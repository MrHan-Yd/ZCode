package workbench

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

type workbenchSkillsFake struct {
	mu      sync.Mutex
	result  contracts.SkillsListResult
	enabled []string
	deleted []string
}

func (f *workbenchSkillsFake) List(context.Context, contracts.CapabilityTarget) (contracts.SkillsListResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.result, nil
}
func (f *workbenchSkillsFake) SetEnabled(_ context.Context, _ contracts.CapabilityTarget, change contracts.SkillEnabledChange) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled = append(f.enabled, change.SkillID)
	return nil
}
func (f *workbenchSkillsFake) CopyToCommon(context.Context, contracts.CapabilityTarget, string) (string, error) {
	return "/common", nil
}
func (f *workbenchSkillsFake) RemoveFromCommon(context.Context, contracts.CapabilityTarget, string) error {
	return nil
}
func (f *workbenchSkillsFake) Delete(_ context.Context, _ contracts.CapabilityTarget, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, id)
	return nil
}

type workbenchSubagentsFake struct {
	mu      sync.Mutex
	result  contracts.SubagentsListResult
	enabled []string
	created []contracts.SubagentConfig
}

func (f *workbenchSubagentsFake) List(context.Context, contracts.CapabilityTarget, string) (contracts.SubagentsListResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.result, nil
}
func (f *workbenchSubagentsFake) SetEnabled(_ context.Context, id string, _ bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled = append(f.enabled, id)
	return nil
}
func (f *workbenchSubagentsFake) Create(_ context.Context, _ contracts.CapabilityTarget, _ string, config contracts.SubagentConfig) (contracts.AgentView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.created = append(f.created, config)
	return contracts.AgentView{ID: "created", Name: config.Name, Path: "/created", Scope: "user", Source: "user"}, nil
}
func (f *workbenchSubagentsFake) Update(_ context.Context, _ contracts.CapabilityTarget, _, id, _ string, _ contracts.SubagentConfig) (contracts.AgentView, error) {
	return contracts.AgentView{ID: id, Name: id, Path: "/u", Scope: "user", Source: "user"}, nil
}
func (f *workbenchSubagentsFake) Delete(context.Context, string, string) error { return nil }

type workbenchCommandsFake struct {
	mu      sync.Mutex
	result  contracts.CommandsListResult
	created []contracts.CommandConfig
	deleted []string
}

func (f *workbenchCommandsFake) List(context.Context, contracts.CapabilityTarget) (contracts.CommandsListResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.result, nil
}
func (f *workbenchCommandsFake) Create(_ context.Context, _ contracts.CapabilityTarget, _ string, config contracts.CommandConfig) (contracts.CommandView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.created = append(f.created, config)
	return contracts.CommandView{ID: "new", Name: config.Name, FilePath: "/new", Source: "user", Scope: "global"}, nil
}
func (f *workbenchCommandsFake) Update(context.Context, contracts.CapabilityTarget, string, string, string, contracts.CommandConfig) (contracts.CommandView, error) {
	return contracts.CommandView{}, nil
}
func (f *workbenchCommandsFake) Delete(_ context.Context, id, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, id)
	return nil
}
func (f *workbenchCommandsFake) SetEnabled(context.Context, string, string, bool) error { return nil }

type workbenchMCPFake struct {
	mu     sync.Mutex
	result contracts.MCPListResult
	status map[string]contracts.MCPStatusSnapshot
	saved  []contracts.MCPSaveRequest
}

func (f *workbenchMCPFake) Load(context.Context, contracts.CapabilityTarget) (contracts.MCPListResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.result, nil
}
func (f *workbenchMCPFake) Statuses(context.Context, contracts.CapabilityTarget) (map[string]contracts.MCPStatusSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status, nil
}
func (f *workbenchMCPFake) Save(_ context.Context, request contracts.MCPSaveRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved = append(f.saved, request)
	return nil
}

type capabilityUITest struct {
	view        *View
	tester      *ui.Tester
	skills      *app.SkillsSettingsController
	subagents   *app.SubagentsSettingsController
	commands    *app.CommandsSettingsController
	mcp         *app.MCPSettingsController
	skillsAPI   *workbenchSkillsFake
	agentsAPI   *workbenchSubagentsFake
	commandsAPI *workbenchCommandsFake
	mcpAPI      *workbenchMCPFake
}

func newCapabilityUITest(t *testing.T, section string) *capabilityUITest {
	t.Helper()
	enabled := false
	skillsAPI := &workbenchSkillsFake{result: contracts.SkillsListResult{
		Skills: []contracts.SkillView{
			{ID: "skill:pdf", Name: "pdf", Description: "PDF helpers", Body: "body", Path: "/u/.zcode/skills/pdf/SKILL.md", Scope: "user", Enabled: true},
			{ID: "skill:plug", Name: "plug", Description: "plugin skill", Path: "/p/SKILL.md", Scope: "plugin", Enabled: true, PluginName: "pdf"},
			{ID: "skill:ws", Name: "ws-skill", Description: "workspace skill", Path: "/ws/.agents/skills/ws/SKILL.md", Scope: "workspace", Enabled: true},
		},
		Capability: contracts.SkillsCapability{UserScopeAvailable: true},
	}}
	agentsAPI := &workbenchSubagentsFake{result: contracts.SubagentsListResult{
		Agents: []contracts.AgentView{
			{ID: "built-in:user:general-purpose", Name: "general-purpose", Description: "generic", Path: "/agents/general.md", Scope: "built-in", Source: "built-in", Enabled: true},
			{ID: "user:user:helper", Name: "helper", Description: "helps", SystemPrompt: "You help.", Path: "/u/.zcode/agents/helper.md", Scope: "user", Source: "user", Enabled: true, ModelSelection: &contracts.ModelSelectionView{ProviderID: "glm", ModelID: "glm-4.6"}},
		},
		Capability: contracts.AgentsCapability{UserScopeAvailable: true},
	}}
	commandsAPI := &workbenchCommandsFake{result: contracts.CommandsListResult{Commands: []contracts.CommandView{
		{ID: "user:global:review", Name: "review", Prompt: "review", Content: "review", FilePath: "/u/.zcode/commands/review.md", Description: "review code", Source: "user", Enabled: true, Scope: "global"},
		{ID: "plugin:global:pdf", Name: "pdf", Prompt: "pdf", Content: "pdf", FilePath: "/p/commands/pdf.md", Source: "plugin", Enabled: true, Scope: "global", PluginName: "pdf", PluginMarketplace: "zcode-plugins-official"},
	}, Capability: contracts.CommandsCapability{UserScopeAvailable: true}}}
	mcpAPI := &workbenchMCPFake{
		result: contracts.MCPListResult{Servers: []contracts.MCPServerRecord{
			{Source: "zcodeagentmcp", Scope: "user", Name: "zeta", Config: map[string]any{"command": "npx", "args": []any{"a"}}, Enabled: &enabled},
		}},
		status: map[string]contracts.MCPStatusSnapshot{"zeta": {Status: "connected", Transport: "stdio", ToolCount: 2}},
	}
	deps := testDeps()
	if err := deps.Workspaces.AddScope(contracts.WorkspaceScope{
		WorkspacePath:    "/tmp/nd35-workspace",
		WorkspacePurpose: contracts.WorkspacePurposeProject,
	}); err != nil {
		t.Fatal(err)
	}
	deps.Skills = app.NewSkillsSettingsController(skillsAPI, nil)
	deps.Subagents = app.NewSubagentsSettingsController(agentsAPI, nil)
	deps.CommandsSettings = app.NewCommandsSettingsController(commandsAPI, nil)
	deps.MCPSettings = app.NewMCPSettingsController(mcpAPI, nil)
	view := New(deps)
	view.openSettings(section)
	tester := ui.NewTester(view.Content, 1280, 1000)
	tester.Frame()
	return &capabilityUITest{view: view, tester: tester, skills: deps.Skills, subagents: deps.Subagents, commands: deps.CommandsSettings, mcp: deps.MCPSettings,
		skillsAPI: skillsAPI, agentsAPI: agentsAPI, commandsAPI: commandsAPI, mcpAPI: mcpAPI}
}

func (c *capabilityUITest) close() {
	c.skills.Close()
	c.subagents.Close()
	c.commands.Close()
	c.mcp.Close()
}

func waitCapability(t *testing.T, tester *ui.Tester, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("等待 capability 界面超时")
}
