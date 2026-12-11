package app

import (
	"context"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// SubagentsSettingsSnapshot 是 ND35 子代理分区的唯一渲染投影。
type SubagentsSettingsSnapshot struct {
	Target         contracts.CapabilityTarget
	Mode           string
	Agents         []contracts.AgentView
	Capability     contracts.AgentsCapability
	Diagnostics    []contracts.AgentDiagnostic
	Loaded         bool
	Loading        bool
	Busy           string
	Notice         string
	Error          string
	OperationError string
}

// SubagentsSettingsController 是窗口内子代理列表与写操作的唯一投影 owner。
type SubagentsSettingsController struct {
	mu      sync.Mutex
	workers sync.WaitGroup

	gateway ports.SubagentsGateway
	notify  func()

	ctx    context.Context
	cancel context.CancelFunc
	closed bool

	generation   uint64
	loadInFlight bool
	changeHook   func(contracts.CapabilityTarget)

	snapshot SubagentsSettingsSnapshot
}

// NewSubagentsSettingsController 构造子代理控制器；gateway 可为 nil。
func NewSubagentsSettingsController(gateway ports.SubagentsGateway, notify func()) *SubagentsSettingsController {
	ctx, cancel := context.WithCancel(context.Background())
	return &SubagentsSettingsController{gateway: gateway, notify: notify, ctx: ctx, cancel: cancel}
}

// SetChangeHook 在写操作成功后触发，用于失效 mention 目录。
func (c *SubagentsSettingsController) SetChangeHook(hook func(contracts.CapabilityTarget)) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.changeHook = hook
	c.mu.Unlock()
}

// Snapshot 返回投影副本。
func (c *SubagentsSettingsController) Snapshot() SubagentsSettingsSnapshot {
	if c == nil {
		return SubagentsSettingsSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	view := c.snapshot
	view.Agents = append([]contracts.AgentView(nil), view.Agents...)
	view.Diagnostics = append([]contracts.AgentDiagnostic(nil), view.Diagnostics...)
	return view
}

// EnsureLoaded 在目标/模式变化或尚未加载时读取子代理。
func (c *SubagentsSettingsController) EnsureLoaded(target contracts.CapabilityTarget, mode string) {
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
	same := c.snapshot.Target.Key() == target.Key() && c.snapshot.Mode == mode
	if same && (c.snapshot.Loaded || c.loadInFlight) {
		c.mu.Unlock()
		return
	}
	if !same {
		c.snapshot.Agents = nil
		c.snapshot.Diagnostics = nil
		c.snapshot.Capability = contracts.AgentsCapability{}
		c.snapshot.Notice = ""
	}
	c.snapshot.Target = target
	c.snapshot.Mode = mode
	c.mu.Unlock()
	c.startLoad(target, mode)
}

// Refresh 强制重读当前投影。
func (c *SubagentsSettingsController) Refresh() {
	if c == nil {
		return
	}
	c.mu.Lock()
	target, mode := c.snapshot.Target, c.snapshot.Mode
	c.mu.Unlock()
	if err := target.Validate(); err != nil {
		c.setError(err.Error())
		return
	}
	c.startLoad(target, mode)
}

func (c *SubagentsSettingsController) startLoad(target contracts.CapabilityTarget, mode string) {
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
	go c.load(generation, target, mode)
}

func (c *SubagentsSettingsController) load(generation uint64, target contracts.CapabilityTarget, mode string) {
	defer c.workers.Done()
	var (
		result contracts.SubagentsListResult
		err    error
	)
	if c.gateway == nil {
		err = capabilityUnavailableError("Subagents")
	} else {
		result, err = c.gateway.List(c.ctx, target, mode)
	}
	agents := contracts.ProjectSubagents(result)
	contracts.SortAgents(agents)
	c.mu.Lock()
	if c.closed || c.generation != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Loading = false
	c.loadInFlight = false
	if err == nil {
		c.snapshot.Agents = agents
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

// SetEnabled 切换用户级子代理启用状态。
func (c *SubagentsSettingsController) SetEnabled(agentID string, enabled bool) {
	c.runWrite("agent:toggle:"+agentID, func(target contracts.CapabilityTarget) error {
		return c.gateway.SetEnabled(c.ctx, agentID, enabled)
	})
}

// Create 创建自定义子代理。
func (c *SubagentsSettingsController) Create(scope string, config contracts.SubagentConfig) {
	if err := config.Validate(); err != nil {
		c.setOperationError(err.Error())
		return
	}
	c.runWrite("agent:create", func(target contracts.CapabilityTarget) error {
		_, err := c.gateway.Create(c.ctx, target, scope, config)
		return err
	})
}

// Update 更新自定义子代理。
func (c *SubagentsSettingsController) Update(scope, agentID, oldFilePath string, config contracts.SubagentConfig) {
	if err := config.Validate(); err != nil {
		c.setOperationError(err.Error())
		return
	}
	c.runWrite("agent:update:"+agentID, func(target contracts.CapabilityTarget) error {
		_, err := c.gateway.Update(c.ctx, target, scope, agentID, oldFilePath, config)
		return err
	})
}

// Delete 删除自定义子代理。
func (c *SubagentsSettingsController) Delete(agentID, filePath string) {
	c.runWrite("agent:delete:"+agentID, func(target contracts.CapabilityTarget) error {
		return c.gateway.Delete(c.ctx, agentID, filePath)
	})
}

func (c *SubagentsSettingsController) runWrite(busy string, run func(contracts.CapabilityTarget) error) {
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
		c.setOperationError(capabilityUnavailableError("Subagents").Error())
		return
	}
	target, mode := c.snapshot.Target, c.snapshot.Mode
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
		c.reloadIfCurrent(target, mode)
	}()
}

func (c *SubagentsSettingsController) reloadIfCurrent(target contracts.CapabilityTarget, mode string) {
	c.mu.Lock()
	current := c.snapshot.Target.Key() == target.Key() && c.snapshot.Mode == mode && !c.closed
	c.mu.Unlock()
	if current {
		c.startLoad(target, mode)
	}
}

func (c *SubagentsSettingsController) finishWrite() func(contracts.CapabilityTarget) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.snapshot.Busy = ""
	if c.closed {
		return nil
	}
	c.snapshot.Notice = "已保存。"
	return c.changeHook
}

func (c *SubagentsSettingsController) setOperationError(message string) {
	c.mu.Lock()
	c.snapshot.OperationError = message
	c.snapshot.Busy = ""
	c.mu.Unlock()
	c.fire()
}

func (c *SubagentsSettingsController) setError(message string) {
	c.mu.Lock()
	c.snapshot.Error = message
	c.snapshot.Loading = false
	c.mu.Unlock()
	c.fire()
}

// Close 取消在途 RPC 并等待 worker 退出。
func (c *SubagentsSettingsController) Close() {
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

func (c *SubagentsSettingsController) fire() {
	if c.notify != nil {
		c.notify()
	}
}
