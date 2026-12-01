package transport

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakeAttachmentConn struct {
	calls    []recordedCall
	response json.RawMessage
	err      error
}

func (f *fakeAttachmentConn) Call(_ context.Context, channel, method string, args []any) (json.RawMessage, error) {
	f.calls = append(f.calls, recordedCall{channel: channel, method: method, args: args})
	if f.err != nil {
		return nil, f.err
	}
	return f.response, nil
}

func (f *fakeAttachmentConn) Listen(context.Context, string, string, any) (ports.EventStream, error) {
	return nil, nil
}

func (f *fakeAttachmentConn) Close() error                         { return nil }
func (f *fakeAttachmentConn) WaitInitialize(context.Context) error { return nil }

func validBeginParams() contracts.AttachmentBeginParams {
	data := []byte("hello")
	return contracts.AttachmentBeginParams{
		Target:      contracts.AttachmentTarget{WorkspacePath: "/w", WorkspaceIdentity: "id-1", SessionID: "s1"},
		UploadID:    "upload-1",
		FileName:    "a.bin",
		MIMEType:    "application/octet-stream",
		TotalBytes:  int64(len(data)),
		TotalChunks: 1,
		Checksum:    contracts.AttachmentChecksum(data),
	}
}

func TestAttachmentClientBegin(t *testing.T) {
	conn := &fakeAttachmentConn{response: json.RawMessage(`{"uploadId":"upload-1","state":"staging","nextChunkIndex":0}`)}
	client, err := NewAttachmentClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.BeginAttachment(context.Background(), validBeginParams())
	if err != nil {
		t.Fatalf("begin 失败: %v", err)
	}
	if result.State != "staging" || result.UploadID != "upload-1" {
		t.Fatalf("begin 结果非法: %+v", result)
	}
	if len(conn.calls) != 1 || conn.calls[0].channel != ChannelAgent || conn.calls[0].method != "attachmentBeginV4" {
		t.Fatalf("调用通道/方法非法: %+v", conn.calls)
	}
	args := marshalArgs(t, conn.calls[0].args)
	for _, want := range []string{`"workspacePath":"/w"`, `"workspaceIdentity":"id-1"`, `"sessionId":"s1"`, `"uploadId":"upload-1"`, `"checksum":"sha256:`} {
		if !strings.Contains(args, want) {
			t.Fatalf("begin 参数缺少 %s: %s", want, args)
		}
	}
}

func TestAttachmentClientChunkCommitAbort(t *testing.T) {
	conn := &fakeAttachmentConn{response: json.RawMessage(`{"uploadId":"upload-1","nextChunkIndex":1}`)}
	client, err := NewAttachmentClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	chunk, err := client.ChunkAttachment(context.Background(), contracts.AttachmentChunkParams{
		Target:   contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"},
		UploadID: "upload-1", SessionID: "s1", ChunkIndex: 0, DataBase64: "aGk=",
	})
	if err != nil || chunk.NextChunkIndex != 1 {
		t.Fatalf("chunk 失败: %+v %v", chunk, err)
	}
	if conn.calls[0].method != "attachmentChunkV4" {
		t.Fatalf("chunk 方法 = %s", conn.calls[0].method)
	}

	conn.response = json.RawMessage(`{"ref":"artifact://x"}`)
	committed, err := client.CommitAttachment(context.Background(), contracts.AttachmentTerminalParams{
		Target:   contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"},
		UploadID: "upload-1", SessionID: "s1",
	})
	if err != nil || committed.Ref != "artifact://x" {
		t.Fatalf("commit 失败: %+v %v", committed, err)
	}

	conn.response = json.RawMessage(`{}`)
	if err := client.AbortAttachment(context.Background(), contracts.AttachmentTerminalParams{
		Target:   contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"},
		UploadID: "upload-1", SessionID: "s1",
	}); err != nil {
		t.Fatalf("abort 失败: %v", err)
	}
	if conn.calls[len(conn.calls)-1].method != "attachmentAbortV4" {
		t.Fatalf("abort 方法 = %s", conn.calls[len(conn.calls)-1].method)
	}
}

func TestAttachmentClientRead(t *testing.T) {
	conn := &fakeAttachmentConn{response: json.RawMessage(`{"dataBase64":"aGk=","mediaType":"image/png","totalBytes":2,"nextOffset":null}`)}
	client, err := NewAttachmentClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.ReadAttachment(context.Background(), contracts.AttachmentReadParams{
		Target:    contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"},
		SessionID: "s1", Ref: "artifact://x", Limit: 1024,
	})
	if err != nil || result.TotalBytes != 2 || result.MediaType != "image/png" {
		t.Fatalf("read 失败: %+v %v", result, err)
	}
	if conn.calls[0].method != "attachmentReadV4" {
		t.Fatalf("read 方法 = %s", conn.calls[0].method)
	}
}

func TestAttachmentClientRejectsInvalidParams(t *testing.T) {
	conn := &fakeAttachmentConn{}
	client, err := NewAttachmentClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.BeginAttachment(context.Background(), contracts.AttachmentBeginParams{}); err == nil {
		t.Fatal("非法 begin 参数应失败")
	}
	if len(conn.calls) != 0 {
		t.Fatal("非法参数不应发起调用")
	}
}

func TestAttachmentClientPropagatesErrors(t *testing.T) {
	conn := &fakeAttachmentConn{err: context.DeadlineExceeded}
	client, err := NewAttachmentClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.BeginAttachment(context.Background(), validBeginParams()); err == nil {
		t.Fatal("连接错误应传播")
	}
}
