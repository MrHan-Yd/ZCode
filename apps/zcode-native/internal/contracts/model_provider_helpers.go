package contracts

import "strings"

func (v ModelProviderView) Clone() ModelProviderView {
	next := v
	next.ProviderOrder = append([]string{}, v.ProviderOrder...)
	next.ProviderTemplates = make([]ModelProviderTemplate, len(v.ProviderTemplates))
	for i, template := range v.ProviderTemplates {
		next.ProviderTemplates[i] = template.Clone()
	}
	next.Providers = make([]ModelProvider, len(v.Providers))
	for i, provider := range v.Providers {
		next.Providers[i] = provider.Clone()
	}
	return next
}

func (t ModelProviderTemplate) Clone() ModelProviderTemplate {
	next := t
	if t.TemplateNameMap != nil {
		next.TemplateNameMap = make(map[string]string, len(t.TemplateNameMap))
		for key, value := range t.TemplateNameMap {
			next.TemplateNameMap[key] = value
		}
	}
	next.Config = t.Config.Clone()
	return next
}

func (p ModelProvider) Clone() ModelProvider {
	next := p
	next.ProviderName = cloneStringPointer(p.ProviderName)
	next.TemplateID = cloneStringPointer(p.TemplateID)
	if p.EffectiveBuiltinConfig != nil {
		value := p.EffectiveBuiltinConfig.Clone()
		next.EffectiveBuiltinConfig = &value
	}
	if p.PersonalConfig != nil {
		value := p.PersonalConfig.Clone()
		next.PersonalConfig = &value
	}
	next.EffectiveConfig = p.EffectiveConfig.Clone()
	next.Issues = append([]ProviderIssue{}, p.Issues...)
	for i := range next.Issues {
		next.Issues[i].Path = append([]string{}, p.Issues[i].Path...)
	}
	next.Models = make([]ModelProviderModel, len(p.Models))
	for i, model := range p.Models {
		next.Models[i] = model.Clone()
	}
	return next
}

func (m ModelProviderModel) Clone() ModelProviderModel {
	next := m
	next.EffectiveBuiltinConfig = m.EffectiveBuiltinConfig.Clone()
	if m.PersonalExactConfig != nil {
		value := m.PersonalExactConfig.Clone()
		next.PersonalExactConfig = &value
	}
	next.UseRecommendedConfig = cloneBoolPointer(m.UseRecommendedConfig)
	next.EffectiveConfig = m.EffectiveConfig.Clone()
	next.Issues = append([]ProviderIssue{}, m.Issues...)
	for i := range next.Issues {
		next.Issues[i].Path = append([]string{}, m.Issues[i].Path...)
	}
	return next
}

func (c ProviderConfig) Clone() ProviderConfig {
	next := c
	next.Group = cloneStringPointer(c.Group)
	next.Visibility = cloneStringPointer(c.Visibility)
	if c.Logo != nil {
		value := *c.Logo
		next.Logo = &value
	}
	if c.Access != nil {
		value := *c.Access
		value.APIKey = cloneStringPointer(c.Access.APIKey)
		value.APIKeyManagementURL = cloneStringPointer(c.Access.APIKeyManagementURL)
		value.Entitled = cloneBoolPointer(c.Access.Entitled)
		next.Access = &value
	}
	if c.API != nil {
		value := *c.API
		value.BaseURL = cloneStringPointer(c.API.BaseURL)
		if c.API.Headers != nil {
			value.Headers = make(map[string]string, len(c.API.Headers))
			for key, header := range c.API.Headers {
				value.Headers[key] = header
			}
		}
		next.API = &value
	}
	next.BuiltinModelIDs = append([]string{}, c.BuiltinModelIDs...)
	next.PersonalModelIDs = append([]string{}, c.PersonalModelIDs...)
	next.ModelOrder = append([]string{}, c.ModelOrder...)
	return next
}

func (m ModelConfig) Clone() ModelConfig {
	next := m
	next.Enabled = cloneBoolPointer(m.Enabled)
	if m.Properties != nil {
		value := *m.Properties
		value.RequiresMfjsToolSchema = cloneBoolPointer(m.Properties.RequiresMfjsToolSchema)
		value.ContextWindow = cloneIntPointer(m.Properties.ContextWindow)
		value.SupportsToolCall = cloneBoolPointer(m.Properties.SupportsToolCall)
		value.SupportsJSONSchemaOutput = cloneBoolPointer(m.Properties.SupportsJSONSchemaOutput)
		value.SupportsNativeWebSearch = cloneBoolPointer(m.Properties.SupportsNativeWebSearch)
		value.SupportsMidConversationSystem = cloneBoolPointer(m.Properties.SupportsMidConversationSystem)
		if m.Properties.InputFormat != nil {
			input := *m.Properties.InputFormat
			input.SupportsText = cloneBoolPointer(m.Properties.InputFormat.SupportsText)
			input.SupportsImage = cloneBoolPointer(m.Properties.InputFormat.SupportsImage)
			input.SupportsVideo = cloneBoolPointer(m.Properties.InputFormat.SupportsVideo)
			input.SupportsAudio = cloneBoolPointer(m.Properties.InputFormat.SupportsAudio)
			input.SupportsPDF = cloneBoolPointer(m.Properties.InputFormat.SupportsPDF)
			value.InputFormat = &input
		}
		if m.Properties.OutputFormat != nil {
			output := *m.Properties.OutputFormat
			output.SupportsText = cloneBoolPointer(m.Properties.OutputFormat.SupportsText)
			value.OutputFormat = &output
		}
		next.Properties = &value
	}
	if m.OptionSpecs != nil {
		value := *m.OptionSpecs
		if m.OptionSpecs.ReasoningLevel != nil {
			reasoning := *m.OptionSpecs.ReasoningLevel
			reasoning.Values = append([]string{}, m.OptionSpecs.ReasoningLevel.Values...)
			reasoning.Map = cloneStringPointer(m.OptionSpecs.ReasoningLevel.Map)
			value.ReasoningLevel = &reasoning
		}
		if m.OptionSpecs.MaxOutputTokens != nil {
			max := *m.OptionSpecs.MaxOutputTokens
			max.Max = cloneIntPointer(m.OptionSpecs.MaxOutputTokens.Max)
			max.Map = cloneStringPointer(m.OptionSpecs.MaxOutputTokens.Map)
			value.MaxOutputTokens = &max
		}
		next.OptionSpecs = &value
	}
	return next
}

// PersonalProviders 返回设置页当前可见的自定义供应商。
func (v ModelProviderView) PersonalProviders() []ModelProvider {
	result := make([]ModelProvider, 0, len(v.Providers))
	for _, provider := range v.Providers {
		if provider.EffectiveConfig.Group != nil && *provider.EffectiveConfig.Group == "standard-personal" {
			result = append(result, provider)
		}
	}
	return result
}

func (v ModelProviderView) Provider(id string) (ModelProvider, bool) {
	for _, provider := range v.Providers {
		if provider.ProviderID == id {
			return provider, true
		}
	}
	return ModelProvider{}, false
}

func (p ModelProvider) Label() string {
	if p.ProviderName != nil && strings.TrimSpace(*p.ProviderName) != "" {
		return *p.ProviderName
	}
	return p.ProviderID
}

func (p ModelProvider) EffectiveAPIKey() string {
	if p.EffectiveConfig.Access != nil && p.EffectiveConfig.Access.APIKey != nil {
		return *p.EffectiveConfig.Access.APIKey
	}
	return ""
}

func (p ModelProvider) EffectiveAccessType() string {
	if p.EffectiveConfig.Access != nil {
		return p.EffectiveConfig.Access.Type
	}
	return "api-key"
}

func (p ModelProvider) EffectiveAPIType() string {
	if p.EffectiveConfig.API != nil && p.EffectiveConfig.API.Type != "" {
		return p.EffectiveConfig.API.Type
	}
	return "anthropic-messages"
}

func (p ModelProvider) EffectiveBaseURL() string {
	if p.EffectiveConfig.API != nil && p.EffectiveConfig.API.BaseURL != nil {
		return *p.EffectiveConfig.API.BaseURL
	}
	return ""
}

func (m ModelProviderModel) ContextWindow() int {
	if m.EffectiveConfig.Properties != nil && m.EffectiveConfig.Properties.ContextWindow != nil {
		return *m.EffectiveConfig.Properties.ContextWindow
	}
	return 0
}

func (m ModelProviderModel) SupportsImage() bool {
	return m.EffectiveConfig.Properties != nil && m.EffectiveConfig.Properties.InputFormat != nil &&
		m.EffectiveConfig.Properties.InputFormat.SupportsImage != nil && *m.EffectiveConfig.Properties.InputFormat.SupportsImage
}

func (m ModelProviderModel) ReasoningLevels() []string {
	if m.EffectiveConfig.OptionSpecs != nil && m.EffectiveConfig.OptionSpecs.ReasoningLevel != nil {
		return append([]string{}, m.EffectiveConfig.OptionSpecs.ReasoningLevel.Values...)
	}
	return nil
}

func (m ModelProviderModel) IsRecommended() bool {
	return m.UseRecommendedConfig == nil || *m.UseRecommendedConfig
}

// TemplateName 使用请求语言、en-US、zh-CN、templateId 的固定回落顺序。
func (t ModelProviderTemplate) TemplateName(locale string) string {
	for _, key := range []string{locale, "en-US", "zh-CN"} {
		if key == "" {
			continue
		}
		if name := strings.TrimSpace(t.TemplateNameMap[key]); name != "" {
			return name
		}
	}
	return t.TemplateID
}

func providerContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func cloneStringPointer(value *string) *string {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneBoolPointer(value *bool) *bool {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneIntPointer(value *int) *int {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}
