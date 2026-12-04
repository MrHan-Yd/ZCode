package transport

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

// TestNativeHostProviderSettingsIntegration 复用真实 native Host 产物验证 ND32：
// 模板、自定义供应商/模型写入、同 Registry 的发送目录、重启恢复、错误边界与 Key 不外泄。
// 未提供 ZCODE_NATIVE_HOST_RUNTIME/BUNDLE/VERSION 时跳过。
func TestNativeHostProviderSettingsIntegration(t *testing.T) {
	runtimePath, bundlePath, version := os.Getenv("ZCODE_NATIVE_HOST_RUNTIME"), os.Getenv("ZCODE_NATIVE_HOST_BUNDLE"), os.Getenv("ZCODE_NATIVE_VERSION")
	if runtimePath == "" || bundlePath == "" || version == "" {
		t.Skip("set native Host runtime/bundle/version to run provider settings integration")
	}
	root := t.TempDir()
	home, data := filepath.Join(root, "home"), filepath.Join(root, "data")
	classic := filepath.Join(home, ".zcode", "v2", "setting.json")
	if err := os.MkdirAll(filepath.Dir(classic), 0o700); err != nil {
		t.Fatal(err)
	}
	sentinel := []byte(`{"locale":"en-US","httpProxy":"classic.invalid","secret":"nd32-classic-sentinel"}`)
	if err := os.WriteFile(classic, sentinel, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	stderr := &settingsTestStderr{}
	source := &settingsSource{}
	start := func() (*Host, *Channel) {
		t.Helper()
		host, err := StartHost(HostConfig{
			RuntimePath: runtimePath, BundlePath: bundlePath, WorkingDir: root, DataBaseDir: data,
			NativeVersion: version, ClientID: "nd32-providers", Stderr: stderr,
			Env: map[string]string{"HOME": home, "USERPROFILE": home, "ZCODE_NATIVE_USER_HOME": home, "ZCODE_CUA_PRODUCT_HELPER": "0"},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = host.Close(context.Background()) })
		if _, err = host.Handshake(ctx); err != nil {
			t.Fatal(err)
		}
		channel, err := host.Channel()
		if err != nil {
			t.Fatal(err)
		}
		if err = channel.WaitInitialize(ctx); err != nil {
			t.Fatal(err)
		}
		source.conn = channel
		return host, channel
	}
	host, channel := start()
	client, err := NewProviderSettingsClientFrom(source)
	if err != nil {
		t.Fatal(err)
	}
	view, err := client.GetView(ctx)
	if err != nil {
		t.Fatalf("读取供应商视图失败: %v", err)
	}
	if len(view.ProviderTemplates) < 20 {
		t.Fatalf("模板数量=%d，期望至少 20", len(view.ProviderTemplates))
	}
	apiTypes := map[string]bool{}
	for _, template := range view.ProviderTemplates {
		if template.Config.API != nil {
			apiTypes[template.Config.API.Type] = true
		}
	}
	for _, apiType := range []string{"anthropic-messages", "openai-chat-completions", "openai-responses"} {
		if !apiTypes[apiType] {
			t.Fatalf("模板目录缺少 API 格式 %s", apiType)
		}
	}
	if len(view.PersonalProviders()) != 0 {
		t.Fatalf("临时数据根不应有自定义供应商: %+v", view.PersonalProviders())
	}

	created, err := client.CreateProvider(ctx, contracts.ProviderCreateRequest{ProviderName: "ND32 Fixture", Locale: "zh-CN"})
	if err != nil {
		t.Fatalf("创建供应商失败: %v", err)
	}
	providerID := created.ProviderID
	if strings.TrimSpace(providerID) == "" {
		t.Fatal("创建供应商缺少 ID")
	}
	baseURL := "https://api.example.com/v1"
	secret := "nd32-secret-sentinel"
	if view, err = client.SaveProvider(ctx, contracts.ProviderSaveRequest{
		ProviderID: providerID, APIType: "openai-chat-completions", BaseURL: &baseURL,
		APIKey: &secret, AccessType: "api-key",
	}); err != nil {
		t.Fatalf("保存供应商连接失败: %v", err)
	}
	provider, ok := view.Provider(providerID)
	if !ok || provider.EffectiveBaseURL() != baseURL || provider.EffectiveAPIKey() != secret || provider.EffectiveAPIType() != "openai-chat-completions" {
		t.Fatalf("供应商连接投影错误: %+v", provider)
	}

	// 切换协议只写 api.type：URL 与 Key 必须保留。
	if view, err = client.SaveProvider(ctx, contracts.ProviderSaveRequest{
		ProviderID: providerID, APIType: "gemini-generate-content", PersonalBase: provider.PersonalConfig,
	}); err != nil {
		t.Fatalf("切换 API 格式失败: %v", err)
	}
	provider, _ = view.Provider(providerID)
	if provider.EffectiveAPIType() != "gemini-generate-content" || provider.EffectiveBaseURL() != baseURL || provider.EffectiveAPIKey() != secret {
		t.Fatalf("切换格式重写了连接字段: %+v", provider)
	}

	contextWindow, maxOutput := 32000, 4096
	image := true
	reasoningMap := `{"reasoning_effort": reasoningLevel}`
	if view, err = client.AddModel(ctx, contracts.ProviderAddModelRequest{
		ProviderID: providerID, ModelID: "nd32-fixture-model", UseRecommended: false,
		Config: contracts.ProviderModelConfigInput{
			Manual: true, ContextWindow: &contextWindow, MaxOutputTokens: &maxOutput,
			InputImage: &image, InputVideo: boolPointerTestTransport(false), InputPDF: boolPointerTestTransport(false),
			SupportsJSONSchemaOutput: boolPointerTestTransport(true), SupportsNativeWebSearch: boolPointerTestTransport(false),
			SupportsMidConversationSystem: boolPointerTestTransport(false),
			ReasoningLevels:               []string{"low", "high"}, ReasoningMap: &reasoningMap,
		},
	}); err != nil {
		t.Fatalf("添加模型失败: %v", err)
	}
	provider, _ = view.Provider(providerID)
	var model contracts.ModelProviderModel
	found := false
	for _, candidate := range provider.Models {
		if candidate.ModelID == "nd32-fixture-model" {
			model, found = candidate, true
			break
		}
	}
	if !found || model.ContextWindow() != contextWindow || !model.SupportsImage() || model.Enabled == false {
		t.Fatalf("模型投影错误: %+v", model)
	}

	// 模型详情：固定配置整体保存，ID 保持不变，能力/上下文/推理等级按提交值生效。
	editedContext, editedMax := 64000, 2048
	editedMap := `{"reasoning_effort": reasoningLevel}`
	if view, err = client.SaveModelDraft(ctx, contracts.ProviderModelDraftRequest{
		ProviderID: providerID, OriginalModelID: "nd32-fixture-model", ModelID: "nd32-fixture-model",
		UseRecommended: false, BasedOnRevision: view.Revision,
		Config: contracts.ProviderModelConfigInput{
			Manual: true, ContextWindow: &editedContext, MaxOutputTokens: &editedMax,
			InputImage: boolPointerTestTransport(false), InputVideo: boolPointerTestTransport(false), InputPDF: boolPointerTestTransport(false),
			SupportsJSONSchemaOutput: boolPointerTestTransport(true), SupportsNativeWebSearch: boolPointerTestTransport(true),
			SupportsMidConversationSystem: boolPointerTestTransport(false),
			ReasoningLevels:               []string{"low", "medium", "high"}, ReasoningMap: &editedMap,
		},
	}); err != nil {
		t.Fatalf("编辑模型固定配置失败: %v", err)
	}
	provider, _ = view.Provider(providerID)
	found = false
	for _, candidate := range provider.Models {
		if candidate.ModelID == "nd32-fixture-model" {
			model, found = candidate, true
		}
	}
	if !found || model.ContextWindow() != editedContext || model.SupportsImage() || len(model.ReasoningLevels()) != 3 {
		t.Fatalf("模型固定配置未生效: %+v", model)
	}

	// 模板供应商使用同一 Registry 的内置模型；设置页标记可选择的模型必须出现在发送目录。
	templateProvider, err := client.CreateProvider(ctx, contracts.ProviderCreateRequest{TemplateID: "openai", Locale: "en-US"})
	if err != nil {
		t.Fatalf("创建模板供应商失败: %v", err)
	}
	templateSecret := "nd32-template-secret"
	if view, err = client.SaveProvider(ctx, contracts.ProviderSaveRequest{
		ProviderID: templateProvider.ProviderID, APIKey: &templateSecret, AccessType: "api-key",
	}); err != nil {
		t.Fatalf("保存模板供应商 Key 失败: %v", err)
	}
	template, ok := view.Provider(templateProvider.ProviderID)
	if !ok {
		t.Fatal("模板供应商未出现在视图")
	}
	var sendable contracts.ModelProviderModel
	found = false
	for _, candidate := range template.Models {
		if candidate.Executable && candidate.Selectable {
			sendable, found = candidate, true
			break
		}
	}
	if !found {
		t.Fatalf("模板供应商没有可发送模型: %+v", template.Models)
	}
	git, err := NewGitClient(channel)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := git.GetModelCatalog(ctx)
	if err != nil {
		t.Fatalf("读取发送模型目录失败: %v", err)
	}
	visible := false
	for _, option := range catalog.Models {
		if option.ProviderID == templateProvider.ProviderID && option.ModelID == sendable.ModelID {
			visible = true
		}
	}
	if !visible {
		t.Fatalf("设置页可发送模型未进入发送目录: %+v", catalog.Models)
	}

	// 禁用供应商后连接测试由服务资格拦截，不触发真实网络。
	disabled := false
	if view, err = client.SaveProvider(ctx, contracts.ProviderSaveRequest{
		ProviderID: providerID, Enabled: &disabled, PersonalBase: provider.PersonalConfig,
	}); err != nil {
		t.Fatalf("禁用供应商失败: %v", err)
	}
	result, err := client.TestConnectivity(ctx, contracts.ProviderConnectivityInput{
		WorkspacePath: root, ProviderID: providerID, ModelID: "nd32-fixture-model",
	})
	if err != nil {
		t.Fatalf("连接测试调用失败: %v", err)
	}
	if result.Success || result.Error == nil || result.Error.Code != "provider-unavailable" {
		t.Fatalf("禁用供应商连接测试结果=%+v", result)
	}

	// 重启后恢复同一供应商/模型与 Key；读取视图需要返回真实 Key 供设置页编辑。
	if _, err = host.Close(ctx); err != nil {
		t.Fatalf("重启前关闭 Host 失败: %v", err)
	}
	host, channel = start()
	client, _ = NewProviderSettingsClientFrom(source)
	view, err = client.GetView(ctx)
	if err != nil {
		t.Fatalf("重启后读取供应商失败: %v", err)
	}
	provider, ok = view.Provider(providerID)
	if !ok || provider.EffectiveAPIKey() != secret {
		t.Fatalf("重启后供应商未恢复: %+v", provider)
	}
	found = false
	for _, candidate := range provider.Models {
		if candidate.ModelID == "nd32-fixture-model" {
			found = true
		}
	}
	if !found {
		t.Fatal("重启后模型未恢复")
	}
	if template, ok = view.Provider(templateProvider.ProviderID); !ok || template.EffectiveAPIKey() != templateSecret {
		t.Fatalf("重启后模板供应商未恢复: %+v", template)
	}

	if _, err = client.DeleteModel(ctx, providerID, "nd32-fixture-model"); err != nil {
		t.Fatalf("删除模型失败: %v", err)
	}
	if _, err = client.DeleteProvider(ctx, providerID); err != nil {
		t.Fatalf("删除供应商失败: %v", err)
	}
	if view, err = client.DeleteProvider(ctx, templateProvider.ProviderID); err != nil {
		t.Fatalf("删除模板供应商失败: %v", err)
	}
	for _, personal := range view.PersonalProviders() {
		if personal.ProviderID == providerID || personal.ProviderID == templateProvider.ProviderID {
			t.Fatal("删除后供应商仍存在")
		}
	}
	if stderr.contains(secret) || stderr.contains(templateSecret) {
		t.Fatal("Host stderr 泄漏 API Key")
	}
	classicAfter, err := os.ReadFile(classic)
	if err != nil {
		t.Fatal(err)
	}
	if string(classicAfter) != string(sentinel) {
		t.Fatal("经典设置 sentinel 被修改")
	}
	var raw map[string]any
	if err = json.Unmarshal(classicAfter, &raw); err != nil || raw["secret"] != "nd32-classic-sentinel" {
		t.Fatal("经典设置 sentinel 内容变化")
	}
}
