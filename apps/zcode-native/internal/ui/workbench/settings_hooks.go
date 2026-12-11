package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// hooksUIState 是 ND36 Hooks 分区的局部状态；关闭设置或切换分区即丢弃。
type hooksUIState struct {
	scope     string
	query     string
	detailID  string
	deleteID  string
	targetKey string
	form      hookFormState
}

func newHooksUIState() hooksUIState { return hooksUIState{scope: "user"} }

func (s *hooksUIState) reset() { *s = newHooksUIState() }

func (v *View) hooksSettings(c *ui.Context, p theme.Palette) {
	if v.deps.Hooks == nil {
		v.settingsLabel(c, p, v.settingsText("Hooks 服务不可用。", "Hooks service is unavailable."), tokens.UIFontBase)
		return
	}
	target, ok := v.capabilityTarget(false)
	if !ok {
		v.capabilityWorkspaceRequired(c, p)
		return
	}
	s := &v.state.settings.hooks
	if s.targetKey != target.Key() {
		s.reset()
		s.targetKey = target.Key()
	}
	v.deps.Hooks.EnsureLoaded(target)
	snapshot := v.deps.Hooks.Snapshot()
	busy := snapshot.Busy != "" || snapshot.Loading
	v.capabilitySectionHeader(c, p,
		v.settingsText("Hooks", "Hooks"),
		v.settingsText("管理工作区与用户的 Hook 声明，并审核 workspace 执行授权。",
			"Manage workspace and user hook declarations and review execution trust."),
		busy, v.deps.Hooks.Refresh, func() {
			if v.settingsButton(c, p, v.settingsText("新建", "New"), "", busy) {
				s.form.openFor(nil, s.scope)
			}
		})
	controls.TextInput(c, &s.query, controls.InputOptions{
		Label:       v.settingsText("搜索 Hook", "Search hooks"),
		Placeholder: v.settingsText("事件、命令或来源路径", "Event, command or source path"),
		Palette:     &p,
	})
	v.hookScopeButtons(c, p, s)
	v.capabilityErrors(c, p, snapshot.Error, snapshot.OperationError, snapshot.TrustError)
	v.capabilityNotice(c, p, snapshot.Notice)
	if snapshot.TrustStoreCorrupt {
		v.settingsLabel(c, p, v.settingsText(
			"Workspace 信任存储损坏：全部持久信任已按未授权处理，Hook 在重新信任前不会执行。",
			"Workspace trust store is corrupt: persistent trust is treated as unauthorized until re-approved."), tokens.UIFontSM)
	}
	scoped := contracts.FilterHooks(snapshot.Hooks, "", s.scope)
	if pending := app.HooksRequiringTrust(scoped); pending > 0 {
		v.settingsLabel(c, p, fmt.Sprintf(v.settingsText(
			"有 %d 个 workspace Hook 尚未信任，执行前需要逐项审核。",
			"%d workspace hook(s) require review before execution."), pending), tokens.UIFontSM)
	}
	if s.deleteID != "" {
		v.hookDeleteDialog(c, p, snapshot)
	}
	if s.form.open {
		v.hookFormView(c, p, snapshot, target)
		return
	}
	if s.detailID != "" {
		for _, hook := range snapshot.Hooks {
			if hook.ID == s.detailID {
				v.hookDetailView(c, p, snapshot, hook)
				return
			}
		}
		s.detailID = ""
	}
	v.hookListView(c, p, snapshot)
}

func (v *View) hookScopeButtons(c *ui.Context, p theme.Palette, s *hooksUIState) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		for _, scope := range []struct{ id, zh, en string }{
			{"user", "用户", "User"},
			{"project", "工作区", "Workspace"},
		} {
			label := v.settingsText(scope.zh, scope.en)
			if s.scope == scope.id {
				label = "· " + label
			}
			if v.settingsButton(c, p, label, "", false) {
				s.scope = scope.id
				s.detailID = ""
			}
		}
	})
}

func (v *View) hookListView(c *ui.Context, p theme.Palette, snapshot app.HooksSettingsSnapshot) {
	s := &v.state.settings.hooks
	hooks := contracts.FilterHooks(snapshot.Hooks, s.query, s.scope)
	pluginHooks := v.pluginHookRows(s.scope, s.query)
	if len(hooks) == 0 && len(pluginHooks) == 0 {
		label := v.settingsText("没有匹配的 Hook。", "No matching hooks.")
		if snapshot.Loading {
			label = v.settingsText("正在加载 Hook…", "Loading hooks…")
		}
		v.settingsLabel(c, p, label, tokens.UIFontSM)
		return
	}
	editable := make([]contracts.HookView, 0, len(hooks))
	readonly := make([]contracts.HookView, 0, len(hooks))
	legacy := make([]contracts.HookView, 0, len(hooks))
	for _, hook := range hooks {
		switch {
		case hook.IsEditable():
			editable = append(editable, hook)
		case hook.IsReadOnlyZCode():
			readonly = append(readonly, hook)
		default:
			legacy = append(legacy, hook)
		}
	}
	v.hookGroup(c, p, snapshot, "安装目录", "Installed", editable, false)
	v.hookGroup(c, p, snapshot, "上游只读", "Upstream (read-only)", readonly, true)
	v.hookGroup(c, p, snapshot, "兼容源（只读）", "Legacy (read-only)", legacy, true)
	if len(pluginHooks) > 0 {
		v.settingsLabel(c, p, v.settingsText("插件（只读）", "Plugins (read-only)"), tokens.UIFontSM)
		for _, row := range pluginHooks {
			v.pluginHookRow(c, p, row)
		}
	}
}

func (v *View) hookGroup(c *ui.Context, p theme.Palette, snapshot app.HooksSettingsSnapshot,
	zh, en string, hooks []contracts.HookView, readOnly bool) {
	if len(hooks) == 0 {
		return
	}
	v.settingsLabel(c, p, fmt.Sprintf("%s（%d）", v.settingsText(zh, en), len(hooks)), tokens.UIFontSM)
	for _, hook := range hooks {
		v.hookRow(c, p, snapshot, hook, readOnly)
	}
}

func (v *View) hookRow(c *ui.Context, p theme.Palette, snapshot app.HooksSettingsSnapshot,
	hook contracts.HookView, readOnly bool) {
	busy := snapshot.Busy != ""
	name := hookRowName(hook)
	v.capabilityCard(c, p, func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Column(c).Fill().Gap(float32(tokens.Space1)).Children(func() {
				line := hook.Event + " · " + hook.Type
				if hook.Matcher != "" {
					line += " · " + hook.Matcher
				}
				if hook.RequiresTrust() {
					line += " · " + contracts.HookTrustLabel(hook.TrustState())
				}
				v.settingsLabel(c, p, line, tokens.UIFontBase)
				v.settingsLabel(c, p, hook.CommandLine(), tokens.UIFontSM)
				if path := hook.SourcePath(); path != "" {
					v.settingsLabel(c, p, path, tokens.UIFontXS)
				}
			})
			if hook.RequiresTrust() && v.settingsButton(c, p,
				v.settingsText("信任", "Trust"), "信任 Hook "+name, busy || !hook.Trustable()) {
				v.deps.Hooks.Trust(hook.ID)
			}
			if v.settingsButton(c, p, v.settingsText("查看", "View"), "查看 Hook "+name, false) {
				v.state.settings.hooks.detailID = hook.ID
			}
			if hook.IsEditable() && !readOnly {
				label := v.settingsText("停用", "Disable")
				if !hook.Enabled {
					label = v.settingsText("启用", "Enable")
				}
				disabled := busy || hook.RequiresTrust()
				if v.settingsButton(c, p, label, "启停 Hook "+name, disabled) {
					v.deps.Hooks.SetEnabled(hook.ID, !hook.Enabled)
				}
			}
		})
	})
}

func (v *View) hookDetailView(c *ui.Context, p theme.Palette, snapshot app.HooksSettingsSnapshot, hook contracts.HookView) {
	busy := snapshot.Busy != ""
	v.capabilityCard(c, p, func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("返回列表", "Back to list"), "", false) {
				v.state.settings.hooks.detailID = ""
			}
		})
		v.settingsLabel(c, p, hook.Event+" · "+hook.Type, tokens.UIFontLG)
		v.hookDetailLine(c, p, "ID", hook.ID)
		if hook.Matcher != "" {
			v.hookDetailLine(c, p, "Matcher", hook.Matcher)
		}
		v.hookDetailLine(c, p, v.settingsText("命令", "Command"), hook.CommandLine())
		v.hookDetailLine(c, p, v.settingsText("作用域", "Scope"), hook.Scope())
		if hook.Location != nil {
			source := hook.Location.Source
			if source == "" {
				source = "zcode"
			}
			v.hookDetailLine(c, p, v.settingsText("声明来源", "Declaration source"), source+"/"+hook.Scope())
		}
		v.hookDetailLine(c, p, v.settingsText("来源路径", "Source"), hook.SourcePath())
		if hook.ConfiguredState != nil {
			state := hook.ConfiguredState
			v.hookDetailLine(c, p, "Gates", fmt.Sprintf(
				"source=%t declaration=%t runtime=%t configured=%t",
				state.SourceRootEnabled, state.DeclarationEnabled, state.RuntimeHooksEnabled, state.ConfiguredEnabled))
		}
		if hook.WorkspaceHook != nil {
			v.hookDetailLine(c, p, "bundleDigest", hook.WorkspaceHook.BundleDigest)
			v.hookDetailLine(c, p, "hookDeclarationDigest", hook.WorkspaceHook.HookDeclarationDigest)
			v.hookDetailLine(c, p, v.settingsText("信任状态", "Trust state"),
				contracts.HookTrustLabel(hook.TrustState()))
			if hook.RequiresTrust() {
				if v.settingsButton(c, p, v.settingsText("信任此 Hook", "Trust this hook"),
					"信任 Hook "+hookRowName(hook), busy || !hook.Trustable()) {
					v.deps.Hooks.Trust(hook.ID)
				}
			}
		}
		if hook.IsEditable() {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				if v.settingsButton(c, p, v.settingsText("编辑", "Edit"), "", busy) {
					v.state.settings.hooks.form.openFor(&hook, v.state.settings.hooks.scope)
				}
				if v.settingsButton(c, p, v.settingsText("删除", "Delete"), "", busy) {
					v.state.settings.hooks.deleteID = hook.ID
				}
			})
		} else {
			v.settingsLabel(c, p, v.settingsText(
				"该 Hook 只读；工作区上游声明请修改源文件。",
				"This hook is read-only; edit the upstream source file."), tokens.UIFontSM)
		}
	})
}

func (v *View) hookDetailLine(c *ui.Context, p theme.Palette, label, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	v.settingsLabel(c, p, label+"："+value, tokens.UIFontSM)
}

func (v *View) hookDeleteDialog(c *ui.Context, p theme.Palette, snapshot app.HooksSettingsSnapshot) {
	s := &v.state.settings.hooks
	var target *contracts.HookView
	for index := range snapshot.Hooks {
		if snapshot.Hooks[index].ID == s.deleteID {
			target = &snapshot.Hooks[index]
			break
		}
	}
	if target == nil {
		s.deleteID = ""
		return
	}
	v.capabilityDialog(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("确定删除 Hook？", "Delete this hook?"), tokens.UIFontBase)
		v.settingsLabel(c, p, target.Event+" · "+target.CommandLine(), tokens.UIFontSM)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("确认删除", "Delete"), "", snapshot.Busy != "") {
				v.deps.Hooks.Delete(s.deleteID)
				s.deleteID = ""
				s.detailID = ""
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				s.deleteID = ""
			}
		})
	})
}

func hookRowName(hook contracts.HookView) string {
	command := strings.TrimSpace(hook.Command)
	if fields := strings.Fields(command); len(fields) > 0 {
		command = fields[0]
	}
	if command == "" {
		command = hook.ID
	}
	if len(command) > 24 {
		command = command[:24]
	}
	return hook.Event + " " + command
}
