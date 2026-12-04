package contracts

import (
	"fmt"
	"strings"
)

func (v ModelProviderView) Validate() error {
	if v.Revision < 0 {
		return fmt.Errorf("模型供应商视图 revision 不能为负")
	}
	for _, id := range v.ProviderOrder {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("模型供应商顺序包含空 ID")
		}
	}
	templates := make(map[string]bool, len(v.ProviderTemplates))
	for _, template := range v.ProviderTemplates {
		id := strings.TrimSpace(template.TemplateID)
		if id == "" {
			return fmt.Errorf("模型供应商模板缺少 ID")
		}
		if templates[id] {
			return fmt.Errorf("模型供应商模板重复: %s", id)
		}
		templates[id] = true
		for locale, name := range template.TemplateNameMap {
			if locale != "zh-CN" && locale != "en-US" {
				return fmt.Errorf("模型供应商模板语言无效: %s", locale)
			}
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("模型供应商模板名不能为空: %s", id)
			}
		}
		if err := template.Config.Validate(); err != nil {
			return fmt.Errorf("模板 %s: %w", id, err)
		}
	}
	providers := make(map[string]bool, len(v.Providers))
	for _, provider := range v.Providers {
		if strings.TrimSpace(provider.ProviderID) == "" {
			return fmt.Errorf("模型供应商缺少 providerId")
		}
		if providers[provider.ProviderID] {
			return fmt.Errorf("模型供应商重复: %s", provider.ProviderID)
		}
		providers[provider.ProviderID] = true
		for _, config := range []*ProviderConfig{provider.EffectiveBuiltinConfig, provider.PersonalConfig} {
			if config != nil {
				if err := config.Validate(); err != nil {
					return fmt.Errorf("供应商 %s: %w", provider.ProviderID, err)
				}
			}
		}
		if err := provider.EffectiveConfig.Validate(); err != nil {
			return fmt.Errorf("供应商 %s: %w", provider.ProviderID, err)
		}
		if err := validateProviderIssues(provider.Issues); err != nil {
			return fmt.Errorf("供应商 %s: %w", provider.ProviderID, err)
		}
		models := make(map[string]bool, len(provider.Models))
		for _, model := range provider.Models {
			if strings.TrimSpace(model.ModelID) == "" {
				return fmt.Errorf("供应商 %s 的模型缺少 ID", provider.ProviderID)
			}
			if models[model.ModelID] {
				return fmt.Errorf("供应商 %s 的模型重复: %s", provider.ProviderID, model.ModelID)
			}
			models[model.ModelID] = true
			if model.Kind != "candidate" {
				return fmt.Errorf("供应商 %s 的模型 %s kind 无效", provider.ProviderID, model.ModelID)
			}
			if err := model.EffectiveBuiltinConfig.Validate(); err != nil {
				return fmt.Errorf("供应商 %s 的模型 %s 继承配置: %w", provider.ProviderID, model.ModelID, err)
			}
			if model.PersonalExactConfig != nil {
				if err := model.PersonalExactConfig.Validate(); err != nil {
					return fmt.Errorf("供应商 %s 的模型 %s 个人配置: %w", provider.ProviderID, model.ModelID, err)
				}
			}
			if err := model.EffectiveConfig.Validate(); err != nil {
				return fmt.Errorf("供应商 %s 的模型 %s 有效配置: %w", provider.ProviderID, model.ModelID, err)
			}
			if err := validateProviderIssues(model.Issues); err != nil {
				return fmt.Errorf("供应商 %s 的模型 %s: %w", provider.ProviderID, model.ModelID, err)
			}
		}
	}
	return nil
}

func (c ProviderConfig) Validate() error {
	if c.Group != nil && !providerContains(providerGroups, *c.Group) {
		return fmt.Errorf("供应商 group 无效: %s", *c.Group)
	}
	if c.Visibility != nil && *c.Visibility != "visible" && *c.Visibility != "hidden" {
		return fmt.Errorf("供应商 visibility 无效: %s", *c.Visibility)
	}
	if c.Logo != nil {
		if c.Logo.Type != "builtin" || strings.TrimSpace(c.Logo.Key) == "" {
			return fmt.Errorf("供应商 logo 无效")
		}
	}
	if c.Access != nil {
		if !providerContains(providerAccessTypes, c.Access.Type) {
			return fmt.Errorf("供应商 access.type 无效: %s", c.Access.Type)
		}
		if c.Access.Type == "zhipu-account" {
			if c.Access.AccountType != "zai" && c.Access.AccountType != "bigmodel" {
				return fmt.Errorf("供应商 accountType 无效")
			}
			if !providerContains([]string{"start-plan", "individual-coding-plan", "team-coding-plan", "off-peak"}, c.Access.Mode) {
				return fmt.Errorf("供应商账号 mode 无效")
			}
			if c.Access.Entitled == nil {
				return fmt.Errorf("供应商账号缺少 entitled")
			}
		}
	}
	if c.API != nil {
		if c.API.Type != "" && !providerContains(providerAPITypes, c.API.Type) {
			return fmt.Errorf("供应商 api.type 无效: %s", c.API.Type)
		}
	}
	for _, ids := range [][]string{c.BuiltinModelIDs, c.PersonalModelIDs, c.ModelOrder} {
		for _, id := range ids {
			if strings.TrimSpace(id) == "" {
				return fmt.Errorf("供应商模型 ID 不能为空")
			}
		}
	}
	return nil
}

func (m ModelConfig) Validate() error {
	if m.Properties != nil {
		if m.Properties.ContextWindow != nil && *m.Properties.ContextWindow <= 0 {
			return fmt.Errorf("上下文窗口必须为正整数")
		}
		if m.Properties.InputFormat != nil && m.Properties.InputFormat.SupportsText != nil && !*m.Properties.InputFormat.SupportsText {
			return fmt.Errorf("输入格式必须支持文本")
		}
	}
	if m.OptionSpecs != nil {
		if spec := m.OptionSpecs.ReasoningLevel; spec != nil {
			if len(spec.Values) == 0 {
				return fmt.Errorf("推理等级不能为空")
			}
			seen := make(map[string]bool, len(spec.Values))
			for _, value := range spec.Values {
				value = strings.TrimSpace(value)
				if value == "" {
					return fmt.Errorf("推理等级不能包含空值")
				}
				if seen[value] {
					return fmt.Errorf("推理等级不能重复: %s", value)
				}
				seen[value] = true
			}
			if spec.Map != nil && strings.TrimSpace(*spec.Map) == "" {
				return fmt.Errorf("推理参数映射不能为空")
			}
		}
		if spec := m.OptionSpecs.MaxOutputTokens; spec != nil {
			if spec.Max != nil && *spec.Max <= 0 {
				return fmt.Errorf("最大输出 Token 必须为正整数")
			}
			if spec.Map != nil && strings.TrimSpace(*spec.Map) == "" {
				return fmt.Errorf("最大输出参数映射不能为空")
			}
		}
	}
	return nil
}

func (i ProviderIssue) Validate() error {
	if !providerContains(providerIssueCodes, i.Code) {
		return fmt.Errorf("配置问题 code 无效: %s", i.Code)
	}
	for _, part := range i.Path {
		if strings.TrimSpace(part) == "" {
			return fmt.Errorf("配置问题 path 不能包含空段")
		}
	}
	return nil
}

func validateProviderIssues(issues []ProviderIssue) error {
	for _, issue := range issues {
		if err := issue.Validate(); err != nil {
			return err
		}
	}
	return nil
}
