package contracts

import "testing"

func TestCapabilityTargetIdentity(t *testing.T) {
	target := CapabilityTarget{WorkspacePath: "/ws", WorkspaceIdentity: "remote-1", UserScope: true}
	if target.Key() != "user|remote-1" {
		t.Fatalf("UI 身份错误: %q", target.Key())
	}
	if target.MentionKey() != "remote-1" {
		t.Fatalf("mention key 必须使用 workspace identity: %q", target.MentionKey())
	}
	local := CapabilityTarget{WorkspacePath: "/ws"}
	if local.MentionKey() != "/ws" {
		t.Fatalf("无 identity 时应回退路径: %q", local.MentionKey())
	}
	if err := (CapabilityTarget{UserScope: false}).Validate(); err == nil {
		t.Fatal("工作区级空路径未拒绝")
	}
}

func TestSkillViewValidationAndFiltering(t *testing.T) {
	valid := SkillView{ID: "skill:1", Name: "pdf", Path: "/tmp/pdf/SKILL.md", Scope: "user", Enabled: true}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法技能被拒绝: %v", err)
	}
	for _, bad := range []SkillView{
		{Name: "x", Path: "/p", Scope: "user"},
		{ID: "x", Path: "/p", Scope: "unknown"},
		{ID: "x", Name: "x", Scope: "user"},
	} {
		if err := bad.Validate(); err == nil {
			t.Fatalf("非法技能未被拒绝: %+v", bad)
		}
	}
	if err := (SkillDiagnostic{Code: "c", Message: "m", Severity: "fatal"}).Validate(); err == nil {
		t.Fatal("未知诊断级别未被拒绝")
	}
	skills := []SkillView{
		{ID: "b", Name: "beta", Path: "/b", Scope: "plugin"},
		{ID: "a", Name: "alpha", Path: "/a", Scope: "workspace"},
		{ID: "c", Name: "gamma", Path: "/c", Scope: "user"},
	}
	SortSkills(skills)
	if skills[0].ID != "a" || skills[1].ID != "c" || skills[2].ID != "b" {
		t.Fatalf("技能排序错误: %+v", skills)
	}
	if got := FilterSkills(skills, "gam", ""); len(got) != 1 || got[0].ID != "c" {
		t.Fatalf("技能搜索错误: %+v", got)
	}
	if got := FilterSkills(skills, "", "plugin"); len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("技能 scope 过滤错误: %+v", got)
	}
}

func TestParseModelSelectionInput(t *testing.T) {
	selection, err := ParseModelSelectionInput("glm/glm-4.6$high")
	if err != nil {
		t.Fatal(err)
	}
	if selection.ProviderID != "glm" || selection.ModelID != "glm-4.6" || selection.ReasoningLevel != "high" {
		t.Fatalf("模型解析错误: %+v", selection)
	}
	if selection.Format() != "glm/glm-4.6$high" {
		t.Fatalf("模型格式化错误: %s", selection.Format())
	}
	if nilSelection, err := ParseModelSelectionInput("  "); err != nil || nilSelection != nil {
		t.Fatalf("空模型应返回 nil: %+v %v", nilSelection, err)
	}
	for _, raw := range []string{"glm", "/model", "glm/"} {
		if _, err := ParseModelSelectionInput(raw); err == nil {
			t.Fatalf("非法模型未拒绝: %q", raw)
		}
	}
}

func TestSubagentProjectionAndCapabilities(t *testing.T) {
	result := SubagentsListResult{
		Agents: []AgentView{
			{ID: "built-in:user:general-purpose", Name: "general-purpose", Path: "/b", Scope: "built-in", Source: "built-in"},
			{ID: "user:user:helper", Name: "helper", Path: "/h", Scope: "user", Source: "user"},
			{ID: "user:workspace:helper", Name: "helper-ws", Path: "/hw", Scope: "workspace", Source: "user"},
			{ID: "plugin:runtime", Name: "plugin-alias", Path: "/pa", Scope: "user", Source: "plugin"},
		},
		PluginAgents: []AgentView{
			{ID: "plugin:plugin:x:reviewer", Name: "plug:reviewer", Path: "/pr", Scope: "user", Source: "plugin"},
		},
	}
	if err := result.Validate(); err != nil {
		t.Fatal(err)
	}
	projected := ProjectSubagents(result)
	if len(projected) != 4 {
		t.Fatalf("插件运行时别名未剪掉: %+v", projected)
	}
	userTab := FilterSubagents(projected, "", "user", "")
	workspaceTab := FilterSubagents(projected, "", "workspace", "")
	if len(userTab) != 3 || len(workspaceTab) != 1 {
		t.Fatalf("分段过滤错误 user=%+v workspace=%+v", userTab, workspaceTab)
	}
	if !projected[1].CanToggle() || projected[1].CanEdit() != true {
		t.Fatal("用户 agent 应可启停/编辑")
	}
	if projected[2].CanToggle() {
		t.Fatal("workspace agent 不应可启停")
	}
	if projected[0].CanEdit() || projected[3].CanEdit() {
		t.Fatal("内置/插件 agent 必须只读")
	}
}

func TestSubagentConfigValidation(t *testing.T) {
	selection, _ := ParseModelSelectionInput("glm/glm-4.6")
	config := SubagentConfig{Name: "helper", Description: "d", SystemPrompt: "p", ModelSelection: selection}
	if err := config.Validate(); err != nil {
		t.Fatalf("合法子代理配置被拒绝: %v", err)
	}
	config.PermissionMode = "yolo"
	if err := config.Validate(); err == nil {
		t.Fatal("未知权限模式未拒绝")
	}
	if _, err := SubagentWriteScope("plugin"); err == nil {
		t.Fatal("插件 scope 写入未被拒绝")
	}
}

func TestCommandsFilteringAndValidation(t *testing.T) {
	commands := []CommandView{
		{ID: "u:global:a", Name: "alpha", FilePath: "/a", Source: "user", Scope: "global", Enabled: true},
		{ID: "u:project:b", Name: "beta", FilePath: "/b", Source: "user", Scope: "project", Enabled: true},
		{ID: "p:global:c", Name: "gamma", FilePath: "/c", Source: "plugin", Scope: "global", Enabled: true},
	}
	result := CommandsListResult{Commands: commands, UserCommands: commands[:2], PluginCommands: commands[2:]}
	if err := result.Validate(); err != nil {
		t.Fatal(err)
	}
	SortCommands(commands)
	if commands[0].Source != "user" || commands[2].Source != "plugin" {
		t.Fatalf("命令排序错误: %+v", commands)
	}
	if got := FilterCommands(commands, "", "workspace", ""); len(got) != 1 || got[0].Scope != "project" {
		t.Fatalf("工作区分段过滤错误: %+v", got)
	}
	if got := FilterCommands(commands, "gam", "user", ""); len(got) != 1 || got[0].Source != "plugin" {
		t.Fatalf("用户分段应包含只读插件命令: %+v", got)
	}
	if got := FilterCommands(commands, "gam", "workspace", ""); len(got) != 0 {
		t.Fatalf("工作区分段不应包含用户级插件命令: %+v", got)
	}
	if _, err := NormalizeCommandStorage("workspace"); err == nil {
		t.Fatal("非法存储级别未拒绝")
	}
	if err := (CommandConfig{Name: "bad/name", Prompt: "p"}).Validate(); err == nil {
		t.Fatal("带路径分隔符的命令名未拒绝")
	}
}

func TestMCPRecordsStatusesAndConfig(t *testing.T) {
	enabled := false
	result := MCPListResult{Servers: []MCPServerRecord{
		{Source: "zcodeagentmcp", Scope: "user", Name: "zeta", Config: map[string]any{"command": "npx", "args": []any{"a"}}, Enabled: &enabled},
		{Source: "zcodeagentmcp", Scope: "workspace", Name: "alpha", ProjectPath: "/ws", Config: map[string]any{"url": "https://example.test/mcp"}},
	}}
	if err := result.Validate(); err != nil {
		t.Fatal(err)
	}
	statuses := map[string]MCPStatusSnapshot{
		"zeta": {Status: "error", Transport: "stdio", FailureKind: "connection_failed", Error: "boom"},
	}
	servers := BuildMCPServers(result, statuses)
	if len(servers) != 2 || servers[0].Name != "zeta" || servers[1].Name != "alpha" {
		t.Fatalf("MCP 排序/投影错误: %+v", servers)
	}
	if servers[0].Enabled || !servers[1].Enabled {
		t.Fatalf("enabled 缺省/显式语义错误: %+v", servers)
	}
	if servers[0].Status.Status != "error" || servers[1].Status.Status != "unknown" {
		t.Fatalf("状态匹配错误: %+v", servers)
	}
	if got := FilterMCPServers(servers, "alp", "", ""); len(got) != 1 || got[0].Name != "alpha" {
		t.Fatalf("MCP 搜索错误: %+v", got)
	}
	if MCPTransport(result.Servers[0].Config) != "stdio" || MCPTransport(result.Servers[1].Config) != "http" {
		t.Fatal("MCP 传输推断错误")
	}
	merged := MergeMCPConfig(map[string]any{"command": "npx", "apiKey": "keep"}, map[string]any{"command": "uvx", "url": nil})
	if merged["command"] != "uvx" || merged["apiKey"] != "keep" {
		t.Fatalf("MCP 合并未保留未知字段: %+v", merged)
	}
	if err := (MCPServerRecord{Source: "bad", Scope: "user", Name: "n", Config: map[string]any{}}).Validate(); err == nil {
		t.Fatal("未知 MCP source 未拒绝")
	}
	if err := (MCPServerRecord{Source: "mcp", Scope: "user", Name: " ", Config: map[string]any{}}).Validate(); err == nil {
		t.Fatal("空 MCP 名称未拒绝")
	}
}

func TestMCPFormParsing(t *testing.T) {
	if values := ParseMCPLines("a\n\n b \n"); len(values) != 2 || values[1] != "b" {
		t.Fatalf("列表解析错误: %+v", values)
	}
	env := ParseMCPKeyValues("A=1\nB = two\nbroken\n=empty")
	if env["A"] != "1" || env["B"] != "two" || len(env) != 2 {
		t.Fatalf("键值解析错误: %+v", env)
	}
	if got := FormatMCPKeyValues(map[string]any{"B": "2", "A": "1", "skip": 3}); got != "A=1\nB=2" {
		t.Fatalf("键值格式化错误: %q", got)
	}
	if got := StringListValue([]any{"x", 2, "y"}); len(got) != 2 || got[0] != "x" || got[1] != "y" {
		t.Fatalf("字符串列表转换错误: %+v", got)
	}
	if err := ValidateMCPSaveAction("upsert"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMCPSaveAction("remove"); err == nil {
		t.Fatal("未知 MCP 动作未拒绝")
	}
}
