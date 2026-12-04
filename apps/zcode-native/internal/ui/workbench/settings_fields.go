package workbench

import (
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

type settingsField struct {
	key, zh, en, kind string
	options           []string
	client            bool
}

var generalSettingsFields = []settingsField{
	{"localePreference", "语言", "Language", "enum", []string{"system", "zh-CN", "en-US"}, true},
	{"interfaceMode", "界面模式", "Interface mode", "enum", []string{"coding", "office"}, true},
	{"terminalInheritSystemProfile", "继承系统终端配置", "Inherit terminal profile", "bool", nil, false},
	{"terminalFontFamily", "终端字体", "Terminal font family", "text", nil, false},
	{"integratedTerminalShell", "Windows 终端 Shell", "Windows terminal shell", "shell", nil, false},
	{"nativeSearchEnhancementsEnabled", "搜索增强", "Search enhancements", "bool", nil, false},
	{"httpProxy", "HTTP 代理", "HTTP proxy", "text", nil, false},
	{"httpProxyNoProxy", "代理绕过列表", "Proxy bypass list", "text", nil, false},
	{"httpProxyCaCertPath", "CA 证书路径", "CA certificate path", "text", nil, false},
	{"desktopChromiumHardwareAccelerationEnabled", "Chromium 硬件加速", "Chromium hardware acceleration", "bool", nil, false},
	{"autoDownloadAndInstallUpdates", "自动下载并安装更新", "Automatic updates", "bool", nil, false},
	{"notificationEnabled", "通知", "Notifications", "bool", nil, true},
	{"notificationSoundEnabled", "通知声音", "Notification sound", "bool", nil, true},
	{"closeToTrayOnWindows", "关闭时最小化到托盘", "Close to tray", "bool", nil, false},
	{"keepAwakeWhileRunning", "运行时防休眠", "Keep awake while running", "bool", nil, false},
	{"zcodeInteractionBehavior", "忙碌时输入行为", "Busy input behavior", "enum", []string{"queue", "guide"}, false},
	{"askUserQuestionAutoResolutionEnabled", "自动处理问答", "Resolve questions automatically", "bool", nil, false},
	{"modelIoFullRetentionEnabled", "完整模型 IO 留存", "Retain full model IO", "bool", nil, false},
	{"messageStreamShowReasoning", "显示思考", "Show reasoning", "bool", nil, false},
	{"messageStreamShowTodos", "显示待办", "Show todos", "bool", nil, false},
	{"toolGroupingExploreEnabled", "探索工具分组", "Group exploration tools", "bool", nil, false},
	{"toolGroupingTerminalEnabled", "终端工具分组", "Group terminal tools", "bool", nil, false},
	{"toolGroupingChangesEnabled", "变更工具分组", "Group change tools", "bool", nil, false},
	{"gitCommitMessageModelSelection", "Git 提交模型", "Git commit model", "model", nil, false},
	{"taskAutoArchiveEnabled", "自动归档任务", "Automatically archive tasks", "bool", nil, false},
	{"taskAutoArchiveOlderThanDays", "自动归档天数", "Archive after days", "enum", []string{"3", "7", "14", "30"}, false},
	{"dataBaseDir", "数据目录", "Data directory", "folder", nil, false},
}
var appearanceSettingsFields = []settingsField{
	{"theme", "主题", "Theme", "enum", []string{"system", "zai-dark", "zai-light"}, true},
	{"uiFontSizePx", "界面字号", "Interface font size", "font", nil, true},
	{"codePreviewSettings.lightTheme", "代码亮色主题", "Code light theme", "enum", []string{"github-light", "zai-light"}, true},
	{"codePreviewSettings.darkTheme", "代码暗色主题", "Code dark theme", "enum", []string{"github-dark", "zai-dark"}, true},
	{"codePreviewSettings.showLineNumbers", "代码行号", "Code line numbers", "bool", nil, true},
	{"codePreviewSettings.wrapLongLines", "代码长行换行", "Wrap code lines", "bool", nil, true},
	{"codePreviewSettings.fontSizePx", "代码字号", "Code font size", "font", nil, true},
}

func (v *View) settingsFields(c *ui.Context, p theme.Palette, fields []settingsField) {
	for _, field := range fields {
		v.settingsFieldControl(c, p, field)
	}
	if v.state.settings.section == "general" {
		v.settingsLabel(c, p, v.settingsText("代理、CA 和 Chromium 加速在重启后生效；更新偏好不代表下载/安装已交付。", "Proxy, CA and Chromium changes require restart; update delivery is not implemented."), tokens.UIFontSM)
		v.settingsLabel(c, p, v.settingsText("Shell 选择只用于 user-execution；底部 PTY 尚无对应公开端口。", "Shell selection applies to user-execution only; the bottom PTY lacks a corresponding public port."), tokens.UIFontSM)
		v.settingsLabel(c, p, v.settingsText("忙碌输入偏好通过现有会话 CAS 命令同步；仍以 Host 路由为准，不覆盖 held/reject 裁决。", "Busy input preference is synchronized through the existing session CAS command; Host routing still governs held/reject decisions."), tokens.UIFontSM)
		v.settingsLabel(c, p, v.settingsText("数据目录保存会迁移原生数据并要求重启；目标已有业务数据或复制失败会拒绝，不删除源目录。", "Data directory changes migrate native data and require restart; existing destination data or copy failures are rejected, and source data is retained."), tokens.UIFontSM)
	}
}
func settingsJSONValue(value any, key string) any {
	raw, _ := json.Marshal(value)
	var object map[string]any
	_ = json.Unmarshal(raw, &object)
	parts := strings.Split(key, ".")
	var result any = object
	for _, part := range parts {
		nested, ok := result.(map[string]any)
		if !ok {
			return nil
		}
		result = nested[part]
	}
	return result
}
func (v *View) settingsFieldValue(field settingsField) any {
	snapshot := v.settingsSnapshot()
	if field.client {
		return settingsJSONValue(snapshot.Preferences, field.key)
	}
	return settingsJSONValue(snapshot.Settings, field.key)
}
func settingsString(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}
func (v *View) settingsFieldDisabled(field settingsField) bool {
	s := v.settingsSnapshot()
	if s.Saving || s.Loading || v.deps.Settings == nil {
		return true
	}
	if field.client && !s.PreferencesLoaded || !field.client && !s.Loaded {
		return true
	}
	switch field.key {
	case "notificationSoundEnabled":
		return !s.Preferences.NotificationEnabled
	case "taskAutoArchiveOlderThanDays":
		return !s.Settings.TaskAutoArchiveEnabled
	case "closeToTrayOnWindows", "integratedTerminalShell":
		return runtime.GOOS != "windows"
	}
	return false
}
func (v *View) settingsFieldControl(c *ui.Context, p theme.Palette, field settingsField) {
	label := v.settingsText(field.zh, field.en)
	value := v.settingsFieldValue(field)
	disabled := v.settingsFieldDisabled(field)
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		v.settingsLabel(c, p, label, tokens.UIFontBase)
		switch field.kind {
		case "bool":
			selected, _ := value.(bool)
			if ui.Checkbox(c, &selected, label).Label(label).FontSize(float32(v.uiFontSize(tokens.UIFontBase))).Disabled(disabled).Changed() {
				v.commitSettingsField(field, selected)
			}
		case "enum":
			selected := settingsString(value)
			options := append([]string{}, field.options...)
			found := false
			for _, option := range options {
				if selected == option {
					found = true
				}
			}
			if selected != "" && !found {
				options = append(options, selected)
			}
			if ui.Select(c, &selected, options).Label(label).Height(float32(tokens.ControlHeight8)).FontSize(float32(v.uiFontSize(tokens.UIFontBase))).Disabled(disabled).Changed() {
				var next any = selected
				if field.key == "taskAutoArchiveOlderThanDays" {
					number, _ := strconv.Atoi(selected)
					next = number
				}
				v.commitSettingsField(field, next)
			}
		case "shell":
			v.settingsShellField(c, p, field, disabled)
		case "model":
			v.settingsModelField(c, p, field, disabled)
		default:
			v.settingsTextField(c, p, field, settingsString(value), disabled)
		}
	})
}
func (v *View) settingsTextField(c *ui.Context, p theme.Palette, field settingsField, current string, disabled bool) {
	draft := v.state.settings.drafts[field.key]
	if draft == nil {
		draft = &settingsDraft{value: current, baseline: current}
		v.state.settings.drafts[field.key] = draft
	}
	// 仅干净草稿跟随新快照；保存失败不覆盖用户正在编辑的内容。
	if draft.value == current {
		draft.baseline = current
	}
	if draft.value == draft.baseline && draft.baseline != current {
		draft.value = current
		draft.baseline = current
	}
	previousFocus := draft.focused
	input := ui.TextInput(c, &draft.value).Label("field:"+field.key).Height(float32(tokens.ControlHeight8)).
		FontSize(float32(v.uiFontSize(tokens.UIFontBase))).Background(p.MustColor(tokens.ColorInput)).
		TextColor(p.MustColor(tokens.ColorForeground)).Border(1, p.MustColor(tokens.ColorInputBorder)).Radius(float32(tokens.RadiusLG)).Disabled(disabled)
	if field.kind == "folder" {
		input.ReadOnly(true)
	}
	if field.kind == "font" {
		input.HandleInput(func(event ui.InputEvent) bool {
			if event.Kind == ui.InputKeyDown && !event.Repeat && event.Key == ui.KeyEscape {
				draft.value = current
				draft.error = ""
				return true
			}
			return false
		})
	}
	draft.focused = input.Focused()
	dirty := strings.TrimSpace(draft.value) != current
	submit := input.Submitted() || field.kind == "font" && previousFocus && !draft.focused && dirty
	ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
		if field.kind == "folder" && v.settingsButton(c, p, v.settingsText("选择目录", "Browse"), "", disabled || v.state.settings.picking) {
			v.pickSettingsFolder()
		}
		if v.settingsButton(c, p, v.settingsText("保存", "Save"), "save:"+field.key, disabled || !dirty || v.state.settings.picking) {
			submit = true
		}
	})
	if submit && !disabled && dirty {
		next := strings.TrimSpace(draft.value)
		var result any = next
		if field.kind == "font" {
			number, err := strconv.ParseFloat(next, 64)
			if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
				draft.value = current
				return
			}
			number = math.Max(12, math.Min(20, math.Round(number)))
			result = int(number)
			draft.value = strconv.Itoa(int(number))
		}
		if field.key == "httpProxyNoProxy" {
			parts := []string{}
			for _, part := range strings.Split(next, ",") {
				if part = strings.TrimSpace(part); part != "" {
					parts = append(parts, part)
				}
			}
			result = strings.Join(parts, ",")
		}
		if v.commitSettingsField(field, result) {
			draft.error = ""
		} else {
			draft.error = v.settingsText("未接受保存，请检查错误或稍后重试。", "Save was not accepted; check errors or retry.")
		}
	}
	if draft.error != "" {
		v.settingsLabel(c, p, draft.error, tokens.UIFontSM)
	}
}
func (v *View) commitSettingsField(field settingsField, value any) bool {
	if v.deps.Settings == nil {
		return false
	}
	if field.kind == "folder" {
		return v.deps.Settings.UpdateDataBaseDir(settingsString(value))
	}
	if !field.client {
		return v.deps.Settings.Update(contracts.SettingsPatch{field.key: value})
	}
	if field.key == "localePreference" {
		systemLocale := v.settingsSnapshot().Settings.Locale
		if v.deps.SystemLocale != nil {
			systemLocale = v.deps.SystemLocale()
		}
		return v.deps.Settings.UpdateLocalePreference(settingsString(value), systemLocale)
	}
	// 每次提交从 owner 最新快照构造，不持有另一份已接受的偏好状态。
	preferences := v.settingsSnapshot().Preferences
	switch field.key {
	case "interfaceMode":
		preferences.InterfaceMode = contracts.NormalizeInterfaceMode(settingsString(value))
	case "theme":
		preferences.Theme = settingsString(value)
	case "uiFontSizePx":
		preferences.UIFontSizePx = value.(int)
	case "notificationEnabled":
		preferences.NotificationEnabled = value.(bool)
	case "notificationSoundEnabled":
		preferences.NotificationSoundEnabled = value.(bool)
	case "codePreviewSettings.lightTheme":
		preferences.CodePreviewSettings.LightTheme = settingsString(value)
	case "codePreviewSettings.darkTheme":
		preferences.CodePreviewSettings.DarkTheme = settingsString(value)
	case "codePreviewSettings.showLineNumbers":
		preferences.CodePreviewSettings.ShowLineNumbers = value.(bool)
	case "codePreviewSettings.wrapLongLines":
		preferences.CodePreviewSettings.WrapLongLines = value.(bool)
	case "codePreviewSettings.fontSizePx":
		preferences.CodePreviewSettings.FontSizePx = value.(int)
	default:
		return false
	}
	return v.deps.Settings.UpdatePreferences(preferences)
}
func (v *View) settingsShellField(c *ui.Context, p theme.Palette, field settingsField, disabled bool) {
	snapshot := v.settingsSnapshot()
	selected := "auto"
	shell := snapshot.Settings.IntegratedTerminalShell
	options := []string{"auto"}
	values := map[string]contracts.SettingsTerminalShell{}
	for _, item := range snapshot.ShellOptions {
		label := item.Label + " · " + item.ID
		options = append(options, label)
		values[label] = item
		if shell != nil && shell.ID == item.ID {
			selected = label
		}
	}
	if shell != nil && shell.Mode == "shell" && selected == "auto" {
		selected = shell.Label + " · " + shell.ID
		options = append(options, selected)
		values[selected] = *shell
	}
	if ui.Select(c, &selected, options).Label(v.settingsText(field.zh, field.en)).FontSize(float32(v.uiFontSize(tokens.UIFontBase))).Disabled(disabled || snapshot.CatalogLoading).Changed() {
		if selected == "auto" {
			v.commitSettingsField(field, contracts.SettingsTerminalShell{Mode: "auto"})
		} else if value, ok := values[selected]; ok {
			v.commitSettingsField(field, value)
		}
	}
	if snapshot.CatalogError != "" {
		v.settingsLabel(c, p, snapshot.CatalogError, tokens.UIFontSM)
	}
}
func (v *View) settingsModelField(c *ui.Context, p theme.Palette, field settingsField, disabled bool) {
	snapshot := v.settingsSnapshot()
	inherit := v.settingsText("跟随当前会话", "Follow current session")
	selected := inherit
	options := []string{inherit}
	values := map[string]contracts.SettingsModelSelection{}
	for _, model := range snapshot.ModelCatalog.Models {
		label := model.ProviderID + " / " + model.ModelID
		options = append(options, label)
		values[label] = contracts.SettingsModelSelection{ProviderID: model.ProviderID, ModelID: model.ModelID}
	}
	if model := snapshot.Settings.GitCommitMessageModelSelection; model != nil {
		selected = model.ProviderID + " / " + model.ModelID
		if _, ok := values[selected]; !ok {
			options = append(options, selected)
		}
		values[selected] = *model
	}
	if ui.Select(c, &selected, options).Label(v.settingsText(field.zh, field.en)).FontSize(float32(v.uiFontSize(tokens.UIFontBase))).Disabled(disabled || snapshot.CatalogLoading).Changed() {
		if selected == inherit {
			v.commitSettingsField(field, nil)
		} else if value, ok := values[selected]; ok {
			v.commitSettingsField(field, value)
		}
	}
	if snapshot.CatalogError != "" {
		v.settingsLabel(c, p, snapshot.CatalogError, tokens.UIFontSM)
	}
}
func (v *View) pickSettingsFolder() {
	callback := v.deps.OpenSettingsFolder
	if callback == nil {
		v.state.settings.error = v.settingsText("目录选择器未接线。", "Folder picker is not connected.")
		return
	}
	generation := v.state.settings.generation
	v.state.settings.picking = true
	go func() {
		path, ok := callback()
		v.settingsFolderMu.Lock()
		v.settingsFolderResult = &settingsFolderResult{path: path, ok: ok, generation: generation}
		v.settingsFolderMu.Unlock()
		v.redraw()
	}()
}
func (v *View) reconcileSettingsFolder() {
	v.settingsFolderMu.Lock()
	result := v.settingsFolderResult
	v.settingsFolderResult = nil
	v.settingsFolderMu.Unlock()
	if result == nil || result.generation != v.state.settings.generation || !v.state.settings.open {
		return
	}
	v.state.settings.picking = false
	if !result.ok || result.path == "" {
		return
	}
	draft := v.state.settings.drafts["dataBaseDir"]
	if draft == nil {
		current := v.settingsSnapshot().Settings.DataBaseDir
		draft = &settingsDraft{value: current, baseline: current}
		v.state.settings.drafts["dataBaseDir"] = draft
	}
	draft.value = result.path
}
