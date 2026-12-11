package contracts

import (
	"fmt"
	"strings"
)

// ModelSmartConfigEntry 镜像 `packages/provider/src/config/model-smart-config.ts` 的严格条目。
//
// 字段全部可为空以保持稀疏；选择器三选一由 Validate 强制。
// 不在这里用 Go regexp 校验 JS 正则（lookbehind 等不兼容），只校验非空。
type ModelSmartConfigEntry struct {
	// 三选一选择器：modelMatch（正则）/ providerId+modelId / templateId+modelId。
	ModelMatch   *string `json:"modelMatch"`
	APITypeMatch *string `json:"apiTypeMatch"`
	BaseURLMatch *string `json:"baseUrlMatch"`
	ProviderID   *string `json:"providerId"`
	TemplateID   *string `json:"templateId"`
	// ModelID 在非 modelMatch 规则中必填；modelMatch 规则不得携带。
	ModelID            *string  `json:"modelId"`
	Enabled            *bool    `json:"enabled"`
	ContextWindow      *int     `json:"contextWindow"`
	MaxOutputTokens    *int     `json:"maxOutputTokens"`
	ReasoningLevelMap  *string  `json:"reasoningLevelMap"`
	MaxOutputTokensMap *string  `json:"maxOutputTokensMap"`
	ReasoningLevels    []string `json:"reasoningLevels"`

	SupportsText                  *bool `json:"supportsText"`
	SupportsImage                 *bool `json:"supportsImage"`
	SupportsVideo                 *bool `json:"supportsVideo"`
	SupportsAudio                 *bool `json:"supportsAudio"`
	SupportsPDF                   *bool `json:"supportsPdf"`
	SupportsToolCall              *bool `json:"supportsToolCall"`
	SupportsJSONSchemaOutput      *bool `json:"supportsJsonSchemaOutput"`
	SupportsNativeWebSearch       *bool `json:"supportsNativeWebSearch"`
	SupportsMidConversationSystem *bool `json:"supportsMidConversationSystem"`
}

// Validate 校验单条规则：
//   - modelMatch / providerId / templateId 必须且只能有一个；
//   - 有 modelMatch 时不得带 modelId；其余规则必须带 modelId；
//   - 所有出现的字符串字段不得为空白；
//   - contextWindow / maxOutputTokens 若存在必须为正数；
//   - reasoningLevels 若存在必须非空、每项非空且不重复。
func (e ModelSmartConfigEntry) Validate() error {
	selectors := 0
	if e.ModelMatch != nil {
		selectors++
	}
	if e.ProviderID != nil {
		selectors++
	}
	if e.TemplateID != nil {
		selectors++
	}
	if selectors != 1 {
		return fmt.Errorf("模型智能配置必须且只能提供 modelMatch/providerId/templateId 之一")
	}
	if e.ModelMatch != nil {
		if e.ModelID != nil {
			return fmt.Errorf("模型智能配置 modelMatch 规则不得携带 modelId")
		}
	} else if e.ModelID == nil {
		return fmt.Errorf("模型智能配置精确规则必须携带 modelId")
	}

	stringsToCheck := []struct {
		name  string
		value *string
	}{
		{"modelMatch", e.ModelMatch},
		{"apiTypeMatch", e.APITypeMatch},
		{"baseUrlMatch", e.BaseURLMatch},
		{"providerId", e.ProviderID},
		{"templateId", e.TemplateID},
		{"modelId", e.ModelID},
		{"reasoningLevelMap", e.ReasoningLevelMap},
		{"maxOutputTokensMap", e.MaxOutputTokensMap},
	}
	for _, item := range stringsToCheck {
		if item.value != nil && strings.TrimSpace(*item.value) == "" {
			return fmt.Errorf("模型智能配置 %s 不能为空白", item.name)
		}
	}

	if e.ContextWindow != nil && *e.ContextWindow <= 0 {
		return fmt.Errorf("模型智能配置 contextWindow 必须为正整数")
	}
	if e.MaxOutputTokens != nil && *e.MaxOutputTokens <= 0 {
		return fmt.Errorf("模型智能配置 maxOutputTokens 必须为正整数")
	}

	if e.ReasoningLevels != nil {
		if len(e.ReasoningLevels) == 0 {
			return fmt.Errorf("模型智能配置 reasoningLevels 不能为空数组")
		}
		seen := make(map[string]bool, len(e.ReasoningLevels))
		for _, level := range e.ReasoningLevels {
			level = strings.TrimSpace(level)
			if level == "" {
				return fmt.Errorf("模型智能配置 reasoningLevels 不能包含空值")
			}
			if seen[level] {
				return fmt.Errorf("模型智能配置 reasoningLevels 不能重复: %s", level)
			}
			seen[level] = true
		}
	}
	return nil
}

// ModelSmartConfigView 是设置页展示用的模型智能配置视图。
//
// 默认来自本地文件，仅在手动同步时更新；revision 是本地内容指纹，
// 文件不存在时为 "absent"，此时 present=false 且 error 为空。
type ModelSmartConfigView struct {
	FilePath  string `json:"filePath"`
	RemoteURL string `json:"remoteUrl"`
	// Revision 非空；文件不存在时为 "absent"。
	Revision string `json:"revision"`
	Present  bool   `json:"present"`
	// Error 为本地文件读取或校验失败说明；缺失文件不算错误。
	Error   *string                 `json:"error"`
	Entries []ModelSmartConfigEntry `json:"entries"`
}

// Validate 校验视图：filePath/remoteUrl/revision 必填；每条规则各自合法。
func (v ModelSmartConfigView) Validate() error {
	if strings.TrimSpace(v.FilePath) == "" {
		return fmt.Errorf("模型智能配置 filePath 不能为空")
	}
	if strings.TrimSpace(v.RemoteURL) == "" {
		return fmt.Errorf("模型智能配置 remoteUrl 不能为空")
	}
	if strings.TrimSpace(v.Revision) == "" {
		return fmt.Errorf("模型智能配置 revision 不能为空")
	}
	for index, entry := range v.Entries {
		if err := entry.Validate(); err != nil {
			return fmt.Errorf("模型智能配置第 %d 条规则: %w", index+1, err)
		}
	}
	return nil
}
