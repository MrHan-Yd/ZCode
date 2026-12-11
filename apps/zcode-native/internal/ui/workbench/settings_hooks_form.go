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

// hookFormState 是新建/编辑 Hook 的局部草稿；控制器仍是唯一写 owner。
type hookFormState struct {
	open          bool
	editingID     string
	event         string
	kind          string
	matcher       string
	command       string
	args          *ui.TextBuffer
	async         bool
	shell         string
	statusMessage string
	timeout       string
	enabled       bool
	storageLevel  string
	custom        *ui.TextBuffer
	error         string
}

func (f *hookFormState) reset() { *f = hookFormState{} }

func (f *hookFormState) openFor(hook *contracts.HookView, scope string) {
	f.reset()
	f.open = true
	f.event = "PreToolUse"
	f.kind = "process"
	f.timeout = "60"
	f.enabled = true
	f.storageLevel = scope
	if f.storageLevel != "project" {
		f.storageLevel = "user"
	}
	f.args = ui.NewTextBuffer("")
	f.custom = ui.NewTextBuffer("")
	if hook == nil {
		return
	}
	f.editingID = hook.ID
	f.event = hook.Event
	f.kind = hook.Type
	f.matcher = hook.Matcher
	f.command = hook.Command
	f.async = hook.Async != nil && *hook.Async
	f.shell = hookShellText(hook.Shell)
	f.statusMessage = hook.StatusMessage
	if hook.Timeout > 0 {
		f.timeout = strconv.FormatFloat(hook.Timeout, 'f', -1, 64)
	} else {
		f.timeout = ""
	}
	f.enabled = hook.Enabled
	f.storageLevel = hook.Scope()
	f.args = ui.NewTextBuffer(strings.Join(hook.Args, "\n"))
	f.custom = ui.NewTextBuffer(contracts.HookCustomJSON(hook.Custom))
}

func hookShellText(shell any) string {
	switch value := shell.(type) {
	case nil:
		return ""
	case bool:
		if value {
			return "true"
		}
		return "false"
	case string:
		return value
	default:
		return ""
	}
}

func (v *View) hookFormView(c *ui.Context, p theme.Palette, snapshot app.HooksSettingsSnapshot, target contracts.CapabilityTarget) {
	f := &v.state.settings.hooks.form
	busy := snapshot.Busy != ""
	v.capabilityDialog(c, p, func() {
		title := v.settingsText("新增 Hook", "New hook")
		if f.editingID != "" {
			title = v.settingsText("编辑 Hook", "Edit hook")
		}
		v.settingsLabel(c, p, title, tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText("事件", "Event"), tokens.UIFontSM)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			for _, event := range contracts.HookEventNames {
				label := event
				if f.event == event {
					label = "· " + label
				}
				if v.settingsButton(c, p, label, "", false) {
					f.event = event
				}
			}
		})
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			for _, kind := range []struct{ id, zh, en string }{
				{"command", "命令", "Command"},
				{"process", "进程", "Process"},
			} {
				label := v.settingsText(kind.zh, kind.en)
				if f.kind == kind.id {
					label = "· " + label
				}
				if v.settingsButton(c, p, label, "", false) {
					f.kind = kind.id
				}
			}
			for _, scope := range []struct{ id, zh, en string }{
				{"user", "用户级", "User"},
				{"project", "工作区级", "Workspace"},
			} {
				label := v.settingsText(scope.zh, scope.en)
				if f.storageLevel == scope.id {
					label = "· " + label
				}
				if v.settingsButton(c, p, label, "", false) {
					f.storageLevel = scope.id
				}
			}
		})
		controls.TextInput(c, &f.matcher, controls.InputOptions{Label: "Matcher", Palette: &p})
		controls.TextInput(c, &f.command, controls.InputOptions{
			Label: v.settingsText("命令", "Command"), Placeholder: "echo hello", Palette: &p,
		})
		if f.kind == "process" {
			controls.TextArea(c, f.args, controls.InputOptions{
				Label: v.settingsText("参数（一行一个）", "Args (one per line)"), MinLines: 2, MaxLines: 8, Palette: &p,
			})
		} else {
			label := v.settingsText("异步执行", "Async")
			if f.async {
				label = "· " + label
			}
			if v.settingsButton(c, p, label, "", false) {
				f.async = !f.async
			}
			controls.TextInput(c, &f.shell, controls.InputOptions{
				Label: "Shell（空 / true / 程序名）", Palette: &p,
			})
		}
		controls.TextInput(c, &f.statusMessage, controls.InputOptions{
			Label: v.settingsText("状态提示", "Status message"), Palette: &p,
		})
		controls.TextInput(c, &f.timeout, controls.InputOptions{
			Label: v.settingsText("超时（秒，可空）", "Timeout (seconds, optional)"), Palette: &p,
		})
		label := v.settingsText("已启用", "Enabled")
		if !f.enabled {
			label = v.settingsText("已停用", "Disabled")
		}
		if v.settingsButton(c, p, label, "", false) {
			f.enabled = !f.enabled
		}
		controls.TextArea(c, f.custom, controls.InputOptions{
			Label:    v.settingsText("自定义字段 JSON（必须是对象）", "Custom fields JSON (object)"),
			MinLines: 2, MaxLines: 8, Palette: &p,
		})
		if f.storageLevel == "project" && target.WorkspacePath == "" {
			v.capabilityErrors(c, p, v.settingsText("工作区级 Hook 需要打开工作区。",
				"Workspace hooks require an open workspace."))
		}
		if f.error != "" {
			v.capabilityErrors(c, p, f.error)
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("保存", "Save"), "", busy) {
				v.submitHookForm()
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				*f = hookFormState{}
			}
		})
	})
}

func (v *View) submitHookForm() {
	f := &v.state.settings.hooks.form
	config, err := hookConfigFromForm(f)
	if err != nil {
		f.error = err.Error()
		return
	}
	if f.editingID != "" {
		v.deps.Hooks.Update(f.editingID, config)
	} else {
		v.deps.Hooks.Create(config)
	}
	*f = hookFormState{}
}

func hookConfigFromForm(f *hookFormState) (contracts.HookConfig, error) {
	custom, err := contracts.ParseHookCustomJSON(f.custom.String())
	if err != nil {
		return contracts.HookConfig{}, err
	}
	var timeout *float64
	if raw := strings.TrimSpace(f.timeout); raw != "" {
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil || value < 0 {
			return contracts.HookConfig{}, errHookTimeout
		}
		timeout = &value
	}
	var async *bool
	if f.kind == "command" {
		value := f.async
		async = &value
	}
	var shell any
	switch raw := strings.TrimSpace(f.shell); raw {
	case "":
		shell = nil
	case "true":
		shell = true
	case "false":
		shell = nil
	default:
		shell = raw
	}
	config := contracts.HookConfig{
		Event:         f.event,
		Matcher:       strings.TrimSpace(f.matcher),
		Type:          f.kind,
		Command:       strings.TrimSpace(f.command),
		Async:         async,
		Shell:         shell,
		StatusMessage: strings.TrimSpace(f.statusMessage),
		Timeout:       timeout,
		Enabled:       f.enabled,
		Custom:        custom,
		StorageLevel:  f.storageLevel,
	}
	if f.kind == "process" {
		config.Args = capabilitySplitList(f.args.String())
	}
	if err := config.Validate(); err != nil {
		return contracts.HookConfig{}, err
	}
	return config, nil
}

var errHookTimeout = hookFormError("超时必须是非负数字。")

type hookFormError string

func (e hookFormError) Error() string { return string(e) }
