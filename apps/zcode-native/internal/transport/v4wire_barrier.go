package transport

import "sync"

// V4 订阅屏障：保证 subscribe 的 ACK 先于首帧，即使 ACK 与首帧同批到达。
//
// 状态机：Waiting --Activate--> Active --Unsubscribe--> Closed。
// Waiting 期间到达的通知按到达顺序缓冲，激活后保序释放；关闭后丢弃并拒绝新帧。

// BarrierPhase 是订阅屏障的阶段。
type BarrierPhase int

const (
	// BarrierWaiting 表示 subscribe 已发出但 ACK 尚未交付，通知需要缓冲。
	BarrierWaiting BarrierPhase = iota
	// BarrierActive 表示 ACK 已交付，通知可直接向上交付。
	BarrierActive
	// BarrierClosed 表示订阅已解除/关闭，后续帧丢弃。
	BarrierClosed
)

// String 返回可读阶段名。
func (p BarrierPhase) String() string {
	switch p {
	case BarrierWaiting:
		return "waiting"
	case BarrierActive:
		return "active"
	case BarrierClosed:
		return "closed"
	default:
		return "unknown"
	}
}

// SubscribeBarrier 是并发安全的订阅激活屏障。
type SubscribeBarrier struct {
	mu       sync.Mutex
	phase    BarrierPhase
	buffered []*TopicWireFrame
}

// NewSubscribeBarrier 返回处于 Waiting 阶段的屏障。
func NewSubscribeBarrier() *SubscribeBarrier {
	return &SubscribeBarrier{phase: BarrierWaiting}
}

// Offer 处理一个到达的通知。
//
// 返回 true 表示调用方应立即交付；false 表示已缓冲（Waiting）或丢弃（Closed）。
func (b *SubscribeBarrier) Offer(frame *TopicWireFrame) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.phase {
	case BarrierActive:
		return true
	case BarrierWaiting:
		b.buffered = append(b.buffered, frame)
		return false
	default: // Closed：丢弃，不泄漏到新作用域。
		return false
	}
}

// Activate 交付 ACK 后调用：切到 Active 并按到达顺序返回全部缓冲帧。
//
// 重复调用幂等，已激活后返回 nil；Closed 后返回 nil。
func (b *SubscribeBarrier) Activate() []*TopicWireFrame {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.phase != BarrierWaiting {
		return nil
	}
	b.phase = BarrierActive
	released := b.buffered
	b.buffered = nil
	return released
}

// Unsubscribe 关闭屏障：清空缓冲并拒绝后续帧。返回关闭前是否处于 Active。
func (b *SubscribeBarrier) Unsubscribe() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	wasActive := b.phase == BarrierActive
	b.phase = BarrierClosed
	b.buffered = nil
	return wasActive
}

// Phase 返回当前阶段。
func (b *SubscribeBarrier) Phase() BarrierPhase {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.phase
}

// BufferedCount 返回当前缓冲的帧数。
func (b *SubscribeBarrier) BufferedCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.buffered)
}
