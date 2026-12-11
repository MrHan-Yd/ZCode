package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// AppSettings 仅是 native Setting service 的 ND31 读取投影，不是第二份持久权威。
// 未知顶层字段兼容未来服务版本；已知字段的类型和范围严格验证。
type AppSettings struct {
	Locale                                     string                  `json:"locale"`
	LocalePreference                           string                  `json:"localePreference"`
	ShortcutBindings                           map[string][]string     `json:"shortcutBindings,omitempty"`
	TerminalInheritSystemProfile               bool                    `json:"terminalInheritSystemProfile"`
	TerminalFontFamily                         string                  `json:"terminalFontFamily,omitempty"`
	IntegratedTerminalShell                    *SettingsTerminalShell  `json:"integratedTerminalShell,omitempty"`
	NativeSearchEnhancementsEnabled            bool                    `json:"nativeSearchEnhancementsEnabled"`
	HttpProxy                                  string                  `json:"httpProxy,omitempty"`
	HttpProxyNoProxy                           string                  `json:"httpProxyNoProxy,omitempty"`
	HttpProxyCaCertPath                        string                  `json:"httpProxyCaCertPath,omitempty"`
	DesktopChromiumHardwareAccelerationEnabled bool                    `json:"desktopChromiumHardwareAccelerationEnabled"`
	ReceivePreviewUpdates                      bool                    `json:"receivePreviewUpdates"`
	AutoDownloadAndInstallUpdates              bool                    `json:"autoDownloadAndInstallUpdates"`
	CloseToTrayOnWindows                       bool                    `json:"closeToTrayOnWindows"`
	KeepAwakeWhileRunning                      bool                    `json:"keepAwakeWhileRunning"`
	ZcodeInteractionBehavior                   string                  `json:"zcodeInteractionBehavior"`
	AskUserQuestionAutoResolutionEnabled       bool                    `json:"askUserQuestionAutoResolutionEnabled"`
	ModelIoFullRetentionEnabled                bool                    `json:"modelIoFullRetentionEnabled"`
	MessageStreamShowReasoning                 bool                    `json:"messageStreamShowReasoning"`
	MessageStreamShowTodos                     bool                    `json:"messageStreamShowTodos"`
	ToolGroupingExploreEnabled                 bool                    `json:"toolGroupingExploreEnabled"`
	ToolGroupingTerminalEnabled                bool                    `json:"toolGroupingTerminalEnabled"`
	ToolGroupingChangesEnabled                 bool                    `json:"toolGroupingChangesEnabled"`
	GitCommitMessageModelSelection             *SettingsModelSelection `json:"gitCommitMessageModelSelection,omitempty"`
	TaskAutoArchiveEnabled                     bool                    `json:"taskAutoArchiveEnabled"`
	TaskAutoArchiveOlderThanDays               int                     `json:"taskAutoArchiveOlderThanDays"`
	// MemoryEnabled 是 ND37 记忆注入总开关；唯一权威在 Host Setting service，默认关闭。
	MemoryEnabled bool   `json:"memoryEnabled"`
	DataBaseDir   string `json:"dataBaseDir,omitempty"`
}

type SettingsTerminalShell struct {
	Mode    string `json:"mode"`
	Dialect string `json:"dialect,omitempty"`
	ID      string `json:"id,omitempty"`
	Label   string `json:"label,omitempty"`
	Path    string `json:"path,omitempty"`
}

type SettingsModelSelection struct {
	ProviderID string                `json:"providerId"`
	ModelID    string                `json:"modelId"`
	Options    *SettingsModelOptions `json:"options,omitempty"`
}
type SettingsModelOptions struct {
	ReasoningLevel string `json:"reasoningLevel,omitempty"`
}

func DefaultAppSettings() AppSettings {
	return AppSettings{Locale: "zh-CN", LocalePreference: "system", TerminalInheritSystemProfile: true, NativeSearchEnhancementsEnabled: true, DesktopChromiumHardwareAccelerationEnabled: true, CloseToTrayOnWindows: true, ZcodeInteractionBehavior: "queue", AskUserQuestionAutoResolutionEnabled: true, MessageStreamShowReasoning: true, ToolGroupingExploreEnabled: true, ToolGroupingTerminalEnabled: true, TaskAutoArchiveOlderThanDays: 7}
}

func (s *AppSettings) UnmarshalJSON(data []byte) error {
	type plain AppSettings
	next := plain(DefaultAppSettings())
	if err := validateSettingsJSON(data, settingsType[AppSettings](), false); err != nil {
		return err
	}
	if err := json.Unmarshal(data, &next); err != nil {
		return err
	}
	value := AppSettings(next)
	if err := value.Validate(); err != nil {
		return err
	}
	*s = value
	return nil
}

func (s AppSettings) Validate() error {
	if !settingsOneOf(s.Locale, "zh-CN", "en-US") || !settingsOneOf(s.LocalePreference, "system", "zh-CN", "en-US") {
		return fmt.Errorf("设置语言无效")
	}
	if !settingsOneOf(s.ZcodeInteractionBehavior, "queue", "guide") {
		return fmt.Errorf("busy 输入行为无效")
	}
	if s.TaskAutoArchiveOlderThanDays < 1 || s.TaskAutoArchiveOlderThanDays > 365 {
		return fmt.Errorf("自动归档天数必须为 1–365")
	}
	if shell := s.IntegratedTerminalShell; shell != nil {
		if !settingsOneOf(shell.Mode, "auto", "shell") {
			return fmt.Errorf("终端选择模式无效")
		}
		if shell.Mode == "shell" && (!settingsOneOf(shell.Dialect, "cmd", "git-bash") || strings.TrimSpace(shell.ID) == "" || strings.TrimSpace(shell.Label) == "" || strings.TrimSpace(shell.Path) == "") {
			return fmt.Errorf("终端 shell 缺少合法 dialect/id/label/path")
		}
	}
	if m := s.GitCommitMessageModelSelection; m != nil {
		if strings.TrimSpace(m.ProviderID) == "" || strings.TrimSpace(m.ModelID) == "" {
			return fmt.Errorf("Git 提交模型缺少 provider/model")
		}
		if m.Options != nil && m.Options.ReasoningLevel != "" && strings.TrimSpace(m.Options.ReasoningLevel) == "" {
			return fmt.Errorf("reasoningLevel 不能为空白")
		}
	}
	return nil
}

// SettingsPatch 是窄字段补丁；未知字段拒绝，数据目录必须走迁移专用命令。
type SettingsPatch map[string]any

func (p SettingsPatch) Validate() error {
	if len(p) == 0 {
		return fmt.Errorf("设置补丁不能为空")
	}
	if _, ok := p["dataBaseDir"]; ok {
		return fmt.Errorf("数据目录必须通过 updateDataBaseDir 更新")
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err = validateSettingsJSON(raw, settingsType[AppSettings](), true); err != nil {
		return err
	}
	var projected AppSettings
	if err = json.Unmarshal(raw, &projected); err != nil {
		return err
	}
	// 空串是公开 Setting service 清除代理/CA/终端字体 override 的提交语义，不能在 native 边界提前拒绝。
	return nil
}
func (p SettingsPatch) Clone() (SettingsPatch, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	var next SettingsPatch
	err = json.Unmarshal(raw, &next)
	return next, err
}
func (s AppSettings) Clone() AppSettings {
	next := s
	next.ShortcutBindings = cloneSettingsBindings(s.ShortcutBindings)
	if s.IntegratedTerminalShell != nil {
		v := *s.IntegratedTerminalShell
		next.IntegratedTerminalShell = &v
	}
	if s.GitCommitMessageModelSelection != nil {
		v := *s.GitCommitMessageModelSelection
		if v.Options != nil {
			o := *v.Options
			v.Options = &o
		}
		next.GitCommitMessageModelSelection = &v
	}
	return next
}
func cloneSettingsBindings(source map[string][]string) map[string][]string {
	if source == nil {
		return nil
	}
	result := make(map[string][]string, len(source))
	for k, v := range source {
		result[k] = append([]string{}, v...)
	}
	return result
}
func settingsOneOf(value string, options ...string) bool {
	for _, option := range options {
		if value == option {
			return true
		}
	}
	return false
}
