package app

import (
	"context"
	"errors"
	"io"
	"sync"

	"zcode-native/internal/ports"
)

// PowerController 是 enabled 与权威运行活动投影的唯一所有者。
// cmd 从 SessionCommandController.activeWorks 投影 running；UI 不直接访问平台。
// 一个 worker 串行持有/释放资源，SetState 仅在状态变化时唤醒，不轮询或自动重试。
type PowerController struct {
	mu         sync.Mutex
	ctx        context.Context
	cancel     context.CancelFunc
	driver     ports.PowerInhibitor
	enabled    bool
	running    bool
	closed     bool
	revision   uint64
	settled    uint64
	err        error
	cleanupErr error
	opCancel   context.CancelFunc
	wake       chan struct{}
	changed    chan struct{}
	done       chan struct{}
}

// NewPowerController 启动唯一副作用 goroutine；ctx 取消与 Close 都释放资源。
func NewPowerController(ctx context.Context, driver ports.PowerInhibitor) *PowerController {
	ctx, cancel := context.WithCancel(ctx)
	c := &PowerController{ctx: ctx, cancel: cancel, driver: driver, wake: make(chan struct{}, 1), changed: make(chan struct{}), done: make(chan struct{})}
	go c.run()
	return c
}

// SetState 原子接收设置和活动投影；只在输入变化时协调平台副作用。
func (c *PowerController) SetState(enabled, running bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.ctx.Err() != nil || c.enabled == enabled && c.running == running {
		return
	}
	c.enabled, c.running = enabled, running
	c.revision++
	// 取消在锁内线性化，防止停止后迟到的 Acquire 继续持有资源。
	if !(enabled && running) && c.opCancel != nil {
		c.opCancel()
	}
	c.signalLocked()
}

func (c *PowerController) signalLocked() {
	close(c.changed)
	c.changed = make(chan struct{})
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// WaitSettled 等待当前权威状态的副作用完成；ctx 只控制等待，不改变运行状态。
func (c *PowerController) WaitSettled(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		c.mu.Lock()
		if !c.closed && c.ctx.Err() == nil && c.settled == c.revision {
			err := c.err
			c.mu.Unlock()
			return err
		}
		changed, done := c.changed, c.done
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return c.Err()
		case <-changed:
		}
	}
}

// Err 返回最近一次协调错误；资源释放失败保留至 Close，不能被后续状态掩盖。
func (c *PowerController) Err() error { c.mu.Lock(); defer c.mu.Unlock(); return c.err }

// Close 拒绝新输入、取消获取/持有，并等待唯一 worker 释放；可并发、幂等调用。
func (c *PowerController) Close() error {
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		c.cancel()
		if c.opCancel != nil {
			c.opCancel()
		}
		c.signalLocked()
	}
	c.mu.Unlock()
	<-c.done
	return c.Err()
}

func (c *PowerController) run() {
	var resource io.Closer
	var heldCtx context.Context
	defer close(c.done)
	for {
		c.mu.Lock()
		closed := c.closed || c.ctx.Err() != nil
		revision, wanted := c.revision, c.enabled && c.running
		alreadySettled := c.settled == revision
		c.mu.Unlock()
		if closed {
			c.release(resource)
			c.mu.Lock()
			c.closed = true
			c.err = errors.Join(c.err, c.cleanupErr)
			c.signalLocked()
			c.mu.Unlock()
			return
		}

		// wake 是合并通知，不是重试票据；已协调的失败状态不能重复获取。
		if alreadySettled {
			select {
			case <-c.ctx.Done():
			case <-c.wake:
			}
			continue
		}
		if resource != nil && heldCtx.Err() != nil {
			c.release(resource)
			resource = nil
		}
		var opErr error
		if !wanted {
			c.release(resource)
			resource = nil
		} else if resource == nil {
			c.mu.Lock()
			// 获取前重检代际，避免已停止状态发出新的平台请求。
			if c.revision != revision || c.closed || c.ctx.Err() != nil {
				c.mu.Unlock()
				continue
			}
			opCtx, cancel := context.WithCancel(c.ctx)
			c.opCancel = cancel
			heldCtx = opCtx
			c.mu.Unlock()
			if c.driver == nil {
				opErr = ports.ErrPowerUnsupported
			} else {
				resource, opErr = c.driver.Acquire(opCtx)
			}
			if resource == nil && opErr == nil {
				opErr = errors.New("power driver returned no resource")
			}
			// 驱动可能忽略取消或交回部分资源；失败/过期结果必须释放，不能成为新状态事实。
			wasCanceled := opCtx.Err() != nil
			if opErr != nil || wasCanceled {
				cancel()
				c.release(resource)
				resource = nil
				// 只忽略 owner 已取消的旧请求；不能把清理时 cancel 误判为驱动取消依据。
				if wasCanceled && errors.Is(opErr, context.Canceled) {
					opErr = nil
				}
			}
		}

		c.mu.Lock()
		if c.revision != revision || c.closed || c.ctx.Err() != nil {
			c.mu.Unlock()
			continue
		}
		c.settled = revision
		c.err = errors.Join(opErr, c.cleanupErr)
		close(c.changed)
		c.changed = make(chan struct{})
		c.mu.Unlock()
		select {
		case <-c.ctx.Done():
		case <-c.wake:
		}
	}
}

func (c *PowerController) release(resource io.Closer) {
	c.mu.Lock()
	if c.opCancel != nil {
		c.opCancel()
		c.opCancel = nil
	}
	c.mu.Unlock()
	if resource != nil {
		err := resource.Close()
		if err != nil {
			c.mu.Lock()
			c.cleanupErr = errors.Join(c.cleanupErr, err)
			c.mu.Unlock()
		}
	}
}
