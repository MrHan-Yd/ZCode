package workbench

import (
	"testing"
)

func TestSkillsSettingsListToggleAndDelete(t *testing.T) {
	c := newCapabilityUITest(t, "skill")
	defer c.close()
	waitCapability(t, c.tester, func() bool { return c.skills.Snapshot().Loaded })
	for _, text := range []string{"Skills", "pdf", "plug", "ws-skill", "PDF helpers", "插件", "工作区", "用户"} {
		if !c.tester.HasText(text) {
			t.Fatalf("Skills 列表缺少 %q", text)
		}
	}
	if err := c.tester.Click("启停技能 pdf"); err != nil {
		t.Fatal(err)
	}
	waitCapability(t, c.tester, func() bool {
		c.skillsAPI.mu.Lock()
		defer c.skillsAPI.mu.Unlock()
		return len(c.skillsAPI.enabled) == 1
	})
	if err := c.tester.Click("查看技能 pdf"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	for _, text := range []string{"正文", "body", "路径：/u/.zcode/skills/pdf/SKILL.md", "移出通用目录"} {
		if !c.tester.HasText(text) {
			t.Fatalf("Skills 详情缺少 %q", text)
		}
	}
	if err := c.tester.Click("返回列表"); err != nil {
		t.Fatal(err)
	}
	if err := c.tester.Click("删除技能 pdf"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if !c.tester.HasText("确定删除 pdf？") {
		t.Fatal("删除确认未展示")
	}
	if err := c.tester.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	waitCapability(t, c.tester, func() bool {
		c.skillsAPI.mu.Lock()
		defer c.skillsAPI.mu.Unlock()
		return len(c.skillsAPI.deleted) == 1
	})
}

func TestSubagentsSettingsCreateToggleAndReadOnly(t *testing.T) {
	c := newCapabilityUITest(t, "subagents")
	defer c.close()
	waitCapability(t, c.tester, func() bool { return c.subagents.Snapshot().Loaded })
	for _, text := range []string{"子代理", "helper", "general-purpose", "内置", "用户"} {
		if !c.tester.HasText(text) {
			t.Fatalf("子代理列表缺少 %q", text)
		}
	}
	if _, ok := c.tester.Find("编辑子代理 general-purpose"); ok {
		t.Fatal("内置子代理不应有编辑入口")
	}
	if err := c.tester.Click("新建子代理"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if !c.tester.HasText("系统提示") {
		t.Fatal("创建表单未展示系统提示")
	}
	form := &c.view.state.settings.subagents.form
	form.name = "writer"
	form.description = "writes docs"
	form.systemPrompt.Set("You write docs.")
	if err := c.tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	waitCapability(t, c.tester, func() bool {
		c.agentsAPI.mu.Lock()
		defer c.agentsAPI.mu.Unlock()
		return len(c.agentsAPI.created) == 1
	})
	c.agentsAPI.mu.Lock()
	created := c.agentsAPI.created[0]
	c.agentsAPI.mu.Unlock()
	if created.Name != "writer" || created.SystemPrompt != "You write docs." {
		t.Fatalf("创建配置错误: %+v", created)
	}
	if err := c.tester.Click("启停子代理 helper"); err != nil {
		t.Fatal(err)
	}
	waitCapability(t, c.tester, func() bool {
		c.agentsAPI.mu.Lock()
		defer c.agentsAPI.mu.Unlock()
		return len(c.agentsAPI.enabled) == 1
	})
	if err := c.tester.Click("查看子代理 helper"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if !c.tester.HasText("模型：glm/glm-4.6") || !c.tester.HasText("系统提示") {
		t.Fatalf("子代理详情缺少模型或系统提示: %v", c.tester.Texts())
	}
}

func TestCommandsSettingsCreateAndDelete(t *testing.T) {
	c := newCapabilityUITest(t, "commands")
	defer c.close()
	waitCapability(t, c.tester, func() bool { return c.commands.Snapshot().Loaded })
	for _, text := range []string{"命令", "/review", "/pdf", "插件", "用户"} {
		if !c.tester.HasText(text) {
			t.Fatalf("命令列表缺少 %q", text)
		}
	}
	if err := c.tester.Click("新建命令"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	form := &c.view.state.settings.commands.form
	form.name = "summarize"
	form.prompt.Set("Summarize the change.")
	if err := c.tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	waitCapability(t, c.tester, func() bool {
		c.commandsAPI.mu.Lock()
		defer c.commandsAPI.mu.Unlock()
		return len(c.commandsAPI.created) == 1
	})
	c.commandsAPI.mu.Lock()
	created := c.commandsAPI.created[0]
	c.commandsAPI.mu.Unlock()
	if created.Name != "summarize" || created.Prompt != "Summarize the change." {
		t.Fatalf("命令创建配置错误: %+v", created)
	}
	if err := c.tester.Click("删除命令 review"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if !c.tester.HasText("确定删除 /review？") {
		t.Fatal("命令删除确认未展示")
	}
	if err := c.tester.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	waitCapability(t, c.tester, func() bool {
		c.commandsAPI.mu.Lock()
		defer c.commandsAPI.mu.Unlock()
		return len(c.commandsAPI.deleted) == 1
	})
}

func TestMCPSettingsStatusToggleAndDelete(t *testing.T) {
	c := newCapabilityUITest(t, "mcp")
	defer c.close()
	waitCapability(t, c.tester, func() bool {
		snapshot := c.mcp.Snapshot()
		return snapshot.Loaded && len(snapshot.Servers) == 1 && snapshot.Servers[0].Status.Status == "connected"
	})
	for _, text := range []string{"MCP", "zeta", "已连接", "2 tools", "用户"} {
		if !c.tester.HasText(text) {
			t.Fatalf("MCP 列表缺少 %q", text)
		}
	}
	if err := c.tester.Click("启停 MCP zeta"); err != nil {
		t.Fatal(err)
	}
	waitCapability(t, c.tester, func() bool {
		c.mcpAPI.mu.Lock()
		defer c.mcpAPI.mu.Unlock()
		return len(c.mcpAPI.saved) == 1
	})
	c.mcpAPI.mu.Lock()
	if c.mcpAPI.saved[0].Action != "set-enabled" {
		c.mcpAPI.mu.Unlock()
		t.Fatalf("启停动作错误: %+v", c.mcpAPI.saved[0])
	}
	c.mcpAPI.mu.Unlock()
	if err := c.tester.Click("编辑 MCP zeta"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if !c.tester.HasText("Command") || !c.tester.HasText("Args（一行一个）") {
		t.Fatal("MCP 编辑表单缺少字段")
	}
	if err := c.tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	waitCapability(t, c.tester, func() bool {
		c.mcpAPI.mu.Lock()
		defer c.mcpAPI.mu.Unlock()
		return len(c.mcpAPI.saved) == 2
	})
	if err := c.tester.Click("删除 MCP zeta"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if !c.tester.HasText("确定删除 zeta？") {
		t.Fatal("MCP 删除确认未展示")
	}
	if err := c.tester.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	waitCapability(t, c.tester, func() bool {
		c.mcpAPI.mu.Lock()
		defer c.mcpAPI.mu.Unlock()
		return len(c.mcpAPI.saved) == 3
	})
	c.mcpAPI.mu.Lock()
	last := c.mcpAPI.saved[2]
	c.mcpAPI.mu.Unlock()
	if last.Action != "delete" {
		t.Fatalf("MCP 删除动作错误: %+v", last)
	}
}
