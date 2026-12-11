package workbench

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// mcpUIState 是 ND35 MCP 分区的局部状态。
type mcpUIState struct {
	scope     string
	query     string
	detailID  string
	deleteID  string
	targetKey string
	form      mcpFormState
}

type mcpFormState struct {
	open        bool
	editingID   string
	scope       string
	projectPath string
	enabled     bool
	name        string
	transport   string
	command     string
	args        *ui.TextBuffer
	url         string
	env         *ui.TextBuffer
	headers     *ui.TextBuffer
	timeout     string
	baseConfig  map[string]any
	location    *contracts.SettingsDirectoryLocation
	error       string
}

func newMCPUIState() mcpUIState { return mcpUIState{scope: "all"} }

func (s *mcpUIState) reset() { *s = newMCPUIState() }

func (f *mcpFormState) reset() { *f = mcpFormState{} }

func (f *mcpFormState) openFor(server *contracts.MCPServerView) {
	f.reset()
	f.open = true
	f.scope = "user"
	f.transport = "stdio"
	f.enabled = true
	f.args = ui.NewTextBuffer("")
	f.env = ui.NewTextBuffer("")
	f.headers = ui.NewTextBuffer("")
	if server == nil {
		f.baseConfig = map[string]any{}
		return
	}
	f.editingID = server.ID
	f.scope = server.Scope
	f.projectPath = server.ProjectPath
	f.enabled = server.Enabled
	f.name = server.Name
	f.location = server.Location
	f.baseConfig = server.Config
	f.transport = contracts.MCPTransport(server.Config)
	f.command = mcpString(server.Config["command"])
	f.url = mcpString(server.Config["url"])
	f.args.Set(strings.Join(contracts.StringListValue(server.Config["args"]), "\n"))
	f.env.Set(contracts.FormatMCPKeyValues(mcpMap(server.Config["env"])))
	f.headers.Set(contracts.FormatMCPKeyValues(mcpMap(server.Config["headers"])))
	f.timeout = mcpString(server.Config["timeoutMs"])
}

func mcpString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case json.Number:
		return typed.String()
	default:
		return ""
	}
}

func mcpMap(value any) map[string]any {
	if typed, ok := value.(map[string]any); ok {
		return typed
	}
	return nil
}

func (v *View) mcpSettings(c *ui.Context, p theme.Palette) {
	if v.deps.MCPSettings == nil {
		v.settingsLabel(c, p, v.settingsText("MCP 服务不可用。", "MCP service is unavailable."), tokens.UIFontBase)
		return
	}
	s := &v.state.settings.mcp
	target, ok := v.capabilityTarget(false)
	if !ok {
		target, _ = v.capabilityTarget(true)
	}
	if s.targetKey != target.Key() {
		s.reset()
		s.targetKey = target.Key()
	}
	v.deps.MCPSettings.EnsureLoaded(target)
	snapshot := v.deps.MCPSettings.Snapshot()
	busy := snapshot.Busy != "" || snapshot.Loading
	v.capabilitySectionHeader(c, p,
		v.settingsText("MCP", "MCP"),
		v.settingsText("配置 MCP server 并查看运行状态。", "Configure MCP servers and inspect runtime status."),
		busy, v.deps.MCPSettings.Refresh,
		func() {
			if v.settingsButton(c, p, v.settingsText("刷新状态", "Refresh status"), "", snapshot.Refreshing) {
				v.deps.MCPSettings.RefreshStatuses()
			}
			if v.settingsButton(c, p, v.settingsText("新增 Server", "New server"), "", busy) {
				s.form.openFor(nil)
			}
		})
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		for _, scope := range []struct{ id, zh, en string }{{"all", "全部", "All"}, {"user", "用户", "User"}, {"workspace", "工作区", "Workspace"}} {
			label := v.settingsText(scope.zh, scope.en)
			if s.scope == scope.id {
				label = "· " + label
			}
			if v.settingsButton(c, p, label, "", false) {
				s.scope = scope.id
			}
		}
	})
	controls.TextInput(c, &s.query, controls.InputOptions{
		Label:       v.settingsText("搜索 MCP", "Search MCP"),
		Placeholder: v.settingsText("名称、来源或项目", "Name, source or project"),
		Palette:     &p,
	})
	v.capabilityErrors(c, p, snapshot.Error, snapshot.OperationError, snapshot.StatusError)
	v.capabilityNotice(c, p, snapshot.Notice)
	if snapshot.Refreshing {
		v.settingsLabel(c, p, v.settingsText("正在刷新状态…", "Refreshing status…"), tokens.UIFontSM)
	}
	if s.form.open {
		v.mcpFormView(c, p, snapshot)
	}
	if s.deleteID != "" {
		v.mcpDeleteDialog(c, p, snapshot)
	}
	if s.detailID != "" {
		for _, server := range snapshot.Servers {
			if server.ID == s.detailID {
				v.mcpDetailView(c, p, snapshot, server)
				return
			}
		}
		s.detailID = ""
	}
	v.mcpListView(c, p, snapshot)
}

func (v *View) mcpListView(c *ui.Context, p theme.Palette, snapshot app.MCPSettingsSnapshot) {
	s := &v.state.settings.mcp
	servers := contracts.FilterMCPServers(snapshot.Servers, s.query, s.scope, "")
	if len(servers) == 0 {
		v.settingsLabel(c, p, v.settingsText("没有匹配的 MCP server。", "No matching MCP servers."), tokens.UIFontSM)
		return
	}
	for _, server := range servers {
		v.mcpRow(c, p, snapshot, server)
	}
}

func (v *View) mcpRow(c *ui.Context, p theme.Palette, snapshot app.MCPSettingsSnapshot, server contracts.MCPServerView) {
	busy := snapshot.Busy != ""
	v.capabilityCard(c, p, func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsNamedButton(c, p, server.Name, "查看 MCP "+server.Name, false) {
				v.state.settings.mcp.detailID = server.ID
			}
			v.settingsLabel(c, p, contracts.MCPSourceLabel(server.Source), tokens.UIFontXS)
			status := capabilityStatusLabel(server.Status.Status)
			if server.Status.ToolCount > 0 {
				status += " · " + strconv.Itoa(server.Status.ToolCount) + " tools"
			}
			v.settingsLabel(c, p, status, tokens.UIFontXS)
			ui.Column(c).Fill()
			label := v.settingsText("停用", "Disable")
			if !server.Enabled {
				label = v.settingsText("启用", "Enable")
			}
			if v.settingsNamedButton(c, p, label, "启停 MCP "+server.Name, busy) {
				v.deps.MCPSettings.SetEnabled(server, !server.Enabled)
			}
			if v.settingsNamedButton(c, p, v.settingsText("编辑", "Edit"), "编辑 MCP "+server.Name, busy) {
				v.state.settings.mcp.form.openFor(&server)
			}
			if v.settingsNamedButton(c, p, v.settingsText("删除", "Delete"), "删除 MCP "+server.Name, busy) {
				v.state.settings.mcp.deleteID = server.ID
			}
		})
		meta := contracts.MCPScopeLabel(server.Scope)
		if server.ProjectPath != "" {
			meta += " · " + server.ProjectPath
		}
		v.settingsLabel(c, p, meta, tokens.UIFontXS)
		if server.Status.Error != "" {
			v.settingsLabel(c, p, v.settingsText("错误：", "Error: ")+server.Status.Error, tokens.UIFontXS)
		}
	})
}

func (v *View) mcpDetailView(c *ui.Context, p theme.Palette, snapshot app.MCPSettingsSnapshot, server contracts.MCPServerView) {
	s := &v.state.settings.mcp
	if v.settingsButton(c, p, v.settingsText("返回列表", "Back to list"), "", false) {
		s.detailID = ""
		return
	}
	v.capabilityCard(c, p, func() {
		v.settingsLabel(c, p, server.Name, tokens.UIFontBase)
		v.settingsLabel(c, p, contracts.MCPSourceLabel(server.Source)+" · "+contracts.MCPScopeLabel(server.Scope)+" · "+contracts.MCPTransport(server.Config), tokens.UIFontSM)
		status := capabilityStatusLabel(server.Status.Status)
		if server.Status.Transport != "" {
			status += " · " + server.Status.Transport
		}
		v.settingsLabel(c, p, status, tokens.UIFontSM)
		if server.Status.UpdatedAt != "" {
			v.settingsLabel(c, p, v.settingsText("状态更新时间：", "Status updated: ")+server.Status.UpdatedAt, tokens.UIFontXS)
		}
		if server.Status.FailureKind != "" {
			v.settingsLabel(c, p, v.settingsText("失败类型：", "Failure kind: ")+server.Status.FailureKind, tokens.UIFontXS)
		}
		if server.Status.Error != "" {
			v.settingsLabel(c, p, server.Status.Error, tokens.UIFontXS)
		}
		if server.Status.Authorization != nil {
			v.settingsLabel(c, p, v.settingsText("授权进行中：", "Authorization pending: ")+server.Status.Authorization.AuthorizationURL, tokens.UIFontXS)
		}
		if server.ProjectPath != "" {
			v.settingsLabel(c, p, v.settingsText("项目：", "Project: ")+server.ProjectPath, tokens.UIFontXS)
		}
		if server.Location != nil {
			v.settingsLabel(c, p, v.settingsText("位置：", "Location: ")+server.Location.DirectoryPath, tokens.UIFontXS)
		}
		if server.File != nil {
			v.settingsLabel(c, p, v.settingsText("文件：", "File: ")+server.File.FilePath, tokens.UIFontXS)
		}
		busy := snapshot.Busy != ""
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			label := v.settingsText("停用", "Disable")
			if !server.Enabled {
				label = v.settingsText("启用", "Enable")
			}
			if v.settingsNamedButton(c, p, label, "启停 MCP "+server.Name, busy) {
				v.deps.MCPSettings.SetEnabled(server, !server.Enabled)
			}
			if v.settingsNamedButton(c, p, v.settingsText("编辑", "Edit"), "编辑 MCP "+server.Name, busy) {
				s.form.openFor(&server)
			}
			if v.settingsNamedButton(c, p, v.settingsText("删除", "Delete"), "删除 MCP "+server.Name, busy) {
				s.deleteID = server.ID
			}
		})
	})
	v.capabilityCard(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("配置", "Config"), tokens.UIFontSM)
		raw, err := json.MarshalIndent(server.Config, "", "  ")
		if err != nil {
			raw = []byte("{}")
		}
		v.settingsLabel(c, p, string(raw), tokens.UIFontXS)
	})
}

func (v *View) mcpDeleteDialog(c *ui.Context, p theme.Palette, snapshot app.MCPSettingsSnapshot) {
	s := &v.state.settings.mcp
	var target *contracts.MCPServerView
	for index := range snapshot.Servers {
		if snapshot.Servers[index].ID == s.deleteID {
			server := snapshot.Servers[index]
			target = &server
			break
		}
	}
	v.capabilityDialog(c, p, func() {
		if target == nil {
			v.settingsLabel(c, p, v.settingsText("MCP Server 已不存在。", "The MCP server no longer exists."), tokens.UIFontSM)
			if v.settingsButton(c, p, v.settingsText("关闭", "Close"), "", false) {
				s.deleteID = ""
			}
			return
		}
		v.settingsLabel(c, p, v.settingsText("删除 MCP Server", "Delete MCP server"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText("确定删除 ", "Delete ")+target.Name+"？", tokens.UIFontSM)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("确认删除", "Delete"), "", snapshot.Busy != "") {
				v.deps.MCPSettings.Delete(*target)
				s.deleteID = ""
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				s.deleteID = ""
			}
		})
	})
}
