package transport

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

const providerViewFixture = `{
  "revision": 3,
  "providerOrder": ["p"],
  "providerTemplates": [{
    "templateId": "openai",
    "templateNameMap": {"zh-CN": "OpenAI", "en-US": "OpenAI"},
    "config": {"api": {"type": "openai-responses", "baseUrl": "https://api.openai.com/v1"}}
  }],
  "providers": [{
    "providerId": "p",
    "providerName": "Fixture",
    "enabled": true,
    "executable": true,
    "effectiveConfig": {
      "group": "standard-personal",
      "access": {"type": "api-key", "apiKey": "sk-fixture-secret"},
      "api": {"type": "openai-responses", "baseUrl": "https://api.openai.com/v1", "headers": {"x-keep": "yes"}}
    },
    "issues": [],
    "models": [{
      "kind": "candidate",
      "modelId": "m",
      "builtin": false,
      "effectiveBuiltinConfig": {},
      "useRecommendedConfig": true,
      "effectiveConfig": {
        "properties": {"contextWindow": 1000, "inputFormat": {"supportsText": true, "supportsImage": true}},
        "optionSpecs": {"reasoningLevel": {"values": ["low", "high"], "map": "{}"}}
      },
      "enabled": true,
      "executable": true,
      "selectable": true,
      "issues": []
    }]
  }]
}`

func providerClientForTest(t *testing.T, conn ports.ChannelConn) *ProviderSettingsClient {
	t.Helper()
	client, err := NewProviderSettingsClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestProviderSettingsClientGetViewAndRefresh(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{"provider-settings.getView": json.RawMessage(providerViewFixture)}}
	client := providerClientForTest(t, conn)
	view, err := client.GetView(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if view.Revision != 3 || len(view.Providers) != 1 || view.Providers[0].EffectiveAPIKey() != "sk-fixture-secret" {
		t.Fatalf("视图投影错误: %+v", view)
	}
	if len(conn.calls) != 1 || conn.calls[0].channel != "provider-settings" || conn.calls[0].method != "getView" || len(conn.calls[0].args) != 0 {
		t.Fatalf("调用=%#v", conn.calls)
	}
	conn.responses["provider-settings.refresh"] = json.RawMessage(providerViewFixture)
	if _, err = client.Refresh(context.Background(), "settings:manual"); err != nil {
		t.Fatal(err)
	}
	if conn.calls[1].method != "refresh" || conn.calls[1].args[0] != "settings:manual" {
		t.Fatalf("refresh 调用=%#v", conn.calls[1])
	}
	if _, err = client.Refresh(context.Background(), " "); err == nil {
		t.Fatal("空 refresh 原因未被拒绝")
	}
}

func TestProviderSettingsClientRejectsInvalidViewWithoutLeakingKey(t *testing.T) {
	raw := strings.Replace(providerViewFixture, `"type": "openai-responses"`, `"type": "unknown-api"`, 1)
	conn := &fakeGitConn{responses: map[string]json.RawMessage{"provider-settings.getView": json.RawMessage(raw)}}
	client := providerClientForTest(t, conn)
	_, err := client.GetView(context.Background())
	if !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("应返回协议错误: %v", err)
	}
	if strings.Contains(err.Error(), "sk-fixture-secret") {
		t.Fatal("协议错误泄漏 API Key")
	}
}

func TestProviderSettingsClientCreateAndSavePatches(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"provider-settings.createPersonalProvider":      json.RawMessage(`{"providerId":"created","view":` + providerViewFixture + `}`),
		"provider-settings.savePersonalProviderOverlay": json.RawMessage(providerViewFixture),
	}}
	client := providerClientForTest(t, conn)
	created, err := client.CreateProvider(context.Background(), contracts.ProviderCreateRequest{TemplateID: "openai", Locale: "en-US"})
	if err != nil {
		t.Fatal(err)
	}
	if created.ProviderID != "created" || created.View.Revision != 3 {
		t.Fatalf("创建结果=%+v", created)
	}
	if conn.calls[0].method != "createPersonalProvider" || len(conn.calls[0].args) != 1 {
		t.Fatalf("创建调用=%#v", conn.calls[0])
	}
	input := conn.calls[0].args[0].(contracts.ProviderCreateRequest)
	if input.TemplateID != "openai" || input.Locale != "en-US" {
		t.Fatalf("创建参数=%+v", input)
	}

	format := contracts.ProviderSaveRequest{ProviderID: "p", APIType: "gemini-generate-content"}
	if _, err = client.SaveProvider(context.Background(), format); err != nil {
		t.Fatal(err)
	}
	call := conn.calls[1]
	if call.method != "savePersonalProviderOverlay" || len(call.args) != 2 {
		t.Fatalf("格式保存调用=%#v", call)
	}
	config := call.args[1].(map[string]any)
	api := config["api"].(map[string]any)
	if len(api) != 1 || api["type"] != "gemini-generate-content" {
		t.Fatalf("格式保存补丁=%#v", config)
	}
	if _, ok := config["access"]; ok {
		t.Fatal("格式保存不能重写 access")
	}

	baseURL := "https://new.example.com/v1"
	key := "sk-new"
	name := "Renamed"
	enabled := true
	save := contracts.ProviderSaveRequest{
		ProviderID: "p", APIType: "openai-responses", BaseURL: &baseURL,
		APIKey: &key, AccessType: "api-key", ProviderName: &name, Enabled: &enabled,
	}
	if _, err = client.SaveProvider(context.Background(), save); err != nil {
		t.Fatal(err)
	}
	call = conn.calls[2]
	if len(call.args) != 3 {
		t.Fatalf("连接保存调用=%#v", call)
	}
	config = call.args[1].(map[string]any)
	if config["api"].(map[string]any)["baseUrl"] != baseURL {
		t.Fatalf("连接保存补丁=%#v", config)
	}
	if config["access"].(map[string]any)["apiKey"] != "sk-new" {
		t.Fatalf("Key 补丁=%#v", config)
	}
	metadata := call.args[2].(map[string]any)
	if metadata["providerName"] != "Renamed" || metadata["enabled"] != true {
		t.Fatalf("metadata=%#v", metadata)
	}
	if _, ok := config["headers"]; ok {
		t.Fatal("保存不能重写 headers")
	}

	// Host 保存入口整体替换 personal overlay；带基线时必须保留未修改的 Key/URL/headers。
	group := "standard-personal"
	existingURL := "https://existing.example.com/v1"
	existingKey := "sk-existing"
	base := &contracts.ProviderConfig{
		Group:  &group,
		Access: &contracts.ProviderAccessConfig{Type: "api-key", APIKey: &existingKey},
		API:    &contracts.ProviderAPIConfig{Type: "openai-chat-completions", BaseURL: &existingURL, Headers: map[string]string{"x-keep": "yes"}},
	}
	mergedRequest := contracts.ProviderSaveRequest{ProviderID: "p", APIType: "gemini-generate-content", PersonalBase: base}
	if _, err = client.SaveProvider(context.Background(), mergedRequest); err != nil {
		t.Fatal(err)
	}
	merged := conn.calls[3].args[1].(map[string]any)
	mergedAPI := merged["api"].(map[string]any)
	if mergedAPI["type"] != "gemini-generate-content" || mergedAPI["baseUrl"] != existingURL ||
		mergedAPI["headers"].(map[string]any)["x-keep"] != "yes" {
		t.Fatalf("基线合并丢失连接字段: %#v", merged)
	}
	if merged["access"].(map[string]any)["apiKey"] != existingKey {
		t.Fatalf("基线合并丢失 Key: %#v", merged)
	}
	if _, ok := merged["builtinModelIds"]; ok {
		t.Fatal("personal overlay 不能发送 builtinModelIds")
	}
	if _, ok := merged["personalModelIds"]; ok {
		t.Fatal("personal overlay 不能发送 personalModelIds")
	}
}

func TestProviderSettingsClientModelOperations(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"provider-settings.addPersonalModel":        json.RawMessage(providerViewFixture),
		"provider-settings.savePersonalModelDraft":  json.RawMessage(providerViewFixture),
		"provider-settings.setPersonalModelEnabled": json.RawMessage(providerViewFixture),
		"provider-settings.deletePersonalModel":     json.RawMessage(providerViewFixture),
	}}
	client := providerClientForTest(t, conn)
	contextWindow := 64000
	image := true
	add := contracts.ProviderAddModelRequest{
		ProviderID: "p", ModelID: "m2", UseRecommended: false,
		Config: contracts.ProviderModelConfigInput{
			Manual: true, ContextWindow: &contextWindow, MaxOutputTokens: &contextWindow,
			InputImage: &image, InputVideo: boolPointerTestTransport(false), InputPDF: boolPointerTestTransport(false),
			SupportsJSONSchemaOutput: boolPointerTestTransport(true), SupportsNativeWebSearch: boolPointerTestTransport(false),
			SupportsMidConversationSystem: boolPointerTestTransport(false),
			ReasoningLevels:               []string{"low", "high"}, ReasoningMap: stringPointerTestTransport("{}"),
		},
	}
	if _, err := client.AddModel(context.Background(), add); err != nil {
		t.Fatal(err)
	}
	call := conn.calls[0]
	if call.method != "addPersonalModel" || len(call.args) != 4 || call.args[3] != false {
		t.Fatalf("添加模型调用=%#v", call)
	}
	config := call.args[2].(map[string]any)
	if config["properties"].(map[string]any)["contextWindow"] != contextWindow {
		t.Fatalf("模型配置=%#v", config)
	}

	draft := contracts.ProviderModelDraftRequest{
		ProviderID: "p", OriginalModelID: "m", ModelID: "m2", UseRecommended: true, BasedOnRevision: 3,
		Config: contracts.ProviderModelConfigInput{Enabled: boolPointerTestTransport(true)},
	}
	if _, err := client.SaveModelDraft(context.Background(), draft); err != nil {
		t.Fatal(err)
	}
	call = conn.calls[1]
	if call.method != "savePersonalModelDraft" || len(call.args) != 1 {
		t.Fatalf("模型草稿调用=%#v", call)
	}
	payload := call.args[0].(map[string]any)
	for _, key := range []string{"providerId", "originalModelId", "nextModelId", "personalConfig", "useRecommendedConfig", "basedOnRevision"} {
		if _, ok := payload[key]; !ok {
			t.Fatalf("模型草稿缺少 %s: %#v", key, payload)
		}
	}
	if payload["basedOnRevision"] != 3 || payload["nextModelId"] != "m2" || payload["useRecommendedConfig"] != true {
		t.Fatalf("模型草稿=%#v", payload)
	}

	// 智能模式保存必须保留已有稀疏个人覆盖，不能把空草稿变成删除覆盖。
	existingContext := 2048
	existingMap := "{}"
	draft.PersonalBase = &contracts.ModelConfig{
		Properties: &contracts.ModelProperties{ContextWindow: &existingContext},
		OptionSpecs: &contracts.ModelOptionSpecs{
			ReasoningLevel: &contracts.ReasoningLevelSpec{Values: []string{"low", "high"}, Map: &existingMap},
		},
	}
	if _, err := client.SaveModelDraft(context.Background(), draft); err != nil {
		t.Fatal(err)
	}
	mergedDraft := conn.calls[2].args[0].(map[string]any)["personalConfig"].(map[string]any)
	if mergedDraft["properties"].(map[string]any)["contextWindow"] != float64(existingContext) {
		t.Fatalf("模型智能覆盖丢失上下文: %#v", mergedDraft)
	}
	if mergedDraft["optionSpecs"].(map[string]any)["reasoningLevel"].(map[string]any)["values"].([]any)[0] != "low" {
		t.Fatalf("模型智能覆盖丢失推理等级: %#v", mergedDraft)
	}
	if mergedDraft["enabled"] != true {
		t.Fatalf("模型智能覆盖未合并 enabled: %#v", mergedDraft)
	}

	if _, err := client.SetModelEnabled(context.Background(), "p", "m", false); err != nil {
		t.Fatal(err)
	}
	call = conn.calls[3]
	if call.method != "setPersonalModelEnabled" || len(call.args) != 3 || call.args[2] != false {
		t.Fatalf("模型启停调用=%#v", call)
	}
	if _, err := client.DeleteModel(context.Background(), "p", "m"); err != nil {
		t.Fatal(err)
	}
	call = conn.calls[4]
	if call.method != "deletePersonalModel" || len(call.args) != 2 {
		t.Fatalf("删除模型调用=%#v", call)
	}
}

func TestProviderSettingsClientConnectivityAndErrorIdentity(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"provider-settings.testModelConnectivity": json.RawMessage(`{"success":false,"error":{"message":"unavailable","code":"provider-unavailable"}}`),
	}}
	client := providerClientForTest(t, conn)
	result, err := client.TestConnectivity(context.Background(), contracts.ProviderConnectivityInput{
		WorkspacePath: "/tmp/nd32", WorkspaceIdentity: "identity", ProviderID: "p", ModelID: "m",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Success || result.Error == nil || result.Error.Code != "provider-unavailable" {
		t.Fatalf("连接测试结果=%+v", result)
	}
	call := conn.calls[0]
	if call.method != "testModelConnectivity" || len(call.args) != 1 {
		t.Fatalf("连接测试调用=%#v", call)
	}
	input := call.args[0].(contracts.ProviderConnectivityInput)
	if input.WorkspacePath != "/tmp/nd32" || input.WorkspaceIdentity != "identity" {
		t.Fatalf("连接测试输入=%+v", input)
	}

	sentinel := errors.New("host down")
	conn.err = sentinel
	if _, err = client.GetView(context.Background()); !errors.Is(err, sentinel) {
		t.Fatalf("错误身份丢失: %v", err)
	}
	if _, err = NewProviderSettingsClientFrom(nil); err == nil {
		t.Fatal("空 source 未被拒绝")
	}
}

func boolPointerTestTransport(value bool) *bool       { return &value }
func stringPointerTestTransport(value string) *string { return &value }
