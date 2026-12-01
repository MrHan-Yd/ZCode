package app

import (
	"errors"
	"path/filepath"
	"testing"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakeResolver struct {
	layout contracts.RootPaths
	err    error
}

func (f fakeResolver) ResolveRootPaths() (contracts.RootPaths, error) {
	return f.layout, f.err
}

type fakeGuard struct {
	acquireErr error
	acquired   int
	released   int
}

func (g *fakeGuard) Acquire() error {
	g.acquired++
	return g.acquireErr
}

func (g *fakeGuard) Release() error {
	g.released++
	return nil
}

func sampleLayout(t *testing.T) contracts.RootPaths {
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

func TestStartAcquiresGuardAndCloseReleases(t *testing.T) {
	layout := sampleLayout(t)
	guard := &fakeGuard{}
	identity, err := Start(fakeResolver{layout: layout}, func(contracts.RootPaths) ports.InstanceGuard {
		return guard
	})
	if err != nil {
		t.Fatalf("Start 失败: %v", err)
	}
	if guard.acquired != 1 {
		t.Fatalf("应获取一次实例锁: %d", guard.acquired)
	}
	if identity.Layout.DataRoot != layout.DataRoot {
		t.Fatalf("布局未透传: %+v", identity.Layout)
	}
	if err := identity.Close(); err != nil {
		t.Fatalf("Close 失败: %v", err)
	}
	if guard.released != 1 {
		t.Fatalf("Close 应释放一次: %d", guard.released)
	}
}

func TestStartFailsOnResolverOrGuard(t *testing.T) {
	resolveErr := errors.New("no home")
	if _, err := Start(fakeResolver{err: resolveErr}, nil); !errors.Is(err, resolveErr) {
		t.Fatalf("解析失败应返回原因: %v", err)
	}

	layout := sampleLayout(t)
	lockErr := errors.New("locked")
	guard := &fakeGuard{acquireErr: lockErr}
	identity, err := Start(fakeResolver{layout: layout}, func(contracts.RootPaths) ports.InstanceGuard {
		return guard
	})
	if !errors.Is(err, lockErr) {
		t.Fatalf("锁失败应返回原因: %v", err)
	}
	if identity.Guard != nil {
		t.Fatalf("锁失败时不应暴露守卫")
	}
}

func TestDescribe(t *testing.T) {
	layout := sampleLayout(t)
	report := Describe(layout)
	if report.AppID != contracts.NativeAppID || report.ProductName != contracts.NativeProductName {
		t.Fatalf("身份字段错误: %+v", report)
	}
	if report.DataRoot != layout.DataRoot || report.UserDataRoot != layout.UserDataRoot {
		t.Fatalf("根路径错误: %+v", report)
	}
	if report.InstanceLock != layout.InstanceLockFile() {
		t.Fatalf("锁路径错误: %+v", report)
	}
}
