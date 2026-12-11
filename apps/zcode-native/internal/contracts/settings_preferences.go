package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ClientPreferences 只由 native userData 偏好文件持久化，不进入 AppSettings RPC。
type ClientPreferences struct {
	Theme                    string              `json:"theme"`
	UIFontSizePx             int                 `json:"uiFontSizePx"`
	InterfaceMode            InterfaceMode       `json:"interfaceMode"`
	LocalePreference         string              `json:"localePreference"`
	NotificationEnabled      bool                `json:"notificationEnabled"`
	NotificationSoundEnabled bool                `json:"notificationSoundEnabled"`
	CodePreviewSettings      CodePreviewSettings `json:"codePreviewSettings"`
	LastSettingsSection      string              `json:"lastSettingsSection"`
	// PromptLibrarySortMode 是 ND37 提示词库列表排序偏好；只接受三个枚举值。
	PromptLibrarySortMode string `json:"promptLibrarySortMode"`
}
type CodePreviewSettings struct {
	LightTheme      string `json:"lightTheme"`
	DarkTheme       string `json:"darkTheme"`
	ShowLineNumbers bool   `json:"showLineNumbers"`
	WrapLongLines   bool   `json:"wrapLongLines"`
	FontSizePx      int    `json:"fontSizePx"`
}

func DefaultClientPreferences() ClientPreferences {
	return ClientPreferences{Theme: "system", UIFontSizePx: 14, InterfaceMode: InterfaceModeCoding, LocalePreference: "system", NotificationEnabled: true, NotificationSoundEnabled: true, CodePreviewSettings: CodePreviewSettings{LightTheme: "github-light", DarkTheme: "github-dark", ShowLineNumbers: true, FontSizePx: 12}, LastSettingsSection: "general", PromptLibrarySortMode: "recentUsed"}
}
func (p *ClientPreferences) UnmarshalJSON(raw []byte) error {
	type plain ClientPreferences
	next := plain(DefaultClientPreferences())
	if err := validateSettingsJSON(raw, settingsType[ClientPreferences](), false); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	value := ClientPreferences(next)
	value.LastSettingsSection = ResolveSettingsSection(value.LastSettingsSection, "general")
	// 旧偏好文件没有该字段时归一为默认值；显式非法值仍交给 Validate 拒绝。
	value.PromptLibrarySortMode = ResolvePromptLibrarySortMode(value.PromptLibrarySortMode)
	if err := value.Validate(); err != nil {
		return err
	}
	*p = value
	return nil
}
func (p ClientPreferences) Validate() error {
	if !settingsOneOf(p.Theme, "system", "zai-dark", "zai-light") {
		return fmt.Errorf("主题必须为 system/zai-dark/zai-light")
	}
	if p.UIFontSizePx < 12 || p.UIFontSizePx > 20 {
		return fmt.Errorf("UI 字号必须为 12–20")
	}
	if p.InterfaceMode != InterfaceModeCoding && p.InterfaceMode != InterfaceModeOffice {
		return fmt.Errorf("interface mode 无效")
	}
	if !settingsOneOf(p.LocalePreference, "system", "zh-CN", "en-US") {
		return fmt.Errorf("语言偏好无效")
	}
	if p.CodePreviewSettings.FontSizePx < 12 || p.CodePreviewSettings.FontSizePx > 20 {
		return fmt.Errorf("代码字号必须为 12–20")
	}
	for _, theme := range []string{p.CodePreviewSettings.LightTheme, p.CodePreviewSettings.DarkTheme} {
		if strings.TrimSpace(theme) == "" || strings.ContainsAny(theme, "\x00\r\n") {
			return fmt.Errorf("代码主题不能为空或含控制字符")
		}
	}
	if p.LastSettingsSection != ResolveSettingsSection(p.LastSettingsSection, "general") {
		return fmt.Errorf("设置分区不可见或未知")
	}
	if !settingsOneOf(p.PromptLibrarySortMode, "recentUsed", "recentUpdated", "name") {
		return fmt.Errorf("提示词排序偏好必须为 recentUsed/recentUpdated/name")
	}
	return nil
}

// ResolvePromptLibrarySortMode 只把已知枚举原样保留，其余（含空串/旧文件缺失）回落 recentUsed。
func ResolvePromptLibrarySortMode(raw string) string {
	switch raw {
	case "recentUsed", "recentUpdated", "name":
		return raw
	default:
		return "recentUsed"
	}
}

// ResolveSettingsLocale 保留 system 偏好，实际语言只投影到当前支持的中文/英文。
func ResolveSettingsLocale(preference, systemLocale string) string {
	if preference == "zh-CN" || preference == "en-US" {
		return preference
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(systemLocale)), "zh") {
		return "zh-CN"
	}
	return "en-US"
}
