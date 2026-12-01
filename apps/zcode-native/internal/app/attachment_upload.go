package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"zcode-native/internal/contracts"
)

// 本文件执行附件上传事务：读内容 → SHA-256 → begin → 从 nextChunkIndex 续传 →
// commit；失败或取消时 best-effort abort。状态更新回到 AttachmentController 的唯一锁。

type attachmentUploadJob struct {
	scopeKey   string
	id         string
	target     contracts.AttachmentTarget
	attachment contracts.ComposerAttachment
	operatorID string
	inline     []byte
}

// pumpLocked 在并发额度内启动排队附件；调用方必须持有 c.mu。
func (c *AttachmentController) pumpLocked() {
	for c.activeUploads < attachmentUploadConcurrency && len(c.queue) > 0 {
		entry := c.queue[0]
		c.queue = c.queue[1:]
		items := c.scopes[entry.scopeKey]
		var current *AttachmentItem
		for index := range items {
			if items[index].ID == entry.id {
				current = &items[index]
				break
			}
		}
		if current == nil || current.ReferenceOwnership != AttachmentOwnershipComposer ||
			(current.Status != AttachmentStatusQueued && current.Status != AttachmentStatusWaitingSession) {
			continue
		}
		target := c.targets[entry.scopeKey]
		if !target.SessionReady() {
			current.Status = AttachmentStatusWaitingSession
			continue
		}
		key := itemKey(entry.scopeKey, current.ID)
		ctx, cancel := context.WithCancel(c.ctx)
		c.inflight[key] = cancel
		c.activeUploads++
		job := attachmentUploadJob{
			scopeKey:   entry.scopeKey,
			id:         current.ID,
			target:     target,
			attachment: current.ComposerAttachment,
			operatorID: current.OperationID,
			inline:     append([]byte(nil), c.inline[key]...),
		}
		go c.runUpload(ctx, job)
	}
}

func (c *AttachmentController) runUpload(ctx context.Context, job attachmentUploadJob) {
	c.updateUploadStatus(job, AttachmentStatusUploading, 0)
	result, err := c.uploadAttachment(ctx, job)
	c.finishUpload(ctx, job, result, err)
}

func (c *AttachmentController) uploadAttachment(ctx context.Context, job attachmentUploadJob) (*contracts.AttachmentRef, error) {
	if c.uploader == nil {
		return nil, ErrAttachmentUploaderUnavailable
	}
	data := job.inline
	if data == nil && job.attachment.LocalPath != "" {
		if c.files == nil {
			return nil, fmt.Errorf("附件读取端口不可用")
		}
		read, err := c.files.ReadFile(job.attachment.LocalPath)
		if err != nil {
			return nil, fmt.Errorf("读取附件失败: %w", err)
		}
		data = read
	}
	plan, err := contracts.PlanPromptAttachment(job.attachment, data != nil)
	if err != nil {
		return nil, err
	}
	if plan.Drop || (data == nil && !plan.ZeroCopy) {
		return nil, &contracts.AttachmentLimitError{
			Code: "attachment.missingContent", FileName: job.attachment.FileName,
			Detail: "附件缺少可读取内容",
		}
	}
	if plan.ZeroCopy {
		ref := contracts.AttachmentRef{
			Ref: job.attachment.LocalPath, FileName: job.attachment.FileName,
			MIMEType: job.attachment.MIMEType, Bytes: job.attachment.SizeBytes,
		}
		return &ref, nil
	}
	if int64(len(data)) > contracts.AttachmentMaxBytes {
		return nil, &contracts.AttachmentLimitError{
			Code: "attachment.payloadTooLarge", FileName: job.attachment.FileName,
			SizeBytes: int64(len(data)), MaxBytes: contracts.AttachmentMaxBytes,
		}
	}
	ref, err := c.uploadTransaction(ctx, job, data)
	if err != nil {
		return nil, err
	}
	return ref, nil
}

func (c *AttachmentController) uploadTransaction(ctx context.Context, job attachmentUploadJob, data []byte) (*contracts.AttachmentRef, error) {
	uploadID := newAttachmentUploadID()
	totalBytes := int64(len(data))
	totalChunks := contracts.AttachmentChunkCount(totalBytes)
	begin := contracts.AttachmentBeginParams{
		Target: job.target, UploadID: uploadID, FileName: job.attachment.FileName,
		MIMEType: job.attachment.MIMEType, TotalBytes: totalBytes,
		TotalChunks: totalChunks, Checksum: contracts.AttachmentChecksum(data),
	}
	if err := begin.Validate(); err != nil {
		return nil, err
	}
	reply, err := c.uploader.BeginAttachment(ctx, begin)
	if err != nil {
		return nil, err
	}
	if err := reply.Validate(); err != nil {
		return nil, err
	}
	began := true
	abort := func() {
		if !began {
			return
		}
		_ = c.uploader.AbortAttachment(context.WithoutCancel(ctx), contracts.AttachmentTerminalParams{
			Target: job.target, UploadID: uploadID, SessionID: job.target.SessionID,
		})
	}
	if reply.State == "committed" {
		began = false
		return &contracts.AttachmentRef{
			Ref: reply.Ref, FileName: job.attachment.FileName,
			MIMEType: job.attachment.MIMEType, Bytes: totalBytes,
		}, nil
	}
	if reply.NextChunkIndex > totalChunks {
		abort()
		return nil, fmt.Errorf("附件上传返回非法进度")
	}
	uploaded := int64(reply.NextChunkIndex) * contracts.AttachmentUploadChunkBytes
	if uploaded > totalBytes {
		uploaded = totalBytes
	}
	c.updateUploadProgress(job, AttachmentStatusUploading, uploaded, totalBytes)
	for index := reply.NextChunkIndex; index < totalChunks; index++ {
		if err := ctx.Err(); err != nil {
			abort()
			return nil, err
		}
		chunk, chunkErr := contracts.EncodeAttachmentChunk(data, index)
		if chunkErr != nil {
			abort()
			return nil, chunkErr
		}
		params := contracts.AttachmentChunkParams{
			Target: job.target, UploadID: uploadID, SessionID: job.target.SessionID,
			ChunkIndex: index, DataBase64: chunk,
		}
		if validateErr := params.Validate(); validateErr != nil {
			abort()
			return nil, validateErr
		}
		result, chunkErr := c.uploader.ChunkAttachment(ctx, params)
		if chunkErr != nil {
			abort()
			return nil, chunkErr
		}
		if result.UploadID != uploadID || result.NextChunkIndex != index+1 {
			abort()
			return nil, fmt.Errorf("附件上传返回非法进度")
		}
		uploaded = int64(index+1) * contracts.AttachmentUploadChunkBytes
		if uploaded > totalBytes {
			uploaded = totalBytes
		}
		c.updateUploadProgress(job, AttachmentStatusUploading, uploaded, totalBytes)
	}
	if err := ctx.Err(); err != nil {
		abort()
		return nil, err
	}
	c.updateUploadProgress(job, AttachmentStatusCommitting, totalBytes, totalBytes)
	committed, err := c.uploader.CommitAttachment(ctx, contracts.AttachmentTerminalParams{
		Target: job.target, UploadID: uploadID, SessionID: job.target.SessionID,
	})
	if err != nil {
		abort()
		return nil, err
	}
	began = false
	if err := committed.Validate(); err != nil {
		return nil, err
	}
	return &contracts.AttachmentRef{
		Ref: committed.Ref, FileName: job.attachment.FileName,
		MIMEType: job.attachment.MIMEType, Bytes: totalBytes,
	}, nil
}

func (c *AttachmentController) updateUploadStatus(job attachmentUploadJob, status AttachmentStatus, progress int) {
	c.updateUploadProgress(job, status, int64(progress), 0)
}

func (c *AttachmentController) updateUploadProgress(job attachmentUploadJob, status AttachmentStatus, uploaded, total int64) {
	key := itemKey(job.scopeKey, job.id)
	c.mu.Lock()
	if c.closed || c.inflight[key] == nil {
		c.mu.Unlock()
		return
	}
	items := c.scopes[job.scopeKey]
	for index := range items {
		if items[index].ID != job.id {
			continue
		}
		items[index].Status = status
		items[index].Progress = attachmentProgressPercent(uploaded, total)
		break
	}
	c.mu.Unlock()
	c.fireNotify()
}

func (c *AttachmentController) finishUpload(ctx context.Context, job attachmentUploadJob, ref *contracts.AttachmentRef, uploadErr error) {
	key := itemKey(job.scopeKey, job.id)
	c.mu.Lock()
	if c.activeUploads > 0 {
		c.activeUploads--
	}
	delete(c.inflight, key)
	if c.closed {
		c.mu.Unlock()
		return
	}
	items := c.scopes[job.scopeKey]
	var current *AttachmentItem
	for index := range items {
		if items[index].ID == job.id {
			current = &items[index]
			break
		}
	}
	if current == nil {
		c.mu.Unlock()
		return
	}
	if uploadErr == nil && ref != nil {
		current.Status = AttachmentStatusReady
		current.Progress = 100
		current.Error = ""
		current.ErrorKind = ""
		current.Ref = ref
		current.Staged = false
		current.ShowComplete = !current.LocalZeroCopy
		c.pumpLocked()
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	if errors.Is(uploadErr, context.Canceled) || errors.Is(uploadErr, context.DeadlineExceeded) || ctx.Err() != nil {
		c.pumpLocked()
		c.mu.Unlock()
		return
	}
	message := "附件上传失败"
	if uploadErr != nil {
		message = uploadErr.Error()
	}
	if isTransientAttachmentError(uploadErr) && current.AutoRetryCount < 1 {
		current.Status = AttachmentStatusQueued
		current.Progress = 0
		current.Error = message
		current.ErrorKind = AttachmentErrorTransient
		current.AutoRetryCount++
		scopeKey, id := job.scopeKey, job.id
		timer := time.AfterFunc(attachmentRetryDelay, func() { c.enqueueRetry(key, scopeKey, id) })
		c.retryTimers[key] = timer
	} else {
		current.Status = AttachmentStatusFailed
		current.Error = message
		if isTransientAttachmentError(uploadErr) {
			current.ErrorKind = AttachmentErrorTransient
		} else {
			current.ErrorKind = AttachmentErrorPermanent
		}
	}
	items = c.scopes[job.scopeKey]
	for index := range items {
		if items[index].ID == job.id {
			items[index] = *current
			break
		}
	}
	c.pumpLocked()
	c.mu.Unlock()
	c.fireNotify()
}

func (c *AttachmentController) enqueueRetry(key, scopeKey, id string) {
	c.mu.Lock()
	delete(c.retryTimers, key)
	if c.closed {
		c.mu.Unlock()
		return
	}
	for _, item := range c.scopes[scopeKey] {
		if item.ID == id && item.Status == AttachmentStatusQueued {
			c.queue = append(c.queue, attachmentQueueEntry{scopeKey: scopeKey, id: id})
			break
		}
	}
	c.pumpLocked()
	c.mu.Unlock()
	c.fireNotify()
}

func attachmentProgressPercent(uploaded, total int64) int {
	if total <= 0 {
		return 0
	}
	percent := int(uploaded * 100 / total)
	if percent > 99 && uploaded < total {
		return 99
	}
	if percent < 0 {
		return 0
	}
	if percent > 99 {
		return 99
	}
	return percent
}

func isTransientAttachmentError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, ErrAttachmentUploaderUnavailable) {
		return false
	}
	var limit *contracts.AttachmentLimitError
	if errors.As(err, &limit) {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, permanent := range []string{
		"payloadtoolarge", "invalidbase64", "invalidserverprogress", "frametoolarge",
		"permission", "eacces", "enoent", "not found", "unsupported",
		"附件缺少", "缺少可读取内容", "远端附件未完成物化",
	} {
		if strings.Contains(message, permanent) {
			return false
		}
	}
	return true
}

func newAttachmentUploadID() string {
	var buffer [12]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return fmt.Sprintf("prompt-attachment-%d", time.Now().UnixNano())
	}
	return "prompt-attachment-" + hex.EncodeToString(buffer[:])
}
