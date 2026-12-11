package workbench

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

// ---- ports fakes ----

type syncUIGithubGateway struct {
	mu sync.Mutex

	account    contracts.GithubAuthAccountState
	accountErr error

	begin      contracts.GithubAuthBeginResult
	beginErr   error
	beginCalls int

	pollCalls int

	signOutCalls int
}

func (g *syncUIGithubGateway) BeginDeviceAuth(context.Context) (contracts.GithubAuthBeginResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.beginCalls++
	return g.begin, g.beginErr
}

func (g *syncUIGithubGateway) PollDeviceAuth(_ context.Context, _ string, interval int) (contracts.GithubAuthPollResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pollCalls++
	if interval <= 0 {
		interval = 5
	}
	return contracts.GithubAuthPollResult{Status: contracts.GithubAuthPollStatusPending, Interval: interval}, nil
}

func (g *syncUIGithubGateway) GetAccount(context.Context) (contracts.GithubAuthAccountState, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.account, g.accountErr
}

func (g *syncUIGithubGateway) SignOut(context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.signOutCalls++
	return nil
}

type syncUISmartGateway struct {
	mu sync.Mutex

	readView  contracts.ModelSmartConfigView
	readErr   error
	readCalls int

	syncView  contracts.ModelSmartConfigView
	syncErr   error
	syncCalls int
}

func (g *syncUISmartGateway) Read(context.Context) (contracts.ModelSmartConfigView, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.readCalls++
	return g.readView, g.readErr
}

func (g *syncUISmartGateway) SyncFromRemote(context.Context) (contracts.ModelSmartConfigView, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.syncCalls++
	return g.syncView, g.syncErr
}

type syncUIProviderGateway struct {
	mu sync.Mutex

	status      contracts.ConfigSyncStatus
	statusCalls int
}

func (g *syncUIProviderGateway) ConfigSyncStatus(context.Context) (contracts.ConfigSyncStatus, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.statusCalls++
	return g.status, nil
}

func (g *syncUIProviderGateway) ListConfigSyncBackups(context.Context) (contracts.ConfigSyncBackupList, error) {
	return contracts.ConfigSyncBackupList{}, nil
}

func (g *syncUIProviderGateway) RestoreConfigSyncBackup(context.Context, string) (contracts.ConfigSyncRestoreOutcome, error) {
	return contracts.ConfigSyncRestoreOutcome{}, nil
}

func (g *syncUIProviderGateway) SyncConfigToGist(context.Context, bool) (contracts.ConfigSyncUploadOutcome, error) {
	return contracts.ConfigSyncUploadOutcome{}, nil
}

func (g *syncUIProviderGateway) PreviewConfigFromGist(context.Context) (contracts.ConfigSyncPreviewOutcome, error) {
	return contracts.ConfigSyncPreviewOutcome{}, nil
}

func (g *syncUIProviderGateway) ApplyConfigFromGist(context.Context, string, int, bool) (contracts.ConfigSyncApplyOutcome, error) {
	return contracts.ConfigSyncApplyOutcome{}, nil
}

type syncUIHookCounter struct {
	mu    sync.Mutex
	count int
}

func (h *syncUIHookCounter) hook() {
	h.mu.Lock()
	h.count++
	h.mu.Unlock()
}

func (h *syncUIHookCounter) value() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.count
}

// ---- helpers ----

func newSyncUIController(t *testing.T, github *syncUIGithubGateway, smart *syncUISmartGateway, provider *syncUIProviderGateway) *app.SyncConfigController {
	t.Helper()
	controller := app.NewSyncConfigController(github, smart, provider, nil)
	t.Cleanup(controller.Close)
	return controller
}

// waitSyncUIFrames 轮询控制器快照并主动泵帧；避免固定 sleep 拖慢测试。
func waitSyncUIFrames(t *testing.T, tester *ui.Tester, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if ready() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("等待同步配置界面异步结果超时")
}

func syncUIStringPtr(value string) *string { return &value }
func syncUIIntPtr(value int) *int          { return &value }

func syncUISmartView(revision string) contracts.ModelSmartConfigView {
	return contracts.ModelSmartConfigView{
		FilePath:  "C:/data/model-smart-config.json",
		RemoteURL: "https://example.com/index.json",
		Revision:  revision,
		Present:   true,
	}
}

func openSyncUIConfigSettings(t *testing.T, controller *app.SyncConfigController) (*View, *ui.Tester) {
	t.Helper()
	deps := testDeps()
	deps.SyncConfig = controller
	view := New(deps)
	view.openSettings("modelSmartConfig")
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	return view, tester
}

// ---- tests ----

func TestSyncConfigGithubDeviceAuthAndCancel(t *testing.T) {
	github := &syncUIGithubGateway{
		account: contracts.GithubAuthAccountState{Connected: false},
		begin: contracts.GithubAuthBeginResult{
			Status:          contracts.GithubAuthBeginStatusOK,
			DeviceCode:      "device-code",
			UserCode:        "ABCD-1234",
			VerificationURI: "https://github.com/login/device",
			Interval:        5,
			ExpiresAt:       time.Now().Add(5 * time.Minute).UnixMilli(),
		},
	}
	smart := &syncUISmartGateway{readView: syncUISmartView("r1")}
	provider := &syncUIProviderGateway{}
	controller := newSyncUIController(t, github, smart, provider)
	_, tester := openSyncUIConfigSettings(t, controller)
	waitSyncUIFrames(t, tester, func() bool {
		snapshot := controller.Snapshot()
		return snapshot.Github.Loaded && !snapshot.Github.Loading
	})
	tester.Frame()
	if _, ok := tester.Find("登录 GitHub"); !ok {
		t.Fatal("未连接时缺少登录按钮")
	}
	if err := tester.Click("登录 GitHub"); err != nil {
		t.Fatalf("点击登录失败: %v", err)
	}
	waitSyncUIFrames(t, tester, func() bool { return controller.Snapshot().Github.Authorizing })
	tester.Frame()
	if _, ok := tester.Find("ABCD-1234"); !ok {
		t.Fatal("授权中缺少设备码")
	}
	if !tester.HasText("https://github.com/login/device") {
		t.Fatal("授权中缺少授权地址")
	}
	for _, text := range []string{"打开授权页面", "取消"} {
		if _, ok := tester.Find(text); !ok {
			t.Fatalf("授权中缺少 %q", text)
		}
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	waitSyncUIFrames(t, tester, func() bool {
		snapshot := controller.Snapshot()
		return !snapshot.Github.Authorizing && snapshot.Github.Phase == contracts.GithubAuthPhaseIdle
	})
	if got := controller.Snapshot().Github.UserCode; got != "" {
		t.Fatalf("取消后仍保留设备码: %q", got)
	}
	tester.Frame()
	if _, ok := tester.Find("ABCD-1234"); ok {
		t.Fatal("取消后仍显示设备码")
	}
}

func TestSyncConfigGithubConnectedAccount(t *testing.T) {
	github := &syncUIGithubGateway{account: contracts.GithubAuthAccountState{
		Connected: true,
		Login:     syncUIStringPtr("octocat"),
		Name:      syncUIStringPtr("Octo"),
	}}
	smart := &syncUISmartGateway{readView: syncUISmartView("r1")}
	controller := newSyncUIController(t, github, smart, &syncUIProviderGateway{})
	_, tester := openSyncUIConfigSettings(t, controller)
	waitSyncUIFrames(t, tester, func() bool {
		snapshot := controller.Snapshot()
		return snapshot.Github.Loaded && snapshot.Github.Phase == contracts.GithubAuthPhaseConnected
	})
	tester.Frame()
	for _, text := range []string{"已登录：Octo", "退出登录"} {
		if _, ok := tester.Find(text); !ok {
			t.Fatalf("已连接账号卡缺少 %q", text)
		}
	}
	if _, ok := tester.Find("登录 GitHub"); ok {
		t.Fatal("已连接时不应显示登录按钮")
	}
}

func TestSyncConfigSmartEntriesExpandCollapse(t *testing.T) {
	providerID, modelID := "p", "deepseek-v3"
	match := "^gpt-7.*"
	view := syncUISmartView("r1")
	view.Entries = []contracts.ModelSmartConfigEntry{
		{ProviderID: &providerID, ModelID: &modelID, ContextWindow: syncUIIntPtr(128000)},
		{ModelMatch: &match},
	}
	github := &syncUIGithubGateway{account: contracts.GithubAuthAccountState{Connected: false}}
	smart := &syncUISmartGateway{readView: view}
	controller := newSyncUIController(t, github, smart, &syncUIProviderGateway{})
	_, tester := openSyncUIConfigSettings(t, controller)
	waitSyncUIFrames(t, tester, func() bool { return controller.Snapshot().Smart.Loaded })
	tester.Frame()
	if _, ok := tester.Find("已配置规则（2）"); !ok {
		t.Fatal("缺少规则计数")
	}
	if _, ok := tester.Find("展开"); !ok {
		t.Fatal("默认收起时缺少展开按钮")
	}
	if _, ok := tester.Find("deepseek-v3"); ok {
		t.Fatal("收起时不应渲染条目")
	}
	if err := tester.Click("展开"); err != nil {
		t.Fatalf("点击展开失败: %v", err)
	}
	tester.Frame()
	if !tester.HasText("deepseek-v3") || !tester.HasText("modelMatch: ^gpt-7.*") {
		t.Fatal("展开后未显示规则选择器")
	}
	if _, ok := tester.Find("收起"); !ok {
		t.Fatal("展开后缺少收起按钮")
	}
	if err := tester.Click("收起"); err != nil {
		t.Fatalf("点击收起失败: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("deepseek-v3"); ok {
		t.Fatal("收起后仍渲染条目")
	}
}

func TestSyncConfigSmartSyncTriggersProviderRefresh(t *testing.T) {
	github := &syncUIGithubGateway{account: contracts.GithubAuthAccountState{Connected: false}}
	smart := &syncUISmartGateway{readView: syncUISmartView("r1"), syncView: syncUISmartView("r2")}
	controller := newSyncUIController(t, github, smart, &syncUIProviderGateway{})
	hook := &syncUIHookCounter{}
	controller.SetProviderRefreshHook(hook.hook)
	_, tester := openSyncUIConfigSettings(t, controller)
	waitSyncUIFrames(t, tester, func() bool { return controller.Snapshot().Smart.Loaded })
	tester.Frame()
	// Provider 同步卡属于模型供应商页，本分区不得渲染。
	if _, ok := tester.Find("上传到 Gist"); ok {
		t.Fatal("同步配置分区不应渲染 Provider 同步卡")
	}
	if !tester.HasText("r1") {
		t.Fatal("缺少本地内容指纹")
	}
	if err := tester.Click("从远端同步"); err != nil {
		t.Fatalf("点击同步失败: %v", err)
	}
	waitSyncUIFrames(t, tester, func() bool {
		snapshot := controller.Snapshot()
		return snapshot.Smart.Loaded && !snapshot.Smart.Syncing && snapshot.Smart.View.Revision == "r2"
	})
	waitSyncUIFrames(t, tester, func() bool { return hook.value() == 1 })
	tester.Frame()
	if !tester.HasText("r2") {
		t.Fatal("同步成功后未显示新的本地指纹")
	}
	smart.mu.Lock()
	syncCalls := smart.syncCalls
	smart.mu.Unlock()
	if syncCalls != 1 {
		t.Fatalf("同步调用次数=%d, want 1", syncCalls)
	}
}
