package app

import (
	"context"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

func testUploadJob(size int64) attachmentUploadJob {
	return attachmentUploadJob{
		scopeKey: "scope",
		id:       "item",
		target:   contracts.AttachmentTarget{WorkspacePath: "/w", WorkspaceIdentity: "id-1", SessionID: "s1"},
		attachment: contracts.ComposerAttachment{
			ID: "item", FileName: "a.bin", MIMEType: "application/octet-stream", SizeBytes: size,
		},
		operatorID: "prompt-attachment-item",
	}
}

func TestUploadTransactionCommitOnBegin(t *testing.T) {
	uploader := &fakeAttachmentUploader{commitOnBegin: true}
	ctrl := NewAttachmentController(uploader, nil, nil)
	defer ctrl.Close()
	data := []byte("hello")
	ref, err := ctrl.uploadTransaction(context.Background(), testUploadJob(int64(len(data))), data)
	if err != nil {
		t.Fatalf("事务失败: %v", err)
	}
	if ref == nil || ref.Ref != "artifact://inline" || ref.Bytes != int64(len(data)) {
		t.Fatalf("ref 非法: %+v", ref)
	}
	uploader.mu.Lock()
	defer uploader.mu.Unlock()
	if len(uploader.chunkCalls) != 0 || uploader.abortCalls != 0 {
		t.Fatalf("committed 命中不应分片: chunks=%d aborts=%d", len(uploader.chunkCalls), uploader.abortCalls)
	}
}

func TestUploadTransactionResumesFromServerProgress(t *testing.T) {
	uploader := &fakeAttachmentUploader{beginNext: 1}
	ctrl := NewAttachmentController(uploader, nil, nil)
	defer ctrl.Close()
	data := make([]byte, contracts.AttachmentUploadChunkBytes+10)
	ref, err := ctrl.uploadTransaction(context.Background(), testUploadJob(int64(len(data))), data)
	if err != nil {
		t.Fatalf("事务失败: %v", err)
	}
	if ref == nil || ref.Ref != "artifact://committed" {
		t.Fatalf("ref 非法: %+v", ref)
	}
	uploader.mu.Lock()
	defer uploader.mu.Unlock()
	if len(uploader.chunkCalls) != 1 || uploader.chunkCalls[0].ChunkIndex != 1 {
		t.Fatalf("应从 nextChunkIndex 续传: %+v", uploader.chunkCalls)
	}
	if uploader.lastTotalChunks != 2 || uploader.lastChecksum != contracts.AttachmentChecksum(data) {
		t.Fatalf("begin 元数据非法: chunks=%d checksum=%s", uploader.lastTotalChunks, uploader.lastChecksum)
	}
	if uploader.abortCalls != 0 {
		t.Fatalf("成功事务不应 abort: %d", uploader.abortCalls)
	}
}

func TestUploadTransactionAbortsOnChunkFailure(t *testing.T) {
	uploader := &fakeAttachmentUploader{chunkErr: errTestChunk}
	ctrl := NewAttachmentController(uploader, nil, nil)
	defer ctrl.Close()
	data := []byte("hello")
	if _, err := ctrl.uploadTransaction(context.Background(), testUploadJob(int64(len(data))), data); err == nil {
		t.Fatal("分片失败应返回错误")
	}
	uploader.mu.Lock()
	defer uploader.mu.Unlock()
	if uploader.abortCalls != 1 {
		t.Fatalf("失败后应 abort 一次: %d", uploader.abortCalls)
	}
}

func TestUploadTransactionRejectsInvalidProgress(t *testing.T) {
	uploader := &fakeAttachmentUploader{wrongNext: true}
	ctrl := NewAttachmentController(uploader, nil, nil)
	defer ctrl.Close()
	data := []byte("hello")
	_, err := ctrl.uploadTransaction(context.Background(), testUploadJob(int64(len(data))), data)
	if err == nil || !strings.Contains(err.Error(), "非法进度") {
		t.Fatalf("非法进度应失败: %v", err)
	}
	uploader.mu.Lock()
	defer uploader.mu.Unlock()
	if uploader.abortCalls != 1 {
		t.Fatalf("非法进度后应 abort: %d", uploader.abortCalls)
	}
}

func TestUploadTransactionRejectsOversizedPayload(t *testing.T) {
	uploader := &fakeAttachmentUploader{}
	ctrl := NewAttachmentController(uploader, nil, nil)
	defer ctrl.Close()
	data := make([]byte, contracts.AttachmentMaxBytes+1)
	if _, err := ctrl.uploadTransaction(context.Background(), testUploadJob(int64(len(data))), data); err == nil {
		t.Fatal("超限数据应被拒绝")
	}
}

var errTestChunk = &testChunkError{}

type testChunkError struct{}

func (e *testChunkError) Error() string { return "chunk write failed" }
