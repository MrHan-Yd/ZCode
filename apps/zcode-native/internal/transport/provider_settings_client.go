package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// ProviderSettingsClient 只访问窗口 base Host 的 provider-settings 服务；
// 不缓存 Provider 事实、不把 workspace 路由混入配置写入。
type ProviderSettingsClient struct{ source ports.ChannelSource }

func NewProviderSettingsClientFrom(source ports.ChannelSource) (*ProviderSettingsClient, error) {
	if source == nil {
		return nil, fmt.Errorf("provider-settings client 需要原生 Host 连接来源")
	}
	return &ProviderSettingsClient{source: source}, nil
}

func (c *ProviderSettingsClient) call(ctx context.Context, method string, args []any) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || c.source == nil {
		return nil, fmt.Errorf("provider-settings client 未初始化")
	}
	conn, err := c.source.Channel()
	if err != nil {
		return nil, fmt.Errorf("模型供应商 Host 连接不可用: %w", err)
	}
	if conn == nil {
		return nil, fmt.Errorf("模型供应商 Host 尚未连接")
	}
	raw, err := conn.Call(ctx, ChannelProviderSettings, method, args)
	if err != nil {
		// 不拼接参数：保存参数可能包含 API Key。
		return nil, fmt.Errorf("provider-settings.%s 失败: %w", method, err)
	}
	return raw, nil
}

func (c *ProviderSettingsClient) decodeView(raw json.RawMessage) (contracts.ModelProviderView, error) {
	var view contracts.ModelProviderView
	if err := json.Unmarshal(raw, &view); err != nil {
		return contracts.ModelProviderView{}, fmt.Errorf("%w: provider-settings 视图无效: %v", contracts.ErrProtocol, err)
	}
	if err := view.Validate(); err != nil {
		return contracts.ModelProviderView{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
	}
	return view, nil
}

func (c *ProviderSettingsClient) GetView(ctx context.Context) (contracts.ModelProviderView, error) {
	raw, err := c.call(ctx, "getView", []any{})
	if err != nil {
		return contracts.ModelProviderView{}, err
	}
	return c.decodeView(raw)
}

func (c *ProviderSettingsClient) Refresh(ctx context.Context, reason string) (contracts.ModelProviderView, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return contracts.ModelProviderView{}, fmt.Errorf("供应商刷新缺少原因")
	}
	raw, err := c.call(ctx, "refresh", []any{reason})
	if err != nil {
		return contracts.ModelProviderView{}, err
	}
	return c.decodeView(raw)
}

func (c *ProviderSettingsClient) CreateProvider(ctx context.Context, input contracts.ProviderCreateRequest) (contracts.ProviderCreationResult, error) {
	if err := input.Validate(); err != nil {
		return contracts.ProviderCreationResult{}, err
	}
	raw, err := c.call(ctx, "createPersonalProvider", []any{input})
	if err != nil {
		return contracts.ProviderCreationResult{}, err
	}
	var result struct {
		ProviderID string                      `json:"providerId"`
		View       contracts.ModelProviderView `json:"view"`
	}
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.ProviderCreationResult{}, fmt.Errorf("%w: 供应商创建结果无效: %v", contracts.ErrProtocol, err)
	}
	if strings.TrimSpace(result.ProviderID) == "" {
		return contracts.ProviderCreationResult{}, fmt.Errorf("%w: 供应商创建结果缺少 providerId", contracts.ErrProtocol)
	}
	if err = result.View.Validate(); err != nil {
		return contracts.ProviderCreationResult{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
	}
	return contracts.ProviderCreationResult{ProviderID: result.ProviderID, View: result.View}, nil
}

func (c *ProviderSettingsClient) SaveProvider(ctx context.Context, request contracts.ProviderSaveRequest) (contracts.ModelProviderView, error) {
	if err := request.Validate(); err != nil {
		return contracts.ModelProviderView{}, err
	}
	config := providerOverlayConfig(request.PersonalBase, request.ConfigPatch())
	args := []any{request.ProviderID, config}
	if metadata := request.MetadataPatch(); metadata != nil {
		args = append(args, metadata)
	}
	raw, err := c.call(ctx, "savePersonalProviderOverlay", args)
	if err != nil {
		return contracts.ModelProviderView{}, err
	}
	return c.decodeView(raw)
}

// providerOverlayConfig 还原 Host 需要的完整 personal overlay。
// Host 的 savePersonalProviderOverlay 是整体替换该层，不是字段级补丁；
// 只发送变更叶子会丢掉已保存的 Key/URL/headers。模型成员由 Host 单独归一，不在此发送。
func providerOverlayConfig(base *contracts.ProviderConfig, patch map[string]any) map[string]any {
	config := map[string]any{}
	if base != nil {
		raw, err := json.Marshal(base)
		if err == nil {
			_ = json.Unmarshal(raw, &config)
		}
		delete(config, "builtinModelIds")
		delete(config, "personalModelIds")
	}
	for key, value := range patch {
		child, ok := value.(map[string]any)
		if !ok {
			config[key] = value
			continue
		}
		existing, _ := config[key].(map[string]any)
		if existing == nil {
			existing = map[string]any{}
		}
		for field, fieldValue := range child {
			existing[field] = fieldValue
		}
		config[key] = existing
	}
	return config
}

func (c *ProviderSettingsClient) DeleteProvider(ctx context.Context, providerID string) (contracts.ModelProviderView, error) {
	providerID = strings.TrimSpace(providerID)
	if providerID == "" {
		return contracts.ModelProviderView{}, fmt.Errorf("删除供应商缺少 providerId")
	}
	raw, err := c.call(ctx, "deletePersonalProvider", []any{providerID})
	if err != nil {
		return contracts.ModelProviderView{}, err
	}
	return c.decodeView(raw)
}

func (c *ProviderSettingsClient) AddModel(ctx context.Context, request contracts.ProviderAddModelRequest) (contracts.ModelProviderView, error) {
	if err := request.Validate(); err != nil {
		return contracts.ModelProviderView{}, err
	}
	config, err := request.Config.Object()
	if err != nil {
		return contracts.ModelProviderView{}, err
	}
	raw, err := c.call(ctx, "addPersonalModel", []any{
		strings.TrimSpace(request.ProviderID), strings.TrimSpace(request.ModelID), config, request.UseRecommended,
	})
	if err != nil {
		return contracts.ModelProviderView{}, err
	}
	return c.decodeView(raw)
}

func (c *ProviderSettingsClient) SaveModelDraft(ctx context.Context, request contracts.ProviderModelDraftRequest) (contracts.ModelProviderView, error) {
	if err := request.Validate(); err != nil {
		return contracts.ModelProviderView{}, err
	}
	config, err := request.Config.Object()
	if err != nil {
		return contracts.ModelProviderView{}, err
	}
	// 智能模式只覆盖显式编辑的叶子；已有稀疏个人覆盖必须保留，不能被空草稿删除。
	if request.UseRecommended && request.PersonalBase != nil {
		config = mergeModelConfig(request.PersonalBase, config)
	}
	payload := map[string]any{
		"providerId":           strings.TrimSpace(request.ProviderID),
		"originalModelId":      strings.TrimSpace(request.OriginalModelID),
		"nextModelId":          strings.TrimSpace(request.ModelID),
		"personalConfig":       config,
		"useRecommendedConfig": request.UseRecommended,
		"basedOnRevision":      request.BasedOnRevision,
	}
	raw, err := c.call(ctx, "savePersonalModelDraft", []any{payload})
	if err != nil {
		return contracts.ModelProviderView{}, err
	}
	return c.decodeView(raw)
}

func (c *ProviderSettingsClient) SetModelEnabled(ctx context.Context, providerID, modelID string, enabled bool) (contracts.ModelProviderView, error) {
	providerID, modelID = strings.TrimSpace(providerID), strings.TrimSpace(modelID)
	if providerID == "" || modelID == "" {
		return contracts.ModelProviderView{}, fmt.Errorf("模型启停缺少 provider/model")
	}
	raw, err := c.call(ctx, "setPersonalModelEnabled", []any{providerID, modelID, enabled})
	if err != nil {
		return contracts.ModelProviderView{}, err
	}
	return c.decodeView(raw)
}

func (c *ProviderSettingsClient) DeleteModel(ctx context.Context, providerID, modelID string) (contracts.ModelProviderView, error) {
	providerID, modelID = strings.TrimSpace(providerID), strings.TrimSpace(modelID)
	if providerID == "" || modelID == "" {
		return contracts.ModelProviderView{}, fmt.Errorf("删除模型缺少 provider/model")
	}
	raw, err := c.call(ctx, "deletePersonalModel", []any{providerID, modelID})
	if err != nil {
		return contracts.ModelProviderView{}, err
	}
	return c.decodeView(raw)
}

func (c *ProviderSettingsClient) TestConnectivity(ctx context.Context, input contracts.ProviderConnectivityInput) (contracts.ProviderConnectivityResult, error) {
	if err := input.Validate(); err != nil {
		return contracts.ProviderConnectivityResult{}, err
	}
	raw, err := c.call(ctx, "testModelConnectivity", []any{input})
	if err != nil {
		return contracts.ProviderConnectivityResult{}, err
	}
	var result contracts.ProviderConnectivityResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.ProviderConnectivityResult{}, fmt.Errorf("%w: 连接测试结果无效: %v", contracts.ErrProtocol, err)
	}
	if err = result.Validate(); err != nil {
		return contracts.ProviderConnectivityResult{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
	}
	return result, nil
}

var _ ports.ModelProviderGateway = (*ProviderSettingsClient)(nil)

// mergeModelConfig 保留已有稀疏个人覆盖，并叠加本次显式编辑的叶子。
func mergeModelConfig(base *contracts.ModelConfig, patch map[string]any) map[string]any {
	config := map[string]any{}
	if base != nil {
		raw, err := json.Marshal(base)
		if err == nil {
			_ = json.Unmarshal(raw, &config)
		}
	}
	return mergeConfigMap(config, patch)
}

func mergeConfigMap(base, patch map[string]any) map[string]any {
	for key, value := range patch {
		child, ok := value.(map[string]any)
		if !ok {
			base[key] = value
			continue
		}
		existing, _ := base[key].(map[string]any)
		if existing == nil {
			existing = map[string]any{}
		}
		base[key] = mergeConfigMap(existing, child)
	}
	return base
}
