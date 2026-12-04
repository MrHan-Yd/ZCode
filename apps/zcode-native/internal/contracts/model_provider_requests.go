package contracts

import (
	"fmt"
	"strings"
)

func (r ProviderCreateRequest) Validate() error {
	if strings.TrimSpace(r.TemplateID) == "" && strings.TrimSpace(r.ProviderName) == "" {
		return fmt.Errorf("添加供应商需要模板或名称")
	}
	if r.Locale != "" && r.Locale != "zh-CN" && r.Locale != "en-US" {
		return fmt.Errorf("供应商语言无效")
	}
	return nil
}

func (r ProviderSaveRequest) Validate() error {
	if strings.TrimSpace(r.ProviderID) == "" {
		return fmt.Errorf("供应商保存缺少 providerId")
	}
	if r.APIType != "" && !providerContains(providerAPITypes, r.APIType) {
		return fmt.Errorf("API 格式无效: %s", r.APIType)
	}
	if r.AccessType != "" && !providerContains([]string{"api-key", "zhipu-coding-plan-api-key"}, r.AccessType) {
		return fmt.Errorf("API Key access 类型无效: %s", r.AccessType)
	}
	if r.ProviderName != nil && strings.TrimSpace(*r.ProviderName) == "" {
		return fmt.Errorf("供应商名称不能为空")
	}
	if r.APIType == "" && r.BaseURL == nil && r.APIKey == nil && r.ProviderName == nil && r.Enabled == nil {
		return fmt.Errorf("供应商保存没有变更")
	}
	return nil
}

// ConfigPatch 只返回本次显式修改的叶子，供 transport 合并到 PersonalBase。
func (r ProviderSaveRequest) ConfigPatch() map[string]any {
	config := map[string]any{}
	if r.APIType != "" || r.BaseURL != nil {
		api := map[string]any{}
		if r.APIType != "" {
			api["type"] = r.APIType
		}
		if r.BaseURL != nil {
			api["baseUrl"] = *r.BaseURL
		}
		config["api"] = api
	}
	if r.APIKey != nil {
		accessType := r.AccessType
		if accessType == "" {
			accessType = "api-key"
		}
		config["access"] = map[string]any{"type": accessType, "apiKey": *r.APIKey}
	}
	return config
}

// MetadataPatch 返回 nil 表示不修改名称/启停，避免普通字段保存复制继承值。
func (r ProviderSaveRequest) MetadataPatch() map[string]any {
	metadata := map[string]any{}
	if r.ProviderName != nil {
		metadata["providerName"] = strings.TrimSpace(*r.ProviderName)
	}
	if r.Enabled != nil {
		metadata["enabled"] = *r.Enabled
	}
	if len(metadata) == 0 {
		return nil
	}
	return metadata
}

func (i ProviderModelConfigInput) Validate() error {
	if i.ContextWindow != nil && *i.ContextWindow <= 0 {
		return fmt.Errorf("上下文窗口必须为正整数")
	}
	if i.MaxOutputTokens != nil && *i.MaxOutputTokens <= 0 {
		return fmt.Errorf("最大输出 Token 必须为正整数")
	}
	if len(i.ReasoningLevels) > 0 {
		seen := make(map[string]bool, len(i.ReasoningLevels))
		for _, level := range i.ReasoningLevels {
			level = strings.TrimSpace(level)
			if level == "" {
				return fmt.Errorf("推理等级不能包含空值")
			}
			if seen[level] {
				return fmt.Errorf("推理等级不能重复: %s", level)
			}
			seen[level] = true
		}
	}
	if (len(i.ReasoningLevels) > 0) != (i.ReasoningMap != nil) {
		return fmt.Errorf("推理等级和推理参数映射必须同时提供")
	}
	if i.ReasoningMap != nil && strings.TrimSpace(*i.ReasoningMap) == "" {
		return fmt.Errorf("推理参数映射不能为空")
	}
	if i.Manual {
		if i.ContextWindow == nil {
			return fmt.Errorf("固定配置缺少上下文窗口")
		}
		for name, value := range map[string]*bool{
			"图像输入": i.InputImage, "视频输入": i.InputVideo, "PDF 输入": i.InputPDF,
			"结构化输出": i.SupportsJSONSchemaOutput, "原生联网搜索": i.SupportsNativeWebSearch,
			"对话中系统消息": i.SupportsMidConversationSystem,
		} {
			if value == nil {
				return fmt.Errorf("固定配置缺少%s", name)
			}
		}
		if len(i.ReasoningLevels) == 0 {
			return fmt.Errorf("固定配置缺少推理等级")
		}
		if i.MaxOutputTokens == nil {
			return fmt.Errorf("固定配置缺少最大输出 Token")
		}
	}
	return nil
}

// Object 生成 Host 接受的 personalConfig；enabled 由调用方决定是否包含。
func (i ProviderModelConfigInput) Object() (map[string]any, error) {
	if err := i.Validate(); err != nil {
		return nil, err
	}
	config := map[string]any{}
	if i.Enabled != nil {
		config["enabled"] = *i.Enabled
	}
	properties := map[string]any{}
	if i.ContextWindow != nil {
		properties["contextWindow"] = *i.ContextWindow
	}
	if i.InputImage != nil || i.InputVideo != nil || i.InputPDF != nil {
		input := map[string]any{}
		if i.InputImage != nil {
			input["supportsImage"] = *i.InputImage
		}
		if i.InputVideo != nil {
			input["supportsVideo"] = *i.InputVideo
		}
		if i.InputPDF != nil {
			input["supportsPdf"] = *i.InputPDF
		}
		properties["inputFormat"] = input
	}
	if i.SupportsJSONSchemaOutput != nil {
		properties["supportsJsonSchemaOutput"] = *i.SupportsJSONSchemaOutput
	}
	if i.SupportsNativeWebSearch != nil {
		properties["supportsNativeWebSearch"] = *i.SupportsNativeWebSearch
	}
	if i.SupportsMidConversationSystem != nil {
		properties["supportsMidConversationSystem"] = *i.SupportsMidConversationSystem
	}
	if len(properties) > 0 {
		config["properties"] = properties
	}
	optionSpecs := map[string]any{}
	if len(i.ReasoningLevels) > 0 {
		levels := make([]string, 0, len(i.ReasoningLevels))
		for _, level := range i.ReasoningLevels {
			levels = append(levels, strings.TrimSpace(level))
		}
		optionSpecs["reasoningLevel"] = map[string]any{"values": levels, "map": strings.TrimSpace(*i.ReasoningMap)}
	}
	if i.MaxOutputTokens != nil {
		optionSpecs["maxOutputTokens"] = map[string]any{"max": *i.MaxOutputTokens}
	}
	if len(optionSpecs) > 0 {
		config["optionSpecs"] = optionSpecs
	}
	return config, nil
}

func (r ProviderAddModelRequest) Validate() error {
	if strings.TrimSpace(r.ProviderID) == "" || strings.TrimSpace(r.ModelID) == "" {
		return fmt.Errorf("添加模型缺少 provider/model")
	}
	return r.Config.Validate()
}

func (r ProviderModelDraftRequest) Validate() error {
	if strings.TrimSpace(r.ProviderID) == "" || strings.TrimSpace(r.OriginalModelID) == "" || strings.TrimSpace(r.ModelID) == "" {
		return fmt.Errorf("模型草稿缺少 provider/model")
	}
	if r.BasedOnRevision < 0 {
		return fmt.Errorf("模型草稿 revision 不能为负")
	}
	return r.Config.Validate()
}

func (i ProviderConnectivityInput) Validate() error {
	if strings.TrimSpace(i.WorkspacePath) == "" {
		return fmt.Errorf("连接测试缺少本地 workspace")
	}
	if strings.TrimSpace(i.ProviderID) == "" || strings.TrimSpace(i.ModelID) == "" {
		return fmt.Errorf("连接测试缺少 provider/model")
	}
	return nil
}

func (r ProviderConnectivityResult) Validate() error {
	if r.Success {
		if r.Error != nil {
			return fmt.Errorf("连接测试成功不能附带错误")
		}
		return nil
	}
	if r.Error == nil {
		return fmt.Errorf("连接测试失败缺少错误")
	}
	if r.Error.Code != "" && r.Error.Code != "provider-unavailable" && r.Error.Code != "model-unavailable" {
		return fmt.Errorf("连接测试错误 code 无效: %s", r.Error.Code)
	}
	return nil
}
