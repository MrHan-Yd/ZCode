package app

import (
	"context"
	"strings"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// SkillsSettingsSnapshot 是 ND35 Skills 分区的唯一渲染投影。
type SkillsSettingsSnapshot struct {
	Target      contracts.CapabilityTarget
	Skills      []contracts.SkillView
	Capability  contracts.SkillsCapability
	Diagnostics []contracts.SkillDiagnostic
	Loaded      bool
	Loading     bool
	// Busy 是当前写操作键；空串表示空闲。
	Busy           string
	Notice         string
	Error          string
	OperationError string
}

// SkillsSettingsController 是窗口内 Skills 列表、启停与删除的唯一投影 owner。
type SkillsSettingsController struct {
	mu      sync.Mutex
	workers sync.WaitGroup

	gateway ports.SkillsGateway
	notify  func()

	ctx    context.Context
	cancel context.CancelFunc
	closed bool

	generation   uint64
	loadInFlight bool
	changeHook   func(contracts.CapabilityTarget)

	snapshot SkillsSettingsSnapshot
}

// NewSkillsSettingsController 构造 Skills 控制器；gateway 可为 nil。
func NewSkillsSettingsController(gateway ports.SkillsGateway, notify func()) *SkillsSettingsController {
	ctx, cancel := context.WithCancel(context.Background())
	return &SkillsSettingsController{gateway: gateway, notify: notify, ctx: ctx, cancel: cancel}
}

// SetChangeHook 在写操作成功后触发，用于失效 mention 目录。
func (c *SkillsSettingsController) SetChangeHook(hook func(contracts.CapabilityTarget)) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.changeHook = hook
	c.mu.Unlock()
}

// Snapshot 返回投影副本。
func (c *SkillsSettingsController) Snapshot() SkillsSettingsSnapshot {
	if c == nil {
		return SkillsSettingsSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	view := c.snapshot
	view.Skills = append([]contracts.SkillView(nil), view.Skills...)
	view.Diagnostics = append([]contracts.SkillDiagnostic(nil), view.Diagnostics...)
	return view
}

// EnsureLoaded 在目标变化或尚未加载时读取技能列表。
func (c *SkillsSettingsController) EnsureLoaded(target contracts.CapabilityTarget) {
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
		c.snapshot.Skills = nil
		c.snapshot.Diagnostics = nil
		c.snapshot.Capability = contracts.SkillsCapability{}
		c.snapshot.Notice = ""
		c.snapshot.Target = target
	}
	c.mu.Unlock()
	c.startLoad(target)
}

// Refresh 强制重读技能列表，保留旧投影直到新结果到达。
func (c *SkillsSettingsController) Refresh() {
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

func (c *SkillsSettingsController) startLoad(target contracts.CapabilityTarget) {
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

func (c *SkillsSettingsController) load(generation uint64, target contracts.CapabilityTarget) {
	defer c.workers.Done()
	var (
		result contracts.SkillsListResult
		err    error
	)
	if c.gateway == nil {
		err = capabilityUnavailableError("Skills")
	} else {
		result, err = c.gateway.List(c.ctx, target)
	}
	contracts.SortSkills(result.Skills)
	c.mu.Lock()
	if c.closed || c.generation != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Loading = false
	c.loadInFlight = false
	if err == nil {
		c.snapshot.Skills = result.Skills
		c.snapshot.Capability = result.Capability
		c.snapshot.Diagnostics = result.Diagnostics
		c.snapshot.Loaded = true
		c.snapshot.Error = ""
	} else {
		c.snapshot.Error = capabilityErrorText(err)
	}
	c.mu.Unlock()
	c.fire()
}

// SetEnabled 切换技能启用状态。
func (c *SkillsSettingsController) SetEnabled(skillID, scope string, enabled bool) {
	change := contracts.SkillEnabledChange{SkillID: skillID, Scope: scope, Enabled: enabled}
	if err := change.Validate(); err != nil {
		c.setOperationError(err.Error())
		return
	}
	c.runWrite("skill:toggle:"+skillID, func(target contracts.CapabilityTarget) error {
		return c.gateway.SetEnabled(c.ctx, target, change)
	})
}

// CopyToCommon 把技能复制到通用目录。
func (c *SkillsSettingsController) CopyToCommon(skillID string) {
	c.runWrite("skill:copy:"+skillID, func(target contracts.CapabilityTarget) error {
		_, err := c.gateway.CopyToCommon(c.ctx, target, skillID)
		return err
	})
}

// RemoveFromCommon 从通用目录移除技能。
func (c *SkillsSettingsController) RemoveFromCommon(skillID string) {
	c.runWrite("skill:remove:"+skillID, func(target contracts.CapabilityTarget) error {
		return c.gateway.RemoveFromCommon(c.ctx, target, skillID)
	})
}

// Delete 删除本地技能；插件技能由 Host 拒绝。
func (c *SkillsSettingsController) Delete(skillID string) {
	c.runWrite("skill:delete:"+skillID, func(target contracts.CapabilityTarget) error {
		return c.gateway.Delete(c.ctx, target, skillID)
	})
}

func (c *SkillsSettingsController) runWrite(busy string, run func(contracts.CapabilityTarget) error) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.snapshot.Busy != "" {
		c.mu.Unlock()
		return
	}
	if c.gateway == nil {
		c.mu.Unlock()
		c.setOperationError(capabilityUnavailableError("Skills").Error())
		return
	}
	target := c.snapshot.Target
	c.snapshot.Busy = busy
	c.snapshot.OperationError = ""
	c.snapshot.Notice = ""
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go func() {
		defer c.workers.Done()
		err := run(target)
		hook := c.finishWrite()
		if err != nil {
			c.setOperationError(capabilityErrorText(err))
			return
		}
		if hook != nil {
			hook(target)
		}
		c.mu.Lock()
		current := c.snapshot.Target.Key() == target.Key()
		c.mu.Unlock()
		if current {
			c.startLoad(target)
		}
	}()
}

func (c *SkillsSettingsController) finishWrite() func(contracts.CapabilityTarget) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.snapshot.Busy = ""
	if c.closed {
		return nil
	}
	c.snapshot.Notice = "已保存。"
	return c.changeHook
}

func (c *SkillsSettingsController) setOperationError(message string) {
	c.mu.Lock()
	c.snapshot.OperationError = message
	c.snapshot.Busy = ""
	c.mu.Unlock()
	c.fire()
}

func (c *SkillsSettingsController) setError(message string) {
	c.mu.Lock()
	c.snapshot.Error = message
	c.snapshot.Loading = false
	c.mu.Unlock()
	c.fire()
}

// Close 取消在途 RPC 并等待 worker 退出。
func (c *SkillsSettingsController) Close() {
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
	c.cancel()
	c.mu.Unlock()
	c.workers.Wait()
}

func (c *SkillsSettingsController) fire() {
	if c.notify != nil {
		c.notify()
	}
}

func capabilityErrorText(err error) string {
	if err == nil {
		return ""
	}
	return strings.TrimSpace(err.Error())
}

func capabilityUnavailableError(label string) error {
	return &capabilityUnavailable{label: label}
}

type capabilityUnavailable struct{ label string }

func (e *capabilityUnavailable) Error() string {
	return e.label + " 服务不可用。"
}
