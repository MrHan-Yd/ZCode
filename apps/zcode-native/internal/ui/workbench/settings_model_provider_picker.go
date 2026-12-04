package workbench

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) providerTemplatePicker(c *ui.Context, p theme.Palette, snapshot app.ProviderSettingsSnapshot) {
	s := &v.state.settings.providers
	ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
		if v.settingsButton(c, p, v.settingsText("返回供应商详情", "Back to provider details"), "provider-picker-back", snapshot.Saving) {
			s.templatePicker = false
		}
		v.settingsLabel(c, p, v.settingsText("添加供应商", "Add provider"), tokens.UIFontLG)
	})
	if snapshot.Saving {
		v.settingsLabel(c, p, v.settingsText("正在创建供应商…", "Creating provider…"), tokens.UIFontSM)
	}
	zhipu := map[string]bool{"bigmodel-api": true, "zai-api": true, "bigmodel-standard-api": true, "zai-standard-api": true}
	locale := v.settingsLocale()
	groups := [][2]string{{"zhipu", v.settingsText("智谱", "Zhipu")}, {"other", v.settingsText("其他", "Other")}}
	for _, group := range groups {
		if group[0] == "zhipu" {
			count := 0
			for _, template := range snapshot.View.ProviderTemplates {
				if zhipu[template.TemplateID] {
					count++
				}
			}
			if count == 0 {
				continue
			}
		}
		v.settingsLabel(c, p, group[1], tokens.UIFontSM)
		if group[0] == "other" {
			if v.settingsButton(c, p, v.settingsText("创建自定义供应商", "Create custom provider"), "provider-create-custom", snapshot.Saving) {
				v.deps.ModelProvider.CreateProvider(contracts.ProviderCreateRequest{
					ProviderName: v.settingsText("新供应商", "New provider"), Locale: locale,
				})
			}
		}
		for _, template := range snapshot.View.ProviderTemplates {
			if group[0] == "zhipu" && !zhipu[template.TemplateID] {
				continue
			}
			if group[0] == "other" && zhipu[template.TemplateID] {
				continue
			}
			if v.settingsButton(c, p, template.TemplateName(locale), "provider-template:"+template.TemplateID, snapshot.Saving) {
				v.deps.ModelProvider.CreateProvider(contracts.ProviderCreateRequest{TemplateID: template.TemplateID, Locale: locale})
			}
		}
	}
}

func (v *View) settingsLocale() string {
	preferences := v.settingsSnapshot().Preferences
	locale := preferences.LocalePreference
	if locale == "system" || locale == "" {
		system := v.settingsSnapshot().Settings.Locale
		if v.deps.SystemLocale != nil {
			system = v.deps.SystemLocale()
		}
		return contracts.ResolveSettingsLocale("system", system)
	}
	if locale == "en-US" {
		return "en-US"
	}
	return "zh-CN"
}

func providerAPIChoices() []providerAPIChoice {
	return []providerAPIChoice{
		{label: "Anthropic Messages (/v1/messages)", value: "anthropic-messages"},
		{label: "Chat Completions (/chat/completions)", value: "openai-chat-completions"},
		{label: "Responses (/responses)", value: "openai-responses"},
		{label: "Gemini GenerateContent (/v1beta/models/{model}:generateContent)", value: "gemini-generate-content"},
	}
}

func (v *View) providerAPIChoiceLabel(choice providerAPIChoice) string {
	title := choice.label
	switch choice.value {
	case "anthropic-messages":
		title = v.settingsText("Anthropic Messages", "Anthropic messages")
	case "openai-chat-completions":
		title = v.settingsText("Chat Completions", "Chat completions")
	case "openai-responses":
		title = "Responses"
	case "gemini-generate-content":
		title = "Gemini GenerateContent"
	}
	path := ""
	if index := strings.Index(choice.label, " ("); index >= 0 {
		path = choice.label[index:]
	}
	return title + path
}

func providerKeyManagementURL(provider contracts.ModelProvider) string {
	if provider.EffectiveConfig.Access != nil && provider.EffectiveConfig.Access.APIKeyManagementURL != nil {
		return *provider.EffectiveConfig.Access.APIKeyManagementURL
	}
	return ""
}

func (v *View) modelConfigSummary(config *contracts.ModelConfig) string {
	if config == nil {
		return v.settingsText("尚未解析到推荐配置。", "No recommended configuration resolved yet.")
	}
	parts := []string{}
	if config.Properties != nil && config.Properties.ContextWindow != nil {
		parts = append(parts, fmt.Sprintf("%s %d", v.settingsText("上下文", "Context"), *config.Properties.ContextWindow))
	}
	if config.OptionSpecs != nil && config.OptionSpecs.MaxOutputTokens != nil && config.OptionSpecs.MaxOutputTokens.Max != nil {
		parts = append(parts, fmt.Sprintf("%s %d", v.settingsText("最大输出", "Max output"), *config.OptionSpecs.MaxOutputTokens.Max))
	}
	if config.OptionSpecs != nil && config.OptionSpecs.ReasoningLevel != nil {
		parts = append(parts, v.settingsText("推理等级", "Reasoning")+" "+strings.Join(config.OptionSpecs.ReasoningLevel.Values, "/"))
	}
	if len(parts) == 0 {
		return v.settingsText("没有可展示的推荐值。", "No recommended values are available.")
	}
	return strings.Join(parts, " · ")
}

func positiveInt(value string) (int, bool) {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed <= 0 {
		return 0, false
	}
	return parsed, true
}

func splitReasoningLevels(value string) []string {
	result := []string{}
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			result = append(result, part)
		}
	}
	return result
}

func boolValue(value *bool) bool {
	return value != nil && *value
}

func boolPointer(value bool) *bool {
	return &value
}
