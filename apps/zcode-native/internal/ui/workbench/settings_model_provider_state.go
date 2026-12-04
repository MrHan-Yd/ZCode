package workbench

import (
	"strings"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

type providerSettingsUIState struct {
	selected       string
	templatePicker bool
	drafts         map[string]*providerFormDraft
	notice         string
	deleteTarget   string
	editor         *providerModelEditor
	pendingTest    *pendingProviderTest
	handledCreated string
}

type providerFormDraft struct {
	name         string
	baseURL      string
	apiType      string
	apiKey       string
	baselineName string
	baselineURL  string
	baselineType string
	baselineKey  string
	secretShown  bool
	error        string
}

type pendingProviderTest struct {
	providerID string
	modelID    string
}

type providerModelEditor struct {
	providerID      string
	originalModelID string
	modelID         string
	builtin         bool
	smart           bool
	enabled         bool
	contextWindow   string
	maxOutput       string
	inputImage      bool
	inputVideo      bool
	inputPDF        bool
	jsonSchema      bool
	nativeWebSearch bool
	midSystem       bool
	reasoningLevels string
	reasoningMap    string
	inherited       *contracts.ModelConfig
	// personalExact 保留智能模式已有的稀疏个人覆盖；固定模式不提交它。
	personalExact *contracts.ModelConfig
	error         string
	submitted     bool
	submittedRev  int
}

type providerAPIChoice struct {
	label string
	value string
}

func (s *providerSettingsUIState) syncSelection(view contracts.ModelProviderView, lastCreated string) []contracts.ModelProvider {
	personal := view.PersonalProviders()
	if lastCreated != "" && lastCreated != s.handledCreated {
		if _, ok := view.Provider(lastCreated); ok {
			s.selected = lastCreated
			s.templatePicker = false
			s.notice = ""
		}
		s.handledCreated = lastCreated
	}
	if s.selected != "" {
		found := false
		for _, provider := range personal {
			if provider.ProviderID == s.selected {
				found = true
				break
			}
		}
		if !found {
			s.selected = ""
		}
	}
	if s.selected == "" && len(personal) > 0 {
		s.selected = personal[0].ProviderID
	}
	if len(personal) == 0 {
		s.selected = ""
	}
	return personal
}

func (v *View) providerDraft(provider contracts.ModelProvider) *providerFormDraft {
	drafts := v.state.settings.providers.drafts
	if drafts == nil {
		drafts = map[string]*providerFormDraft{}
		v.state.settings.providers.drafts = drafts
	}
	draft := drafts[provider.ProviderID]
	if draft == nil {
		draft = &providerFormDraft{}
		drafts[provider.ProviderID] = draft
		v.syncProviderDraft(draft, provider)
		return draft
	}
	// 干净草稿跟随权威投影；用户有未保存修改时不被刷新覆盖。
	if !providerDraftDirty(draft, provider) {
		v.syncProviderDraft(draft, provider)
	}
	return draft
}

func providerDraftDirty(draft *providerFormDraft, provider contracts.ModelProvider) bool {
	return strings.TrimSpace(draft.name) != provider.Label() ||
		strings.TrimSpace(draft.baseURL) != provider.EffectiveBaseURL() ||
		draft.apiType != provider.EffectiveAPIType() ||
		draft.apiKey != provider.EffectiveAPIKey()
}

func (v *View) syncProviderDraft(draft *providerFormDraft, provider contracts.ModelProvider) {
	draft.name = provider.Label()
	draft.baseURL = provider.EffectiveBaseURL()
	draft.apiType = provider.EffectiveAPIType()
	draft.apiKey = provider.EffectiveAPIKey()
	draft.baselineName = draft.name
	draft.baselineURL = draft.baseURL
	draft.baselineType = draft.apiType
	draft.baselineKey = draft.apiKey
}

func (v *View) saveProviderDraft(provider contracts.ModelProvider, enabled *bool) bool {
	if v.deps.ModelProvider == nil {
		return false
	}
	s := &v.state.settings.providers
	draft := v.providerDraft(provider)
	request := contracts.ProviderSaveRequest{ProviderID: provider.ProviderID}
	name := strings.TrimSpace(draft.name)
	if name == "" {
		if enabled == nil {
			draft.error = v.settingsText("供应商名称不能为空。", "Provider name cannot be empty.")
			return false
		}
		// 启停只提交 metadata；空名称草稿不阻断开关，也不把空名写盘。
		name = provider.Label()
	}
	if name != provider.Label() {
		request.ProviderName = &name
	}
	baseURL := strings.TrimSpace(draft.baseURL)
	if baseURL != provider.EffectiveBaseURL() {
		request.BaseURL = &baseURL
		request.APIType = draft.apiType
	}
	if draft.apiType != provider.EffectiveAPIType() {
		request.APIType = draft.apiType
	}
	if draft.apiKey != provider.EffectiveAPIKey() {
		key := draft.apiKey
		request.APIKey = &key
		request.AccessType = provider.EffectiveAccessType()
	}
	request.Enabled = enabled
	if err := request.Validate(); err != nil {
		if enabled == nil {
			draft.error = v.settingsText("没有需要保存的修改。", "There are no changes to save.")
		} else {
			s.notice = err.Error()
		}
		return false
	}
	if !v.deps.ModelProvider.SaveProvider(request) {
		draft.error = v.settingsText("未接受保存，请稍后重试。", "Save was not accepted; retry shortly.")
		return false
	}
	draft.error = ""
	s.notice = ""
	return true
}

func (v *View) requestProviderTest(provider contracts.ModelProvider, model contracts.ModelProviderModel) {
	if !provider.Enabled {
		v.state.settings.providers.notice = v.settingsText("请先启用供应商。", "Enable the provider first.")
		return
	}
	if draft := v.providerDraft(provider); providerDraftDirty(draft, provider) {
		if v.saveProviderDraft(provider, nil) {
			v.state.settings.providers.pendingTest = &pendingProviderTest{providerID: provider.ProviderID, modelID: model.ModelID}
		}
		return
	}
	v.startProviderTest(provider, model)
}

func (v *View) reconcileProviderPendingTest(snapshot app.ProviderSettingsSnapshot) {
	s := &v.state.settings.providers
	pending := s.pendingTest
	if pending == nil || snapshot.Saving {
		return
	}
	s.pendingTest = nil
	if snapshot.OperationError != "" {
		s.notice = snapshot.OperationError
		return
	}
	provider, ok := snapshot.View.Provider(pending.providerID)
	if !ok {
		return
	}
	var model contracts.ModelProviderModel
	found := false
	for _, candidate := range provider.Models {
		if candidate.ModelID == pending.modelID {
			model, found = candidate, true
			break
		}
	}
	if !found {
		return
	}
	v.startProviderTest(provider, model)
}

func (v *View) startProviderTest(provider contracts.ModelProvider, model contracts.ModelProviderModel) {
	if v.deps.ModelProvider == nil {
		return
	}
	scope, ok := v.deps.Workspaces.ActiveScope()
	if !ok {
		v.state.settings.providers.notice = v.settingsText("连接测试需要当前本地 workspace。", "Connectivity testing requires an active local workspace.")
		return
	}
	input := contracts.ProviderConnectivityInput{
		WorkspacePath: scope.WorkspacePath, WorkspaceIdentity: scope.WorkspaceIdentity,
		ProviderID: provider.ProviderID, ModelID: model.ModelID,
	}
	if !v.deps.ModelProvider.TestConnectivity(input) {
		v.state.settings.providers.notice = v.settingsText("连接测试未启动，请稍后重试。", "Connectivity test did not start; retry shortly.")
		return
	}
	v.state.settings.providers.notice = ""
}
