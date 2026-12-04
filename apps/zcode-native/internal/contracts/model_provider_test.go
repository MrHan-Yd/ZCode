package contracts

import (
	"encoding/json"
	"strings"
	"testing"
)

func providerTestView() ModelProviderView {
	group := "standard-personal"
	visibility := "visible"
	apiType := "openai-chat-completions"
	baseURL := "https://api.example.com/v1"
	key := "sk-fixture"
	accessType := "api-key"
	context := 128000
	maxOutput := 8192
	recommended := true
	reasoningMap := `{"reasoning_effort": reasoningLevel}`
	return ModelProviderView{
		Revision:      7,
		ProviderOrder: []string{"fixture-provider"},
		ProviderTemplates: []ModelProviderTemplate{{
			TemplateID:      "openai",
			TemplateNameMap: map[string]string{"zh-CN": "OpenAI", "en-US": "OpenAI"},
			Config: ProviderConfig{
				API: &ProviderAPIConfig{Type: "openai-responses", BaseURL: &baseURL},
			},
		}},
		Providers: []ModelProvider{{
			ProviderID:   "fixture-provider",
			ProviderName: stringPointer("Fixture"),
			Enabled:      true,
			Executable:   true,
			EffectiveConfig: ProviderConfig{
				Group: &group, Visibility: &visibility,
				Access: &ProviderAccessConfig{Type: accessType, APIKey: &key},
				API:    &ProviderAPIConfig{Type: apiType, BaseURL: &baseURL, Headers: map[string]string{"x-fixture": "keep"}},
			},
			Models: []ModelProviderModel{{
				Kind: "candidate", ModelID: "fixture-model", Builtin: false,
				EffectiveBuiltinConfig: ModelConfig{},
				UseRecommendedConfig:   &recommended,
				EffectiveConfig: ModelConfig{
					Properties: &ModelProperties{ContextWindow: &context},
					OptionSpecs: &ModelOptionSpecs{ReasoningLevel: &ReasoningLevelSpec{Values: []string{"low", "high"}, Map: &reasoningMap},
						MaxOutputTokens: &MaxOutputTokenSpec{Max: &maxOutput}},
				},
				Enabled: true, Executable: true, Selectable: true,
			}},
		}},
	}
}

func stringPointer(value string) *string { return &value }

func TestModelProviderViewValidateAndTemplateName(t *testing.T) {
	view := providerTestView()
	if err := view.Validate(); err != nil {
		t.Fatalf("合法视图被拒绝: %v", err)
	}
	if got := view.ProviderTemplates[0].TemplateName("en-US"); got != "OpenAI" {
		t.Fatalf("模板名=%q", got)
	}
	template := ModelProviderTemplate{TemplateID: "bare", TemplateNameMap: map[string]string{"zh-CN": "中文"}}
	if got := template.TemplateName("en-US"); got != "中文" {
		t.Fatalf("模板名回落=%q", got)
	}
	if got := (ModelProviderTemplate{TemplateID: "bare"}).TemplateName("en-US"); got != "bare" {
		t.Fatalf("模板 ID 回落=%q", got)
	}
	provider := view.Providers[0]
	if provider.Label() != "Fixture" || provider.EffectiveAPIKey() != "sk-fixture" || provider.EffectiveAPIType() != "openai-chat-completions" {
		t.Fatal("供应商派生值错误")
	}
	if view.PersonalProviders()[0].ProviderID != "fixture-provider" {
		t.Fatal("自定义供应商过滤错误")
	}
}

func TestModelProviderViewRejectsInvalidFacts(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ModelProviderView)
	}{
		{"empty-provider", func(v *ModelProviderView) { v.Providers[0].ProviderID = "" }},
		{"duplicate-provider", func(v *ModelProviderView) { v.Providers = append(v.Providers, v.Providers[0]) }},
		{"bad-group", func(v *ModelProviderView) { value := "unknown"; v.Providers[0].EffectiveConfig.Group = &value }},
		{"bad-api-type", func(v *ModelProviderView) {
			v.Providers[0].EffectiveConfig.API.Type = "unknown"
		}},
		{"bad-access-type", func(v *ModelProviderView) { v.Providers[0].EffectiveConfig.Access.Type = "unknown" }},
		{"bad-issue-code", func(v *ModelProviderView) {
			v.Providers[0].Issues = []ProviderIssue{{Code: "unknown", Path: []string{"a"}, Message: "x"}}
		}},
		{"empty-issue-path", func(v *ModelProviderView) {
			v.Providers[0].Issues = []ProviderIssue{{Code: "invalid-config", Path: []string{""}, Message: "x"}}
		}},
		{"bad-model-kind", func(v *ModelProviderView) { v.Providers[0].Models[0].Kind = "other" }},
		{"duplicate-model", func(v *ModelProviderView) {
			v.Providers[0].Models = append(v.Providers[0].Models, v.Providers[0].Models[0])
		}},
		{"bad-context", func(v *ModelProviderView) {
			zero := 0
			v.Providers[0].Models[0].EffectiveConfig.Properties.ContextWindow = &zero
		}},
		{"duplicate-reasoning", func(v *ModelProviderView) {
			v.Providers[0].Models[0].EffectiveConfig.OptionSpecs.ReasoningLevel.Values = []string{"low", "low"}
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			view := providerTestView()
			test.mutate(&view)
			if err := view.Validate(); err == nil {
				t.Fatal("非法视图未被拒绝")
			}
		})
	}
}

func TestModelProviderViewJSONIgnoresUnknownFields(t *testing.T) {
	view := providerTestView()
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]any
	if err = json.Unmarshal(raw, &object); err != nil {
		t.Fatal(err)
	}
	object["futureField"] = "ignored"
	providers := object["providers"].([]any)
	providers[0].(map[string]any)["accountState"] = map[string]any{"future": true}
	raw, _ = json.Marshal(object)
	var decoded ModelProviderView
	if err = json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if err = decoded.Validate(); err != nil {
		t.Fatalf("未知扩展字段应兼容: %v", err)
	}
	if !strings.Contains(string(raw), "accountState") {
		t.Fatal("fixture 未包含未知字段")
	}
}

func TestModelProviderViewCloneIsDeep(t *testing.T) {
	view := providerTestView()
	clone := view.Clone()
	view.Providers[0].EffectiveConfig.API.Headers["x-fixture"] = "changed"
	view.Providers[0].Models[0].EffectiveConfig.OptionSpecs.ReasoningLevel.Values[0] = "changed"
	*view.Providers[0].EffectiveConfig.Access.APIKey = "changed"
	view.ProviderTemplates[0].TemplateNameMap["en-US"] = "changed"
	if clone.Providers[0].EffectiveConfig.API.Headers["x-fixture"] != "keep" ||
		clone.Providers[0].Models[0].EffectiveConfig.OptionSpecs.ReasoningLevel.Values[0] != "low" ||
		*clone.Providers[0].EffectiveConfig.Access.APIKey != "sk-fixture" ||
		clone.ProviderTemplates[0].TemplateNameMap["en-US"] != "OpenAI" {
		t.Fatal("克隆仍共享底层数据")
	}
}

func TestProviderSaveRequestPatchesOnlyChangedLeaves(t *testing.T) {
	formatOnly := ProviderSaveRequest{ProviderID: "p", APIType: "gemini-generate-content"}
	if err := formatOnly.Validate(); err != nil {
		t.Fatal(err)
	}
	patch := formatOnly.ConfigPatch()
	api := patch["api"].(map[string]any)
	if len(api) != 1 || api["type"] != "gemini-generate-content" {
		t.Fatalf("格式切换补丁=%#v", patch)
	}
	if _, ok := patch["access"]; ok {
		t.Fatal("格式切换不能包含 access")
	}
	if formatOnly.MetadataPatch() != nil {
		t.Fatal("格式切换不能物化名称/启停")
	}

	baseURL := "https://new.example.com/v1"
	key := ""
	enabled := false
	save := ProviderSaveRequest{
		ProviderID: "p", APIType: "openai-responses", BaseURL: &baseURL,
		APIKey: &key, AccessType: "api-key", ProviderName: stringPointer(" Renamed "), Enabled: &enabled,
	}
	if err := save.Validate(); err != nil {
		t.Fatal(err)
	}
	patch = save.ConfigPatch()
	api = patch["api"].(map[string]any)
	if api["type"] != "openai-responses" || api["baseUrl"] != baseURL {
		t.Fatalf("连接补丁=%#v", patch)
	}
	access := patch["access"].(map[string]any)
	if access["type"] != "api-key" || access["apiKey"] != "" {
		t.Fatalf("Key 补丁=%#v", patch)
	}
	if _, ok := api["headers"]; ok {
		t.Fatal("普通保存不能重写 headers")
	}
	metadata := save.MetadataPatch()
	if metadata["providerName"] != "Renamed" || metadata["enabled"] != false {
		t.Fatalf("metadata=%#v", metadata)
	}
}

func TestProviderModelConfigInputBuildsSparseAndManual(t *testing.T) {
	context := 200000
	maxOutput := 16384
	image := true
	sparse := ProviderModelConfigInput{
		ContextWindow: &context, InputImage: &image, MaxOutputTokens: &maxOutput,
		ReasoningLevels: []string{"low", "high"}, ReasoningMap: stringPointer("{}"),
	}
	object, err := sparse.Object()
	if err != nil {
		t.Fatal(err)
	}
	properties := object["properties"].(map[string]any)
	if properties["contextWindow"] != context {
		t.Fatalf("sparse properties=%#v", properties)
	}
	if properties["inputFormat"].(map[string]any)["supportsImage"] != true {
		t.Fatal("sparse 输入能力缺失")
	}
	if _, ok := properties["supportsJsonSchemaOutput"]; ok {
		t.Fatal("未设置的能力不能写入补丁")
	}

	manual := ProviderModelConfigInput{
		Manual: true, ContextWindow: &context, MaxOutputTokens: &maxOutput,
		InputImage: boolPointerTest(true), InputVideo: boolPointerTest(false), InputPDF: boolPointerTest(false),
		SupportsJSONSchemaOutput: boolPointerTest(true), SupportsNativeWebSearch: boolPointerTest(false),
		SupportsMidConversationSystem: boolPointerTest(false),
		ReasoningLevels:               []string{"low", "high"}, ReasoningMap: stringPointer("{}"),
	}
	object, err = manual.Object()
	if err != nil {
		t.Fatal(err)
	}
	props := object["properties"].(map[string]any)
	for _, key := range []string{"contextWindow", "supportsJsonSchemaOutput", "supportsNativeWebSearch", "supportsMidConversationSystem", "inputFormat"} {
		if _, ok := props[key]; !ok {
			t.Fatalf("固定配置缺少 %s: %#v", key, props)
		}
	}
	if _, ok := object["optionSpecs"].(map[string]any)["reasoningLevel"]; !ok {
		t.Fatal("固定配置缺少推理等级")
	}

	invalid := ProviderModelConfigInput{Manual: true}
	if _, err = invalid.Object(); err == nil {
		t.Fatal("不完整固定配置未被拒绝")
	}
	onlyLevels := ProviderModelConfigInput{ReasoningLevels: []string{"low"}}
	if _, err = onlyLevels.Object(); err == nil {
		t.Fatal("推理等级缺少映射未被拒绝")
	}
}

func TestProviderConnectivityResultValidation(t *testing.T) {
	if err := (ProviderConnectivityResult{Success: true}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (ProviderConnectivityResult{Success: false, Error: &ProviderConnectivityError{Code: "provider-unavailable", Message: "x"}}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (ProviderConnectivityResult{Success: true, Error: &ProviderConnectivityError{}}).Validate(); err == nil {
		t.Fatal("成功结果携带错误未被拒绝")
	}
	if err := (ProviderConnectivityResult{Success: false}).Validate(); err == nil {
		t.Fatal("失败结果缺少错误未被拒绝")
	}
	if err := (ProviderConnectivityResult{Success: false, Error: &ProviderConnectivityError{Code: "other"}}).Validate(); err == nil {
		t.Fatal("未知错误 code 未被拒绝")
	}
}

func boolPointerTest(value bool) *bool { return &value }
