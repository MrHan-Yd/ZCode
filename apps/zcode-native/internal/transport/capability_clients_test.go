package transport

import (
	"context"
	"encoding/json"
	"testing"

	"zcode-native/internal/contracts"
)

const capabilitySkillsFixture = `{
  "skills": [
    {"id":"skill:pdf","name":"pdf","description":"PDF helpers","body":"body","path":"/home/u/.zcode/skills/pdf/SKILL.md","scope":"user","enabled":true},
    {"id":"skill:plugin","name":"plug","description":"","body":"","path":"/plugins/p/SKILL.md","scope":"plugin","enabled":false,"pluginName":"p","pluginId":"p@zcode-plugins-official"}
  ],
  "capability": {"userScopeAvailable": true},
  "diagnostics": [{"code":"skill_scan_failed","severity":"warning","message":"one root failed","path":"/bad"}]
}`

const capabilitySubagentsFixture = `{
  "agents": [
    {"id":"built-in:user:helper","name":"helper","description":"d","systemPrompt":"p","path":"/agents/helper.md","scope":"user","source":"built-in","enabled":true,"modelSelection":{"providerId":"glm","modelId":"glm-4.6","options":{"reasoningLevel":"high"}}},
    {"id":"user:workspace:helper","name":"helper-ws","description":"d","systemPrompt":"p","path":"/ws/.zcode/agents/helper.md","scope":"workspace","source":"user","enabled":true}
  ],
  "userAgents": [],
  "pluginAgents": [],
  "capability": {"userScopeAvailable": true},
  "diagnostics": []
}`

const capabilityCommandsFixture = `{
  "commands": [
    {"id":"user:global:review","name":"review","prompt":"review","content":"review","filePath":"/home/u/.zcode/commands/review.md","source":"user","agentSource":"zcodeAgent","enabled":true,"scope":"global"},
    {"id":"plugin:global:pdf","name":"pdf","prompt":"pdf","content":"pdf","filePath":"/plugins/p/commands/pdf.md","source":"plugin","enabled":true,"scope":"global","pluginName":"p","pluginMarketplace":"zcode-plugins-official","pluginEnabled":true}
  ],
  "userCommands": [],
  "pluginCommands": [],
  "capability": {"userScopeAvailable": true}
}`

const capabilityMCPFixture = `{
  "servers": [
    {"source":"zcodeagentmcp","scope":"user","name":"zeta","config":{"command":"npx","args":["a"]},"enabled":false,"file":{"format":"json","filePath":"/home/u/.zcode/config.json"}},
    {"source":"zcodeagentmcp","scope":"workspace","name":"alpha","projectPath":"C:/ws","config":{"url":"https://example.test/mcp"}}
  ]
}`

const capabilityMCPStatusFixture = `{
  "statuses": {"zeta": {"status":"error","transport":"stdio","toolCount":0,"updatedAt":"2026-12-11T00:00:00Z","error":"boom","failureKind":"connection_failed"}}
}`

func capabilityTargetFixture() contracts.CapabilityTarget {
	return contracts.CapabilityTarget{WorkspacePath: "C:/ws", WorkspaceIdentity: "ws-1"}
}

func TestSkillsClientArgsAndDecode(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"skills.list":         json.RawMessage(capabilitySkillsFixture),
		"skills.setEnabled":   json.RawMessage(`null`),
		"skills.copyToCommon": json.RawMessage(`{"newPath":"/home/u/.zcode/skills/pdf"}`),
	}}
	client, err := NewSkillsClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.List(context.Background(), capabilityTargetFixture())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Skills) != 2 || len(result.Diagnostics) != 1 || result.Skills[1].Scope != "plugin" {
		t.Fatalf("技能解码错误: %+v", result)
	}
	args := conn.calls[0].args[0].(map[string]any)
	if args["provider"] != "glm" || args["workspacePath"] != "C:/ws" || args["workspaceIdentity"] != "ws-1" {
		t.Fatalf("技能列表参数错误: %#v", args)
	}
	if err := client.SetEnabled(context.Background(), capabilityTargetFixture(), contracts.SkillEnabledChange{SkillID: "skill:pdf", Scope: "user", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	setArgs := conn.calls[1].args[0].(map[string]any)
	if setArgs["skillId"] != "skill:pdf" || setArgs["enabled"] != false || setArgs["scope"] != "user" || setArgs["provider"] != "glm" {
		t.Fatalf("技能启停参数错误: %#v", setArgs)
	}
	newPath, err := client.CopyToCommon(context.Background(), capabilityTargetFixture(), "skill:pdf")
	if err != nil || newPath != "/home/u/.zcode/skills/pdf" {
		t.Fatalf("复制到通用目录错误: %q %v", newPath, err)
	}
}

func TestSubagentsClientArgsAndModelSelectionShape(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"subagents.list": json.RawMessage(capabilitySubagentsFixture),
	}}
	client, err := NewSubagentsClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.List(context.Background(), capabilityTargetFixture(), "allRuntimeScopes")
	if err != nil {
		t.Fatal(err)
	}
	selection := result.Agents[0].ModelSelection
	if selection == nil || selection.ProviderID != "glm" || selection.ModelID != "glm-4.6" || selection.ReasoningLevel != "high" {
		t.Fatalf("模型选项解码错误: %+v", selection)
	}
	args := conn.calls[0].args[0].(map[string]any)
	if args["mode"] != "allRuntimeScopes" || args["provider"] != "glm" {
		t.Fatalf("子代理列表参数错误: %#v", args)
	}
	scope, _ := contracts.ParseModelSelectionInput("glm/glm-4.6$medium")
	config := contracts.SubagentConfig{Name: "helper", Description: "d", SystemPrompt: "p", ModelSelection: scope}
	raw, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	options, ok := wire["modelSelection"].(map[string]any)["options"].(map[string]any)
	if !ok || options["reasoningLevel"] != "medium" {
		t.Fatalf("模型选择序列化形状错误: %s", raw)
	}
}

func TestCommandsSettingsClientArgsAndDecode(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"commands.list":             json.RawMessage(capabilityCommandsFixture),
		"commands.writeCommandFile": json.RawMessage(`{"command":{"id":"user:global:new","name":"new","prompt":"p","content":"p","filePath":"/new.md","source":"user","enabled":true,"scope":"global"}}`),
	}}
	client, err := NewCommandsSettingsClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.List(context.Background(), capabilityTargetFixture())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Commands) != 2 || result.Commands[1].PluginName != "p" {
		t.Fatalf("命令解码错误: %+v", result)
	}
	if args := conn.calls[0].args[0].(map[string]any); args["agentSource"] != "zcodeAgent" {
		t.Fatalf("命令列表缺少 agentSource: %#v", args)
	}
	command, err := client.Create(context.Background(), capabilityTargetFixture(), "project", contracts.CommandConfig{Name: "new", Prompt: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if command.ID != "user:global:new" {
		t.Fatalf("命令创建解码错误: %+v", command)
	}
	writeArgs := conn.calls[1].args[0].(map[string]any)
	if writeArgs["storageLevel"] != "project" || writeArgs["agentSource"] != "zcodeAgent" || writeArgs["workspacePath"] != "C:/ws" {
		t.Fatalf("命令创建参数错误: %#v", writeArgs)
	}
}

func TestMCPSettingsClientLoadStatusSave(t *testing.T) {
	enabled := true
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"mcp-sync.loadMcpFromUserDirectory":       json.RawMessage(capabilityMCPFixture),
		"mcp-sync.listWorkspaceMcpServerStatuses": json.RawMessage(capabilityMCPStatusFixture),
		"mcp-sync.saveMcpToUserDirectory":         json.RawMessage(`null`),
	}}
	client, err := NewMCPSettingsClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	list, err := client.Load(context.Background(), capabilityTargetFixture())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Servers) != 2 {
		t.Fatalf("MCP 列表解码错误: %+v", list)
	}
	statuses, err := client.Statuses(context.Background(), capabilityTargetFixture())
	if err != nil {
		t.Fatal(err)
	}
	if statuses["zeta"].FailureKind != "connection_failed" {
		t.Fatalf("MCP 状态解码错误: %+v", statuses)
	}
	statusArgs := conn.calls[1].args[0].(map[string]any)
	if statusArgs["mode"] != "status" || statusArgs["workspacePath"] != "C:/ws" || statusArgs["workspaceIdentity"] != "ws-1" {
		t.Fatalf("MCP 状态参数错误: %#v", statusArgs)
	}
	if err := client.Save(context.Background(), contracts.MCPSaveRequest{
		Action: "upsert", Name: "alpha", Config: map[string]any{"url": "https://x"}, Enabled: &enabled, ProjectPath: "C:/ws",
	}); err != nil {
		t.Fatal(err)
	}
	saveArgs := conn.calls[2].args[0].(map[string]any)
	if saveArgs["action"] != "upsert" || saveArgs["source"] != "zcodeagentmcp" || saveArgs["enabled"] != true || saveArgs["projectPath"] != "C:/ws" {
		t.Fatalf("MCP 保存参数错误: %#v", saveArgs)
	}
}

func TestCapabilityAllowlistChannels(t *testing.T) {
	allowlist := DefaultAllowlist()
	for _, channel := range []string{ChannelSkills, ChannelSubagents, ChannelCommands, ChannelMcpSync} {
		if !allowlist.Allows(channel) {
			t.Fatalf("默认 allowlist 缺少 %s", channel)
		}
	}
}
