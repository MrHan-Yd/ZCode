package platform

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"

	"zcode-native/internal/ports"
)

type fakePlatformPowerLease struct {
	mu     sync.Mutex
	calls  int
	err    error
	closed chan struct{}
}

func (l *fakePlatformPowerLease) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.closed != nil && l.calls == 1 {
		close(l.closed)
	}
	return l.err
}
func (l *fakePlatformPowerLease) count() int { l.mu.Lock(); defer l.mu.Unlock(); return l.calls }

func TestPowerInhibitorInjectedLifecycle(t *testing.T) {
	want := errors.New("close failed")
	lease := &fakePlatformPowerLease{err: want, closed: make(chan struct{})}
	calls := 0
	driver := newPowerInhibitor(func(context.Context) (io.Closer, error) { calls++; return lease, nil })
	ctx, cancel := context.WithCancel(context.Background())
	resource, err := driver.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	<-lease.closed
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if err := resource.Close(); !errors.Is(err, want) {
				t.Errorf("close: %v", err)
			}
		})
	}
	wg.Wait()
	if calls != 1 || lease.count() != 1 {
		t.Fatalf("acquire/close: %d/%d", calls, lease.count())
	}
}

func TestPowerInhibitorCanceledAndFailedAcquire(t *testing.T) {
	calls := 0
	driver := newPowerInhibitor(func(context.Context) (io.Closer, error) { calls++; return nil, nil })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := driver.Acquire(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v", err)
	}
	if calls != 0 {
		t.Fatalf("canceled acquisition performed: %d", calls)
	}
	if _, err := driver.Acquire(context.Background()); err == nil {
		t.Fatal("nil resource is not success")
	}
	want := errors.New("acquire failed")
	lease := &fakePlatformPowerLease{}
	driver = newPowerInhibitor(func(context.Context) (io.Closer, error) { return lease, want })
	if _, err := driver.Acquire(context.Background()); !errors.Is(err, want) {
		t.Fatalf("acquire: %v", err)
	}
	if lease.count() != 1 {
		t.Fatal("partial acquisition leaked")
	}
}

func TestPowerInhibitorCanceledDuringAcquireReleases(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	lease := &fakePlatformPowerLease{}
	driver := newPowerInhibitor(func(context.Context) (io.Closer, error) { cancel(); return lease, nil })
	if resource, err := driver.Acquire(ctx); resource != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("late resource=%v err=%v", resource, err)
	}
	if lease.count() != 1 {
		t.Fatal("late acquisition leaked")
	}
}

func TestUnsupportedPowerInhibitor(t *testing.T) {
	driver := newPowerInhibitor(unsupportedPowerAcquire)
	if resource, err := driver.Acquire(context.Background()); resource != nil || !errors.Is(err, ports.ErrPowerUnsupported) {
		t.Fatalf("unsupported resource=%v err=%v", resource, err)
	}
}
