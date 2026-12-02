package app

import (
	"context"
	"sync"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// BackgroundBashController 拥有后台输出快照、轮询代际与跟随状态。
// work 本身属于 runtime；这里只查询已公开的 workId 输出，不取消、不重跑。
type BackgroundBashController struct {
	reader ports.BackgroundBashReader
	notify func()

	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.Mutex
	closed bool
	states map[string]*backgroundBashState

	// pollInterval 允许测试缩短轮询；生产默认 1 秒。
	pollInterval time.Duration
}

type backgroundBashState struct {
	tabID        string
	workspaceKey string
	target       contracts.AttachmentTarget
	workID       string

	latest    *contracts.BackgroundBashResult
	frozen    *contracts.BackgroundBashResult
	errText   string
	following bool
	visible   bool
	loading   bool
	serial    uint64
	polling   bool
	pollStop  context.CancelFunc
}

// BackgroundBashView 是 UI 的单 tab 快照。
type BackgroundBashView struct {
	TabID     string
	WorkID    string
	Latest    *contracts.BackgroundBashResult
	Display   *contracts.BackgroundBashResult
	Error     string
	Following bool
	Loading   bool
}

func NewBackgroundBashController(reader ports.BackgroundBashReader, notify func()) *BackgroundBashController {
	ctx, cancel := context.WithCancel(context.Background())
	return &BackgroundBashController{reader: reader, notify: notify, ctx: ctx, cancel: cancel, states: map[string]*backgroundBashState{}, pollInterval: time.Second}
}

// Ensure 绑定 tab 与 work；同一 tab 换 work 时停止旧轮询。
func (c *BackgroundBashController) Ensure(tabID, workspaceKey string, target contracts.AttachmentTarget, workID string) bool {
	if c == nil || readerMissing(c.reader) || tabID == "" || workspaceKey == "" || workID == "" {
		return false
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	if state := c.states[tabID]; state != nil {
		if state.workID == workID && state.target == target {
			c.mu.Unlock()
			return true
		}
		c.stopPollLocked(state)
	}
	c.states[tabID] = &backgroundBashState{
		tabID: tabID, workspaceKey: workspaceKey, target: target, workID: workID,
		following: true, loading: true,
	}
	c.mu.Unlock()
	c.fireNotify()
	return true
}

// SetVisible 只在面板可见时轮询；隐藏立即停止，迟到结果按代际丢弃。
func (c *BackgroundBashController) SetVisible(tabID string, visible bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	state := c.states[tabID]
	if state == nil || c.closed || state.visible == visible {
		c.mu.Unlock()
		return
	}
	state.visible = visible
	if visible {
		c.startPollLocked(state)
	} else {
		c.stopPollLocked(state)
	}
	c.mu.Unlock()
}

// Refresh 重新查询一次；可见时后续 running 仍继续轮询。
func (c *BackgroundBashController) Refresh(tabID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	state := c.states[tabID]
	if state == nil || c.closed {
		c.mu.Unlock()
		return
	}
	state.loading = true
	state.errText = ""
	if state.visible {
		c.stopPollLocked(state)
		c.startPollLocked(state)
	}
	c.mu.Unlock()
	c.fireNotify()
}

// Pause 冻结当前输出，保留滚动位置。
func (c *BackgroundBashController) Pause(tabID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	state := c.states[tabID]
	if state != nil && state.following {
		state.following = false
		if state.frozen == nil && state.latest != nil {
			copy := *state.latest
			state.frozen = &copy
		}
	}
	c.mu.Unlock()
	c.fireNotify()
}

// Resume 恢复跟随并立即重查。
func (c *BackgroundBashController) Resume(tabID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	state := c.states[tabID]
	if state == nil || c.closed {
		c.mu.Unlock()
		return
	}
	state.following, state.frozen = true, nil
	c.mu.Unlock()
	c.Refresh(tabID)
}

func (c *BackgroundBashController) View(tabID string) BackgroundBashView {
	view := BackgroundBashView{TabID: tabID}
	if c == nil {
		return view
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.states[tabID]
	if state == nil {
		return view
	}
	view.WorkID, view.Error, view.Following, view.Loading = state.workID, state.errText, state.following, state.loading
	view.Latest = cloneBackgroundBash(state.latest)
	if state.frozen != nil {
		view.Display = cloneBackgroundBash(state.frozen)
	} else {
		view.Display = cloneBackgroundBash(state.latest)
	}
	return view
}

// SetVisibleWorkspace 只让当前 workspace 的 active bash 标签轮询；其余停止。
func (c *BackgroundBashController) SetVisibleWorkspace(workspaceKey, activeTabID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	changed := false
	for tabID, state := range c.states {
		visible := state.workspaceKey == workspaceKey && tabID == activeTabID
		if state.visible == visible {
			continue
		}
		state.visible = visible
		changed = true
		if visible {
			c.startPollLocked(state)
		} else {
			c.stopPollLocked(state)
		}
	}
	c.mu.Unlock()
	if changed {
		c.fireNotify()
	}
}

// ReconcileWorkspaces 停止并移除已关闭 workspace 的轮询状态。
func (c *BackgroundBashController) ReconcileWorkspaces(open []string) {
	if c == nil || len(open) == 0 {
		return
	}
	set := make(map[string]struct{}, len(open))
	for _, key := range open {
		set[key] = struct{}{}
	}
	c.mu.Lock()
	for tabID, state := range c.states {
		if _, ok := set[state.workspaceKey]; !ok {
			c.stopPollLocked(state)
			delete(c.states, tabID)
		}
	}
	c.mu.Unlock()
}

// Close 停止单个 tab 的轮询。
func (c *BackgroundBashController) Close(tabID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if state := c.states[tabID]; state != nil {
		c.stopPollLocked(state)
		delete(c.states, tabID)
	}
	c.mu.Unlock()
}

func (c *BackgroundBashController) CloseWorkspace(workspaceKey string) {
	if c == nil || workspaceKey == "" {
		return
	}
	c.mu.Lock()
	for tabID, state := range c.states {
		if state.workspaceKey == workspaceKey {
			c.stopPollLocked(state)
			delete(c.states, tabID)
		}
	}
	c.mu.Unlock()
}

func (c *BackgroundBashController) CloseAll() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	for tabID, state := range c.states {
		c.stopPollLocked(state)
		delete(c.states, tabID)
	}
	c.mu.Unlock()
	c.cancel()
}

func (c *BackgroundBashController) startPollLocked(state *backgroundBashState) {
	if c.reader == nil || state.polling {
		return
	}
	state.serial++
	serial := state.serial
	ctx, cancel := context.WithCancel(c.ctx)
	state.polling, state.pollStop = true, cancel
	state.loading = true
	go func() {
		defer func() {
			c.mu.Lock()
			if state.serial == serial {
				state.polling = false
				state.pollStop = nil
			}
			c.mu.Unlock()
		}()
		for {
			result, err := c.reader.BackgroundBashOutput(ctx, state.target, state.workID)
			c.mu.Lock()
			if c.closed || c.states[state.tabID] != state || state.serial != serial {
				c.mu.Unlock()
				return
			}
			state.loading = false
			if err != nil {
				state.errText = err.Error()
			} else {
				state.errText = ""
				copy := result
				state.latest = &copy
			}
			running := err == nil && result.IsOutput() && result.Status == contracts.BackgroundBashRunning
			interval := c.pollInterval
			c.mu.Unlock()
			c.fireNotify()
			if !running {
				return
			}
			if interval <= 0 {
				interval = time.Second
			}
			select {
			case <-time.After(interval):
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (c *BackgroundBashController) stopPollLocked(state *backgroundBashState) {
	state.serial++
	state.polling = false
	state.loading = false
	if state.pollStop != nil {
		state.pollStop()
		state.pollStop = nil
	}
}

func (c *BackgroundBashController) fireNotify() {
	if c == nil || c.notify == nil {
		return
	}
	c.notify()
}

func cloneBackgroundBash(result *contracts.BackgroundBashResult) *contracts.BackgroundBashResult {
	if result == nil {
		return nil
	}
	copy := *result
	return &copy
}

// readerMissing 允许 nil 端口降级为“不轮询”，不在 UI 里伪造输出。
func readerMissing(reader ports.BackgroundBashReader) bool {
	return reader == nil
}
