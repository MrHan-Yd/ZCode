package app

import (
	"context"
	"strings"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// ND15 会话投影订阅：只解码命令层需要的最小面，完整消息流随 ND16/ND17。

// SetProjectionSource 注入会话订阅端口；nil 时只依赖已摄入的状态。
func (c *SessionCommandController) SetProjectionSource(source ports.ConversationProjectionSource) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.projection = source
	c.mu.Unlock()
}

// WatchSession 为已绑定会话启动一次订阅；同一 session 幂等。
func (c *SessionCommandController) WatchSession(ctx context.Context, target contracts.AttachmentTarget) error {
	if c == nil {
		return nil
	}
	sessionID := strings.TrimSpace(target.SessionID)
	if sessionID == "" {
		return nil
	}
	c.mu.Lock()
	source := c.projection
	if source == nil || c.closed {
		c.mu.Unlock()
		return nil
	}
	if _, ok := c.watchers[sessionID]; ok {
		c.mu.Unlock()
		return nil
	}
	watchCtx, cancel := context.WithCancel(ctx)
	c.watchers[sessionID] = cancel
	c.mu.Unlock()
	go c.runSessionWatch(watchCtx, source, target, sessionID)
	return nil
}

func (c *SessionCommandController) runSessionWatch(ctx context.Context, source ports.ConversationProjectionSource, target contracts.AttachmentTarget, sessionID string) {
	defer func() {
		c.mu.Lock()
		delete(c.watchers, sessionID)
		c.mu.Unlock()
	}()
	const maxAttempts = 5
	backoff := 500 * time.Millisecond
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return
		}
		lastErr = c.watchOnce(ctx, source, target, sessionID)
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 5*time.Second {
			backoff *= 2
		}
	}
	if lastErr != nil {
		c.reportError(lastErr)
		c.fireNotify()
	}
}

// watchOnce 建立一次订阅并消费到流结束或出错；返回首个错误。
func (c *SessionCommandController) watchOnce(ctx context.Context, source ports.ConversationProjectionSource, target contracts.AttachmentTarget, sessionID string) error {
	subscriptionID, err := source.Subscribe(ctx, target)
	if err != nil {
		return err
	}
	defer func() {
		_ = source.Unsubscribe(context.Background(), target, subscriptionID)
	}()
	stream, err := source.Frames(ctx, target)
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()
	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-stream.Events():
			if !ok {
				if stream.Err() != nil {
					return stream.Err()
				}
				return nil
			}
			logical, decodeErr := source.DecodeFrame(event.Data, sessionID)
			if decodeErr != nil {
				c.reportError(decodeErr)
				continue
			}
			if len(logical) == 0 {
				continue
			}
			c.IngestConversationFrame(sessionID, logical)
		}
	}
}

// IngestConversationFrame 应用一个完整逻辑帧；损坏帧只记录，不改变状态。
func (c *SessionCommandController) IngestConversationFrame(sessionID string, logical []byte) bool {
	if c == nil || strings.TrimSpace(sessionID) == "" || len(logical) == 0 {
		return false
	}
	c.mu.Lock()
	projection := c.projections[sessionID]
	if projection == nil {
		projection = &contracts.ConversationProjection{}
	}
	changed, err := projection.ApplyFrame(logical)
	if err != nil {
		c.mu.Unlock()
		c.reportError(err)
		return false
	}
	if !changed {
		c.mu.Unlock()
		return false
	}
	c.projections[sessionID] = projection
	state := projection.State
	c.mu.Unlock()
	c.IngestSessionState(state)
	return true
}
