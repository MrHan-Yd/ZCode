package app

import (
	"context"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// CommandsSettingsSnapshot 是 ND35 命令分区的唯一渲染投影。
type CommandsSettingsSnapshot struct {
	Target         contracts.CapabilityTarget
	Commands       []contracts.CommandView
	Capability     contracts.CommandsCapability
	Loaded         bool
	Loading        bool
	Busy           string
	Notice         string
	Error          string
	OperationError string
}

// CommandsSettingsController 是窗口内命令列表与写操作的唯一投影 owner。
type CommandsSettingsController struct {
	mu      sync.Mutex
	workers sync.WaitGroup

	gateway ports.CommandsGateway
	notify  func()

	ctx    context.Context
	cancel context.CancelFunc
	closed bool

	generation   uint64
	loadInFlight bool
	changeHook   func(contracts.CapabilityTarget)

	snapshot CommandsSettingsSnapshot
}

// NewCommandsSettingsController 构造命令控制器；gateway 可为 nil。
func NewCommandsSettingsController(gateway ports.CommandsGateway, notify func()) *CommandsSettingsController {
	ctx, cancel := context.WithCancel(context.Background())
	return &CommandsSettingsController{gateway: gateway, notify: notify, ctx: ctx, cancel: cancel}
}

// SetChangeHook 在写操作成功后触发，用于失效 mention 目录。
func (c *CommandsSettingsController) SetChangeHook(hook func(contracts.CapabilityTarget)) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.changeHook = hook
	c.mu.Unlock()
}

// Snapshot 返回投影副本。
func (c *CommandsSettingsController) Snapshot() CommandsSettingsSnapshot {
	if c == nil {
		return CommandsSettingsSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	view := c.snapshot
	view.Commands = append([]contracts.CommandView(nil), view.Commands...)
	return view
}

// EnsureLoaded 在目标变化或尚未加载时读取命令。
func (c *CommandsSettingsController) EnsureLoaded(target contracts.CapabilityTarget) {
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
		c.snapshot.Commands = nil
		c.snapshot.Capability = contracts.CommandsCapability{}
		c.snapshot.Notice = ""
		c.snapshot.Target = target
	}
	c.mu.Unlock()
	c.startLoad(target)
}

// Refresh 强制重读当前投影。
func (c *CommandsSettingsController) Refresh() {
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

func (c *CommandsSettingsController) startLoad(target contracts.CapabilityTarget) {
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

func (c *CommandsSettingsController) load(generation uint64, target contracts.CapabilityTarget) {
	defer c.workers.Done()
	var (
		result contracts.CommandsListResult
		err    error
	)
	if c.gateway == nil {
		err = capabilityUnavailableError("Commands")
	} else {
		result, err = c.gateway.List(c.ctx, target)
	}
	commands := projectCommands(result)
	contracts.SortCommands(commands)
	c.mu.Lock()
	if c.closed || c.generation != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Loading = false
	c.loadInFlight = false
	if err == nil {
		c.snapshot.Commands = commands
		c.snapshot.Capability = result.Capability
		c.snapshot.Loaded = true
		c.snapshot.Error = ""
	} else {
		c.snapshot.Error = capabilityErrorText(err)
	}
	c.mu.Unlock()
	c.fire()
}

func projectCommands(result contracts.CommandsListResult) []contracts.CommandView {
	if len(result.Commands) > 0 {
		return result.Commands
	}
	commands := make([]contracts.CommandView, 0, len(result.UserCommands)+len(result.PluginCommands))
	commands = append(commands, result.UserCommands...)
	commands = append(commands, result.PluginCommands...)
	return commands
}

// Create 创建命令。
func (c *CommandsSettingsController) Create(storageLevel string, config contracts.CommandConfig) {
	if err := config.Validate(); err != nil {
		c.setOperationError(err.Error())
		return
	}
	if err := c.validateStorageTarget(storageLevel); err != nil {
		c.setOperationError(err.Error())
		return
	}
	c.runWrite("command:create", func(target contracts.CapabilityTarget) error {
		_, err := c.gateway.Create(c.ctx, target, storageLevel, config)
		return err
	})
}

// Update 更新命令；oldFilePath 用于重命名。
func (c *CommandsSettingsController) Update(storageLevel, commandID, oldFilePath string, config contracts.CommandConfig) {
	if err := config.Validate(); err != nil {
		c.setOperationError(err.Error())
		return
	}
	if err := c.validateStorageTarget(storageLevel); err != nil {
		c.setOperationError(err.Error())
		return
	}
	c.runWrite("command:update:"+commandID, func(target contracts.CapabilityTarget) error {
		_, err := c.gateway.Update(c.ctx, target, storageLevel, commandID, oldFilePath, config)
		return err
	})
}

func (c *CommandsSettingsController) validateStorageTarget(storageLevel string) error {
	level, err := contracts.NormalizeCommandStorage(storageLevel)
	if err != nil {
		return err
	}
	if level == "project" {
		c.mu.Lock()
		path := c.snapshot.Target.WorkspacePath
		c.mu.Unlock()
		if path == "" {
			return errProjectCommandNeedsWorkspace{}
		}
	}
	return nil
}

type errProjectCommandNeedsWorkspace struct{}

func (errProjectCommandNeedsWorkspace) Error() string {
	return "工作区级命令需要打开工作区"
}

// Delete 删除用户命令。
func (c *CommandsSettingsController) Delete(commandID, filePath string) {
	c.runWrite("command:delete:"+commandID, func(contracts.CapabilityTarget) error {
		return c.gateway.Delete(c.ctx, commandID, filePath)
	})
}

// SetEnabled 切换用户命令启用状态。
func (c *CommandsSettingsController) SetEnabled(commandID, filePath string, enabled bool) {
	c.runWrite("command:toggle:"+commandID, func(contracts.CapabilityTarget) error {
		return c.gateway.SetEnabled(c.ctx, commandID, filePath, enabled)
	})
}

func (c *CommandsSettingsController) runWrite(busy string, run func(contracts.CapabilityTarget) error) {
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
		c.setOperationError(capabilityUnavailableError("Commands").Error())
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
		current := c.snapshot.Target.Key() == target.Key() && !c.closed
		c.mu.Unlock()
		if current {
			c.startLoad(target)
		}
	}()
}

func (c *CommandsSettingsController) finishWrite() func(contracts.CapabilityTarget) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.snapshot.Busy = ""
	if c.closed {
		return nil
	}
	c.snapshot.Notice = "已保存。"
	return c.changeHook
}

func (c *CommandsSettingsController) setOperationError(message string) {
	c.mu.Lock()
	c.snapshot.OperationError = message
	c.snapshot.Busy = ""
	c.mu.Unlock()
	c.fire()
}

func (c *CommandsSettingsController) setError(message string) {
	c.mu.Lock()
	c.snapshot.Error = message
	c.snapshot.Loading = false
	c.mu.Unlock()
	c.fire()
}

// Close 取消在途 RPC 并等待 worker 退出。
func (c *CommandsSettingsController) Close() {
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

func (c *CommandsSettingsController) fire() {
	if c.notify != nil {
		c.notify()
	}
}
