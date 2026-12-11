package workbench

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

func TestPluginSettingsNavigationAndStoreList(t *testing.T) {
	view, tester, controller, _, _ := newPluginUITest(t)
	defer controller.Close()
	waitPluginUIIdle(t, tester, controller)
	for _, text := range []string{"插件商店", "已安装", "管理已安装", "精选", "PDF 工具", "notes", "legacy"} {
		if _, ok := tester.Find(text); !ok && !tester.HasText(text) {
			t.Fatalf("商店列表缺少 %q", text)
		}
	}
	if got := view.state.settings.section; got != "plugin" {
		t.Fatalf("分区未切换: %q", got)
	}
	// 切换到个人分段。
	if err := tester.Click("个人"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText("团队市场") || !tester.HasText("team-widget") {
		t.Fatal("个人分段未展示个人市场与插件")
	}
}

func TestPluginStoreSearchFilter(t *testing.T) {
	view, tester, controller, _, _ := newPluginUITest(t)
	defer controller.Close()
	waitPluginUIIdle(t, tester, controller)
	view.state.settings.plugins.query = "notes"
	tester.Frame()
	if !tester.HasText("notes") || !tester.HasText("搜索结果") {
		t.Fatal("搜索未命中 notes")
	}
	if tester.HasText("team-widget") {
		t.Fatal("搜索结果不应包含未命中的团队插件")
	}
}

func TestPluginDetailTrialPrefillsDraft(t *testing.T) {
	view, tester, controller, _, drafts := newPluginUITest(t)
	defer controller.Close()
	waitPluginUIIdle(t, tester, controller)
	if err := tester.Click("查看 PDF 工具"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	for _, text := range []string{"PDF 工具", "demo-skill", "插件配置", "示例提示词"} {
		if !tester.HasText(text) {
			t.Fatalf("详情缺少 %q", text)
		}
	}
	if err := tester.Click("试用"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if view.state.settings.open {
		t.Fatal("试用后应关闭设置")
	}
	scope := contracts.NewDraftScope(contracts.PaneWorkspaceScope{WorkspacePath: "/tmp/nd34-workspace"}, "")
	draft := drafts.Snapshot(scope)
	if !strings.Contains(draft.Text, "plugin://pdf@zcode-plugins-official") {
		t.Fatalf("草稿未预填插件 mention: %q", draft.Text)
	}
}

func TestPluginDetailExamplePromptPrefillsPrompt(t *testing.T) {
	view, tester, controller, _, drafts := newPluginUITest(t)
	defer controller.Close()
	waitPluginUIIdle(t, tester, controller)
	if err := tester.Click("查看 PDF 工具"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if err := tester.Click("示例提示词 Summarize this pdf"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if view.state.settings.open {
		t.Fatal("示例提示词应关闭设置")
	}
	scope := contracts.NewDraftScope(contracts.PaneWorkspaceScope{WorkspacePath: "/tmp/nd34-workspace"}, "")
	draft := drafts.Snapshot(scope)
	if !strings.Contains(draft.Text, "Summarize this pdf") || !strings.Contains(draft.Text, "plugin://") {
		t.Fatalf("示例提示词未预填: %q", draft.Text)
	}
}

func TestPluginManageToggleAndUninstall(t *testing.T) {
	_, tester, controller, gateway, _ := newPluginUITest(t)
	defer controller.Close()
	waitPluginUIIdle(t, tester, controller)
	if err := tester.Click("管理已安装"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText("管理已安装") || !tester.HasText("已启用") {
		t.Fatal("管理视图缺少状态")
	}
	if err := tester.Click("停用 PDF 工具"); err != nil {
		t.Fatal(err)
	}
	waitPluginUI(t, tester, controller, func(snapshot app.PluginStoreSnapshot) bool { return snapshot.Busy == "" })
	gateway.mu.Lock()
	enabled := append([]string(nil), gateway.enabled...)
	gateway.mu.Unlock()
	if len(enabled) != 1 || enabled[0] != "pdf@zcode-plugins-official" {
		t.Fatalf("启停调用错误: %#v", enabled)
	}
	if err := tester.Click("卸载 PDF 工具"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText("确定卸载 PDF 工具？") {
		t.Fatal("缺少卸载确认")
	}
	if err := tester.Click("确认卸载"); err != nil {
		t.Fatal(err)
	}
	waitPluginUI(t, tester, controller, func(snapshot app.PluginStoreSnapshot) bool { return snapshot.Busy == "" })
	gateway.mu.Lock()
	defer gateway.mu.Unlock()
	if len(gateway.uninstalled) != 1 || gateway.uninstalled[0] != "pdf@zcode-plugins-official" {
		t.Fatalf("卸载调用错误: %#v", gateway.uninstalled)
	}
}

func TestPluginSourcesRefreshRemoveAndAdd(t *testing.T) {
	view, tester, controller, gateway, _ := newPluginUITest(t)
	defer controller.Close()
	waitPluginUIIdle(t, tester, controller)
	if err := tester.Click("市场源"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText("ZCode 官方市场") || !tester.HasText("团队市场") {
		t.Fatal("市场源弹层缺少来源")
	}
	if _, ok := tester.Find("移除市场 zcode-plugins-official"); ok {
		t.Fatal("官方市场不应可移除")
	}
	if err := tester.Click("移除市场 team-market"); err != nil {
		t.Fatal(err)
	}
	waitPluginUI(t, tester, controller, func(snapshot app.PluginStoreSnapshot) bool { return snapshot.Busy == "" })
	gateway.mu.Lock()
	removed := append([]string(nil), gateway.removeSources...)
	gateway.mu.Unlock()
	if len(removed) != 1 || removed[0] != "team-market" {
		t.Fatalf("移除市场调用错误: %#v", removed)
	}
	// 打开新建市场源并添加。
	if err := tester.Click("新建市场源"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	view.state.settings.plugins.addSource = "https://example.com/market.git"
	tester.Frame()
	if err := tester.Click("添加"); err != nil {
		t.Fatal(err)
	}
	waitPluginUI(t, tester, controller, func(snapshot app.PluginStoreSnapshot) bool { return snapshot.Busy == "" })
	gateway.mu.Lock()
	defer gateway.mu.Unlock()
	if len(gateway.addSources) != 1 || gateway.addSources[0] != "https://example.com/market.git" {
		t.Fatalf("添加市场调用错误: %#v", gateway.addSources)
	}
}

func TestPluginConfigSaveAndClear(t *testing.T) {
	view, tester, controller, gateway, _ := newPluginUITest(t)
	defer controller.Close()
	waitPluginUIIdle(t, tester, controller)
	if err := tester.Click("查看 PDF 工具"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	// 草稿由渲染初始化；修改 token 并清空 limit。
	values := view.state.settings.plugins.configDrafts["pdf@zcode-plugins-official"]
	if values == nil || values["token"] == nil {
		t.Fatal("配置草稿未初始化")
	}
	*values["token"] = "new-token"
	if err := tester.Click("清除 limit"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if err := tester.Click("保存配置 PDF 工具"); err != nil {
		t.Fatal(err)
	}
	waitPluginUI(t, tester, controller, func(snapshot app.PluginStoreSnapshot) bool { return snapshot.Busy == "" })
	gateway.mu.Lock()
	defer gateway.mu.Unlock()
	if len(gateway.configured) != 1 {
		t.Fatalf("配置调用次数=%d", len(gateway.configured))
	}
	options := gateway.configured[0]
	if options["token"] != "new-token" || options["enabled"] != true {
		t.Fatalf("配置值错误: %#v", options)
	}
	if _, exists := options["limit"]; exists {
		t.Fatal("清空项不应出现在 options")
	}
	if len(gateway.clearKeys) != 1 || len(gateway.clearKeys[0]) != 1 || gateway.clearKeys[0][0] != "limit" {
		t.Fatalf("清空键错误: %#v", gateway.clearKeys)
	}
}

func TestPluginSettingsUnavailableWithoutController(t *testing.T) {
	deps := testDeps()
	deps.Workspaces.AddScope(contracts.WorkspaceScope{WorkspacePath: "/tmp/nd34", WorkspacePurpose: contracts.WorkspacePurposeProject})
	view := New(deps)
	view.openSettings("plugin")
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	if !tester.HasText("插件服务不可用。") {
		t.Fatal("未接线时插件分区应明确提示不可用")
	}
}

func TestPluginSettingsWithoutWorkspace(t *testing.T) {
	gateway := &pluginUIGateway{overview: pluginUIOverview(), known: true}
	controller := app.NewPluginStoreController(gateway, nil)
	defer controller.Close()
	deps := testDeps()
	deps.Plugins = controller
	view := New(deps)
	view.openSettings("plugin")
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	if !tester.HasText("打开工作区后可管理插件。") {
		t.Fatal("无 workspace 时应提示先打开工作区")
	}
}
