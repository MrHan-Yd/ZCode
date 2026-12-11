package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) mcpFormView(c *ui.Context, p theme.Palette, snapshot app.MCPSettingsSnapshot) {
	s := &v.state.settings.mcp
	f := &s.form
	disabled := snapshot.Busy != ""
	v.capabilityDialog(c, p, func() {
		title := v.settingsText("新增 MCP Server", "New MCP server")
		if f.editingID != "" {
			title = v.settingsText("编辑 MCP Server", "Edit MCP server")
		}
		v.settingsLabel(c, p, title, tokens.UIFontBase)
		controls.TextInput(c, &f.name, controls.InputOptions{Label: "名称", Palette: &p})
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			for _, scope := range []struct{ id, zh, en string }{{"user", "用户级", "User"}, {"workspace", "工作区级", "Workspace"}} {
				label := v.settingsText(scope.zh, scope.en)
				if f.scope == scope.id {
					label = "· " + label
				}
				if v.settingsButton(c, p, label, "", false) {
					f.scope = scope.id
				}
			}
		})
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			for _, transport := range []struct{ id, zh, en string }{{"stdio", "stdio", "stdio"}, {"http", "http", "http"}, {"sse", "sse", "sse"}} {
				label := v.settingsText(transport.zh, transport.en)
				if f.transport == transport.id {
					label = "· " + label
				}
				if v.settingsButton(c, p, label, "", false) {
					f.transport = transport.id
				}
			}
		})
		if f.transport == "stdio" {
			controls.TextInput(c, &f.command, controls.InputOptions{Label: "Command", Placeholder: "npx", Palette: &p})
			controls.TextArea(c, f.args, controls.InputOptions{Label: "Args（一行一个）", MinLines: 3, MaxLines: 8, Palette: &p})
			controls.TextArea(c, f.env, controls.InputOptions{Label: "Env（KEY=VALUE）", MinLines: 2, MaxLines: 8, Palette: &p})
		} else {
			controls.TextInput(c, &f.url, controls.InputOptions{Label: "URL", Placeholder: "https://…/mcp", Palette: &p})
			controls.TextArea(c, f.headers, controls.InputOptions{Label: "Headers（KEY=VALUE）", MinLines: 2, MaxLines: 8, Palette: &p})
		}
		controls.TextInput(c, &f.timeout, controls.InputOptions{Label: "超时（毫秒，可空）", Palette: &p})
		label := v.settingsText("已启用", "Enabled")
		if !f.enabled {
			label = v.settingsText("已停用", "Disabled")
		}
		if v.settingsButton(c, p, label, "", false) {
			f.enabled = !f.enabled
		}
		if f.error != "" {
			v.capabilityErrors(c, p, f.error)
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("保存", "Save"), "", disabled) {
				v.submitMCPForm()
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				f.reset()
			}
		})
	})
}

func (v *View) submitMCPForm() {
	s := &v.state.settings.mcp
	f := &s.form
	timeout, err := capabilityParseInt(f.timeout, "超时")
	if err != nil {
		f.error = err.Error()
		return
	}
	patch := map[string]any{"type": f.transport}
	if f.transport == "stdio" {
		patch["command"] = strings.TrimSpace(f.command)
		patch["args"] = contracts.ParseMCPLines(f.args.String())
		patch["env"] = contracts.ParseMCPKeyValues(f.env.String())
		patch["url"] = nil
		patch["headers"] = nil
	} else {
		patch["url"] = strings.TrimSpace(f.url)
		patch["headers"] = contracts.ParseMCPKeyValues(f.headers.String())
		patch["command"] = nil
		patch["args"] = nil
		patch["env"] = nil
	}
	if timeout != nil {
		patch["timeoutMs"] = *timeout
	} else {
		patch["timeoutMs"] = nil
	}
	config := contracts.MergeMCPConfig(f.baseConfig, patch)
	server := contracts.MCPServerView{
		ID:          f.editingID,
		Scope:       f.scope,
		ProjectPath: f.projectPath,
		Location:    f.location,
	}
	if server.Scope == "workspace" && server.ProjectPath == "" {
		scope, ok := v.activePaneScope()
		if !ok {
			f.error = v.settingsText("工作区级 MCP 需要打开工作区。", "Workspace MCP requires an open workspace.")
			return
		}
		server.ProjectPath = scope.WorkspacePath
	}
	request := contracts.MCPSaveRequest{Action: "upsert", Name: f.name, Config: config}
	if err := request.Validate(); err != nil {
		f.error = err.Error()
		return
	}
	v.deps.MCPSettings.Upsert(server, f.name, config, f.enabled)
	f.reset()
}
