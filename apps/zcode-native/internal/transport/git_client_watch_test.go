package transport

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func TestGitClientHostPlatformUsesSystemInfo(t *testing.T) {
	first := &fakeGitConn{responses: map[string]json.RawMessage{"system.info": json.RawMessage(`{"homedir":"/fixture-home","platform":"linux"}`)}}
	second := &fakeGitConn{responses: map[string]json.RawMessage{"system.info": json.RawMessage(`{"homedir":"/fixture-home","platform":"win32"}`)}}
	source := &fakeGitSource{conn: first}
	client, _ := NewGitClientFrom(source)
	platform, err := client.GetGitHostPlatform(context.Background())
	if err != nil || platform != "linux" {
		t.Fatalf("目标 Host 平台 = %q err=%v", platform, err)
	}
	gitAssertCall(t, first.calls[0], "system", "info", `[]`)
	source.conn = second
	platform, err = client.GetGitHostPlatform(context.Background())
	if err != nil || platform != "win32" || source.resolutions != 2 {
		t.Fatalf("重连必须重新读取 Host 平台: %q err=%v resolutions=%d", platform, err, source.resolutions)
	}
	gitAssertCall(t, second.calls[0], "system", "info", `[]`)
	var _ ports.GitWatchPlatform = (*GitClient)(nil)
}

func TestGitClientHostPlatformDoesNotGuessOnErrors(t *testing.T) {
	for _, raw := range []string{`null`, `{}`, `{"homedir":"/fixture-home","platform":null}`, `{"homedir":"/fixture-home","platform":false}`, `{"homedir":"/fixture-home","platform":" "}`} {
		conn := &fakeGitConn{responses: map[string]json.RawMessage{"system.info": json.RawMessage(raw)}}
		platform, err := gitClientForTest(t, conn).GetGitHostPlatform(context.Background())
		if err == nil || platform != "" {
			t.Fatalf("不明平台应报错，不使用前端平台兜底: raw=%s platform=%q err=%v", raw, platform, err)
		}
	}
	serviceErr := contracts.NewServiceError(-32603, "Fixture system info failure", nil)
	conn := &fakeGitConn{err: serviceErr}
	if platform, err := gitClientForTest(t, conn).GetGitHostPlatform(context.Background()); platform != "" || !errors.Is(err, serviceErr) {
		t.Fatalf("平台查询失败保留 code 且无猜测: %q err=%v", platform, err)
	}
}

func TestGitFileWatcherDynamicSourceReconnection(t *testing.T) {
	first := &fakeFileConn{responses: map[string]json.RawMessage{"watch": json.RawMessage(`{"id":"first-watch"}`)}}
	second := &fakeFileConn{responses: map[string]json.RawMessage{"watch": json.RawMessage(`{"id":"second-watch"}`)}}
	source := &fakeGitSource{conn: first}
	client, err := NewFileWatcherClientFrom(source)
	if err != nil || source.resolutions != 0 {
		t.Fatalf("构造不固定连接: err=%v resolutions=%d", err, source.resolutions)
	}
	ctx := context.Background()
	if id, err := client.Watch(ctx, "/w/.git", true); err != nil || id != "first-watch" {
		t.Fatalf("first watch = %q err=%v", id, err)
	}
	if _, err := client.WatchEvents(ctx, "first-watch"); err != nil {
		t.Fatal(err)
	}
	source.conn = second
	if id, err := client.Watch(ctx, "/w/.git", false); err != nil || id != "second-watch" {
		t.Fatalf("second watch = %q err=%v", id, err)
	}
	if _, err := client.WatchEvents(ctx, "second-watch"); err != nil {
		t.Fatal(err)
	}
	if err := client.Unwatch(ctx, "second-watch"); err != nil {
		t.Fatal(err)
	}
	if source.resolutions != 5 || len(first.calls) != 1 || len(first.listens) != 1 || len(second.calls) != 2 || len(second.listens) != 1 {
		t.Fatalf("watch/listen/unwatch 必须逐次解析连接: resolutions=%d first=%+v second=%+v", source.resolutions, first, second)
	}
	gitAssertCall(t, second.calls[0], "file-watcher", "watch", `[{"path":"/w/.git","recursive":false}]`)
	gitAssertCall(t, second.calls[1], "file-watcher", "unwatch", `[{"id":"second-watch"}]`)
	if second.listens[0].event != "onDynamicChange" || second.listens[0].arg != "second-watch" {
		t.Fatalf("监听协议不变: %+v", second.listens[0])
	}
}

func TestGitFileWatcherSourceFailuresNeverFallback(t *testing.T) {
	conn := &fakeFileConn{responses: map[string]json.RawMessage{"watch": json.RawMessage(`{"id":"fixture-watch"}`)}}
	source := &fakeGitSource{conn: conn}
	client, _ := NewFileWatcherClientFrom(source)
	ctx := context.Background()
	if _, err := client.Watch(ctx, "/w", false); err != nil {
		t.Fatal(err)
	}
	source.err = contracts.NewClosedError(19, errors.New("fixture disconnected"))
	if _, err := client.Watch(ctx, "/w", false); !errors.Is(err, contracts.ErrClosed) {
		t.Fatalf("watch source error = %v", err)
	}
	if _, err := client.WatchEvents(ctx, "fixture-watch"); !errors.Is(err, contracts.ErrClosed) {
		t.Fatalf("listen source error = %v", err)
	}
	if err := client.Unwatch(ctx, "fixture-watch"); !errors.Is(err, contracts.ErrClosed) {
		t.Fatalf("unwatch source error = %v", err)
	}
	if len(conn.calls) != 1 || len(conn.listens) != 0 {
		t.Fatal("来源失败不能向旧连接发调用/订阅")
	}
	source.err, source.conn = nil, nil
	if _, err := client.Watch(ctx, "/w", false); err == nil {
		t.Fatal("nil source conn 必须报错")
	}
	before := source.resolutions
	if _, err := client.Watch(ctx, "", false); err == nil {
		t.Fatal("空路径必须报错")
	}
	if err := client.Unwatch(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := client.WatchEvents(ctx, ""); err == nil {
		t.Fatal("空 watcher ID 必须报错")
	}
	if source.resolutions != before {
		t.Fatal("参数无效或 no-op 不应解析连接")
	}
	if _, err := NewFileWatcherClientFrom(nil); err == nil {
		t.Fatal("nil source 应拒绝")
	}
}
