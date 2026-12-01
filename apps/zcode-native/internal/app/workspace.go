package app

import (
	"context"
	"strings"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// WorkspaceController 是打开 workspace scopes、当前选中、任务选中与最近项目的所有者。
//
// 可用性由平台检查器提供；远端连接状态属于 ND35，本控制器只保留 identity 字段。
type WorkspaceController struct {
	source  ports.WorkbenchSource
	checker ports.WorkspaceDirectoryChecker
	notify  func()
	ctx     context.Context
	cancel  context.CancelFunc

	mu              sync.Mutex
	scopes          []contracts.WorkspaceScope
	watchers        map[string]context.CancelFunc
	hook            WorkspaceEventHook
	activeKey       string
	activeTasks     map[string]contracts.TaskAddress
	recent          []string
	settingsLoading bool
	settingsLoaded  bool
	settingsFailed  bool
	closed          bool
}

// WorkspaceEventHook 在 workspace 变更事件到达时被调用；只携带身份 key。
type WorkspaceEventHook func(workspaceKey string)

// NewWorkspaceController 构造 workspace 控制器；checker/ source 可为 nil（降级测试）。
func NewWorkspaceController(source ports.WorkbenchSource, checker ports.WorkspaceDirectoryChecker, notify func()) *WorkspaceController {
	ctx, cancel := context.WithCancel(context.Background())
	return &WorkspaceController{
		source:      source,
		checker:     checker,
		notify:      notify,
		ctx:         ctx,
		cancel:      cancel,
		activeTasks: make(map[string]contracts.TaskAddress),
		watchers:    make(map[string]context.CancelFunc),
		scopes:      make([]contracts.WorkspaceScope, 0),
	}
}

// SetEventHook 注册 workspace 事件回调；由装配层接到 TaskListController.Invalidate。
func (c *WorkspaceController) SetEventHook(hook WorkspaceEventHook) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.hook = hook
	c.mu.Unlock()
}

// AddScope 登记一个打开 workspace；同 identity key 只保留一次。
func (c *WorkspaceController) AddScope(scope contracts.WorkspaceScope) error {
	if c == nil {
		return ErrWorkbenchUnavailable
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	key := scope.Key()

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrWorkbenchUnavailable
	}
	added := false
	if !c.hasScopeLocked(key) {
		c.scopes = append(c.scopes, scope)
		added = true
	}
	if c.activeKey == "" {
		c.activeKey = key
	}
	if scope.WorkspacePurpose != contracts.WorkspacePurposeConversation {
		next := contracts.WorkspaceSettings{RecentProjects: c.recent}.WithRecentProject(scope.WorkspacePath)
		c.recent = next.RecentProjects
	}
	recent := append([]string(nil), c.recent...)
	c.mu.Unlock()

	if added {
		c.startWatch(scope, key)
	}
	if c.notify != nil {
		c.notify()
	}
	c.saveRecent(recent)
	return nil
}

// RemoveScope 关闭一个 workspace 并清理它的任务选中。
func (c *WorkspaceController) RemoveScope(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	kept := make([]contracts.WorkspaceScope, 0, len(c.scopes))
	for _, scope := range c.scopes {
		if scope.Key() == key {
			continue
		}
		kept = append(kept, scope)
	}
	c.scopes = kept
	delete(c.activeTasks, key)
	if cancel, ok := c.watchers[key]; ok {
		cancel()
		delete(c.watchers, key)
	}
	if c.activeKey == key {
		c.activeKey = ""
		if len(c.scopes) > 0 {
			c.activeKey = c.scopes[0].Key()
		}
	}
	c.mu.Unlock()
	if c.notify != nil {
		c.notify()
	}
}

// SetActive 切换当前 workspace。
func (c *WorkspaceController) SetActive(key string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if !c.hasScopeLocked(key) {
		c.mu.Unlock()
		return false
	}
	if c.activeKey == key {
		c.mu.Unlock()
		return true
	}
	c.activeKey = key
	c.mu.Unlock()
	if c.notify != nil {
		c.notify()
	}
	return true
}

// ActiveScope 返回当前 workspace。
func (c *WorkspaceController) ActiveScope() (contracts.WorkspaceScope, bool) {
	if c == nil {
		return contracts.WorkspaceScope{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, scope := range c.scopes {
		if scope.Key() == c.activeKey {
			return scope, true
		}
	}
	return contracts.WorkspaceScope{}, false
}

// SetActiveTask 记录 workspace 下当前选中的任务。
func (c *WorkspaceController) SetActiveTask(address contracts.TaskAddress) {
	if c == nil || address.Validate() != nil {
		return
	}
	c.mu.Lock()
	c.activeTasks[address.WorkspaceKey()] = address
	c.mu.Unlock()
	if c.notify != nil {
		c.notify()
	}
}

// ActiveTask 返回 workspace 下当前选中的任务。
func (c *WorkspaceController) ActiveTask(key string) (contracts.TaskAddress, bool) {
	if c == nil {
		return contracts.TaskAddress{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	address, ok := c.activeTasks[key]
	return address, ok
}

// Scopes 返回打开 workspace 的副本。
func (c *WorkspaceController) Scopes() []contracts.WorkspaceScope {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]contracts.WorkspaceScope(nil), c.scopes...)
}

// States 返回带可用性与选中标记的 workspace 行。
func (c *WorkspaceController) States() []contracts.WorkspaceState {
	scopes := c.Scopes()
	if c == nil {
		return nil
	}
	c.mu.Lock()
	activeKey := c.activeKey
	c.mu.Unlock()
	states := make([]contracts.WorkspaceState, 0, len(scopes))
	for _, scope := range scopes {
		states = append(states, contracts.WorkspaceState{
			Scope:        scope,
			Availability: c.checkAvailability(scope),
			Active:       scope.Key() == activeKey,
		})
	}
	return states
}

// RecentProjects 返回最近项目列表副本。
func (c *WorkspaceController) RecentProjects() []string {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.recent...)
}

// EnsureSettings 读取一次 recentProjects；并发调用只触发一次加载。
func (c *WorkspaceController) EnsureSettings() {
	if c == nil || c.source == nil {
		return
	}
	c.mu.Lock()
	if c.settingsLoaded || c.settingsLoading || c.settingsFailed || c.closed {
		c.mu.Unlock()
		return
	}
	c.settingsLoading = true
	c.mu.Unlock()

	go func() {
		settings, err := c.source.LoadWorkspaceSettings(c.ctx)

		c.mu.Lock()
		applied := !c.closed
		if applied {
			c.settingsLoading = false
			if err == nil {
				c.settingsLoaded = true
				c.recent = mergeRecent(c.recent, settings.RecentProjects)
			} else {
				// 失败不每帧重试；最近项目保持本地已知值。
				c.settingsFailed = true
			}
		}
		c.mu.Unlock()
		if applied && c.notify != nil {
			c.notify()
		}
	}()
}

// Close 取消在途加载。
func (c *WorkspaceController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()
	c.cancel()
}

func (c *WorkspaceController) hasScopeLocked(key string) bool {
	for _, scope := range c.scopes {
		if scope.Key() == key {
			return true
		}
	}
	return false
}

func (c *WorkspaceController) checkAvailability(scope contracts.WorkspaceScope) contracts.WorkspaceAvailability {
	if c.checker == nil {
		return contracts.WorkspaceAvailabilityAvailable
	}
	return c.checker.Check(scope.WorkspacePath)
}

// startWatch 订阅一个 workspace 的变更事件；事件只触发失效，不承载事实。
func (c *WorkspaceController) startWatch(scope contracts.WorkspaceScope, key string) {
	if c == nil || c.source == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.watchers[key] != nil {
		c.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(c.ctx)
	c.watchers[key] = cancel
	c.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			c.mu.Lock()
			delete(c.watchers, key)
			c.mu.Unlock()
		}()
		stream, err := c.source.SubscribeWorkspaceEvents(ctx, scope)
		if err != nil {
			return
		}
		defer func() { _ = stream.Close() }()
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-stream.Events():
				if !ok {
					return
				}
				c.mu.Lock()
				hook := c.hook
				c.mu.Unlock()
				if hook != nil {
					hook(key)
				}
			}
		}
	}()
}

func (c *WorkspaceController) saveRecent(recent []string) {
	if c == nil || c.source == nil || len(recent) == 0 {
		return
	}
	go func() {
		_ = c.source.SaveRecentProjects(c.ctx, recent)
	}()
}

// mergeRecent 保留本地更新条目在前，再追加磁盘里未出现过的条目，最多 10 条。
func mergeRecent(local, stored []string) []string {
	merged := append([]string(nil), local...)
	seen := make(map[string]struct{}, len(merged))
	for _, path := range merged {
		seen[path] = struct{}{}
	}
	for _, path := range stored {
		trimmed := strings.TrimSpace(path)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		merged = append(merged, trimmed)
		if len(merged) == 10 {
			break
		}
	}
	if len(merged) > 10 {
		merged = merged[:10]
	}
	return merged
}
