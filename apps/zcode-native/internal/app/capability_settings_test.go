package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

type skillsFake struct {
	mu      sync.Mutex
	result  contracts.SkillsListResult
	listErr error

	block      chan struct{}
	blockNext  bool
	enabled    []contracts.SkillEnabledChange
	removed    []string
	deleted    []string
	copied     []string
	failToggle bool
}

func (f *skillsFake) List(context.Context, contracts.CapabilityTarget) (contracts.SkillsListResult, error) {
	f.mu.Lock()
	block, blocked, err := f.block, f.blockNext, f.listErr
	f.blockNext = false
	f.mu.Unlock()
	if blocked && block != nil {
		<-block
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.result, err
}

func (f *skillsFake) SetEnabled(_ context.Context, _ contracts.CapabilityTarget, change contracts.SkillEnabledChange) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failToggle {
		return context.DeadlineExceeded
	}
	f.enabled = append(f.enabled, change)
	return nil
}

func (f *skillsFake) CopyToCommon(_ context.Context, _ contracts.CapabilityTarget, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copied = append(f.copied, id)
	return "/common/" + id, nil
}

func (f *skillsFake) RemoveFromCommon(_ context.Context, _ contracts.CapabilityTarget, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, id)
	return nil
}

func (f *skillsFake) Delete(_ context.Context, _ contracts.CapabilityTarget, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, id)
	return nil
}

func waitSkills(t *testing.T, c *SkillsSettingsController, condition func(SkillsSettingsSnapshot) bool) SkillsSettingsSnapshot {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snapshot := c.Snapshot()
		if condition(snapshot) {
			return snapshot
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待 Skills 投影超时: %+v", c.Snapshot())
	return SkillsSettingsSnapshot{}
}

func TestSkillsSettingsLoadToggleAndHook(t *testing.T) {
	gateway := &skillsFake{result: contracts.SkillsListResult{
		Skills: []contracts.SkillView{
			{ID: "plugin", Name: "plugin", Path: "/p", Scope: "plugin", Enabled: true},
			{ID: "user", Name: "user", Path: "/u", Scope: "user", Enabled: true},
		},
		Capability: contracts.SkillsCapability{UserScopeAvailable: true},
	}}
	controller := NewSkillsSettingsController(gateway, nil)
	defer controller.Close()
	var hooked []string
	controller.SetChangeHook(func(target contracts.CapabilityTarget) { hooked = append(hooked, target.Key()) })
	target := contracts.CapabilityTarget{WorkspacePath: "/ws"}
	controller.EnsureLoaded(target)
	snapshot := waitSkills(t, controller, func(s SkillsSettingsSnapshot) bool { return s.Loaded && s.Busy == "" })
	if len(snapshot.Skills) != 2 || snapshot.Skills[0].ID != "user" || snapshot.Skills[1].ID != "plugin" {
		t.Fatalf("技能排序错误: %+v", snapshot.Skills)
	}
	controller.SetEnabled("user", "user", false)
	waitSkills(t, controller, func(s SkillsSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.enabled) == 1
	})
	if len(hooked) != 1 || hooked[0] != target.Key() {
		t.Fatalf("change hook 未触发: %+v", hooked)
	}
	controller.CopyToCommon("user")
	waitSkills(t, controller, func(s SkillsSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.copied) == 1
	})
	controller.RemoveFromCommon("user")
	waitSkills(t, controller, func(s SkillsSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.removed) == 1
	})
	controller.Delete("user")
	waitSkills(t, controller, func(s SkillsSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.deleted) == 1
	})
}

func TestSkillsSettingsDropsStaleGeneration(t *testing.T) {
	gateway := &skillsFake{result: contracts.SkillsListResult{Skills: []contracts.SkillView{{ID: "a", Name: "a", Path: "/a", Scope: "user"}}}}
	gateway.block = make(chan struct{})
	gateway.blockNext = true
	controller := NewSkillsSettingsController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.CapabilityTarget{WorkspacePath: "/first"})
	controller.EnsureLoaded(contracts.CapabilityTarget{WorkspacePath: "/second"})
	close(gateway.block)
	snapshot := waitSkills(t, controller, func(s SkillsSettingsSnapshot) bool { return s.Loaded && s.Target.WorkspacePath == "/second" })
	if snapshot.Target.WorkspacePath != "/second" {
		t.Fatalf("迟到结果覆盖了新目标: %+v", snapshot)
	}
}

type subagentsFake struct {
	mu      sync.Mutex
	result  contracts.SubagentsListResult
	enabled []string
	created []contracts.SubagentConfig
	updated []string
	deleted []string
}

func (f *subagentsFake) List(context.Context, contracts.CapabilityTarget, string) (contracts.SubagentsListResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.result, nil
}
func (f *subagentsFake) SetEnabled(_ context.Context, id string, enabled bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled = append(f.enabled, id)
	return nil
}
func (f *subagentsFake) Create(_ context.Context, _ contracts.CapabilityTarget, _ string, config contracts.SubagentConfig) (contracts.AgentView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.created = append(f.created, config)
	return contracts.AgentView{ID: "new", Name: config.Name, Path: "/new", Scope: "user", Source: "user"}, nil
}
func (f *subagentsFake) Update(_ context.Context, _ contracts.CapabilityTarget, _, id, _ string, _ contracts.SubagentConfig) (contracts.AgentView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updated = append(f.updated, id)
	return contracts.AgentView{ID: id, Name: id, Path: "/u", Scope: "user", Source: "user"}, nil
}
func (f *subagentsFake) Delete(_ context.Context, id, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, id)
	return nil
}

func waitSubagents(t *testing.T, c *SubagentsSettingsController, condition func(SubagentsSettingsSnapshot) bool) SubagentsSettingsSnapshot {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if snapshot := c.Snapshot(); condition(snapshot) {
			return snapshot
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待 Subagents 投影超时: %+v", c.Snapshot())
	return SubagentsSettingsSnapshot{}
}

func TestSubagentsSettingsWritesValidate(t *testing.T) {
	gateway := &subagentsFake{result: contracts.SubagentsListResult{
		Agents: []contracts.AgentView{{ID: "user:user:helper", Name: "helper", Path: "/h", Scope: "user", Source: "user", Enabled: true}},
	}}
	controller := NewSubagentsSettingsController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.CapabilityTarget{WorkspacePath: "/ws"}, "settingsUserOnly")
	waitSubagents(t, controller, func(s SubagentsSettingsSnapshot) bool { return s.Loaded })
	controller.Create("user", contracts.SubagentConfig{})
	waitSubagents(t, controller, func(s SubagentsSettingsSnapshot) bool { return s.OperationError != "" })
	if len(gateway.created) != 0 {
		t.Fatal("非法配置不应到达 Host")
	}
	controller.Create("user", contracts.SubagentConfig{Name: "n", Description: "d", SystemPrompt: "p"})
	waitSubagents(t, controller, func(s SubagentsSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.created) == 1
	})
	controller.SetEnabled("user:user:helper", false)
	waitSubagents(t, controller, func(s SubagentsSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.enabled) == 1
	})
	controller.Update("user", "user:user:helper", "/h", contracts.SubagentConfig{Name: "n", Description: "d", SystemPrompt: "p"})
	waitSubagents(t, controller, func(s SubagentsSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.updated) == 1
	})
	controller.Delete("user:user:helper", "/h")
	waitSubagents(t, controller, func(s SubagentsSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.deleted) == 1
	})
}

type commandsFake struct {
	mu      sync.Mutex
	result  contracts.CommandsListResult
	created []contracts.CommandConfig
	deleted []string
	toggled []string
}

func (f *commandsFake) List(context.Context, contracts.CapabilityTarget) (contracts.CommandsListResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.result, nil
}
func (f *commandsFake) Create(_ context.Context, _ contracts.CapabilityTarget, _ string, config contracts.CommandConfig) (contracts.CommandView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.created = append(f.created, config)
	return contracts.CommandView{ID: "new", Name: config.Name, FilePath: "/new", Source: "user", Scope: "global"}, nil
}
func (f *commandsFake) Update(context.Context, contracts.CapabilityTarget, string, string, string, contracts.CommandConfig) (contracts.CommandView, error) {
	return contracts.CommandView{}, nil
}
func (f *commandsFake) Delete(_ context.Context, id, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, id)
	return nil
}
func (f *commandsFake) SetEnabled(_ context.Context, id, _ string, _ bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.toggled = append(f.toggled, id)
	return nil
}

func waitCommands(t *testing.T, c *CommandsSettingsController, condition func(CommandsSettingsSnapshot) bool) CommandsSettingsSnapshot {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if snapshot := c.Snapshot(); condition(snapshot) {
			return snapshot
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待 Commands 投影超时: %+v", c.Snapshot())
	return CommandsSettingsSnapshot{}
}

func TestCommandsSettingsProjectRequiresWorkspace(t *testing.T) {
	gateway := &commandsFake{result: contracts.CommandsListResult{Commands: []contracts.CommandView{{ID: "u", Name: "u", FilePath: "/u", Source: "user", Scope: "global", Enabled: true}}}}
	controller := NewCommandsSettingsController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.CapabilityTarget{UserScope: true})
	waitCommands(t, controller, func(s CommandsSettingsSnapshot) bool { return s.Loaded })
	controller.Create("project", contracts.CommandConfig{Name: "p", Prompt: "p"})
	snapshot := waitCommands(t, controller, func(s CommandsSettingsSnapshot) bool { return s.OperationError != "" })
	if snapshot.OperationError != "工作区级命令需要打开工作区" {
		t.Fatalf("缺少工作区错误不明确: %q", snapshot.OperationError)
	}
	if len(gateway.created) != 0 {
		t.Fatal("缺少工作区时不应写入 Host")
	}
	controller.Create("user", contracts.CommandConfig{Name: "p", Prompt: "p"})
	waitCommands(t, controller, func(s CommandsSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.created) == 1
	})
	controller.SetEnabled("u", "/u", false)
	waitCommands(t, controller, func(s CommandsSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.toggled) == 1
	})
	controller.Delete("u", "/u")
	waitCommands(t, controller, func(s CommandsSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.deleted) == 1
	})
}

type mcpFake struct {
	mu            sync.Mutex
	result        contracts.MCPListResult
	statuses      map[string]contracts.MCPStatusSnapshot
	saved         []contracts.MCPSaveRequest
	statusesCalls int
}

func (f *mcpFake) Load(context.Context, contracts.CapabilityTarget) (contracts.MCPListResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.result, nil
}
func (f *mcpFake) Statuses(context.Context, contracts.CapabilityTarget) (map[string]contracts.MCPStatusSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statusesCalls++
	return f.statuses, nil
}
func (f *mcpFake) Save(_ context.Context, request contracts.MCPSaveRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved = append(f.saved, request)
	return nil
}

func waitMCP(t *testing.T, c *MCPSettingsController, condition func(MCPSettingsSnapshot) bool) MCPSettingsSnapshot {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if snapshot := c.Snapshot(); condition(snapshot) {
			return snapshot
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待 MCP 投影超时: %+v", c.Snapshot())
	return MCPSettingsSnapshot{}
}

func TestMCPSettingsLoadStatusAndSave(t *testing.T) {
	enabled := false
	gateway := &mcpFake{
		result: contracts.MCPListResult{Servers: []contracts.MCPServerRecord{
			{Source: "zcodeagentmcp", Scope: "user", Name: "zeta", Config: map[string]any{"command": "npx"}, Enabled: &enabled},
		}},
		statuses: map[string]contracts.MCPStatusSnapshot{"zeta": {Status: "connected", Transport: "stdio", ToolCount: 2}},
	}
	controller := NewMCPSettingsController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.CapabilityTarget{WorkspacePath: "/ws"})
	snapshot := waitMCP(t, controller, func(s MCPSettingsSnapshot) bool { return s.Loaded && !s.Refreshing && s.Busy == "" })
	if len(snapshot.Servers) != 1 || snapshot.Servers[0].Status.Status != "connected" || snapshot.Servers[0].Status.ToolCount != 2 {
		t.Fatalf("MCP 状态投影错误: %+v", snapshot.Servers)
	}
	server := snapshot.Servers[0]
	controller.Upsert(server, "zeta", map[string]any{"command": "uvx"}, true)
	waitMCP(t, controller, func(s MCPSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.saved) == 1
	})
	controller.SetEnabled(server, true)
	waitMCP(t, controller, func(s MCPSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.saved) == 2
	})
	controller.Delete(server)
	waitMCP(t, controller, func(s MCPSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.saved) == 3
	})
	gateway.mu.Lock()
	saved := append([]contracts.MCPSaveRequest(nil), gateway.saved...)
	gateway.mu.Unlock()
	if saved[0].Action != "upsert" || saved[1].Action != "set-enabled" || saved[2].Action != "delete" {
		t.Fatalf("MCP 写操作顺序错误: %+v", saved)
	}
}
