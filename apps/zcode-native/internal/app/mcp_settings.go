package app

import (
	"context"
	"strings"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// MCPSettingsSnapshot 是 ND35 MCP 分区的唯一渲染投影。
type MCPSettingsSnapshot struct {
	Target         contracts.CapabilityTarget
	Servers        []contracts.MCPServerView
	Loaded         bool
	Loading        bool
	Refreshing     bool
	Busy           string
	StatusError    string
	Notice         string
	Error          string
	OperationError string
}

// MCPSettingsController 是窗口内 MCP 配置与状态投影的唯一 owner。
//
// 配置写回 Host mcp-sync；运行态来自 agent 的 status 列表，原生不做本地探测。
type MCPSettingsController struct {
	mu      sync.Mutex
	workers sync.WaitGroup

	gateway ports.MCPSettingsGateway
	notify  func()

	ctx    context.Context
	cancel context.CancelFunc
	closed bool

	generation       uint64
	statusGeneration uint64
	loadInFlight     bool
	changeHook       func(contracts.CapabilityTarget)

	snapshot MCPSettingsSnapshot
}

// NewMCPSettingsController 构造 MCP 控制器；gateway 可为 nil。
func NewMCPSettingsController(gateway ports.MCPSettingsGateway, notify func()) *MCPSettingsController {
	ctx, cancel := context.WithCancel(context.Background())
	return &MCPSettingsController{gateway: gateway, notify: notify, ctx: ctx, cancel: cancel}
}

// SetChangeHook 在写操作成功后触发，用于失效 mention 目录。
func (c *MCPSettingsController) SetChangeHook(hook func(contracts.CapabilityTarget)) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.changeHook = hook
	c.mu.Unlock()
}

// Snapshot 返回投影副本。
func (c *MCPSettingsController) Snapshot() MCPSettingsSnapshot {
	if c == nil {
		return MCPSettingsSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	view := c.snapshot
	view.Servers = append([]contracts.MCPServerView(nil), view.Servers...)
	return view
}

// EnsureLoaded 在目标变化或尚未加载时读取配置。
func (c *MCPSettingsController) EnsureLoaded(target contracts.CapabilityTarget) {
	if c == nil {
		return
	}
	target = contracts.NormalizeCapabilityTarget(target)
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
		c.snapshot.Servers = nil
		c.snapshot.Notice = ""
		c.snapshot.StatusError = ""
	}
	c.snapshot.Target = target
	c.mu.Unlock()
	c.startLoad(target)
}

// Refresh 强制重读配置并刷新状态。
func (c *MCPSettingsController) Refresh() {
	if c == nil {
		return
	}
	c.mu.Lock()
	target := c.snapshot.Target
	c.mu.Unlock()
	c.startLoad(target)
}

// RefreshStatuses 只刷新运行态，不重读配置。
func (c *MCPSettingsController) RefreshStatuses() {
	if c == nil {
		return
	}
	c.mu.Lock()
	target := c.snapshot.Target
	if c.closed || c.snapshot.Refreshing || target.WorkspacePath == "" {
		c.mu.Unlock()
		return
	}
	c.snapshot.Refreshing = true
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go c.loadStatuses(target)
}

func (c *MCPSettingsController) startLoad(target contracts.CapabilityTarget) {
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

func (c *MCPSettingsController) load(generation uint64, target contracts.CapabilityTarget) {
	defer c.workers.Done()
	var (
		result contracts.MCPListResult
		err    error
	)
	if c.gateway == nil {
		err = capabilityUnavailableError("MCP")
	} else {
		result, err = c.gateway.Load(c.ctx, target)
	}
	c.mu.Lock()
	if c.closed || c.generation != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Loading = false
	c.loadInFlight = false
	if err != nil {
		c.snapshot.Error = capabilityErrorText(err)
		c.mu.Unlock()
		c.fire()
		return
	}
	statuses := make(map[string]contracts.MCPStatusSnapshot, len(c.snapshot.Servers))
	for _, server := range c.snapshot.Servers {
		statuses[server.Name] = server.Status
	}
	c.snapshot.Servers = contracts.BuildMCPServers(result, statuses)
	c.snapshot.Loaded = true
	c.snapshot.Error = ""
	c.mu.Unlock()
	c.fire()
	c.startStatusRefresh(target)
}

func (c *MCPSettingsController) startStatusRefresh(target contracts.CapabilityTarget) {
	if strings.TrimSpace(target.WorkspacePath) == "" {
		return
	}
	c.mu.Lock()
	if c.closed || c.snapshot.Refreshing {
		c.mu.Unlock()
		return
	}
	c.snapshot.Refreshing = true
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go c.loadStatuses(target)
}

func (c *MCPSettingsController) loadStatuses(target contracts.CapabilityTarget) {
	defer c.workers.Done()
	c.mu.Lock()
	c.statusGeneration++
	generation := c.statusGeneration
	c.mu.Unlock()
	if c.gateway == nil {
		c.mu.Lock()
		c.snapshot.Refreshing = false
		c.mu.Unlock()
		c.fire()
		return
	}
	statuses, err := c.gateway.Statuses(c.ctx, target)
	c.mu.Lock()
	if c.closed || c.statusGeneration != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Refreshing = false
	if err != nil {
		c.snapshot.StatusError = capabilityErrorText(err)
		c.mu.Unlock()
		c.fire()
		return
	}
	for index := range c.snapshot.Servers {
		if status, ok := statuses[c.snapshot.Servers[index].Name]; ok {
			c.snapshot.Servers[index].Status = status
		}
	}
	c.snapshot.StatusError = ""
	c.mu.Unlock()
	c.fire()
}

// Upsert 新增或更新 MCP server。
func (c *MCPSettingsController) Upsert(server contracts.MCPServerView, name string, config map[string]any, enabled bool) {
	request := contracts.MCPSaveRequest{
		Action:      "upsert",
		Name:        name,
		Config:      config,
		Enabled:     &enabled,
		ProjectPath: server.ProjectPath,
		Location:    server.Location,
	}
	c.runSave("mcp:upsert:"+name, request)
}

// SetEnabled 启用/停用 MCP server。
func (c *MCPSettingsController) SetEnabled(server contracts.MCPServerView, enabled bool) {
	request := contracts.MCPSaveRequest{
		Action:      "set-enabled",
		Name:        server.Name,
		Enabled:     &enabled,
		ProjectPath: server.ProjectPath,
		Location:    server.Location,
	}
	c.runSave("mcp:toggle:"+server.Name, request)
}

// Delete 删除 MCP server。
func (c *MCPSettingsController) Delete(server contracts.MCPServerView) {
	request := contracts.MCPSaveRequest{
		Action:      "delete",
		Name:        server.Name,
		ProjectPath: server.ProjectPath,
		Location:    server.Location,
	}
	c.runSave("mcp:delete:"+server.Name, request)
}

func (c *MCPSettingsController) runSave(busy string, request contracts.MCPSaveRequest) {
	if c == nil {
		return
	}
	if err := request.Validate(); err != nil {
		c.setOperationError(err.Error())
		return
	}
	c.mu.Lock()
	if c.closed || c.snapshot.Busy != "" {
		c.mu.Unlock()
		return
	}
	if c.gateway == nil {
		c.mu.Unlock()
		c.setOperationError(capabilityUnavailableError("MCP").Error())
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
		err := c.gateway.Save(c.ctx, request)
		hook := c.finishWrite()
		if err != nil {
			c.setOperationError(capabilityErrorText(err))
			return
		}
		if hook != nil {
			hook(target)
		}
		c.mu.Lock()
		current := c.snapshot.Target.Key() == target.Key() && !c.closed
		c.mu.Unlock()
		if current {
			c.startLoad(target)
		}
	}()
}

func (c *MCPSettingsController) finishWrite() func(contracts.CapabilityTarget) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.snapshot.Busy = ""
	if c.closed {
		return nil
	}
	c.snapshot.Notice = "已保存。"
	return c.changeHook
}

func (c *MCPSettingsController) setOperationError(message string) {
	c.mu.Lock()
	c.snapshot.OperationError = message
	c.snapshot.Busy = ""
	c.mu.Unlock()
	c.fire()
}

// Close 取消在途 RPC 并等待 worker 退出。
func (c *MCPSettingsController) Close() {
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
	c.statusGeneration++
	c.snapshot.Loading = false
	c.snapshot.Refreshing = false
	c.snapshot.Busy = ""
	c.cancel()
	c.mu.Unlock()
	c.workers.Wait()
}

func (c *MCPSettingsController) fire() {
	if c.notify != nil {
		c.notify()
	}
}
