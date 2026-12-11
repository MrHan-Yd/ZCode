package workbench

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// subagentsUIState 是 ND35 子代理分区的局部状态。
type subagentsUIState struct {
	tab       string
	query     string
	detailID  string
	deleteID  string
	targetKey string
	form      subagentFormState
}

type subagentFormState struct {
	open           bool
	editingID      string
	oldFilePath    string
	scope          string
	name           string
	description    string
	color          string
	model          string
	permissionMode string
	maxTurns       string
	tools          string
	skills         string
	injectAgentsMD string
	systemPrompt   *ui.TextBuffer
	error          string
}

func newSubagentsUIState() subagentsUIState { return subagentsUIState{tab: "user"} }

func (s *subagentsUIState) reset() { *s = newSubagentsUIState() }

func (f *subagentFormState) reset() { *f = subagentFormState{} }

func (f *subagentFormState) openFor(agent *contracts.AgentView, scope string) {
	f.reset()
	f.open = true
	f.scope = scope
	if agent == nil {
		f.systemPrompt = ui.NewTextBuffer("")
		return
	}
	f.editingID = agent.ID
	f.oldFilePath = agent.Path
	f.scope = agent.Scope
	f.name = agent.Name
	f.description = agent.Description
	f.color = agent.Color
	f.model = agent.ModelSelection.Format()
	f.permissionMode = agent.PermissionMode
	if agent.MaxTurns != nil {
		f.maxTurns = strconv.Itoa(*agent.MaxTurns)
	}
	f.tools = capabilityJoinList(agent.Tools)
	f.skills = capabilityJoinList(agent.Skills)
	f.injectAgentsMD = capabilityBoolText(agent.InjectAgentsMD)
	f.systemPrompt = ui.NewTextBuffer(agent.SystemPrompt)
}

func (v *View) subagentsSettings(c *ui.Context, p theme.Palette) {
	if v.deps.Subagents == nil {
		v.settingsLabel(c, p, v.settingsText("子代理服务不可用。", "Subagent service is unavailable."), tokens.UIFontBase)
		return
	}
	s := &v.state.settings.subagents
	userScope := s.tab == "user"
	target, ok := v.capabilityTarget(userScope)
	if !ok {
		v.capabilityWorkspaceRequired(c, p)
		return
	}
	mode := "settingsUserOnly"
	if !userScope {
		mode = "allRuntimeScopes"
	}
	targetKey := target.Key() + "|" + mode
	if s.targetKey != targetKey {
		s.reset()
		s.tab = map[bool]string{true: "user", false: "workspace"}[userScope]
		s.targetKey = targetKey
	}
	v.deps.Subagents.EnsureLoaded(target, mode)
	snapshot := v.deps.Subagents.Snapshot()
	busy := snapshot.Busy != "" || snapshot.Loading
	v.capabilitySectionHeader(c, p,
		v.settingsText("子代理", "Subagents"),
		v.settingsText("配置可复用的专用子智能体。", "Configure reusable specialized subagents."),
		busy, v.deps.Subagents.Refresh,
		func() {
			if v.settingsButton(c, p, v.settingsText("新建子代理", "New subagent"), "", busy) {
				s.form.openFor(nil, map[bool]string{true: "user", false: "workspace"}[userScope])
			}
		})
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		for _, tab := range []struct{ id, zh, en string }{{"user", "用户", "User"}, {"workspace", "工作区", "Workspace"}} {
			label := v.settingsText(tab.zh, tab.en)
			if s.tab == tab.id {
				label = "· " + label
			}
			if v.settingsButton(c, p, label, "", false) {
				s.tab = tab.id
			}
		}
	})
	controls.TextInput(c, &s.query, controls.InputOptions{
		Label:       v.settingsText("搜索子代理", "Search subagents"),
		Placeholder: v.settingsText("名称、描述或路径", "Name, description or path"),
		Palette:     &p,
	})
	v.capabilityErrors(c, p, snapshot.Error, snapshot.OperationError)
	v.capabilityNotice(c, p, snapshot.Notice)
	if s.form.open {
		v.subagentFormView(c, p, snapshot)
	}
	if s.deleteID != "" {
		v.subagentDeleteDialog(c, p, snapshot)
	}
	if s.detailID != "" {
		for _, agent := range snapshot.Agents {
			if agent.ID == s.detailID {
				v.subagentDetailView(c, p, snapshot, agent)
				return
			}
		}
		s.detailID = ""
	}
	v.subagentListView(c, p, snapshot, userScope)
}

func (v *View) subagentListView(c *ui.Context, p theme.Palette, snapshot app.SubagentsSettingsSnapshot, userScope bool) {
	s := &v.state.settings.subagents
	agents := contracts.FilterSubagents(snapshot.Agents, s.query, s.tab, "")
	if userScope {
		agents = contracts.FilterSubagents(agents, "", "user", "")
	}
	if len(agents) == 0 {
		v.settingsLabel(c, p, v.settingsText("没有匹配的子代理。", "No matching subagents."), tokens.UIFontSM)
		return
	}
	lastBadge := ""
	for _, agent := range agents {
		if badge := contracts.AgentBadgeLabel(agent); badge != lastBadge {
			lastBadge = badge
			v.settingsLabel(c, p, badge, tokens.UIFontSM)
		}
		v.subagentRow(c, p, snapshot, agent)
	}
	for _, diagnostic := range snapshot.Diagnostics {
		v.settingsLabel(c, p, diagnostic.Code+": "+diagnostic.Message, tokens.UIFontXS)
	}
}

func (v *View) subagentRow(c *ui.Context, p theme.Palette, snapshot app.SubagentsSettingsSnapshot, agent contracts.AgentView) {
	busy := snapshot.Busy != ""
	v.capabilityCard(c, p, func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsNamedButton(c, p, agent.Name, "查看子代理 "+agent.Name, false) {
				v.state.settings.subagents.detailID = agent.ID
			}
			v.settingsLabel(c, p, contracts.AgentBadgeLabel(agent), tokens.UIFontXS)
			ui.Column(c).Fill()
			if agent.CanToggle() {
				label := v.settingsText("停用", "Disable")
				if !agent.Enabled {
					label = v.settingsText("启用", "Enable")
				}
				if v.settingsNamedButton(c, p, label, "启停子代理 "+agent.Name, busy) {
					v.deps.Subagents.SetEnabled(agent.ID, !agent.Enabled)
				}
			}
			if agent.CanEdit() {
				if v.settingsNamedButton(c, p, v.settingsText("编辑", "Edit"), "编辑子代理 "+agent.Name, busy) {
					v.state.settings.subagents.form.openFor(&agent, agent.Scope)
				}
				if v.settingsNamedButton(c, p, v.settingsText("删除", "Delete"), "删除子代理 "+agent.Name, busy) {
					v.state.settings.subagents.deleteID = agent.ID
				}
			}
		})
		if agent.Description != "" {
			v.settingsLabel(c, p, agent.Description, tokens.UIFontSM)
		}
		if agent.ModelSelection != nil {
			v.settingsLabel(c, p, v.settingsText("模型：", "Model: ")+agent.ModelSelection.Format(), tokens.UIFontXS)
		}
	})
}

func (v *View) subagentDetailView(c *ui.Context, p theme.Palette, snapshot app.SubagentsSettingsSnapshot, agent contracts.AgentView) {
	s := &v.state.settings.subagents
	if v.settingsButton(c, p, v.settingsText("返回列表", "Back to list"), "", false) {
		s.detailID = ""
		return
	}
	v.capabilityCard(c, p, func() {
		v.settingsLabel(c, p, agent.Name, tokens.UIFontBase)
		v.settingsLabel(c, p, contracts.AgentBadgeLabel(agent)+" · "+agent.Scope, tokens.UIFontSM)
		if agent.Description != "" {
			v.settingsLabel(c, p, agent.Description, tokens.UIFontSM)
		}
		if agent.Path != "" {
			v.settingsLabel(c, p, v.settingsText("路径：", "Path: ")+agent.Path, tokens.UIFontXS)
		}
		for _, line := range []string{
			capabilityLine("模型", agent.ModelSelection.Format()),
			capabilityLine("权限模式", agent.PermissionMode),
			capabilityLine("工具", capabilityJoinList(agent.Tools)),
			capabilityLine("禁用工具", capabilityJoinList(agent.DisallowedTools)),
			capabilityLine("技能", capabilityJoinList(agent.Skills)),
			capabilityLine("注入 AGENTS.md", capabilityBoolText(agent.InjectAgentsMD)),
		} {
			if line != "" {
				v.settingsLabel(c, p, line, tokens.UIFontXS)
			}
		}
		busy := snapshot.Busy != ""
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if agent.CanToggle() {
				label := v.settingsText("停用", "Disable")
				if !agent.Enabled {
					label = v.settingsText("启用", "Enable")
				}
				if v.settingsNamedButton(c, p, label, "启停子代理 "+agent.Name, busy) {
					v.deps.Subagents.SetEnabled(agent.ID, !agent.Enabled)
				}
			}
			if agent.CanEdit() {
				if v.settingsNamedButton(c, p, v.settingsText("编辑", "Edit"), "编辑子代理 "+agent.Name, busy) {
					s.form.openFor(&agent, agent.Scope)
				}
				if v.settingsNamedButton(c, p, v.settingsText("删除", "Delete"), "删除子代理 "+agent.Name, busy) {
					s.deleteID = agent.ID
				}
			}
			if !agent.CanEdit() {
				v.settingsLabel(c, p, v.settingsText("内置/插件代理为只读。", "Built-in/plugin agents are read-only."), tokens.UIFontXS)
			}
		})
	})
	if strings.TrimSpace(agent.SystemPrompt) != "" {
		v.capabilityCard(c, p, func() {
			v.settingsLabel(c, p, v.settingsText("系统提示", "System prompt"), tokens.UIFontSM)
			v.settingsLabel(c, p, agent.SystemPrompt, tokens.UIFontXS)
		})
	}
}

func capabilityLine(label, value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	return label + "：" + value
}

func (v *View) subagentFormView(c *ui.Context, p theme.Palette, snapshot app.SubagentsSettingsSnapshot) {
	s := &v.state.settings.subagents
	f := &s.form
	disabled := snapshot.Busy != ""
	v.capabilityDialog(c, p, func() {
		title := v.settingsText("新建子代理", "New subagent")
		if f.editingID != "" {
			title = v.settingsText("编辑子代理", "Edit subagent")
		}
		v.settingsLabel(c, p, title, tokens.UIFontBase)
		controls.TextInput(c, &f.name, controls.InputOptions{Label: "名称", Placeholder: "helper", Palette: &p})
		controls.TextInput(c, &f.description, controls.InputOptions{Label: "描述", Palette: &p})
		controls.TextInput(c, &f.model, controls.InputOptions{Label: "模型（provider/model$level，可空）", Palette: &p})
		controls.TextInput(c, &f.permissionMode, controls.InputOptions{Label: "权限模式（auto/plan）", Palette: &p})
		controls.TextInput(c, &f.maxTurns, controls.InputOptions{Label: "最大轮次（可空）", Palette: &p})
		controls.TextInput(c, &f.tools, controls.InputOptions{Label: "工具（逗号分隔，可空=全部）", Palette: &p})
		controls.TextInput(c, &f.skills, controls.InputOptions{Label: "技能（逗号分隔）", Palette: &p})
		controls.TextInput(c, &f.color, controls.InputOptions{Label: "颜色（可空）", Palette: &p})
		controls.TextInput(c, &f.injectAgentsMD, controls.InputOptions{Label: "注入 AGENTS.md（true/false，可空）", Palette: &p})
		controls.TextArea(c, f.systemPrompt, controls.InputOptions{
			Label:    "系统提示",
			MinLines: 4,
			MaxLines: 10,
			Palette:  &p,
		})
		if f.error != "" {
			v.capabilityErrors(c, p, f.error)
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("保存", "Save"), "", disabled) {
				v.submitSubagentForm()
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				f.reset()
			}
		})
	})
}

func (v *View) submitSubagentForm() {
	s := &v.state.settings.subagents
	f := &s.form
	selection, err := contracts.ParseModelSelectionInput(f.model)
	if err != nil {
		f.error = err.Error()
		return
	}
	maxTurns, err := capabilityParseInt(f.maxTurns, "最大轮次")
	if err != nil {
		f.error = err.Error()
		return
	}
	inject, err := capabilityParseBool(f.injectAgentsMD, "注入 AGENTS.md")
	if err != nil {
		f.error = err.Error()
		return
	}
	config := contracts.SubagentConfig{
		Name:           f.name,
		Description:    f.description,
		SystemPrompt:   f.systemPrompt.String(),
		Color:          f.color,
		ModelSelection: selection,
		Tools:          capabilitySplitList(f.tools),
		Skills:         capabilitySplitList(f.skills),
		InjectAgentsMD: inject,
		PermissionMode: f.permissionMode,
		MaxTurns:       maxTurns,
	}
	if err := config.Validate(); err != nil {
		f.error = err.Error()
		return
	}
	scope := f.scope
	if scope == "" {
		scope = "user"
	}
	if f.editingID != "" {
		v.deps.Subagents.Update(scope, f.editingID, f.oldFilePath, config)
	} else {
		v.deps.Subagents.Create(scope, config)
	}
	f.reset()
}

func (v *View) subagentDeleteDialog(c *ui.Context, p theme.Palette, snapshot app.SubagentsSettingsSnapshot) {
	s := &v.state.settings.subagents
	var target *contracts.AgentView
	for index := range snapshot.Agents {
		if snapshot.Agents[index].ID == s.deleteID {
			agent := snapshot.Agents[index]
			target = &agent
			break
		}
	}
	v.capabilityDialog(c, p, func() {
		if target == nil {
			v.settingsLabel(c, p, v.settingsText("子代理已不存在。", "The subagent no longer exists."), tokens.UIFontSM)
			if v.settingsButton(c, p, v.settingsText("关闭", "Close"), "", false) {
				s.deleteID = ""
			}
			return
		}
		v.settingsLabel(c, p, v.settingsText("删除子代理", "Delete subagent"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText("确定删除 ", "Delete ")+target.Name+"？", tokens.UIFontSM)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("确认删除", "Delete"), "", snapshot.Busy != "") {
				v.deps.Subagents.Delete(target.ID, target.Path)
				s.deleteID = ""
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				s.deleteID = ""
			}
		})
	})
}
