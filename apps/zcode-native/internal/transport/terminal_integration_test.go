//go:build integration

package transport

import (
	"context"
	"runtime"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

// TestTerminalRealHost 验证 ND23 公开 terminal 通道：真实 shell、输出、resize 与退出。
func TestTerminalRealHost(t *testing.T) {
	runtimePath, bundlePath, version := requireHostEnv(t)
	host, err := StartHost(HostConfig{
		RuntimePath: runtimePath, BundlePath: bundlePath,
		WorkingDir: t.TempDir(), DataBaseDir: t.TempDir(),
		NativeVersion: version, ClientID: "native-nd23-terminal",
	})
	if err != nil {
		t.Fatalf("start host: %v", err)
	}
	t.Cleanup(func() { _, _ = host.Close(context.Background()) })

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if _, err := host.Handshake(ctx); err != nil {
		t.Fatalf("handshake: %v", err)
	}
	channel, err := host.Channel()
	if err != nil {
		t.Fatalf("channel: %v", err)
	}
	if err := channel.WaitInitialize(ctx); err != nil {
		t.Fatalf("wait initialize: %v", err)
	}
	client, err := NewTerminalClient(channel)
	if err != nil {
		t.Fatalf("client: %v", err)
	}

	profile, err := client.Create(ctx, contracts.TerminalCreateParams{Cols: 80, Rows: 24, Cwd: t.TempDir()})
	if err != nil {
		t.Fatalf("create terminal: %v", err)
	}
	defer func() { _ = client.Dispose(context.Background(), profile.ID) }()
	if profile.Shell == "" || profile.ID == "" || !profile.FontFamilySource.Valid() {
		t.Fatalf("profile=%+v", profile)
	}

	data, err := client.Data(ctx, profile.ID)
	if err != nil {
		t.Fatalf("subscribe data: %v", err)
	}
	defer data.Close()
	exit, err := client.Exit(ctx, profile.ID)
	if err != nil {
		t.Fatalf("subscribe exit: %v", err)
	}
	defer exit.Close()

	if err := client.Resize(ctx, profile.ID, 100, 30); err != nil {
		t.Fatalf("resize: %v", err)
	}
	command := "exit\n"
	if runtime.GOOS == "windows" {
		command = "exit\r\n"
	}
	if err := client.Write(ctx, profile.ID, []byte(command)); err != nil {
		t.Fatalf("write: %v", err)
	}

	received := 0
	sawExit := false
	deadline := time.After(45 * time.Second)
	for !sawExit {
		select {
		case chunk, ok := <-data.Data():
			if !ok {
				if data.Err() != nil {
					t.Fatalf("data stream: %v", data.Err())
				}
			} else {
				received += len(chunk)
			}
		case code, ok := <-exit.Exit():
			if ok {
				sawExit = true
				if code < 0 {
					t.Fatalf("exit code=%d", code)
				}
			}
		case <-deadline:
			t.Fatalf("terminal 未在超时内退出，已接收 %d 字节", received)
		}
	}
}
