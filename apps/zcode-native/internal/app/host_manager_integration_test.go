//go:build integration

package app_test

import (
	"context"
	"os"
	"testing"
	"time"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/transport"
)

func TestHostManagerRealHost(t *testing.T) {
	runtimePath := os.Getenv("ZCODE_NATIVE_HOST_RUNTIME")
	bundlePath := os.Getenv("ZCODE_NATIVE_HOST_BUNDLE")
	version := os.Getenv("ZCODE_NATIVE_VERSION")
	if runtimePath == "" || bundlePath == "" || version == "" {
		t.Skip("set ZCODE_NATIVE_HOST_RUNTIME/BUNDLE/VERSION to run the window host integration test")
	}

	launcher := transport.NewLauncher(transport.HostConfig{
		RuntimePath:   runtimePath,
		BundlePath:    bundlePath,
		WorkingDir:    t.TempDir(),
		DataBaseDir:   t.TempDir(),
		NativeVersion: version,
		ClientID:      "native-nd08",
	})
	manager := app.NewHostManager(launcher, version, "native-nd08")

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := manager.Start(ctx); err != nil {
		t.Fatalf("启动窗口 Host 失败: %v", err)
	}
	t.Cleanup(func() {
		_, _ = manager.Stop(context.Background())
	})
	if manager.State() != contracts.HostStateReady {
		t.Fatalf("状态应为 ready，实际 %s", manager.State())
	}

	raw, err := manager.Call(ctx, transport.ChannelSystem, "info", nil)
	if err != nil {
		t.Fatalf("system.info 调用失败: %v", err)
	}
	t.Logf("system.info = %s", raw)

	if _, err := manager.Stop(ctx); err != nil {
		t.Fatalf("停止窗口 Host 失败: %v", err)
	}
	if manager.State() != contracts.HostStateClosed {
		t.Fatalf("停止后应为 closed，实际 %s", manager.State())
	}
}
