package app

import (
	"context"
	"strings"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// HooksSettingsSnapshot 是 ND36 Hooks 分区的唯一渲染投影。
type HooksSettingsSnapshot struct {
	Target            contracts.CapabilityTarget
	Hooks             []contracts.HookView
	HooksEnabled      bool
	WorkspaceSnapshot *contracts.WorkspaceHookSnapshotRef
	TrustStoreCorrupt bool
	Loaded            bool
	Loading           bool
	// Busy 是当前写操作键；空串表示空闲。
	Busy string
	// TrustingID 是正在提交授权的 Hook id。
	TrustingID string
	Notice     string
	// TrustError 保留最近一次被 Host 拒绝的 reasonCode 解释。
	TrustError     string
	Error          string
	OperationError string
}

// HooksSettingsController 是窗口内 Hooks 列表、写操作与单项授权的唯一投影 owner。
//
// Hook 文件、bundle digest 与 trust store 的事实都在 Host；本控制器不写 trust store，
// 也不因 save/edit 成功而本地补 trusted_persistent。
type HooksSettingsController struct {
	mu      sync.Mutex
	workers sync.WaitGroup

	gateway ports.HooksGateway
	notify  func()

	ctx    context.Context
	cancel context.CancelFunc
	closed bool

	generation   uint64
	loadInFlight bool

	snapshot HooksSettingsSnapshot
}

// NewHooksSettingsController 构造 Hooks 控制器；gateway 可为 nil。
func NewHooksSettingsController(gateway ports.HooksGateway, notify func()) *HooksSettingsController {
	ctx, cancel := context.WithCancel(context.Background())
	return &HooksSettingsController{gateway: gateway, notify: notify, ctx: ctx, cancel: cancel}
}

// Snapshot 返回投影副本。
func (c *HooksSettingsController) Snapshot() HooksSettingsSnapshot {
	if c == nil {
		return HooksSettingsSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	view := c.snapshot
	view.Hooks = contracts.CloneHooks(view.Hooks)
	if view.WorkspaceSnapshot != nil {
		snapshot := *view.WorkspaceSnapshot
		snapshot.SourceFiles = append([]contracts.WorkspaceHookSourceFile(nil), snapshot.SourceFiles...)
		view.WorkspaceSnapshot = &snapshot
	}
	return view
}

// EnsureLoaded 在目标变化或尚未加载时读取 Hook 列表。
func (c *HooksSettingsController) EnsureLoaded(target contracts.CapabilityTarget) {
	if c == nil {
		return
	}
	target = contracts.NormalizeCapabilityTarget(target)
	if err := target.Validate(); err != nil {
		c.setError(err.Error())
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	same := c.snapshot.Target.Key() == target.Key()
	if same && (c.snapshot.Loaded || c.loadInFlight) {
		c.mu.Unlock()
		return
	}
	if !same {
		c.snapshot.Hooks = nil
		c.snapshot.HooksEnabled = false
		c.snapshot.WorkspaceSnapshot = nil
		c.snapshot.TrustStoreCorrupt = false
		c.snapshot.Notice = ""
		c.snapshot.TrustError = ""
		c.snapshot.OperationError = ""
		c.snapshot.Target = target
	}
	c.mu.Unlock()
	c.startLoad(target)
}

// Refresh 强制重读 Hook 列表，保留旧投影直到新结果到达。
func (c *HooksSettingsController) Refresh() {
	if c == nil {
		return
	}
	c.mu.Lock()
	target := c.snapshot.Target
	c.mu.Unlock()
	if err := target.Validate(); err != nil {
		c.setError(err.Error())
		return
	}
	c.startLoad(target)
}

// RefreshWorkspace 在插件声明变化后仅刷新匹配的当前目标。
// 其他 workspace 的事件不得触发本窗口重读，更不能把当前投影换成别人的 digest。
func (c *HooksSettingsController) RefreshWorkspace(workspaceKey string) {
	if c == nil {
		return
	}
	workspaceKey = strings.TrimSpace(workspaceKey)
	c.mu.Lock()
	target := c.snapshot.Target
	loaded := c.snapshot.Loaded
	c.mu.Unlock()
	if workspaceKey == "" || target.MentionKey() != workspaceKey || !loaded {
		return
	}
	c.startLoad(target)
}

func (c *HooksSettingsController) startLoad(target contracts.CapabilityTarget) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.generation++
	generation := c.generation
	c.snapshot.Loading = !c.snapshot.Loaded
	c.snapshot.Error = ""
	c.loadInFlight = true
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go c.load(generation, target)
}

func (c *HooksSettingsController) load(generation uint64, target contracts.CapabilityTarget) {
	defer c.workers.Done()
	var (
		result contracts.HookListResult
		err    error
	)
	if c.gateway == nil {
		err = capabilityUnavailableError("Hooks")
	} else {
		result, err = c.gateway.Load(c.ctx, target)
	}
	contracts.SortHooks(result.Hooks)
	c.mu.Lock()
	if c.closed || c.generation != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Loading = false
	c.loadInFlight = false
	if err == nil {
		c.snapshot.Hooks = result.Hooks
		c.snapshot.HooksEnabled = result.HooksEnabled
		c.snapshot.WorkspaceSnapshot = result.WorkspaceHookSnapshot
		c.snapshot.TrustStoreCorrupt = result.TrustStoreCorrupt
		c.snapshot.Loaded = true
		c.snapshot.Error = ""
	} else {
		c.snapshot.Error = capabilityErrorText(err)
	}
	c.mu.Unlock()
	c.fire()
}

// Close 取消在途 RPC 并等待 worker 退出。
func (c *HooksSettingsController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.generation++
	c.snapshot.Loading = false
	c.snapshot.Busy = ""
	c.snapshot.TrustingID = ""
	c.cancel()
	c.mu.Unlock()
	c.workers.Wait()
}

func (c *HooksSettingsController) fire() {
	if c.notify != nil {
		c.notify()
	}
}

// HooksRequiringTrust 返回当前目标下仍需审核的 workspace Hook 数量。
func HooksRequiringTrust(hooks []contracts.HookView) int {
	count := 0
	for _, hook := range hooks {
		if hook.RequiresTrust() {
			count++
		}
	}
	return count
}
