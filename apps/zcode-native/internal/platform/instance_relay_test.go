package platform

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

func relayLayout(t *testing.T) contracts.RootPaths {
	t.Helper()
	home := t.TempDir()
	layout, err := contracts.BuildRootPaths(contracts.NativeIdentity(), contracts.RootInput{
		HomeDir:      home,
		UserDataRoot: filepath.Join(home, "appdata"),
		CacheRoot:    filepath.Join(home, "cache"),
	})
	if err != nil {
		t.Fatalf("构造布局失败: %v", err)
	}
	return layout
}

func TestInstanceRelayForwardsLaunchArgs(t *testing.T) {
	layout := relayLayout(t)
	relay, err := NewInstanceRelay()
	if err != nil {
		t.Fatalf("创建中继: %v", err)
	}
	defer relay.Close()
	guard := NewInstanceGuard(layout)
	guard.SetRelay(relay.Address(), relay.Token())
	if err := guard.Acquire(); err != nil {
		t.Fatalf("获取实例锁: %v", err)
	}
	defer guard.Release()

	deliveries := make(chan []string, 1)
	relay.Serve(func(args []string, workingDir string) {
		deliveries <- append([]string{workingDir}, args...)
	})

	forwarded, err := ForwardLaunch(layout, []string{"--open-workspace", "."}, "C:/work")
	if err != nil || !forwarded {
		t.Fatalf("转发失败: forwarded=%v err=%v", forwarded, err)
	}
	select {
	case got := <-deliveries:
		if len(got) != 3 || got[0] != "C:/work" || got[1] != "--open-workspace" || got[2] != "." {
			t.Fatalf("转发内容错误: %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("首个实例未收到转发")
	}

	holder, err := readLockHolder(layout.InstanceLockFile())
	if err != nil {
		t.Fatalf("读取锁持有者: %v", err)
	}
	if holder.RelayAddress != relay.Address() || holder.RelayToken != relay.Token() {
		t.Fatalf("锁持有者未发布中继信息: %+v", holder)
	}
}

func TestForwardLaunchWithoutRelay(t *testing.T) {
	layout := relayLayout(t)
	guard := NewInstanceGuard(layout)
	if err := guard.Acquire(); err != nil {
		t.Fatalf("获取实例锁: %v", err)
	}
	defer guard.Release()
	forwarded, err := ForwardLaunch(layout, []string{"x"}, ".")
	if err != nil || forwarded {
		t.Fatalf("缺少中继应返回 false,nil: forwarded=%v err=%v", forwarded, err)
	}
}

func TestForwardLaunchRejectsBadToken(t *testing.T) {
	layout := relayLayout(t)
	relay, err := NewInstanceRelay()
	if err != nil {
		t.Fatalf("创建中继: %v", err)
	}
	defer relay.Close()
	guard := NewInstanceGuard(layout)
	guard.SetRelay(relay.Address(), relay.Token())
	if err := guard.Acquire(); err != nil {
		t.Fatalf("获取实例锁: %v", err)
	}
	defer guard.Release()
	relay.Serve(func([]string, string) {})

	holder, err := readLockHolder(layout.InstanceLockFile())
	if err != nil {
		t.Fatalf("读取锁持有者: %v", err)
	}
	holder.RelayToken = "invalid-token"
	data, err := json.Marshal(holder)
	if err != nil {
		t.Fatalf("序列化: %v", err)
	}
	if err := os.WriteFile(layout.InstanceLockFile(), append(data, '\n'), 0o600); err != nil {
		t.Fatalf("改写锁持有者: %v", err)
	}

	forwarded, err := ForwardLaunch(layout, []string{"x"}, ".")
	if forwarded || err == nil || !strings.Contains(err.Error(), "拒绝") {
		t.Fatalf("错误令牌应被拒绝: forwarded=%v err=%v", forwarded, err)
	}
}

func TestForwardLaunchUnreachableRelay(t *testing.T) {
	layout := relayLayout(t)
	holder := LockHolder{
		AppID:        layout.Identity.AppID,
		PID:          os.Getpid(),
		RelayAddress: "127.0.0.1:1",
		RelayToken:   "token",
	}
	data, err := json.Marshal(holder)
	if err != nil {
		t.Fatalf("序列化: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(layout.InstanceLockFile()), 0o755); err != nil {
		t.Fatalf("创建锁目录: %v", err)
	}
	if err := os.WriteFile(layout.InstanceLockFile(), append(data, '\n'), 0o600); err != nil {
		t.Fatalf("写入锁: %v", err)
	}
	defer os.Remove(layout.InstanceLockFile())

	forwarded, err := ForwardLaunch(layout, []string{"x"}, ".")
	if forwarded || err == nil || !strings.Contains(err.Error(), "连接首个实例失败") {
		t.Fatalf("不可达中继应报错: forwarded=%v err=%v", forwarded, err)
	}
}

func TestInstanceRelayCloseIdempotent(t *testing.T) {
	relay, err := NewInstanceRelay()
	if err != nil {
		t.Fatalf("创建中继: %v", err)
	}
	if err := relay.Close(); err != nil {
		t.Fatalf("第一次关闭: %v", err)
	}
	if err := relay.Close(); err != nil {
		t.Fatalf("重复关闭应幂等: %v", err)
	}
}

func urlQueryEscape(value string) string {
	return url.QueryEscape(value)
}
