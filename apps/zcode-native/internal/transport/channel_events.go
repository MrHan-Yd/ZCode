package transport

import (
	"encoding/json"
	"fmt"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// Event 是订阅事件；使用 ports.Event 以让 Channel 直接实现 ChannelConn。
type Event = ports.Event

// EventStream 是单条订阅事件流。
type EventStream struct {
	id      uint32
	channel string
	event   string
	events  chan Event

	mu     sync.Mutex
	err    error
	closed bool
	conn   *Channel
}

// Events 返回事件通道；连接或订阅关闭后通道会关闭。
func (s *EventStream) Events() <-chan Event {
	return s.events
}

// Err 返回订阅失败或缓冲区溢出的原因。
func (s *EventStream) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Close 发送 EventDispose 并释放本地订阅。
func (s *EventStream) Close() error {
	return s.conn.disposeStream(s.id)
}

func (s *EventStream) push(event Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	select {
	case s.events <- event:
	default:
		if s.err == nil {
			s.err = fmt.Errorf("%w: event buffer overflow", contracts.ErrTransport)
		}
	}
}

func (s *EventStream) terminate(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if err != nil && s.err == nil {
		s.err = err
	}
	s.closed = true
	close(s.events)
}

func (c *Channel) registerStream(channel, event string) (uint32, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isClosedLocked() {
		return 0, c.closedErrorLocked()
	}
	id := c.nextID
	c.nextID++
	stream := &EventStream{
		id:      id,
		channel: channel,
		event:   event,
		events:  make(chan Event, 64),
		conn:    c,
	}
	c.streams[id] = stream
	return id, nil
}

func (c *Channel) findStream(id uint32) *EventStream {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.streams[id]
}

func (c *Channel) disposeStream(id uint32) error {
	c.mu.Lock()
	stream, ok := c.streams[id]
	delete(c.streams, id)
	c.mu.Unlock()
	if !ok {
		return nil
	}
	if !c.isClosed() {
		_ = c.send([]any{int32(contracts.RequestTypeEventDispose), int32(id)}, Undefined)
	}
	stream.terminate(nil)
	return nil
}

func (c *Channel) removeStream(id uint32, closeEvents bool) {
	c.mu.Lock()
	stream, ok := c.streams[id]
	delete(c.streams, id)
	c.mu.Unlock()
	if ok && closeEvents {
		stream.terminate(nil)
	}
}

func (c *Channel) deliverEvent(id uint32, body any) {
	c.mu.Lock()
	stream := c.streams[id]
	c.mu.Unlock()
	if stream == nil {
		return
	}
	data := json.RawMessage("null")
	if value, ok := body.(JSONValue); ok && len(value.Raw) > 0 {
		data = append(json.RawMessage(nil), value.Raw...)
	}
	stream.push(Event{Channel: stream.channel, Event: stream.event, Data: data})
}
