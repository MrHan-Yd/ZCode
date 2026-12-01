package app

import (
	"context"
	"sync"
)

// RequestLane 区分交互面与控制面的并发额度。
type RequestLane string

const (
	// LaneInteractive 是聊天等交互面请求。
	LaneInteractive RequestLane = "interactive"
	// LaneControl 是 plugin / mcp-status 等控制面请求。
	LaneControl RequestLane = "control"
)

// 已知控制面 channel；未列入的按交互面处理。
// 本轮只登记已知名称，实际服务端口随 ND33/ND34 接入，不改 Allowlist。
var controlChannels = map[string]struct{}{
	"plugin":       {},
	"zcode-plugin": {},
	"mcp-status":   {},
	"zcode-mcp":    {},
}

// LaneForChannel 返回 channel 所属 lane。
func LaneForChannel(channel string) RequestLane {
	if _, ok := controlChannels[channel]; ok {
		return LaneControl
	}
	return LaneInteractive
}

// LaneGate 为交互面与控制面各设独立并发额度。
//
// 关键不变量：慢的控制面请求只占控制额度，不阻塞交互面请求。
type LaneGate struct {
	interactive chan struct{}
	control     chan struct{}
}

// NewLaneGate 构造并发门；容量非正时回退到默认值。
func NewLaneGate(interactiveCapacity, controlCapacity int) *LaneGate {
	if interactiveCapacity <= 0 {
		interactiveCapacity = 8
	}
	if controlCapacity <= 0 {
		controlCapacity = 2
	}
	return &LaneGate{
		interactive: make(chan struct{}, interactiveCapacity),
		control:     make(chan struct{}, controlCapacity),
	}
}

// acquire 获取 lane 额度，返回释放函数；ctx 取消时返回错误。
func (g *LaneGate) acquire(ctx context.Context, lane RequestLane) (func(), error) {
	sem := g.interactive
	if lane == LaneControl {
		sem = g.control
	}
	select {
	case sem <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-sem }) }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
