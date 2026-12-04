package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

func TestModelProviderAddAndEditModel(t *testing.T) {
	service := newProviderUIService(uiProviderView(1, true))
	controller := providerUIController(t, service)
	deps := testDeps()
	deps.ModelProvider = controller
	view := New(deps)
	view.openSettings("modelProvider")
	// 添加模型：先按智能配置创建，避免要求用户手工推导隐藏叶子。
	view.state.settings.providers.selected = "p"
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	if err := tester.Click("model-add:p"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if _, ok := tester.Find("添加模型"); !ok {
		t.Fatal("添加模型对话框未打开")
	}
	if err := tester.Click("model:editor:id"); err != nil {
		t.Fatal(err)
	}
	tester.Type("new-model")
	tester.Frame()
	if err := tester.Click("model-editor-save"); err != nil {
		t.Fatal(err)
	}
	waitProviderFrames(t, tester, func() bool {
		return !controller.Snapshot().Saving && view.state.settings.providers.editor == nil
	})
	service.mu.Lock()
	add := service.lastAdd
	service.mu.Unlock()
	if add.ModelID != "new-model" || !add.UseRecommended || add.Config.Enabled == nil || !*add.Config.Enabled {
		t.Fatalf("添加模型请求=%+v", add)
	}

	// 编辑已有模型：关闭智能配置后固定参数写入。
	if err := tester.Click("model:edit:p:m"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if err := tester.Click("智能配置"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if err := tester.Click("model:editor:contextWindow"); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Type("32000")
	if err := tester.Click("model:editor:maxOutputTokens"); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Type("4096")
	if err := tester.Click("model:editor:reasoningLevels"); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Type("low, high")
	if err := tester.Click("model:editor:reasoningMap"); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Type("{}")
	tester.Frame()
	if err := tester.Click("model-editor-save"); err != nil {
		t.Fatal(err)
	}
	waitProviderFrames(t, tester, func() bool {
		return !controller.Snapshot().Saving && view.state.settings.providers.editor == nil
	})
	service.mu.Lock()
	draft := service.lastDraft
	service.mu.Unlock()
	if !draft.Config.Manual || draft.Config.ContextWindow == nil || *draft.Config.ContextWindow != 32000 ||
		draft.Config.MaxOutputTokens == nil || *draft.Config.MaxOutputTokens != 4096 {
		t.Fatalf("模型固定配置=%+v", draft)
	}
	if len(draft.Config.ReasoningLevels) != 2 || draft.Config.ReasoningMap == nil {
		t.Fatalf("模型推理配置=%+v", draft.Config)
	}
}

func TestModelProviderConnectivityAndDelete(t *testing.T) {
	service := newProviderUIService(uiProviderView(1, true))
	service.test = contracts.ProviderConnectivityResult{Success: true}
	controller := providerUIController(t, service)
	deps := testDeps()
	if err := deps.Workspaces.AddScope(contracts.WorkspaceScope{WorkspacePath: "/tmp/nd32-ui", WorkspacePurpose: contracts.WorkspacePurposeProject}); err != nil {
		t.Fatal(err)
	}
	deps.ModelProvider = controller
	view := New(deps)
	view.openSettings("modelProvider")
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	if err := tester.Click("model:test:p:m"); err != nil {
		t.Fatal(err)
	}
	waitProviderUI(t, func() bool {
		return controller.Snapshot().Tests[app.ProviderTestKey("p", "m")].Success
	})
	tester.Frame()
	if _, ok := tester.Find("连接成功"); !ok {
		t.Fatal("连接测试成功未展示")
	}
	service.mu.Lock()
	lastTest := service.lastTest
	service.mu.Unlock()
	if lastTest.WorkspacePath != "/tmp/nd32-ui" || lastTest.ProviderID != "p" || lastTest.ModelID != "m" {
		t.Fatalf("连接测试输入=%+v", lastTest)
	}

	if err := tester.Click("provider-delete:p"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if _, ok := tester.Find("删除供应商"); !ok {
		t.Fatal("删除供应商确认框未打开")
	}
	if err := tester.Click("provider-delete-confirm"); err != nil {
		t.Fatal(err)
	}
	waitProviderUI(t, func() bool { return !controller.Snapshot().Saving && service.deleted })
	tester.Frame()
	if len(controller.Snapshot().View.Providers) != 0 {
		t.Fatal("删除供应商后视图仍有供应商")
	}
	if _, ok := tester.Find("暂无自定义模型供应商"); !ok {
		t.Fatal("删除后未回到空态")
	}
}
