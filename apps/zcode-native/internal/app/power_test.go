package app

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
)

type fakePowerDriver struct {
	mu         sync.Mutex
	acquires   int
	releases   int
	acquireErr error
	releaseErr error
	partial    bool
	started    chan context.Context
	unblock    chan struct{}
}

func (d *fakePowerDriver) Acquire(ctx context.Context) (io.Closer, error) {
	d.mu.Lock()
	d.acquires++
	err, partial := d.acquireErr, d.partial
	d.mu.Unlock()
	if d.started != nil {
		d.started <- ctx
	}
	if d.unblock != nil {
		// 即使驱动迟到交回资源，控制器也必须按取消后的权威状态释放。
		<-d.unblock
	}
	if err != nil && !partial {
		return nil, err
	}
	return &fakePowerLease{driver: d}, err
}

func (d *fakePowerDriver) counts() (int, int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.acquires, d.releases
}

type fakePowerLease struct{ driver *fakePowerDriver }

func (l *fakePowerLease) Close() error {
	l.driver.mu.Lock()
	defer l.driver.mu.Unlock()
	l.driver.releases++
	return l.driver.releaseErr
}

func settlePower(t *testing.T, c *PowerController) error {
	t.Helper()
	return c.WaitSettled(context.Background())
}

func TestPowerControllerTransitionsAndIdempotency(t *testing.T) {
	driver := &fakePowerDriver{}
	c := NewPowerController(context.Background(), driver)
	t.Cleanup(func() { _ = c.Close() })
	for _, state := range [][2]bool{{false, false}, {false, true}, {true, false}} {
		c.SetState(state[0], state[1])
		if err := settlePower(t, c); err != nil {
			t.Fatal(err)
		}
	}
	if a, r := driver.counts(); a != 0 || r != 0 {
		t.Fatalf("inactive counts: %d/%d", a, r)
	}
	c.SetState(true, true)
	if err := settlePower(t, c); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		c.SetState(true, true)
	}
	if err := settlePower(t, c); err != nil {
		t.Fatal(err)
	}
	if a, r := driver.counts(); a != 1 || r != 0 {
		t.Fatalf("active counts: %d/%d", a, r)
	}
	c.SetState(true, false)
	if err := settlePower(t, c); err != nil {
		t.Fatal(err)
	}
	c.SetState(false, true)
	if err := settlePower(t, c); err != nil {
		t.Fatal(err)
	}
	if a, r := driver.counts(); a != 1 || r != 1 {
		t.Fatalf("stopped counts: %d/%d", a, r)
	}
	c.SetState(true, true)
	if err := settlePower(t, c); err != nil {
		t.Fatal(err)
	}
	c.SetState(false, true)
	if err := settlePower(t, c); err != nil {
		t.Fatal(err)
	}
	if a, r := driver.counts(); a != 2 || r != 2 {
		t.Fatalf("disabled counts: %d/%d", a, r)
	}
	c.SetState(true, true)
	if err := settlePower(t, c); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c.SetState(true, true)
	if a, r := driver.counts(); a != 3 || r != 3 {
		t.Fatalf("closed counts: %d/%d", a, r)
	}
}

func TestPowerControllerAcquireFailureDoesNotRetryUnchangedState(t *testing.T) {
	want := errors.New("unsupported driver")
	driver := &fakePowerDriver{acquireErr: want}
	c := NewPowerController(context.Background(), driver)
	t.Cleanup(func() { _ = c.Close() })
	c.SetState(true, true)
	if err := settlePower(t, c); !errors.Is(err, want) {
		t.Fatalf("acquire error: %v", err)
	}
	if !errors.Is(c.Err(), want) {
		t.Fatalf("Err: %v", c.Err())
	}
	c.SetState(true, true)
	if err := settlePower(t, c); !errors.Is(err, want) {
		t.Fatalf("unchanged error: %v", err)
	}
	if a, r := driver.counts(); a != 1 || r != 0 {
		t.Fatalf("retry counts: %d/%d", a, r)
	}
	c.SetState(false, false)
	if err := settlePower(t, c); err != nil {
		t.Fatal(err)
	}
}

func TestPowerControllerPartialAcquireAndReleaseErrors(t *testing.T) {
	acquireErr, releaseErr := errors.New("acquire"), errors.New("release")
	driver := &fakePowerDriver{acquireErr: acquireErr, releaseErr: releaseErr, partial: true}
	c := NewPowerController(context.Background(), driver)
	t.Cleanup(func() { _ = c.Close() })
	c.SetState(true, true)
	err := settlePower(t, c)
	if !errors.Is(err, acquireErr) || !errors.Is(err, releaseErr) {
		t.Fatalf("partial failure: %v", err)
	}
	if a, r := driver.counts(); a != 1 || r != 1 {
		t.Fatalf("partial counts: %d/%d", a, r)
	}
	if err := c.Close(); !errors.Is(err, releaseErr) {
		t.Fatalf("close failure: %v", err)
	}
	if a, r := driver.counts(); a != 1 || r != 1 {
		t.Fatalf("double release: %d/%d", a, r)
	}
}

func TestPowerControllerReleaseFailureAndNilResource(t *testing.T) {
	want := errors.New("clear failed")
	driver := &fakePowerDriver{releaseErr: want}
	c := NewPowerController(context.Background(), driver)
	c.SetState(true, true)
	if err := settlePower(t, c); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); !errors.Is(err, want) {
		t.Fatalf("Close: %v", err)
	}
	if !errors.Is(c.Err(), want) {
		t.Fatalf("Err: %v", c.Err())
	}
	c = NewPowerController(context.Background(), nilPowerDriver{})
	t.Cleanup(func() { _ = c.Close() })
	c.SetState(true, true)
	if err := settlePower(t, c); err == nil {
		t.Fatal("nil lease must not report success")
	}
}

type nilPowerDriver struct{}

func (nilPowerDriver) Acquire(context.Context) (io.Closer, error) { return nil, nil }

func TestPowerControllerCancelsLateAcquireOnDisable(t *testing.T) {
	driver := &fakePowerDriver{started: make(chan context.Context, 1), unblock: make(chan struct{})}
	c := NewPowerController(context.Background(), driver)
	t.Cleanup(func() { _ = c.Close() })
	c.SetState(true, true)
	opCtx := <-driver.started
	c.SetState(false, true)
	<-opCtx.Done()
	close(driver.unblock)
	if err := settlePower(t, c); err != nil {
		t.Fatal(err)
	}
	if a, r := driver.counts(); a != 1 || r != 1 {
		t.Fatalf("late resource leak: %d/%d", a, r)
	}
}

func TestPowerControllerStopThenResumeDuringAcquire(t *testing.T) {
	driver := &fakePowerDriver{started: make(chan context.Context, 2), unblock: make(chan struct{})}
	c := NewPowerController(context.Background(), driver)
	t.Cleanup(func() { _ = c.Close() })
	c.SetState(true, true)
	firstCtx := <-driver.started
	c.SetState(false, true)
	c.SetState(true, true)
	<-firstCtx.Done()
	close(driver.unblock)
	if err := settlePower(t, c); err != nil {
		t.Fatal(err)
	}
	secondCtx := <-driver.started
	if secondCtx.Err() != nil {
		t.Fatal("resumed acquisition already canceled")
	}
	if a, r := driver.counts(); a != 2 || r != 1 {
		t.Fatalf("resume counts: %d/%d", a, r)
	}
}

func TestPowerControllerDriverCanceledErrorIsNotSuppressed(t *testing.T) {
	driver := &fakePowerDriver{acquireErr: context.Canceled}
	c := NewPowerController(context.Background(), driver)
	t.Cleanup(func() { _ = c.Close() })
	c.SetState(true, true)
	if err := settlePower(t, c); !errors.Is(err, context.Canceled) {
		t.Fatalf("driver error suppressed: %v", err)
	}
}

func TestPowerControllerParentCancellationAndConcurrentClose(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	driver := &fakePowerDriver{}
	c := NewPowerController(ctx, driver)
	c.SetState(true, true)
	if err := settlePower(t, c); err != nil {
		t.Fatal(err)
	}
	cancel()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { c.SetState(true, true); _ = c.Close() })
	}
	wg.Wait()
	if a, r := driver.counts(); a != 1 || r != 1 {
		t.Fatalf("concurrent close: %d/%d", a, r)
	}
}

func TestPowerControllerCloseCancelsAcquireAndWaitContext(t *testing.T) {
	driver := &fakePowerDriver{started: make(chan context.Context, 1), unblock: make(chan struct{})}
	c := NewPowerController(context.Background(), driver)
	c.SetState(true, true)
	opCtx := <-driver.started
	waitCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.WaitSettled(waitCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("wait cancellation: %v", err)
	}
	closed := make(chan error, 1)
	go func() { closed <- c.Close() }()
	<-opCtx.Done()
	close(driver.unblock)
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	if a, r := driver.counts(); a != 1 || r != 1 {
		t.Fatalf("close acquire: %d/%d", a, r)
	}
}
