//go:build integration

package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func requireHostEnv(t *testing.T) (runtimePath, bundlePath, version string) {
	t.Helper()
	runtimePath = os.Getenv("ZCODE_NATIVE_HOST_RUNTIME")
	bundlePath = os.Getenv("ZCODE_NATIVE_HOST_BUNDLE")
	version = os.Getenv("ZCODE_NATIVE_VERSION")
	if runtimePath == "" || bundlePath == "" || version == "" {
		t.Skip("set ZCODE_NATIVE_HOST_RUNTIME/BUNDLE/VERSION to run the bridge integration test")
	}
	return runtimePath, bundlePath, version
}

func TestHostVerticalSlice(t *testing.T) {
	runtimePath, bundlePath, version := requireHostEnv(t)
	dataDir := t.TempDir()
	workDir := t.TempDir()
	stderr := &lockedBuffer{}

	host, err := StartHost(HostConfig{
		RuntimePath:   runtimePath,
		BundlePath:    bundlePath,
		WorkingDir:    workDir,
		DataBaseDir:   dataDir,
		NativeVersion: version,
		ClientID:      "native-integration",
		Stderr:        stderr,
	})
	if err != nil {
		t.Fatalf("start host: %v", err)
	}
	t.Cleanup(func() {
		if stderr.String() != "" {
			t.Logf("host stderr:\n%s", stderr.String())
		}
		_, _ = host.Close(context.Background())
	})

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	start := time.Now()
	hello, err := host.Handshake(ctx)
	if err != nil {
		t.Fatalf("handshake: %v", err)
	}
	if hello.Version != version {
		t.Fatalf("hello version = %s, want %s", hello.Version, version)
	}
	channel, err := host.Channel()
	if err != nil {
		t.Fatalf("channel: %v", err)
	}
	if err := channel.WaitInitialize(ctx); err != nil {
		t.Fatalf("wait initialize: %v", err)
	}
	startup := time.Since(start)
	rssBytes, rssErr := ProcessRSSBytes(host.PID())

	info, err := channel.Call(ctx, ChannelSystem, "info", nil)
	if err != nil {
		t.Fatalf("system.info: %v", err)
	}
	var infoObject map[string]any
	if err := json.Unmarshal(info, &infoObject); err != nil {
		t.Fatalf("parse system.info %s: %v", info, err)
	}
	if infoObject["platform"] == "" || infoObject["homedir"] == "" {
		t.Fatalf("system.info = %#v", infoObject)
	}

	_, err = channel.Call(ctx, ChannelSystem, "doesNotExist", []any{})
	if !errors.Is(err, contracts.ErrService) {
		t.Fatalf("missing method error = %v, want ErrService", err)
	}
	var serviceErr *contracts.BridgeError
	if !errors.As(err, &serviceErr) || !strings.Contains(serviceErr.Message, "Method not found") {
		t.Fatalf("service error = %#v", serviceErr)
	}

	watchDir := t.TempDir()
	watchRaw, err := channel.Call(ctx, ChannelFileWatcher, "watch", []any{
		map[string]any{"path": watchDir, "recursive": false},
	})
	if err != nil {
		t.Fatalf("file-watcher.watch: %v", err)
	}
	var watchResult struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(watchRaw, &watchResult); err != nil || watchResult.ID == "" {
		t.Fatalf("watch result = %s, err = %v", watchRaw, err)
	}

	stream, err := channel.Listen(ctx, ChannelFileWatcher, "onDynamicChange", watchResult.ID)
	if err != nil {
		t.Fatalf("listen onDynamicChange: %v", err)
	}

	// Windows fs.watch 可能在监听建立瞬间漏掉第一次写入；周期性触发直到收到事件。
	deadline := time.Now().Add(30 * time.Second)
	received := false
	for attempt := 0; !received; attempt++ {
		file := filepath.Join(watchDir, fmt.Sprintf("event-%d-%d.txt", attempt, time.Now().UnixNano()))
		if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
			t.Fatalf("write watched file: %v", err)
		}
		select {
		case event, ok := <-stream.Events():
			if !ok {
				t.Fatalf("event stream closed: %v", stream.Err())
			}
			if event.Channel != ChannelFileWatcher || event.Event != "onDynamicChange" {
				t.Fatalf("event = %+v", event)
			}
			received = true
		case <-time.After(750 * time.Millisecond):
			if time.Now().After(deadline) {
				t.Fatalf("file watcher event not received; stderr:\n%s", stderr.String())
			}
		}
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("close stream: %v", err)
	}
	if _, err := channel.Call(ctx, ChannelFileWatcher, "unwatch", []any{map[string]any{"id": watchResult.ID}}); err != nil {
		t.Fatalf("file-watcher.unwatch: %v", err)
	}

	callsStart := time.Now()
	for i := 0; i < 100; i++ {
		if _, err := channel.Call(ctx, ChannelSystem, "info", nil); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	calls := time.Since(callsStart)

	if err := channel.Close(); err != nil {
		t.Fatalf("close channel: %v", err)
	}
	status, err := host.Close(context.Background())
	if err != nil {
		t.Fatalf("close host: %v", err)
	}
	if status.Code != 0 {
		t.Fatalf("host exit code = %d; stderr:\n%s", status.Code, stderr.String())
	}

	report := map[string]any{
		"startupMs":    startup.Milliseconds(),
		"rssBytes":     rssBytes,
		"rssError":     errorString(rssErr),
		"calls100Ms":   calls.Milliseconds(),
		"hostExitCode": status.Code,
		"hostVersion":  version,
	}
	if output := resolveOverheadOutput(); output != "" {
		payload, _ := json.MarshalIndent(report, "", "  ")
		if err := os.WriteFile(output, append(payload, '\n'), 0o644); err != nil {
			t.Fatalf("write overhead report: %v", err)
		}
	}
	t.Logf("host overhead: startup=%s rss=%d calls100=%s", startup, rssBytes, calls)
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func resolveOverheadOutput() string {
	output := os.Getenv("ZCODE_NATIVE_OVERHEAD_OUT")
	if output == "" {
		return ""
	}
	return output
}
