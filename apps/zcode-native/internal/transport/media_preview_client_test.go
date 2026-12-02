package transport

import (
	"context"
	"encoding/json"
	"testing"
)

func TestMediaPreviewClientPrepareAndRelease(t *testing.T) {
	conn := &fakeFileConn{responses: map[string]json.RawMessage{
		"prepare": json.RawMessage(`{"kind":"local-url","mediaType":"video/mp4","path":"/w/clip.mp4","size":2048,"url":"zcode-media://x"}`),
		"release": json.RawMessage(`null`),
	}}
	client, err := NewMediaPreviewClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	preparation, err := client.PrepareMediaPreview(context.Background(), "/w/clip.mp4", "video")
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if preparation.Kind != "local-url" || preparation.Path != "/w/clip.mp4" || preparation.MediaType != "video/mp4" {
		t.Fatalf("准备 = %+v", preparation)
	}
	if conn.calls[0].channel != ChannelMediaPreview || conn.calls[0].method != "prepare" {
		t.Fatalf("调用 = %+v", conn.calls[0])
	}
	if got := marshalArgs(t, conn.calls[0].args); got != `[{"expectedKind":"video","path":"/w/clip.mp4"}]` {
		t.Fatalf("参数 = %s", got)
	}
	if err := client.ReleaseMediaPreview(context.Background(), "lease-1"); err != nil {
		t.Fatalf("release: %v", err)
	}
	if conn.calls[1].method != "release" {
		t.Fatalf("release 调用 = %+v", conn.calls[1])
	}
	if err := client.ReleaseMediaPreview(context.Background(), ""); err != nil {
		t.Fatalf("空 release 应为空操作: %v", err)
	}
	if len(conn.calls) != 2 {
		t.Fatalf("空 release 不应调用 RPC: %d", len(conn.calls))
	}
}

func TestMediaPreviewClientRejectsBadUnion(t *testing.T) {
	cases := []string{
		`{"kind":"remote","mediaType":"video/mp4","url":"https://x"}`,
		`{"kind":"inline","mediaType":"audio/mpeg","dataBase64":"","size":0}`,
		`{"kind":"host-range-url","mediaType":"video/mp4","previewId":"p","url":"https://x"}`,
		`{"kind":"local-url","mediaType":"","path":"/w/a.mp4"}`,
	}
	for _, response := range cases {
		conn := &fakeFileConn{responses: map[string]json.RawMessage{"prepare": json.RawMessage(response)}}
		client, err := NewMediaPreviewClient(conn)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.PrepareMediaPreview(context.Background(), "/w/a.mp4", "video"); err == nil {
			t.Fatalf("应拒绝 %s", response)
		}
	}
	if _, err := NewMediaPreviewClient(nil); err == nil {
		t.Fatal("nil 连接应被拒绝")
	}
}
