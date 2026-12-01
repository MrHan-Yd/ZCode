package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

type fakeAttachmentUploader struct {
	mu              sync.Mutex
	beginCalls      int
	chunkCalls      []contracts.AttachmentChunkParams
	commitCalls     int
	abortCalls      int
	beginNext       int
	commitOnBegin   bool
	beginErr        error
	chunkErr        error
	wrongNext       bool
	lastChecksum    string
	lastTotalChunks int
}

func (f *fakeAttachmentUploader) BeginAttachment(_ context.Context, params contracts.AttachmentBeginParams) (contracts.AttachmentBeginResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.beginCalls++
	f.lastChecksum = params.Checksum
	f.lastTotalChunks = params.TotalChunks
	if f.beginErr != nil {
		return contracts.AttachmentBeginResult{}, f.beginErr
	}
	if f.commitOnBegin {
		return contracts.AttachmentBeginResult{
			UploadID: params.UploadID, State: "committed", NextChunkIndex: params.TotalChunks,
			Ref: "artifact://inline",
		}, nil
	}
	return contracts.AttachmentBeginResult{
		UploadID: params.UploadID, State: "staging", NextChunkIndex: f.beginNext,
	}, nil
}

func (f *fakeAttachmentUploader) ChunkAttachment(_ context.Context, params contracts.AttachmentChunkParams) (contracts.AttachmentChunkResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chunkCalls = append(f.chunkCalls, params)
	if f.chunkErr != nil {
		return contracts.AttachmentChunkResult{}, f.chunkErr
	}
	next := params.ChunkIndex + 1
	if f.wrongNext {
		next++
	}
	return contracts.AttachmentChunkResult{UploadID: params.UploadID, NextChunkIndex: next}, nil
}

func (f *fakeAttachmentUploader) CommitAttachment(_ context.Context, params contracts.AttachmentTerminalParams) (contracts.AttachmentCommitResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commitCalls++
	return contracts.AttachmentCommitResult{Ref: "artifact://committed"}, nil
}

func (f *fakeAttachmentUploader) AbortAttachment(_ context.Context, _ contracts.AttachmentTerminalParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.abortCalls++
	return nil
}

func (f *fakeAttachmentUploader) ReadAttachment(_ context.Context, _ contracts.AttachmentReadParams) (contracts.AttachmentReadResult, error) {
	return contracts.AttachmentReadResult{}, nil
}

type fakeAttachmentFiles struct {
	mu       sync.Mutex
	files    map[string][]byte
	temps    map[string][]byte
	writeErr error
}

func (f *fakeAttachmentFiles) ReadFile(path string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.files[path]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte(nil), data...), nil
}

func (f *fakeAttachmentFiles) WriteTemp(name string, data []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.writeErr != nil {
		return "", f.writeErr
	}
	path := "/tmp/attachments/" + name
	f.temps[path] = append([]byte(nil), data...)
	return path, nil
}

func testAttachmentScope(session string) contracts.DraftScope {
	return contracts.DraftScope{
		WorkspacePath: "/tmp/nd14", WorkspaceIdentity: "id-1", SessionID: session,
	}
}

func waitAttachment(t *testing.T, c *AttachmentController, scope contracts.DraftScope, id string, status AttachmentStatus) AttachmentItem {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, item := range c.Snapshot(scope) {
			if (id == "" || item.ID == id) && item.Status == status {
				return item
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待附件状态 %s 超时: %+v", status, c.Snapshot(scope))
	return AttachmentItem{}
}

func TestAttachmentAddPathsZeroCopy(t *testing.T) {
	ctrl := NewAttachmentController(nil, nil, nil)
	defer ctrl.Close()
	scope := testAttachmentScope("")
	added, limited := ctrl.AddPaths(scope, []string{"/w/a.txt"}, contracts.AttachmentSourceFile)
	if added != 1 || limited {
		t.Fatalf("添加结果 = %d, %v", added, limited)
	}
	items := ctrl.Snapshot(scope)
	if len(items) != 1 || !items[0].Ready() || !items[0].LocalZeroCopy {
		t.Fatalf("本地路径附件应直接 ready: %+v", items)
	}
	if items[0].Ref == nil || items[0].Ref.Ref != "/w/a.txt" || items[0].MIMEType != "text/plain" {
		t.Fatalf("零拷贝 ref 非法: %+v", items[0].Ref)
	}
	refs, ok := ctrl.PrepareForSend(scope)
	if !ok || len(refs) != 1 || refs[0].Ref != "/w/a.txt" {
		t.Fatalf("发送门禁应通过: %+v %v", refs, ok)
	}
}

func TestAttachmentLimitAndIdentityIsolation(t *testing.T) {
	ctrl := NewAttachmentController(nil, nil, nil)
	defer ctrl.Close()
	scope := testAttachmentScope("")
	paths := make([]string, 10)
	for index := range paths {
		paths[index] = "/w/file-" + string(rune('a'+index)) + ".txt"
	}
	added, limited := ctrl.AddPaths(scope, paths, contracts.AttachmentSourceFile)
	if added != contracts.MaxChatAttachments || !limited || len(ctrl.Snapshot(scope)) != contracts.MaxChatAttachments {
		t.Fatalf("应限制在 %d 个附件: %d %v", contracts.MaxChatAttachments, added, limited)
	}
	other := testAttachmentScope("")
	other.WorkspaceIdentity = "id-2"
	if len(ctrl.Snapshot(other)) != 0 {
		t.Fatal("同路径不同 identity 不应共享附件")
	}
}

func TestAttachmentRemoveAndClear(t *testing.T) {
	ctrl := NewAttachmentController(nil, nil, nil)
	defer ctrl.Close()
	scope := testAttachmentScope("")
	ctrl.AddPaths(scope, []string{"/w/a.txt", "/w/b.txt"}, contracts.AttachmentSourceFile)
	items := ctrl.Snapshot(scope)
	if !ctrl.Remove(scope, items[0].ID) || len(ctrl.Snapshot(scope)) != 1 {
		t.Fatal("移除单项失败")
	}
	if !ctrl.Clear(scope, nil) || len(ctrl.Snapshot(scope)) != 0 {
		t.Fatal("清空附件失败")
	}
}

func TestAttachmentClipboardTextAndImage(t *testing.T) {
	files := &fakeAttachmentFiles{temps: map[string][]byte{}}
	ctrl := NewAttachmentController(nil, files, nil)
	defer ctrl.Close()
	scope := testAttachmentScope("")
	if err := ctrl.AddClipboardText(scope, "hello\nworld"); err != nil {
		t.Fatalf("剪贴板文本失败: %v", err)
	}
	text := ctrl.Snapshot(scope)[0]
	if text.SourceKind != contracts.AttachmentSourceClipboardText || text.LineCount != 2 || text.CharCount != 11 {
		t.Fatalf("剪贴板文本元数据非法: %+v", text.ComposerAttachment)
	}
	if text.LocalPath == "" || !text.Ready() {
		t.Fatalf("剪贴板文本应落盘并 ready: %+v", text)
	}
	if err := ctrl.AddClipboardImage(scope, []byte{1, 2, 3}, "image/png"); err != nil {
		t.Fatalf("剪贴板图片失败: %v", err)
	}
	image := ctrl.Snapshot(scope)[1]
	if image.SourceKind != contracts.AttachmentSourceClipboardImage || image.SizeBytes != 3 || image.MIMEType != "image/png" {
		t.Fatalf("剪贴板图片元数据非法: %+v", image.ComposerAttachment)
	}
}

func TestAttachmentRestoreSessionOwned(t *testing.T) {
	ctrl := NewAttachmentController(nil, nil, nil)
	defer ctrl.Close()
	scope := testAttachmentScope("s1")
	refs := []contracts.AttachmentRef{{Ref: "artifact://x", FileName: "a.png", MIMEType: "image/png", Bytes: 10}}
	if !ctrl.RestoreSessionOwned(scope, refs) {
		t.Fatal("恢复 session-owned 附件失败")
	}
	item := ctrl.Snapshot(scope)[0]
	if item.ReferenceOwnership != AttachmentOwnershipSession || !item.Ready() || !item.Adopted {
		t.Fatalf("恢复结果非法: %+v", item)
	}
	if ctrl.RestoreSessionOwned(scope, refs) {
		t.Fatal("已有附件时不应再恢复")
	}
	prepared, ok := ctrl.PrepareForSend(scope)
	if !ok || prepared[0].Ref != "artifact://x" {
		t.Fatalf("恢复后应可发送: %+v %v", prepared, ok)
	}
}

func TestAttachmentPromoteRequeuesInline(t *testing.T) {
	uploader := &fakeAttachmentUploader{}
	ctrl := NewAttachmentController(uploader, nil, nil)
	defer ctrl.Close()
	root := testAttachmentScope("")
	data := []byte("inline-image")
	if _, err := ctrl.AddInline(root, "a.png", "image/png", data); err != nil {
		t.Fatalf("内联附件失败: %v", err)
	}
	waitAttachment(t, ctrl, root, "", AttachmentStatusWaitingSession)
	session := testAttachmentScope("s1")
	if !ctrl.Promote(root, session) {
		t.Fatal("Root 提升失败")
	}
	item := waitAttachment(t, ctrl, session, "", AttachmentStatusReady)
	if item.Ref == nil || item.Ref.Ref != "artifact://committed" {
		t.Fatalf("上传结果非法: %+v", item.Ref)
	}
	uploader.mu.Lock()
	defer uploader.mu.Unlock()
	if uploader.beginCalls != 1 || uploader.commitCalls != 1 || uploader.lastChecksum != contracts.AttachmentChecksum(data) {
		t.Fatalf("上传事务调用异常: begins=%d commits=%d checksum=%s",
			uploader.beginCalls, uploader.commitCalls, uploader.lastChecksum)
	}
}

func TestAttachmentPermanentFailureAndRetry(t *testing.T) {
	uploader := &fakeAttachmentUploader{beginErr: errors.New("permission denied")}
	ctrl := NewAttachmentController(uploader, nil, nil)
	defer ctrl.Close()
	scope := testAttachmentScope("s1")
	id, err := ctrl.AddInline(scope, "a.png", "image/png", []byte("data"))
	if err != nil {
		t.Fatalf("内联附件失败: %v", err)
	}
	failed := waitAttachment(t, ctrl, scope, id, AttachmentStatusFailed)
	if failed.ErrorKind != AttachmentErrorPermanent || !strings.Contains(failed.Error, "permission") {
		t.Fatalf("失败分类非法: %+v", failed)
	}
	uploader.mu.Lock()
	uploader.beginErr = nil
	uploader.mu.Unlock()
	if !ctrl.Retry(scope, id) {
		t.Fatal("重试失败")
	}
	waitAttachment(t, ctrl, scope, id, AttachmentStatusReady)
}

func TestAttachmentTransientFailureAutoRetriesOnce(t *testing.T) {
	uploader := &fakeAttachmentUploader{chunkErr: errors.New("network hiccup")}
	ctrl := NewAttachmentController(uploader, nil, nil)
	defer ctrl.Close()
	scope := testAttachmentScope("s1")
	id, err := ctrl.AddInline(scope, "a.png", "image/png", []byte("data"))
	if err != nil {
		t.Fatalf("内联附件失败: %v", err)
	}
	failed := waitAttachment(t, ctrl, scope, id, AttachmentStatusFailed)
	if failed.ErrorKind != AttachmentErrorTransient {
		t.Fatalf("瞬时失败分类非法: %+v", failed)
	}
	uploader.mu.Lock()
	defer uploader.mu.Unlock()
	if uploader.beginCalls != 2 {
		t.Fatalf("应自动重试一次: %d", uploader.beginCalls)
	}
}

func TestAttachmentRuntimeUnavailableKeepsLocalAndZeroCopy(t *testing.T) {
	ctrl := NewAttachmentController(nil, nil, nil)
	defer ctrl.Close()
	scope := testAttachmentScope("")
	if _, err := ctrl.AddInline(scope, "a.png", "image/png", []byte("data")); err != nil {
		t.Fatalf("内联附件失败: %v", err)
	}
	ctrl.AddPaths(scope, []string{"/w/local.txt"}, contracts.AttachmentSourceFile)
	ctrl.RuntimeUnavailable()
	items := ctrl.Snapshot(scope)
	var inlineItem, localItem *AttachmentItem
	for index := range items {
		if items[index].LocalZeroCopy {
			localItem = &items[index]
		} else {
			inlineItem = &items[index]
		}
	}
	if inlineItem == nil || inlineItem.Status != AttachmentStatusWaitingSession ||
		inlineItem.ErrorKind != AttachmentErrorRuntimeRestarted ||
		inlineItem.RuntimeRebuildRetryCount != 1 {
		t.Fatalf("内联附件应降回 waitingSession: %+v", inlineItem)
	}
	if localItem == nil || !localItem.Ready() {
		t.Fatalf("本地零拷贝不应受换代影响: %+v", localItem)
	}
}

func TestAttachmentSendGateBlocksUnready(t *testing.T) {
	ctrl := NewAttachmentController(nil, nil, nil)
	defer ctrl.Close()
	scope := testAttachmentScope("")
	id, err := ctrl.AddInline(scope, "a.png", "image/png", []byte("data"))
	if err != nil {
		t.Fatalf("内联附件失败: %v", err)
	}
	ctrl.AddPaths(scope, []string{"/w/a.txt"}, contracts.AttachmentSourceFile)
	if _, ok := ctrl.PrepareForSend(scope); ok {
		t.Fatal("存在未就绪附件时应拒绝发送")
	}
	ctrl.Remove(scope, id)
	if refs, ok := ctrl.PrepareForSend(scope); !ok || len(refs) != 1 {
		t.Fatalf("移除未就绪项后应可发送: %+v %v", refs, ok)
	}
}
