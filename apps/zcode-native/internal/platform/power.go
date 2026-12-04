package platform

import (
	"context"
	"errors"
	"io"
	"sync"

	"zcode-native/internal/ports"
)

type powerAcquire func(context.Context) (io.Closer, error)
type powerInhibitor struct{ acquire powerAcquire }

// NewPowerInhibitor 选择当前平台驱动；所有失败保持可观察，不使用 MyGo 的空 release 兜底。
func NewPowerInhibitor() ports.PowerInhibitor { return newPowerInhibitor(nativePowerAcquire) }
func newPowerInhibitor(acquire powerAcquire) ports.PowerInhibitor {
	return &powerInhibitor{acquire: acquire}
}

func (p *powerInhibitor) Acquire(ctx context.Context) (io.Closer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	resource, err := p.acquire(ctx)
	if err == nil && resource == nil {
		err = errors.New("power driver returned no resource")
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		// 部分获取和取消后的迟到资源不能泄漏；同时保留获取与清理错误。
		if resource != nil {
			err = errors.Join(err, resource.Close())
		}
		return nil, err
	}
	lease := &powerLease{resource: resource, done: make(chan struct{})}
	go func() {
		select {
		case <-ctx.Done():
			_ = lease.Close()
		case <-lease.done:
		}
	}()
	return lease, nil
}

type powerLease struct {
	once     sync.Once
	resource io.Closer
	done     chan struct{}
	err      error
}

func (l *powerLease) Close() error {
	l.once.Do(func() { l.err = l.resource.Close(); close(l.done) })
	return l.err
}

func unsupportedPowerAcquire(context.Context) (io.Closer, error) {
	return nil, ports.ErrPowerUnsupported
}
