package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

type settingsUIService struct {
	mu          sync.Mutex
	settings    contracts.AppSettings
	preferences contracts.ClientPreferences
	reject      bool
	writes      int
}

func newSettingsUIService() *settingsUIService {
	return &settingsUIService{settings: contracts.DefaultAppSettings(), preferences: contracts.DefaultClientPreferences()}
}
func (s *settingsUIService) Get(context.Context) (contracts.AppSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings.Clone(), nil
}
func (s *settingsUIService) Update(_ context.Context, patch contracts.SettingsPatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writes++
	if s.reject {
		return errors.New("保存被拒绝")
	}
	raw, _ := json.Marshal(s.settings)
	var value map[string]any
	_ = json.Unmarshal(raw, &value)
	for key, next := range patch {
		value[key] = next
	}
	raw, _ = json.Marshal(value)
	return json.Unmarshal(raw, &s.settings)
}
func (s *settingsUIService) UpdateDataBaseDir(_ context.Context, path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reject {
		return errors.New("迁移失败")
	}
	s.settings.DataBaseDir = path
	return nil
}
func (s *settingsUIService) Load(context.Context) (contracts.ClientPreferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.preferences, nil
}
func (s *settingsUIService) Save(_ context.Context, p contracts.ClientPreferences) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reject {
		return errors.New("偏好保存被拒绝")
	}
	s.preferences = p
	return nil
}
func settingsUITestController(t *testing.T, service *settingsUIService) *app.SettingsController {
	t.Helper()
	controller := app.NewSettingsController(service, service, nil)
	t.Cleanup(controller.Close)
	controller.Load()
	waitSettingsUI(t, func() bool { s := controller.Snapshot(); return s.Loaded && s.PreferencesLoaded && !s.Loading })
	return controller
}
func waitSettingsUI(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("等待设置异步结果超时")
}
func settingsUIWaitSave(t *testing.T, controller *app.SettingsController) {
	t.Helper()
	waitSettingsUI(t, func() bool { return !controller.Snapshot().Saving })
}
func settingsUIField(key string) settingsField {
	for _, field := range append(append([]settingsField{}, generalSettingsFields...), appearanceSettingsFields...) {
		if field.key == key {
			return field
		}
	}
	return settingsField{}
}

func TestSettingsHeadlessSaveRejectAndControllerRestart(t *testing.T) {
	service := newSettingsUIService()
	controller := settingsUITestController(t, service)
	deps := testDeps()
	deps.Settings = controller
	view := New(deps)
	view.openSettings("general")
	// 只渲染目标正式控件以直接覆盖文本输入、Enter提交和失败草稿保留。
	tester := ui.NewTester(func(c *ui.Context) { view.settingsFieldControl(c, theme.ZaiLight(), settingsUIField("httpProxy")) }, 700, 300)
	tester.Frame()
	if err := tester.Click("field:httpProxy"); err != nil {
		t.Fatal(err)
	}
	tester.Type(" http://127.0.0.1:8123 ")
	tester.Key(0, ui.KeyEnter)
	settingsUIWaitSave(t, controller)
	tester.Frame()
	if got := controller.Snapshot().Settings.HttpProxy; got != "http://127.0.0.1:8123" {
		t.Fatalf("代理提交=%q", got)
	}
	service.mu.Lock()
	service.reject = true
	service.mu.Unlock()
	tester.Click("field:httpProxy")
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Type("http://127.0.0.1:9000")
	tester.Key(0, ui.KeyEnter)
	settingsUIWaitSave(t, controller)
	tester.Frame()
	if got := view.state.settings.drafts["httpProxy"].value; got != "http://127.0.0.1:9000" {
		t.Fatalf("失败丢失草稿=%q", got)
	}
	if controller.Snapshot().Settings.HttpProxy != "http://127.0.0.1:8123" {
		t.Fatal("失败改变生效投影")
	}
	if controller.Snapshot().OperationError == "" {
		t.Fatal("失败没有错误投影")
	}
	restarted := settingsUITestController(t, service)
	if restarted.Snapshot().Settings.HttpProxy != "http://127.0.0.1:8123" {
		t.Fatal("重建controller未恢复成功持久快照")
	}
}

func TestSettingsHeadlessAppearanceFontCommitEscapeBlurAndIndependentPreview(t *testing.T) {
	service := newSettingsUIService()
	controller := settingsUITestController(t, service)
	deps := testDeps()
	deps.Settings = controller
	view := New(deps)
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Children(func() {
			view.settingsFieldControl(c, theme.ZaiLight(), settingsUIField("uiFontSizePx"))
			view.settingsButton(c, theme.ZaiLight(), "blur-target", "", false)
		})
	}, 600, 300)
	tester.Frame()
	tester.Click("field:uiFontSizePx")
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Type("20")
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if controller.Snapshot().Preferences.UIFontSizePx != 14 || view.state.settings.drafts["uiFontSizePx"].value != "14" {
		t.Fatal("Escape应还原而不提交")
	}
	tester.Click("field:uiFontSizePx")
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Type("18.4")
	tester.Click("blur-target")
	settingsUIWaitSave(t, controller)
	tester.Frame()
	if controller.Snapshot().Preferences.UIFontSizePx != 18 {
		t.Fatal("blur未round提交UI字号")
	}
	if view.previewFontSize("new-code-tab") != 12 {
		t.Fatal("UI字号改变了独立代码字号")
	}
	if view.uiFontSize(tokens.UIFontSM) != 16 {
		t.Fatal("UI角色字号未消费owner")
	}
	preferences := controller.Snapshot().Preferences
	preferences.Theme = "zai-dark"
	preferences.CodePreviewSettings.FontSizePx = 20
	preferences.CodePreviewSettings.ShowLineNumbers = false
	preferences.CodePreviewSettings.WrapLongLines = true
	preferences.CodePreviewSettings.DarkTheme = "zai-light"
	if !controller.UpdatePreferences(preferences) {
		t.Fatal("偏好提交未接受")
	}
	settingsUIWaitSave(t, controller)
	if view.palette().Mode() != theme.ModeDark || view.codePalette(view.palette()).Mode() != theme.ModeLight {
		t.Fatal("独立代码主题未消费")
	}
	if view.previewFontSize("new-code-tab") != 20 || !view.previewWrap("new-code-tab") {
		t.Fatal("独立代码字号/wrap未消费")
	}
	preview := ui.NewTester(func(c *ui.Context) { view.renderSettingsCode(c, view.palette(), "go", []string{"func main() {}"}) }, 600, 200)
	preview.Frame()
	if _, ok := preview.Find("1"); ok {
		t.Fatal("关闭行号后仍显示行号")
	}
	legacy := New(testDeps())
	if legacy.previewFontSize("legacy") != int(tokens.CodeDefaultFontSize) {
		t.Fatal("未装配Settings时不能改变ND24默认14")
	}
	restarted := settingsUITestController(t, service)
	if restarted.Snapshot().Preferences.CodePreviewSettings != preferences.CodePreviewSettings {
		t.Fatal("代码偏好重建未恢复")
	}
}

func TestSettingsHeadlessRecordingConflictCancelConfirmAndFailedPersistence(t *testing.T) {
	service := newSettingsUIService()
	controller := settingsUITestController(t, service)
	deps := testDeps()
	deps.Settings = controller
	shortcuts := app.NewShortcutControllerForPlatform(nil, false)
	deps.Shortcuts = shortcuts
	controller.SetSettingsHook(func(settings contracts.AppSettings) { shortcuts.SetOverrides(settings.ShortcutBindings) })
	var exclusive []bool
	deps.SetShortcutRecordingActive = func(active bool) { exclusive = append(exclusive, active) }
	view := New(deps)
	view.openSettings("shortcuts")
	settingsUIWaitSave(t, controller)
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	tester.Click("record:openSettings:0")
	tester.Frame()
	tester.Key(ui.Ctrl, ui.KeyK)
	tester.Frame()
	if view.state.centerOpen {
		t.Fatal("录制期间触发命令中心")
	}
	if view.state.settings.conflict == nil {
		t.Fatal("occupied未要求确认")
	}
	tester.Click("取消")
	tester.Frame()
	if service.writes != 0 {
		t.Fatal("取消冲突仍写盘")
	}
	tester.Click("record:openSettings:0")
	tester.Frame()
	tester.Key(ui.Ctrl, ui.KeyK)
	tester.Frame()
	tester.Click("确认抢绑")
	settingsUIWaitSave(t, controller)
	tester.Frame()
	if bindings := shortcuts.BindingsFor(contracts.ShortcutCommandOpenCommandCenter); len(bindings) != 1 || bindings[0] != "CmdOrCtrl+Shift+p" {
		t.Fatalf("抢绑删除了其他绑定=%v", bindings)
	}
	if bindings := shortcuts.BindingsFor(contracts.ShortcutCommandOpenSettings); len(bindings) != 1 || bindings[0] != "CmdOrCtrl+k" {
		t.Fatalf("确认抢绑未生效=%v", bindings)
	}
	service.mu.Lock()
	service.reject = true
	service.mu.Unlock()
	tester.Click("record:openSettings:0")
	tester.Frame()
	tester.Key(ui.Ctrl|ui.Alt, ui.KeyG)
	tester.Frame()
	settingsUIWaitSave(t, controller)
	if shortcuts.BindingsFor(contracts.ShortcutCommandOpenSettings)[0] != "CmdOrCtrl+k" {
		t.Fatal("保存失败替换生效表")
	}
	view.startSettingsRecording(contracts.ShortcutCommandOpenSettings, 0)
	view.handleSettingsShortcutInput(ui.InputEvent{Kind: ui.InputCompose, Text: "中"})
	view.handleSettingsShortcutInput(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyJ, Mods: ui.Ctrl})
	if !view.settingsKeyboardExclusive() {
		t.Fatal("IME录入了键")
	}
	view.releaseSettingsKeyboard()
	for i, value := range exclusive {
		if i > 0 && value == exclusive[i-1] {
			t.Fatal("独占回调非幂等")
		}
	}
}

func TestSettingsFolderDraftCancellationLateResultAndSave(t *testing.T) {
	service := newSettingsUIService()
	controller := settingsUITestController(t, service)
	deps := testDeps()
	deps.Settings = controller
	picked := filepath.Join(t.TempDir(), "chosen")
	results := make(chan settingsFolderResult, 1)
	deps.OpenSettingsFolder = func() (string, bool) { result := <-results; return result.path, result.ok }
	view := New(deps)
	view.openSettings("general")
	view.state.settings.drafts["dataBaseDir"] = &settingsDraft{}
	view.pickSettingsFolder()
	results <- settingsFolderResult{path: picked, ok: true}
	waitSettingsUI(t, func() bool { view.reconcileSettingsFolder(); return !view.state.settings.picking })
	if view.state.settings.drafts["dataBaseDir"].value != picked {
		t.Fatal("选择器未产生草稿")
	}
	if controller.Snapshot().Settings.DataBaseDir != "" {
		t.Fatal("选择目录直接写入owner")
	}
	view.pickSettingsFolder()
	results <- settingsFolderResult{ok: false}
	waitSettingsUI(t, func() bool { view.reconcileSettingsFolder(); return !view.state.settings.picking })
	if view.state.settings.drafts["dataBaseDir"].value != picked {
		t.Fatal("取消选择改变草稿")
	}
	if !view.commitSettingsField(settingsUIField("dataBaseDir"), picked) {
		t.Fatal("目录保存未接受")
	}
	settingsUIWaitSave(t, controller)
	if !controller.Snapshot().RestartRequired || controller.Snapshot().Settings.DataBaseDir != picked {
		t.Fatal("迁移保存未投影重启要求")
	}
	view.pickSettingsFolder()
	view.closeSettings()
	results <- settingsFolderResult{path: "late", ok: true}
	waitSettingsUI(t, func() bool {
		view.settingsFolderMu.Lock()
		defer view.settingsFolderMu.Unlock()
		return view.settingsFolderResult != nil
	})
	view.reconcileSettingsFolder()
	if len(view.state.settings.drafts) != 0 {
		t.Fatal("关闭页迟到目录结果恢复草稿")
	}
}

func TestSettingsLocaleDualOwnerAndExplicitChineseWinsOldEnglish(t *testing.T) {
	service := newSettingsUIService()
	controller := settingsUITestController(t, service)
	deps := testDeps()
	deps.Settings = controller
	deps.SystemLocale = func() string { return "en-GB" }
	view := New(deps)
	if !view.commitSettingsField(settingsUIField("localePreference"), "en-US") {
		t.Fatal("语言提交未接受")
	}
	settingsUIWaitSave(t, controller)
	if controller.Snapshot().Settings.Locale != "en-US" || controller.Snapshot().Preferences.LocalePreference != "en-US" {
		t.Fatal("语言两owner未对账")
	}
	if !view.commitSettingsField(settingsUIField("localePreference"), "zh-CN") {
		t.Fatal("中文提交未接受")
	}
	settingsUIWaitSave(t, controller)
	if view.settingsText("设置", "Settings") != "设置" {
		t.Fatal("中文不能被旧英文服务投影覆盖")
	}
	if !view.commitSettingsField(settingsUIField("localePreference"), "system") {
		t.Fatal("系统语言提交未接受")
	}
	settingsUIWaitSave(t, controller)
	if controller.Snapshot().Settings.Locale != "en-US" || controller.Snapshot().Preferences.LocalePreference != "system" {
		t.Fatal("系统语言未保留偏好语义")
	}
}

func TestSettingsMessagePreferencesProjectWithoutDeletingFacts(t *testing.T) {
	service := newSettingsUIService()
	service.settings.MessageStreamShowReasoning = false
	service.settings.MessageStreamShowTodos = false
	controller := settingsUITestController(t, service)
	deps := testDeps()
	deps.Settings = controller
	view := New(deps)
	reasoning := contracts.ConversationRow{Kind: contracts.RowReasoning}
	todo := contracts.ConversationRow{Kind: contracts.RowToolCall, ToolName: "TodoWrite"}
	read := contracts.ConversationRow{Kind: contracts.RowToolCall, ToolName: "Read"}
	bash := contracts.ConversationRow{Kind: contracts.RowToolCall, ToolName: "Bash"}
	edit := contracts.ConversationRow{Kind: contracts.RowToolCall, ToolName: "Edit"}
	if view.showSettingsWorkRow(reasoning) || view.showSettingsWorkRow(todo) {
		t.Fatal("隐藏偏好未消费")
	}
	if view.settingsToolGroup(read) != "explore" || view.settingsToolGroup(bash) != "terminal" || view.settingsToolGroup(edit) != "" {
		t.Fatal("三类分组默认未消费")
	}
	patch := contracts.SettingsPatch{"messageStreamShowReasoning": true, "messageStreamShowTodos": true, "toolGroupingExploreEnabled": false, "toolGroupingTerminalEnabled": false, "toolGroupingChangesEnabled": true}
	controller.Update(patch)
	settingsUIWaitSave(t, controller)
	if !view.showSettingsWorkRow(reasoning) || !view.showSettingsWorkRow(todo) || view.settingsToolGroup(read) != "" || view.settingsToolGroup(bash) != "" || view.settingsToolGroup(edit) != "changes" {
		t.Fatal("更新后的五个显示偏好未全部消费")
	}
	if reasoning.Kind != contracts.RowReasoning || todo.ToolName != "TodoWrite" {
		t.Fatal("显示派生不能删除运行事实")
	}
}
