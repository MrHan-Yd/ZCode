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

// commandsUIState 是 ND35 命令分区的局部状态。
type commandsUIState struct {
	tab       string
	source    string
	query     string
	detailID  string
	deleteID  string
	targetKey string
	form      commandFormState
}

type commandFormState struct {
	open         bool
	editingID    string
	oldFilePath  string
	storageLevel string
	name         string
	description  string
	argumentHint string
	prompt       *ui.TextBuffer
	error        string
}

func newCommandsUIState() commandsUIState {
	return commandsUIState{tab: "user", source: "all"}
}

func (s *commandsUIState) reset() { *s = newCommandsUIState() }

func (f *commandFormState) reset() { *f = commandFormState{} }

func (f *commandFormState) openFor(command *contracts.CommandView, tab string) {
	f.reset()
	f.open = true
	f.storageLevel = "user"
	if tab == "workspace" {
		f.storageLevel = "project"
	}
	f.prompt = ui.NewTextBuffer("")
	if command == nil {
		return
	}
	f.editingID = command.ID
	f.oldFilePath = command.FilePath
	f.name = command.Name
	f.description = command.Description
	f.argumentHint = command.ArgumentHint
	if command.Scope == "project" {
		f.storageLevel = "project"
	}
	f.prompt.Set(command.Prompt)
}

func (v *View) commandsSettings(c *ui.Context, p theme.Palette) {
	if v.deps.CommandsSettings == nil {
		v.settingsLabel(c, p, v.settingsText("命令服务不可用。", "Command service is unavailable."), tokens.UIFontBase)
		return
	}
	s := &v.state.settings.commands
	userScope := s.tab == "user"
	target, ok := v.capabilityTarget(userScope)
	if !ok {
		v.capabilityWorkspaceRequired(c, p)
		return
	}
	if s.targetKey != target.Key() {
		s.reset()
		s.tab = map[bool]string{true: "user", false: "workspace"}[userScope]
		s.targetKey = target.Key()
	}
	v.deps.CommandsSettings.EnsureLoaded(target)
	snapshot := v.deps.CommandsSettings.Snapshot()
	busy := snapshot.Busy != "" || snapshot.Loading
	v.capabilitySectionHeader(c, p,
		v.settingsText("命令", "Commands"),
		v.settingsText("创建可复用的斜杠命令。", "Create reusable slash commands."),
		busy, v.deps.CommandsSettings.Refresh,
		func() {
			if v.settingsButton(c, p, v.settingsText("新建命令", "New command"), "", busy) {
				s.form.openFor(nil, s.tab)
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
		Label:       v.settingsText("搜索命令", "Search commands"),
		Placeholder: v.settingsText("名称、描述或路径", "Name, description or path"),
		Palette:     &p,
	})
	v.capabilityErrors(c, p, snapshot.Error, snapshot.OperationError)
	v.capabilityNotice(c, p, snapshot.Notice)
	if s.form.open {
		v.commandFormView(c, p, snapshot)
	}
	if s.deleteID != "" {
		v.commandDeleteDialog(c, p, snapshot)
	}
	if s.detailID != "" {
		for _, command := range snapshot.Commands {
			if command.ID == s.detailID {
				v.commandDetailView(c, p, snapshot, command)
				return
			}
		}
		s.detailID = ""
	}
	v.commandListView(c, p, snapshot)
}

func (v *View) commandListView(c *ui.Context, p theme.Palette, snapshot app.CommandsSettingsSnapshot) {
	s := &v.state.settings.commands
	commands := contracts.FilterCommands(snapshot.Commands, s.query, s.tab, s.source)
	if len(commands) == 0 {
		v.settingsLabel(c, p, v.settingsText("没有匹配的命令。", "No matching commands."), tokens.UIFontSM)
		return
	}
	lastSource := ""
	for _, command := range commands {
		source := "用户"
		if command.IsPluginCommand() {
			source = "插件"
		}
		if source != lastSource {
			lastSource = source
			v.settingsLabel(c, p, source, tokens.UIFontSM)
		}
		v.commandRow(c, p, snapshot, command)
	}
}

func (v *View) commandRow(c *ui.Context, p theme.Palette, snapshot app.CommandsSettingsSnapshot, command contracts.CommandView) {
	busy := snapshot.Busy != ""
	v.capabilityCard(c, p, func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsNamedButton(c, p, "/"+command.Name, "查看命令 "+command.Name, false) {
				v.state.settings.commands.detailID = command.ID
			}
			meta := command.Scope
			if command.IsPluginCommand() {
				meta = "插件 · " + command.PluginName
			}
			v.settingsLabel(c, p, meta, tokens.UIFontXS)
			ui.Column(c).Fill()
			if !command.IsPluginCommand() {
				label := v.settingsText("停用", "Disable")
				if !command.Enabled {
					label = v.settingsText("启用", "Enable")
				}
				if v.settingsNamedButton(c, p, label, "启停命令 "+command.Name, busy) {
					v.deps.CommandsSettings.SetEnabled(command.ID, command.FilePath, !command.Enabled)
				}
				if v.settingsNamedButton(c, p, v.settingsText("编辑", "Edit"), "编辑命令 "+command.Name, busy) {
					v.state.settings.commands.form.openFor(&command, v.state.settings.commands.tab)
				}
				if v.settingsNamedButton(c, p, v.settingsText("删除", "Delete"), "删除命令 "+command.Name, busy) {
					v.state.settings.commands.deleteID = command.ID
				}
			}
		})
		if command.Description != "" {
			v.settingsLabel(c, p, command.Description, tokens.UIFontSM)
		}
		if command.ArgumentHint != "" {
			v.settingsLabel(c, p, v.settingsText("参数：", "Arguments: ")+command.ArgumentHint, tokens.UIFontXS)
		}
	})
}

func (v *View) commandDetailView(c *ui.Context, p theme.Palette, snapshot app.CommandsSettingsSnapshot, command contracts.CommandView) {
	s := &v.state.settings.commands
	if v.settingsButton(c, p, v.settingsText("返回列表", "Back to list"), "", false) {
		s.detailID = ""
		return
	}
	v.capabilityCard(c, p, func() {
		v.settingsLabel(c, p, "/"+command.Name, tokens.UIFontBase)
		v.settingsLabel(c, p, command.Scope+" · "+command.Source, tokens.UIFontSM)
		if command.Description != "" {
			v.settingsLabel(c, p, command.Description, tokens.UIFontSM)
		}
		if command.ArgumentHint != "" {
			v.settingsLabel(c, p, v.settingsText("参数提示：", "Argument hint: ")+command.ArgumentHint, tokens.UIFontXS)
		}
		v.settingsLabel(c, p, v.settingsText("文件：", "File: ")+command.FilePath, tokens.UIFontXS)
		if command.Location != nil {
			v.settingsLabel(c, p, "位置："+command.Location.DirectoryPath, tokens.UIFontXS)
		}
		busy := snapshot.Busy != ""
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if !command.IsPluginCommand() {
				label := v.settingsText("停用", "Disable")
				if !command.Enabled {
					label = v.settingsText("启用", "Enable")
				}
				if v.settingsNamedButton(c, p, label, "启停命令 "+command.Name, busy) {
					v.deps.CommandsSettings.SetEnabled(command.ID, command.FilePath, !command.Enabled)
				}
				if v.settingsNamedButton(c, p, v.settingsText("编辑", "Edit"), "编辑命令 "+command.Name, busy) {
					s.form.openFor(&command, s.tab)
				}
				if v.settingsNamedButton(c, p, v.settingsText("删除", "Delete"), "删除命令 "+command.Name, busy) {
					s.deleteID = command.ID
				}
			} else {
				v.settingsLabel(c, p, v.settingsText("插件命令为只读。", "Plugin commands are read-only."), tokens.UIFontXS)
			}
		})
	})
	if strings.TrimSpace(command.Prompt) != "" {
		v.capabilityCard(c, p, func() {
			v.settingsLabel(c, p, v.settingsText("Prompt", "Prompt"), tokens.UIFontSM)
			v.settingsLabel(c, p, command.Prompt, tokens.UIFontXS)
		})
	}
}

func (v *View) commandFormView(c *ui.Context, p theme.Palette, snapshot app.CommandsSettingsSnapshot) {
	s := &v.state.settings.commands
	f := &s.form
	disabled := snapshot.Busy != ""
	v.capabilityDialog(c, p, func() {
		title := v.settingsText("新建命令", "New command")
		if f.editingID != "" {
			title = v.settingsText("编辑命令", "Edit command")
		}
		v.settingsLabel(c, p, title, tokens.UIFontBase)
		controls.TextInput(c, &f.name, controls.InputOptions{Label: "名称（不含 /）", Placeholder: "review", Palette: &p})
		controls.TextInput(c, &f.description, controls.InputOptions{Label: "描述", Palette: &p})
		controls.TextInput(c, &f.argumentHint, controls.InputOptions{Label: "参数提示", Palette: &p})
		controls.TextArea(c, f.prompt, controls.InputOptions{
			Label:    "Prompt",
			MinLines: 4,
			MaxLines: 10,
			Palette:  &p,
		})
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			for _, level := range []struct{ id, zh, en string }{{"user", "用户级", "User"}, {"project", "项目级", "Project"}} {
				label := v.settingsText(level.zh, level.en)
				if f.storageLevel == level.id {
					label = "· " + label
				}
				if v.settingsButton(c, p, label, "", false) {
					f.storageLevel = level.id
				}
			}
		})
		if f.error != "" {
			v.capabilityErrors(c, p, f.error)
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("保存", "Save"), "", disabled) {
				v.submitCommandForm()
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				f.reset()
			}
		})
	})
}

func (v *View) submitCommandForm() {
	s := &v.state.settings.commands
	f := &s.form
	config := contracts.CommandConfig{Name: f.name, Prompt: f.prompt.String(), Description: f.description, ArgumentHint: f.argumentHint}
	if err := config.Validate(); err != nil {
		f.error = err.Error()
		return
	}
	if f.editingID != "" {
		v.deps.CommandsSettings.Update(f.storageLevel, f.editingID, f.oldFilePath, config)
	} else {
		v.deps.CommandsSettings.Create(f.storageLevel, config)
	}
	f.reset()
}

func (v *View) commandDeleteDialog(c *ui.Context, p theme.Palette, snapshot app.CommandsSettingsSnapshot) {
	s := &v.state.settings.commands
	var target *contracts.CommandView
	for index := range snapshot.Commands {
		if snapshot.Commands[index].ID == s.deleteID {
			command := snapshot.Commands[index]
			target = &command
			break
		}
	}
	v.capabilityDialog(c, p, func() {
		if target == nil {
			v.settingsLabel(c, p, v.settingsText("命令已不存在。", "The command no longer exists."), tokens.UIFontSM)
			if v.settingsButton(c, p, v.settingsText("关闭", "Close"), "", false) {
				s.deleteID = ""
			}
			return
		}
		v.settingsLabel(c, p, v.settingsText("删除命令", "Delete command"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText("确定删除 /", "Delete /")+target.Name+"？", tokens.UIFontSM)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("确认删除", "Delete"), "", snapshot.Busy != "") {
				v.deps.CommandsSettings.Delete(target.ID, target.FilePath)
				s.deleteID = ""
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				s.deleteID = ""
			}
		})
	})
}
