package platform

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

func testLayoutWithRoots(t *testing.T) contracts.RootPaths {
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

func TestInstanceLockExclusive(t *testing.T) {
	layout := testLayoutWithRoots(t)
	guard := NewInstanceGuard(layout)
	if guard.Path != layout.InstanceLockFile() {
		t.Fatalf("锁路径错误: %s", guard.Path)
	}
	if !strings.Contains(guard.Path, contracts.InstanceLockFileName) {
		t.Fatalf("锁文件名必须区分身份: %s", guard.Path)
	}
	if err := guard.Acquire(); err != nil {
		t.Fatalf("首次获取失败: %v", err)
	}
	second := NewInstanceGuard(layout)
	if err := second.Acquire(); !errors.Is(err, ErrInstanceLocked) {
		t.Fatalf("第二次获取应失败: %v", err)
	}
	if err := guard.Release(); err != nil {
		t.Fatalf("释放失败: %v", err)
	}
	if err := guard.Release(); err != nil {
		t.Fatalf("重复释放应安全: %v", err)
	}
	if err := second.Acquire(); err != nil {
		t.Fatalf("释放后应可获取: %v", err)
	}
	if err := second.Release(); err != nil {
		t.Fatalf("最终释放失败: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(guard.Path))
	if err != nil {
		t.Fatalf("读取锁目录失败: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("锁目录不应残留临时文件: %+v", entries)
	}
}

func TestInstanceLockTakesOverStaleHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), contracts.InstanceLockFileName)
	stale := LockHolder{AppID: contracts.NativeAppID, PID: 999999, StartedAt: time.Now().Add(-time.Hour)}
	data, err := json.Marshal(stale)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("写入陈旧锁失败: %v", err)
	}
	lock, err := AcquireInstanceLock(path, LockHolder{AppID: contracts.NativeAppID, PID: os.Getpid(), StartedAt: time.Now()})
	if err != nil {
		t.Fatalf("应接管陈旧锁: %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("释放失败: %v", err)
	}
}

func TestInstanceLockTakesOverCorruptLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), contracts.InstanceLockFileName)
	if err := os.WriteFile(path, []byte("not-json"), 0o600); err != nil {
		t.Fatalf("写入损坏锁失败: %v", err)
	}
	lock, err := AcquireInstanceLock(path, LockHolder{AppID: contracts.NativeAppID, PID: os.Getpid(), StartedAt: time.Now()})
	if err != nil {
		t.Fatalf("应接管损坏锁: %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("释放失败: %v", err)
	}
}

func TestInstanceLockReleaseRefusesTakeover(t *testing.T) {
	path := filepath.Join(t.TempDir(), contracts.InstanceLockFileName)
	lock, err := AcquireInstanceLock(path, LockHolder{AppID: contracts.NativeAppID, PID: os.Getpid(), StartedAt: time.Now()})
	if err != nil {
		t.Fatalf("获取失败: %v", err)
	}
	other := LockHolder{AppID: contracts.NativeAppID, PID: os.Getpid() + 1, StartedAt: time.Now()}
	data, _ := json.Marshal(other)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("替换锁失败: %v", err)
	}
	if err := lock.Release(); err == nil {
		t.Fatalf("锁被接管后不应静默释放")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("接管后的锁不应被删除: %v", err)
	}
}

func TestInstanceLockPathsDifferBetweenIdentities(t *testing.T) {
	layout := testLayoutWithRoots(t)
	userData := layout.UserDataRoot
	nativeLock := filepath.Join(userData, contracts.NativeIdentity().InstanceLockName)
	classicLock := filepath.Join(userData, contracts.ClassicIdentity().InstanceLockName)
	if contracts.SamePath(nativeLock, classicLock) {
		t.Fatalf("原生与原版的单实例锁不得同名")
	}
}
