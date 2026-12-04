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

type providerUIService struct {
	mu        sync.Mutex
	view      contracts.ModelProviderView
	lastSave  contracts.ProviderSaveRequest
	lastAdd   contracts.ProviderAddModelRequest
	lastDraft contracts.ProviderModelDraftRequest
	lastTest  contracts.ProviderConnectivityInput
	test      contracts.ProviderConnectivityResult
	testErr   error
	testGate  chan struct{}
	deleted   bool
}

func newProviderUIService(view contracts.ModelProviderView) *providerUIService {
	return &providerUIService{view: view}
}

func (s *providerUIService) bumpLocked() {
	s.view.Revision++
	s.view = s.view.Clone()
}

func (s *providerUIService) GetView(context.Context) (contracts.ModelProviderView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.view.Clone(), nil
}

func (s *providerUIService) Refresh(context.Context, string) (contracts.ModelProviderView, error) {
	return s.GetView(context.Background())
}

func (s *providerUIService) CreateProvider(_ context.Context, input contracts.ProviderCreateRequest) (contracts.ProviderCreationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	group := "standard-personal"
	apiType := "openai-chat-completions"
	baseURL := "https://api.example.com/v1"
	provider := contracts.ModelProvider{
		ProviderID: "created", Enabled: true, Executable: true,
		EffectiveConfig: contracts.ProviderConfig{
			Group:  &group,
			Access: &contracts.ProviderAccessConfig{Type: "api-key"},
			API:    &contracts.ProviderAPIConfig{Type: apiType, BaseURL: &baseURL},
		},
	}
	if input.TemplateID != "" {
		provider.TemplateID = &input.TemplateID
	}
	if input.ProviderName != "" {
		provider.ProviderName = &input.ProviderName
	}
	s.view.Providers = append(s.view.Providers, provider)
	s.view.ProviderOrder = append(s.view.ProviderOrder, provider.ProviderID)
	s.bumpLocked()
	return contracts.ProviderCreationResult{ProviderID: provider.ProviderID, View: s.view.Clone()}, nil
}

func (s *providerUIService) SaveProvider(_ context.Context, request contracts.ProviderSaveRequest) (contracts.ModelProviderView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastSave = request
	for i := range s.view.Providers {
		provider := &s.view.Providers[i]
		if provider.ProviderID != request.ProviderID {
			continue
		}
		if request.ProviderName != nil {
			name := *request.ProviderName
			provider.ProviderName = &name
		}
		if request.Enabled != nil {
			provider.Enabled = *request.Enabled
		}
		if request.APIType != "" {
			if provider.EffectiveConfig.API == nil {
				provider.EffectiveConfig.API = &contracts.ProviderAPIConfig{}
			}
			provider.EffectiveConfig.API.Type = request.APIType
		}
		if request.BaseURL != nil {
			value := *request.BaseURL
			provider.EffectiveConfig.API.BaseURL = &value
		}
		if request.APIKey != nil {
			value := *request.APIKey
			provider.EffectiveConfig.Access.APIKey = &value
		}
	}
	s.bumpLocked()
	return s.view.Clone(), nil
}

func (s *providerUIService) DeleteProvider(_ context.Context, providerID string) (contracts.ModelProviderView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = true
	providers := s.view.Providers[:0]
	for _, provider := range s.view.Providers {
		if provider.ProviderID != providerID {
			providers = append(providers, provider)
		}
	}
	s.view.Providers = providers
	s.bumpLocked()
	return s.view.Clone(), nil
}

func (s *providerUIService) AddModel(_ context.Context, request contracts.ProviderAddModelRequest) (contracts.ModelProviderView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastAdd = request
	for i := range s.view.Providers {
		if s.view.Providers[i].ProviderID != request.ProviderID {
			continue
		}
		model := contracts.ModelProviderModel{
			Kind: "candidate", ModelID: request.ModelID, EffectiveBuiltinConfig: contracts.ModelConfig{},
			EffectiveConfig: contracts.ModelConfig{}, Enabled: true, Executable: true, Selectable: true,
		}
		s.view.Providers[i].Models = append(s.view.Providers[i].Models, model)
	}
	s.bumpLocked()
	return s.view.Clone(), nil
}

func (s *providerUIService) SaveModelDraft(_ context.Context, request contracts.ProviderModelDraftRequest) (contracts.ModelProviderView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastDraft = request
	for i := range s.view.Providers {
		if s.view.Providers[i].ProviderID != request.ProviderID {
			continue
		}
		for j := range s.view.Providers[i].Models {
			if s.view.Providers[i].Models[j].ModelID == request.OriginalModelID {
				s.view.Providers[i].Models[j].ModelID = request.ModelID
				break
			}
		}
	}
	s.bumpLocked()
	return s.view.Clone(), nil
}

func (s *providerUIService) SetModelEnabled(_ context.Context, providerID, modelID string, enabled bool) (contracts.ModelProviderView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.view.Providers {
		if s.view.Providers[i].ProviderID != providerID {
			continue
		}
		for j := range s.view.Providers[i].Models {
			if s.view.Providers[i].Models[j].ModelID == modelID {
				s.view.Providers[i].Models[j].Enabled = enabled
			}
		}
	}
	s.bumpLocked()
	return s.view.Clone(), nil
}

func (s *providerUIService) DeleteModel(_ context.Context, providerID, modelID string) (contracts.ModelProviderView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.view.Providers {
		if s.view.Providers[i].ProviderID != providerID {
			continue
		}
		models := s.view.Providers[i].Models[:0]
		for _, model := range s.view.Providers[i].Models {
			if model.ModelID != modelID {
				models = append(models, model)
			}
		}
		s.view.Providers[i].Models = models
	}
	s.bumpLocked()
	return s.view.Clone(), nil
}

func (s *providerUIService) TestConnectivity(_ context.Context, input contracts.ProviderConnectivityInput) (contracts.ProviderConnectivityResult, error) {
	s.mu.Lock()
	s.lastTest = input
	gate := s.testGate
	result, err := s.test, s.testErr
	s.mu.Unlock()
	if gate != nil {
		<-gate
	}
	return result, err
}

func uiProviderTemplates() []contracts.ModelProviderTemplate {
	baseURL := "https://api.openai.com/v1"
	zaiURL := "https://api.z.ai/api/anthropic"
	return []contracts.ModelProviderTemplate{
		{TemplateID: "zai-api", TemplateNameMap: map[string]string{"zh-CN": "Z.ai Coding Plan", "en-US": "Z.ai Coding Plan"},
			Config: contracts.ProviderConfig{API: &contracts.ProviderAPIConfig{Type: "anthropic-messages", BaseURL: &zaiURL}}},
		{TemplateID: "openai", TemplateNameMap: map[string]string{"zh-CN": "OpenAI", "en-US": "OpenAI"},
			Config: contracts.ProviderConfig{API: &contracts.ProviderAPIConfig{Type: "openai-responses", BaseURL: &baseURL}}},
		{TemplateID: "anthropic", TemplateNameMap: map[string]string{"zh-CN": "Anthropic", "en-US": "Anthropic"},
			Config: contracts.ProviderConfig{API: &contracts.ProviderAPIConfig{Type: "anthropic-messages", BaseURL: &baseURL}}},
	}
}

func uiProviderView(revision int, withProvider bool) contracts.ModelProviderView {
	view := contracts.ModelProviderView{Revision: revision, ProviderTemplates: uiProviderTemplates(), ProviderOrder: []string{}}
	if !withProvider {
		return view
	}
	group, apiType := "standard-personal", "anthropic-messages"
	baseURL, key := "https://api.example.com/v1", "sk-ui-secret"
	contextWindow, maxOutput := 128000, 8192
	reasoningMap := `{}`
	recommended := true
	view.ProviderOrder = []string{"p"}
	view.Providers = []contracts.ModelProvider{{
		ProviderID: "p", ProviderName: stringPtrUI("Fixture"), Enabled: true, Executable: true,
		EffectiveConfig: contracts.ProviderConfig{
			Group:  &group,
			Access: &contracts.ProviderAccessConfig{Type: "api-key", APIKey: &key},
			API:    &contracts.ProviderAPIConfig{Type: apiType, BaseURL: &baseURL},
		},
		Models: []contracts.ModelProviderModel{{
			Kind: "candidate", ModelID: "m", Builtin: false, EffectiveBuiltinConfig: contracts.ModelConfig{},
			UseRecommendedConfig: &recommended,
			EffectiveConfig: contracts.ModelConfig{
				Properties: &contracts.ModelProperties{
					ContextWindow: &contextWindow,
					InputFormat:   &contracts.ModelInputFormat{SupportsText: boolPtrUI(true), SupportsImage: boolPtrUI(true)},
				},
				OptionSpecs: &contracts.ModelOptionSpecs{
					ReasoningLevel:  &contracts.ReasoningLevelSpec{Values: []string{"low", "high"}, Map: &reasoningMap},
					MaxOutputTokens: &contracts.MaxOutputTokenSpec{Max: &maxOutput},
				},
			},
			Enabled: true, Executable: true, Selectable: true,
		}},
	}}
	return view
}

func providerUIController(t *testing.T, service *providerUIService) *app.ProviderSettingsController {
	t.Helper()
	controller := app.NewProviderSettingsController(service, nil)
	t.Cleanup(controller.Close)
	controller.Load()
	waitProviderUI(t, func() bool { s := controller.Snapshot(); return s.Loaded && !s.Loading })
	return controller
}

func waitProviderUI(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("等待供应商界面异步结果超时")
}

// 对话框关闭与 pending test 由渲染帧内 reconcile 提交，测试必须主动泵帧。
func waitProviderFrames(t *testing.T, tester *ui.Tester, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if ready() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("等待供应商界面 reconcile 超时")
}

func TestModelProviderEmptyStateAndTemplatePicker(t *testing.T) {
	service := newProviderUIService(uiProviderView(1, false))
	controller := providerUIController(t, service)
	deps := testDeps()
	deps.ModelProvider = controller
	view := New(deps)
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	if err := tester.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("模型供应商"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	for _, text := range []string{"暂无自定义模型供应商", "添加供应商", "刷新"} {
		if _, ok := tester.Find(text); !ok {
			t.Fatalf("空态缺少 %q", text)
		}
	}
	if err := tester.Click("provider-add"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	for _, text := range []string{"智谱", "其他", "创建自定义供应商", "OpenAI", "Z.ai Coding Plan"} {
		if _, ok := tester.Find(text); !ok {
			t.Fatalf("模板选择缺少 %q", text)
		}
	}
	if err := tester.Click("provider-template:openai"); err != nil {
		t.Fatal(err)
	}
	waitProviderUI(t, func() bool {
		return !controller.Snapshot().Saving && controller.Snapshot().LastCreatedProviderID == "created"
	})
	tester.Frame()
	if view.state.settings.providers.selected != "created" {
		t.Fatalf("创建后未补选: %q", view.state.settings.providers.selected)
	}
	if _, ok := tester.Find("供应商名称"); !ok {
		t.Fatal("创建后未显示供应商详情")
	}
}

func TestModelProviderSaveConnectionAndKey(t *testing.T) {
	service := newProviderUIService(uiProviderView(1, true))
	controller := providerUIController(t, service)
	deps := testDeps()
	deps.ModelProvider = controller
	view := New(deps)
	view.openSettings("modelProvider")
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	if err := tester.Click("provider:baseUrl:p"); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Type("https://proxy.example.com/v1")
	tester.Frame()
	if err := tester.Click("provider-save:p"); err != nil {
		t.Fatal(err)
	}
	waitProviderUI(t, func() bool { return !controller.Snapshot().Saving })
	service.mu.Lock()
	save := service.lastSave
	service.mu.Unlock()
	if save.BaseURL == nil || *save.BaseURL != "https://proxy.example.com/v1" || save.APIType != "anthropic-messages" {
		t.Fatalf("Base URL 保存=%+v", save)
	}
	if save.APIKey != nil {
		t.Fatal("未修改 Key 时不应提交 access")
	}

	// 格式切换只提交 api.type；直接切换草稿，验证写入边界不重写 URL/Key。
	view.state.settings.providers.drafts["p"].apiType = "gemini-generate-content"
	tester.Frame()
	if err := tester.Click("provider-save:p"); err != nil {
		t.Fatal(err)
	}
	waitProviderUI(t, func() bool { return !controller.Snapshot().Saving })
	service.mu.Lock()
	save = service.lastSave
	service.mu.Unlock()
	if save.APIType != "gemini-generate-content" || save.BaseURL != nil || save.APIKey != nil {
		t.Fatalf("格式切换保存=%+v", save)
	}

	if err := tester.Click("provider:apiKey:p"); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Type("sk-ui-new")
	tester.Frame()
	if err := tester.Click("provider-save:p"); err != nil {
		t.Fatal(err)
	}
	waitProviderUI(t, func() bool { return !controller.Snapshot().Saving })
	service.mu.Lock()
	save = service.lastSave
	service.mu.Unlock()
	if save.APIKey == nil || *save.APIKey != "sk-ui-new" || save.AccessType != "api-key" {
		t.Fatalf("Key 保存=%+v", save)
	}
}

func stringPtrUI(value string) *string { return &value }
func boolPtrUI(value bool) *bool       { return &value }
