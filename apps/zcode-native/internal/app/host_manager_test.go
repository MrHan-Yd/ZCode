package app

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type noopChannel struct{}

func (noopChannel) WaitInitialize(context.Context) error { return nil }

func (noopChannel) Call(context.Context, string, string, []any) (json.RawMessage, error) {
	return json.RawMessage("null"), nil
}

func (noopChannel) Listen(context.Context, string, string, any) (ports.EventStream, error) {
	return nil, errors.New("listen not implemented in fake")
}

func (noopChannel) Close() error { return nil }

type fakeHost struct {
	hello        contracts.HelloMessage
	handshakeErr error
	channelErr   error
	channel      ports.ChannelConn
	exit         chan contracts.ExitStatus
	exitOnce     sync.Once
}

func newFakeHost() *fakeHost {
	return &fakeHost{
		hello:   contracts.HelloMessage{Type: contracts.HelloMessageType, Version: "test", Platform: "win32", Arch: "x64", PID: 1},
		channel: noopChannel{},
		exit:    make(chan contracts.ExitStatus, 1),
	}
}

func (f *fakeHost) Start(context.Context) error { return nil }

func (f *fakeHost) Handshake(context.Context, string, string) (contracts.HelloMessage, error) {
	return f.hello, f.handshakeErr
}

func (f *fakeHost) Channel() (ports.ChannelConn, error) {
	if f.channelErr != nil {
		return nil, f.channelErr
	}
	return f.channel, nil
}

func (f *fakeHost) Wait() (contracts.ExitStatus, error) {
	status := <-f.exit
	return status, nil
}

func (f *fakeHost) Close(context.Context) (contracts.ExitStatus, error) {
	status := contracts.ExitStatus{Code: 0}
	f.triggerExit(status)
	return status, nil
}

func (f *fakeHost) CloseInput() error { return nil }
func (f *fakeHost) Terminate() error  { return nil }
func (f *fakeHost) Kill() error       { return nil }

func (f *fakeHost) triggerExit(status contracts.ExitStatus) {
	f.exitOnce.Do(func() { f.exit <- status })
}

type fakeLauncher struct {
	mu           sync.Mutex
	hosts        []*fakeHost
	launchErr    error
	handshakeErr error
}

func (l *fakeLauncher) Launch(context.Context) (ports.HostProcess, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.launchErr != nil {
		return nil, l.launchErr
	}
	host := newFakeHost()
	host.handshakeErr = l.handshakeErr
	l.hosts = append(l.hosts, host)
	return host, nil
}

func (l *fakeLauncher) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.hosts)
}

func (l *fakeLauncher) at(index int) *fakeHost {
	l.mu.Lock()
	defer l.mu.Unlock()
	if index < 0 || index >= len(l.hosts) {
		return nil
	}
	return l.hosts[index]
}

func waitForState(t *testing.T, manager *HostManager, want contracts.HostState) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if manager.State() == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("状态未到 %s，实际 %s", want, manager.State())
}

func waitForHostCount(t *testing.T, launcher *fakeLauncher, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if launcher.count() == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("Host 数未到 %d，实际 %d", want, launcher.count())
}

func TestHostManagerStartReadyAndStop(t *testing.T) {
	launcher := &fakeLauncher{}
	manager := NewHostManager(launcher, "test", "client")
	if err := manager.Start(context.Background()); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	if manager.State() != contracts.HostStateReady {
		t.Fatalf("状态应为 ready，实际 %s", manager.State())
	}
	if _, err := manager.Channel(); err != nil {
		t.Fatalf("ready 时应能取连接: %v", err)
	}
	// 重复 Start 幂等，不重复拉起。
	if err := manager.Start(context.Background()); err != nil {
		t.Fatalf("重复启动失败: %v", err)
	}
	if launcher.count() != 1 {
		t.Fatalf("不应重复拉起 Host，实际 %d", launcher.count())
	}

	status, err := manager.Stop(context.Background())
	if err != nil {
		t.Fatalf("停止失败: %v", err)
	}
	if status.Code != 0 {
		t.Fatalf("退出码应为 0，实际 %d", status.Code)
	}
	if manager.State() != contracts.HostStateClosed {
		t.Fatalf("停止后状态应为 closed，实际 %s", manager.State())
	}
	// 重复 Stop 返回同一结果。
	if _, err := manager.Stop(context.Background()); err != nil {
		t.Fatalf("重复停止失败: %v", err)
	}
	if _, err := manager.Channel(); err == nil {
		t.Fatal("关闭后不应再取到连接")
	}
}

func TestHostManagerHandshakeFailure(t *testing.T) {
	launcher := &fakeLauncher{handshakeErr: errors.New("版本不一致")}
	manager := NewHostManager(launcher, "1", "c")
	if err := manager.Start(context.Background()); err == nil {
		t.Fatal("握手失败时 Start 应返回错误")
	}
	if manager.State() != contracts.HostStateFailed {
		t.Fatalf("状态应为 failed，实际 %s", manager.State())
	}
	if err := manager.Start(context.Background()); !errors.Is(err, ErrHostFailed) {
		t.Fatalf("failed 后重试应返回 ErrHostFailed，实际 %v", err)
	}
}

func TestHostManagerLaunchFailure(t *testing.T) {
	launcher := &fakeLauncher{launchErr: errors.New("缺少 runtime")}
	manager := NewHostManager(launcher, "1", "c")
	if err := manager.Start(context.Background()); err == nil {
		t.Fatal("拉起失败时 Start 应返回错误")
	}
	if manager.State() != contracts.HostStateFailed {
		t.Fatalf("状态应为 failed，实际 %s", manager.State())
	}
}

func TestHostManagerUnexpectedExitRestartsThenFails(t *testing.T) {
	launcher := &fakeLauncher{}
	manager := NewHostManager(launcher, "1", "c")
	if err := manager.Start(context.Background()); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	// 首次意外退出：应重启一次并回到 ready。
	launcher.at(0).triggerExit(contracts.ExitStatus{Code: 1})
	waitForHostCount(t, launcher, 2)
	waitForState(t, manager, contracts.HostStateReady)
	if launcher.count() != 2 {
		t.Fatalf("应重启一次，Host 数=%d", launcher.count())
	}
	// 再次意外退出：超过上限，进入 failed。
	launcher.at(1).triggerExit(contracts.ExitStatus{Code: 2})
	waitForState(t, manager, contracts.HostStateFailed)
}
