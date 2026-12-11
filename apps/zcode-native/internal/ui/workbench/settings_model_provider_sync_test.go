package workbench

import (
	"context"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// modelProviderSyncGateway 是 ports.ProviderConfigSyncGateway 的 fake。
//
// 它只记录调用次数并返回测试注入的结果；上传可用 gate 阻塞，以便在渲染帧里
// 观察 busy 状态。实现该接口即验证模型供应商页确实经由 ports 端口取数。
type modelProviderSyncGateway struct {
	mu sync.Mutex

	status      contracts.ConfigSyncStatus
	statusCalls int

	uploadOutcome contracts.ConfigSyncUploadOutcome
	uploadErr     error
	uploadCalls   int
	uploadConfirm []bool
	uploadGate    <-chan struct{}
}

var _ ports.ProviderConfigSyncGateway = (*modelProviderSyncGateway)(nil)

func (g *modelProviderSyncGateway) ConfigSyncStatus(context.Context) (contracts.ConfigSyncStatus, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.statusCalls++
	return g.status, nil
}

func (g *modelProviderSyncGateway) ListConfigSyncBackups(context.Context) (contracts.ConfigSyncBackupList, error) {
	return contracts.ConfigSyncBackupList{}, nil
}

func (g *modelProviderSyncGateway) RestoreConfigSyncBackup(context.Context, string) (contracts.ConfigSyncRestoreOutcome, error) {
	return contracts.ConfigSyncRestoreOutcome{}, nil
}

func (g *modelProviderSyncGateway) SyncConfigToGist(ctx context.Context, confirmSecretUpload bool) (contracts.ConfigSyncUploadOutcome, error) {
	g.mu.Lock()
	g.uploadCalls++
	g.uploadConfirm = append(g.uploadConfirm, confirmSecretUpload)
	gate := g.uploadGate
	outcome, err := g.uploadOutcome, g.uploadErr
	g.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
		}
	}
	return outcome, err
}

func (g *modelProviderSyncGateway) PreviewConfigFromGist(context.Context) (contracts.ConfigSyncPreviewOutcome, error) {
	return contracts.ConfigSyncPreviewOutcome{}, nil
}

func (g *modelProviderSyncGateway) ApplyConfigFromGist(context.Context, string, int, bool) (contracts.ConfigSyncApplyOutcome, error) {
	return contracts.ConfigSyncApplyOutcome{}, nil
}

func (g *modelProviderSyncGateway) statusCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.statusCalls
}

func (g *modelProviderSyncGateway) uploadState() (int, []bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.uploadCalls, append([]bool(nil), g.uploadConfirm...)
}

func (g *modelProviderSyncGateway) uploadCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.uploadCalls
}

// newModelProviderSyncController 用 fake gateway 构造与「同步配置」分区共享的
// SyncConfigController；模型供应商页只消费它的投影。
func newModelProviderSyncController(t *testing.T, gateway ports.ProviderConfigSyncGateway) *app.SyncConfigController {
	t.Helper()
	controller := app.NewSyncConfigController(
		&syncUIGithubGateway{account: contracts.GithubAuthAccountState{Connected: false}},
		&syncUISmartGateway{},
		gateway,
		nil,
	)
	t.Cleanup(controller.Close)
	return controller
}

func openModelProviderSyncSettings(t *testing.T, syncController *app.SyncConfigController) (*View, *ui.Tester) {
	t.Helper()
	providerController := providerUIController(t, newProviderUIService(uiProviderView(1, false)))
	deps := testDeps()
	deps.ModelProvider = providerController
	deps.SyncConfig = syncController
	view := New(deps)
	view.openSettings("modelProvider")
	tester := ui.NewTester(view.Content, 1200, 1000)
	tester.Frame()
	return view, tester
}

// TestModelProviderSettingsShowsProviderSyncCard 验证同步卡位于模型供应商页，
// 未连接时给出提示与可用按钮，并能跳转到「同步配置」分区而不重复读取状态。
func TestModelProviderSettingsShowsProviderSyncCard(t *testing.T) {
	gateway := &modelProviderSyncGateway{status: contracts.ConfigSyncStatus{Connected: false}}
	controller := newModelProviderSyncController(t, gateway)
	view, tester := openModelProviderSyncSettings(t, controller)
	waitSyncUIFrames(t, tester, func() bool { return controller.Snapshot().Provider.StatusLoaded })
	tester.Frame()

	if _, ok := tester.Find("Provider 配置同步"); !ok {
		t.Fatal("模型供应商页缺少 Provider 配置同步卡")
	}
	if !tester.HasText("尚未登录 GitHub 账号。") {
		t.Fatal("未连接时缺少登录提示")
	}
	// 上传/下载需要 GitHub 连接，还原需要本地备份；未连接时三者都禁用。
	for _, label := range []string{"上传到 Gist", "从 Gist 下载", "从备份还原"} {
		info, ok := tester.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("缺少按钮 %q", label)
		}
		if !info.Disabled {
			t.Fatalf("未连接时按钮 %q 应禁用", label)
		}
	}
	// 刷新与「去登录」不依赖连接态，应保持可用。
	for _, label := range []string{"刷新", "去登录"} {
		info, ok := tester.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("缺少按钮 %q", label)
		}
		if info.Disabled {
			t.Fatalf("按钮 %q 不应禁用", label)
		}
	}
	if got := gateway.statusCount(); got != 1 {
		t.Fatalf("状态读取次数=%d, want 1", got)
	}

	if err := tester.Click("去登录"); err != nil {
		t.Fatalf("点击去登录失败: %v", err)
	}
	if view.state.settings.section != "modelSmartConfig" {
		t.Fatalf("分区=%q, want modelSmartConfig", view.state.settings.section)
	}
	// 切换分区复用同一控制器；已加载的状态不得重复发起 RPC。
	if got := gateway.statusCount(); got != 1 {
		t.Fatalf("切换分区后重复读取状态: %d", got)
	}
	// 切换分区后渲染同步配置页；Provider 同步卡只属于模型供应商页。
	tester.Frame()
	if !tester.HasText("模型智能配置") {
		t.Fatal("切换后未渲染同步配置分区")
	}
	if _, ok := tester.Find("上传到 Gist"); ok {
		t.Fatal("同步配置分区不应渲染 Provider 同步卡")
	}
}

// TestModelProviderSettingsSecretWarningCancelKeepsSyncState 验证疑似密钥确认弹窗
// 取消后不重发上传，也不改写已读取的同步状态。
func TestModelProviderSettingsSecretWarningCancelKeepsSyncState(t *testing.T) {
	gateway := &modelProviderSyncGateway{
		status: contracts.ConfigSyncStatus{Connected: true, LocalItemCount: 2},
		uploadOutcome: contracts.ConfigSyncUploadOutcome{
			Status: contracts.ConfigSyncOutcomeError,
			Error: &contracts.ConfigSyncError{
				Code:    contracts.ConfigSyncErrorSecretWarning,
				Message: "疑似密钥",
				SecretWarnings: []contracts.ConfigSyncSecretWarning{
					{FileName: "provider.p.json", Line: 7, Pattern: "api-key"},
				},
			},
		},
	}
	controller := newModelProviderSyncController(t, gateway)
	_, tester := openModelProviderSyncSettings(t, controller)
	waitSyncUIFrames(t, tester, func() bool { return controller.Snapshot().Provider.StatusLoaded })
	tester.Frame()

	if err := tester.Click("上传到 Gist"); err != nil {
		t.Fatalf("点击上传失败: %v", err)
	}
	waitSyncUIFrames(t, tester, func() bool { return len(controller.Snapshot().Provider.SecretWarnings) > 0 })
	tester.Frame()
	if _, ok := tester.Find("疑似密钥确认"); !ok {
		t.Fatal("secret_warning 时未弹出确认对话框")
	}
	before := controller.Snapshot().Provider

	if err := tester.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	waitSyncUIFrames(t, tester, func() bool { return len(controller.Snapshot().Provider.SecretWarnings) == 0 })
	tester.Frame()
	if _, ok := tester.Find("疑似密钥确认"); ok {
		t.Fatal("取消后确认对话框仍然存在")
	}

	after := controller.Snapshot().Provider
	if after.Status.Connected != before.Status.Connected || after.Status.LocalItemCount != before.Status.LocalItemCount {
		t.Fatal("取消确认弹窗改变了同步状态")
	}
	calls, confirms := gateway.uploadState()
	if calls != 1 || len(confirms) != 1 || confirms[0] {
		t.Fatalf("取消后不应重发上传: calls=%d confirms=%v", calls, confirms)
	}
}

// TestModelProviderSettingsDisablesSyncActionsWhileBusy 验证 busy 时所有同步入口
// （含刷新）都禁用，且不重复发起上传。
func TestModelProviderSettingsDisablesSyncActionsWhileBusy(t *testing.T) {
	gate := make(chan struct{})
	gateway := &modelProviderSyncGateway{
		status:     contracts.ConfigSyncStatus{Connected: true, LocalItemCount: 2, BackupCount: 1},
		uploadGate: gate,
	}
	controller := newModelProviderSyncController(t, gateway)
	_, tester := openModelProviderSyncSettings(t, controller)
	waitSyncUIFrames(t, tester, func() bool { return controller.Snapshot().Provider.StatusLoaded })
	tester.Frame()

	if err := tester.Click("上传到 Gist"); err != nil {
		t.Fatalf("点击上传失败: %v", err)
	}
	// busy 在发起瞬间置位，gateway 的调用记录在 worker 启动后写入；两者都就绪
	// 才断言按钮状态，避免把调度顺序当成行为差异。
	waitSyncUIFrames(t, tester, func() bool {
		return controller.Snapshot().Provider.Busy == "upload" && gateway.uploadCount() == 1
	})
	tester.Frame()
	if !tester.HasText("正在上传到 Gist…") {
		t.Fatal("busy 时缺少进行中文案")
	}
	for _, label := range []string{"上传到 Gist", "从 Gist 下载", "从备份还原", "刷新"} {
		info, ok := tester.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("缺少按钮 %q", label)
		}
		if !info.Disabled {
			t.Fatalf("busy 时按钮 %q 应禁用", label)
		}
	}
	if calls, _ := gateway.uploadState(); calls != 1 {
		t.Fatalf("busy 时不应重复上传: calls=%d", calls)
	}

	close(gate)
	waitSyncUIFrames(t, tester, func() bool { return controller.Snapshot().Provider.Busy == "" })
}

// TestModelProviderSettingsSyncUnavailableWithoutController 验证未注入同步控制器时
// 页面给出明确提示而不是静默空白。
func TestModelProviderSettingsSyncUnavailableWithoutController(t *testing.T) {
	providerController := providerUIController(t, newProviderUIService(uiProviderView(1, false)))
	deps := testDeps()
	deps.ModelProvider = providerController
	view := New(deps)
	view.openSettings("modelProvider")
	tester := ui.NewTester(view.Content, 1200, 1000)
	tester.Frame()
	if !tester.HasText("Provider 配置同步不可用。") {
		t.Fatal("未注入同步控制器时应提示同步不可用")
	}
}
