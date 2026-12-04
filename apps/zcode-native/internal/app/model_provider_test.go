package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

type fakeProviderGateway struct {
	mu         sync.Mutex
	view       contracts.ModelProviderView
	loadErr    error
	writeErr   error
	create     contracts.ProviderCreationResult
	createErr  error
	testResult contracts.ProviderConnectivityResult
	testErr    error
	calls      []string
	lastSave   contracts.ProviderSaveRequest
	lastDraft  contracts.ProviderModelDraftRequest
	lastTest   contracts.ProviderConnectivityInput
	writeGate  chan struct{}
	testGate   chan struct{}
}

func (g *fakeProviderGateway) GetView(context.Context) (contracts.ModelProviderView, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, "getView")
	return g.view, g.loadErr
}

func (g *fakeProviderGateway) Refresh(_ context.Context, reason string) (contracts.ModelProviderView, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, "refresh:"+reason)
	return g.view, g.loadErr
}

func (g *fakeProviderGateway) CreateProvider(_ context.Context, input contracts.ProviderCreateRequest) (contracts.ProviderCreationResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, "create:"+input.TemplateID+input.ProviderName)
	if g.createErr != nil {
		return contracts.ProviderCreationResult{}, g.createErr
	}
	return g.create, nil
}

func (g *fakeProviderGateway) SaveProvider(_ context.Context, request contracts.ProviderSaveRequest) (contracts.ModelProviderView, error) {
	g.mu.Lock()
	g.calls = append(g.calls, "save:"+request.ProviderID)
	g.lastSave = request
	gate := g.writeGate
	g.mu.Unlock()
	if gate != nil {
		<-gate
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.writeErr != nil {
		return contracts.ModelProviderView{}, g.writeErr
	}
	return g.view, nil
}

func (g *fakeProviderGateway) DeleteProvider(context.Context, string) (contracts.ModelProviderView, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, "delete-provider")
	return g.view, g.writeErr
}

func (g *fakeProviderGateway) AddModel(_ context.Context, request contracts.ProviderAddModelRequest) (contracts.ModelProviderView, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, "add-model")
	return g.view, g.writeErr
}

func (g *fakeProviderGateway) SaveModelDraft(_ context.Context, request contracts.ProviderModelDraftRequest) (contracts.ModelProviderView, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, "save-model")
	g.lastDraft = request
	return g.view, g.writeErr
}

func (g *fakeProviderGateway) SetModelEnabled(context.Context, string, string, bool) (contracts.ModelProviderView, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, "set-enabled")
	return g.view, g.writeErr
}

func (g *fakeProviderGateway) DeleteModel(context.Context, string, string) (contracts.ModelProviderView, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, "delete-model")
	return g.view, g.writeErr
}

func (g *fakeProviderGateway) TestConnectivity(_ context.Context, input contracts.ProviderConnectivityInput) (contracts.ProviderConnectivityResult, error) {
	g.mu.Lock()
	g.calls = append(g.calls, "test")
	g.lastTest = input
	gate := g.testGate
	g.mu.Unlock()
	if gate != nil {
		<-gate
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.testResult, g.testErr
}

func appProviderView(revision int) contracts.ModelProviderView {
	group := "standard-personal"
	apiType := "openai-chat-completions"
	baseURL := "https://api.example.com/v1"
	key := "sk-fixture"
	contextWindow := 1000
	return contracts.ModelProviderView{
		Revision:      revision,
		ProviderOrder: []string{"p"},
		Providers: []contracts.ModelProvider{{
			ProviderID: "p", Enabled: true, Executable: true,
			EffectiveConfig: contracts.ProviderConfig{
				Group:  &group,
				Access: &contracts.ProviderAccessConfig{Type: "api-key", APIKey: &key},
				API:    &contracts.ProviderAPIConfig{Type: apiType, BaseURL: &baseURL},
			},
			Models: []contracts.ModelProviderModel{{
				Kind: "candidate", ModelID: "m", EffectiveBuiltinConfig: contracts.ModelConfig{},
				EffectiveConfig: contracts.ModelConfig{Properties: &contracts.ModelProperties{ContextWindow: &contextWindow}},
				Enabled:         true, Executable: true, Selectable: true,
			}},
		}},
	}
}

func waitProviderController(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("等待供应商异步结果超时")
}

func newProviderControllerTest(t *testing.T, gateway *fakeProviderGateway) (*ProviderSettingsController, *int) {
	t.Helper()
	refreshes := 0
	var mu sync.Mutex
	controller := NewProviderSettingsController(gateway, nil)
	controller.SetCatalogRefreshHook(func() {
		mu.Lock()
		refreshes++
		mu.Unlock()
	})
	t.Cleanup(controller.Close)
	controller.Load()
	waitProviderController(t, func() bool { return controller.Snapshot().Loaded && !controller.Snapshot().Loading })
	return controller, &refreshes
}

func TestProviderSettingsControllerLoadAndRefresh(t *testing.T) {
	gateway := &fakeProviderGateway{view: appProviderView(4)}
	controller, refreshes := newProviderControllerTest(t, gateway)
	view := controller.Snapshot().View
	if view.Revision != 4 || len(view.Providers) != 1 {
		t.Fatalf("加载投影=%+v", view)
	}
	if !controller.Refresh("settings:manual") {
		t.Fatal("刷新未被接受")
	}
	waitProviderController(t, func() bool { return !controller.Snapshot().Loading })
	if controller.Snapshot().View.Revision != 4 {
		t.Fatal("刷新未替换视图")
	}
	*refreshes += 0
	if *refreshes < 2 {
		t.Fatalf("模型目录刷新次数=%d", *refreshes)
	}
}

func TestProviderSettingsControllerLoadFailureKeepsNoProjection(t *testing.T) {
	gateway := &fakeProviderGateway{loadErr: errors.New("provider registry unavailable")}
	controller := NewProviderSettingsController(gateway, nil)
	t.Cleanup(controller.Close)
	controller.Load()
	waitProviderController(t, func() bool { return !controller.Snapshot().Loading })
	snapshot := controller.Snapshot()
	if snapshot.Loaded || !strings.Contains(snapshot.Error, "provider registry unavailable") {
		t.Fatalf("失败投影=%+v", snapshot)
	}
	if controller.SaveProvider(contracts.ProviderSaveRequest{ProviderID: "p", APIType: "openai-responses"}) {
		t.Fatal("未加载时不应接受写入")
	}
}

func TestProviderSettingsControllerWriteSerializedAndRedactsSecret(t *testing.T) {
	gateway := &fakeProviderGateway{view: appProviderView(1), writeGate: make(chan struct{})}
	controller, _ := newProviderControllerTest(t, gateway)
	gateway.mu.Lock()
	gateway.writeErr = errors.New("save rejected for sk-secret-value")
	gateway.mu.Unlock()
	key := "sk-secret-value"
	if !controller.SaveProvider(contracts.ProviderSaveRequest{ProviderID: "p", APIKey: &key, AccessType: "api-key"}) {
		t.Fatal("首次写入未被接受")
	}
	if controller.SaveProvider(contracts.ProviderSaveRequest{ProviderID: "p", Enabled: boolPtrTest(true)}) {
		t.Fatal("写入期间不应接受第二次写入")
	}
	close(gateway.writeGate)
	waitProviderController(t, func() bool { return !controller.Snapshot().Saving })
	snapshot := controller.Snapshot()
	if strings.Contains(snapshot.OperationError, key) || !strings.Contains(snapshot.OperationError, "[redacted]") {
		t.Fatalf("Key 未脱敏: %q", snapshot.OperationError)
	}
	if snapshot.View.Revision != 1 {
		t.Fatal("保存失败不应替换旧视图")
	}
	gateway.mu.Lock()
	last := gateway.lastSave
	gateway.mu.Unlock()
	if last.APIKey == nil || *last.APIKey != key {
		t.Fatalf("保存请求=%+v", last)
	}
}

func TestProviderSettingsControllerCreateSelectionAndModelDraft(t *testing.T) {
	gateway := &fakeProviderGateway{view: appProviderView(2), create: contracts.ProviderCreationResult{ProviderID: "created", View: appProviderView(5)}}
	controller, _ := newProviderControllerTest(t, gateway)
	if !controller.CreateProvider(contracts.ProviderCreateRequest{ProviderName: "New provider"}) {
		t.Fatal("创建未被接受")
	}
	waitProviderController(t, func() bool { return !controller.Snapshot().Saving })
	snapshot := controller.Snapshot()
	if snapshot.LastCreatedProviderID != "created" || snapshot.View.Revision != 5 {
		t.Fatalf("创建投影=%+v", snapshot)
	}

	draft := contracts.ProviderModelDraftRequest{
		ProviderID: "p", OriginalModelID: "m", ModelID: "m2", UseRecommended: true, BasedOnRevision: 5,
		Config: contracts.ProviderModelConfigInput{Enabled: boolPtrTest(true)},
	}
	if !controller.SaveModelDraft(draft) {
		t.Fatal("模型草稿未被接受")
	}
	waitProviderController(t, func() bool { return !controller.Snapshot().Saving })
	gateway.mu.Lock()
	last := gateway.lastDraft
	gateway.mu.Unlock()
	if last.ModelID != "m2" || last.BasedOnRevision != 5 {
		t.Fatalf("模型草稿=%+v", last)
	}
}

func TestProviderSettingsControllerConnectivityStatesAndCancel(t *testing.T) {
	gateway := &fakeProviderGateway{
		view:       appProviderView(1),
		testResult: contracts.ProviderConnectivityResult{Success: true},
		testGate:   make(chan struct{}),
	}
	controller, _ := newProviderControllerTest(t, gateway)
	input := contracts.ProviderConnectivityInput{WorkspacePath: "/tmp/nd32", ProviderID: "p", ModelID: "m"}
	if !controller.TestConnectivity(input) {
		t.Fatal("连接测试未启动")
	}
	if !controller.Snapshot().Tests[ProviderTestKey("p", "m")].Testing {
		t.Fatal("测试状态未进入进行中")
	}
	controller.CancelConnectivity("p", "m")
	state := controller.Snapshot().Tests[ProviderTestKey("p", "m")]
	if !state.Cancelled || state.Testing {
		t.Fatalf("取消状态=%+v", state)
	}
	close(gateway.testGate)
	waitProviderController(t, func() bool {
		return !controller.Snapshot().Tests[ProviderTestKey("p", "m")].Testing
	})
	state = controller.Snapshot().Tests[ProviderTestKey("p", "m")]
	if !state.Cancelled || state.Success {
		t.Fatalf("迟到结果覆盖了取消状态: %+v", state)
	}

	gateway.mu.Lock()
	gateway.testGate = nil
	gateway.testResult = contracts.ProviderConnectivityResult{Success: false, Error: &contracts.ProviderConnectivityError{Code: "provider-unavailable", Message: "unavailable"}}
	gateway.mu.Unlock()
	if !controller.TestConnectivity(input) {
		t.Fatal("第二次连接测试未启动")
	}
	waitProviderController(t, func() bool {
		state := controller.Snapshot().Tests[ProviderTestKey("p", "m")]
		return !state.Testing && state.Message == "unavailable"
	})
	if controller.Snapshot().Tests[ProviderTestKey("p", "m")].Code != "provider-unavailable" {
		t.Fatal("连接测试错误 code 丢失")
	}
}

func TestProviderSettingsControllerCloseCancelsTests(t *testing.T) {
	gateway := &fakeProviderGateway{view: appProviderView(1), testGate: make(chan struct{})}
	controller, _ := newProviderControllerTest(t, gateway)
	input := contracts.ProviderConnectivityInput{WorkspacePath: "/tmp/nd32", ProviderID: "p", ModelID: "m"}
	if !controller.TestConnectivity(input) {
		t.Fatal("连接测试未启动")
	}
	done := make(chan struct{})
	go func() {
		controller.Close()
		close(done)
	}()
	time.Sleep(10 * time.Millisecond)
	select {
	case <-done:
		t.Fatal("Close 在测试仍阻塞时提前返回")
	default:
	}
	close(gateway.testGate)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Close 未等待测试结束")
	}
}

func boolPtrTest(value bool) *bool { return &value }
