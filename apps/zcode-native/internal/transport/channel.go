package transport

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// Channel 是最小 @zcode/rpc 客户端：等待 Initialize、调用、订阅、取消与关闭。
// 一个连接一个 reader goroutine，按请求 id 分发响应与事件。

type responseResult struct {
	kind int32
	body any
}

// Channel 是一条已完成握手的 RPC 连接。
type Channel struct {
	reader *bufio.Reader
	writer io.Writer
	allow  *Allowlist

	mu      sync.Mutex
	nextID  uint32
	pending map[uint32]chan responseResult
	streams map[uint32]*EventStream

	initOnce sync.Once
	initCh   chan struct{}

	done      chan struct{}
	closeOnce sync.Once
	closeErr  error
}

// NewChannel 创建连接并启动读循环。
func NewChannel(reader *bufio.Reader, writer io.Writer, allow *Allowlist) *Channel {
	c := &Channel{
		reader:  reader,
		writer:  writer,
		allow:   allow,
		pending: make(map[uint32]chan responseResult),
		streams: make(map[uint32]*EventStream),
		initCh:  make(chan struct{}),
		done:    make(chan struct{}),
	}
	go c.readLoop()
	return c
}

// WaitInitialize 等待服务端 Initialize 帧。
func (c *Channel) WaitInitialize(ctx context.Context) error {
	select {
	case <-c.initCh:
		return nil
	case <-c.done:
		return c.closedError()
	case <-ctx.Done():
		return contextError(ctx)
	}
}

// Call 调用一个服务方法；args 为参数数组。
func (c *Channel) Call(ctx context.Context, channel, method string, args []any) (json.RawMessage, error) {
	if !c.allow.Allows(channel) {
		return nil, deniedError(channel)
	}
	if args == nil {
		args = []any{}
	}
	id, resultCh, err := c.registerPending()
	if err != nil {
		return nil, err
	}
	header := []any{int32(contracts.RequestTypePromise), int32(id), channel, method}
	if err := c.send(header, args); err != nil {
		c.removePending(id)
		return nil, err
	}

	select {
	case result := <-resultCh:
		if result.kind == int32(contracts.ResponseTypePromiseOK) {
			return bodyToJSON(result.body)
		}
		return nil, serviceErrorFromBody(result.body)
	case <-c.done:
		return nil, c.closedError()
	case <-ctx.Done():
		c.removePending(id)
		_ = c.sendCancel(id)
		return nil, contextError(ctx)
	}
}

// Listen 订阅事件；arg 为动态事件的单参数。
func (c *Channel) Listen(ctx context.Context, channel, event string, arg any) (ports.EventStream, error) {
	if !c.allow.Allows(channel) {
		return nil, deniedError(channel)
	}
	id, err := c.registerStream(channel, event)
	if err != nil {
		return nil, err
	}
	header := []any{int32(contracts.RequestTypeEventListen), int32(id), channel, event}
	if err := c.send(header, arg); err != nil {
		c.removeStream(id, false)
		return nil, err
	}
	stream := c.findStream(id)
	if stream == nil {
		return nil, c.closedError()
	}
	return stream, nil
}

// Close 幂等关闭连接，所有待决调用以 ErrClosed 失败。
func (c *Channel) Close() error {
	c.fail(contracts.ErrClosed)
	return nil
}

func (c *Channel) registerPending() (uint32, chan responseResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isClosedLocked() {
		return 0, nil, c.closedErrorLocked()
	}
	id := c.nextID
	c.nextID++
	ch := make(chan responseResult, 1)
	c.pending[id] = ch
	return id, ch, nil
}
