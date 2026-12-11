package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// HookConfig 是新建/编辑表单提交的配置。
type HookConfig struct {
	Event         string
	Matcher       string
	Type          string
	Command       string
	Args          []string
	Async         *bool
	Shell         any
	StatusMessage string
	Timeout       *float64
	Enabled       bool
	Custom        map[string]any
	StorageLevel  string
}

// Validate 校验表单配置；process 不接受 async/shell，command 不接受 args。
func (c HookConfig) Validate() error {
	if !IsValidHookEvent(c.Event) {
		return fmt.Errorf("未知 Hook event %q", c.Event)
	}
	if !IsValidHookType(c.Type) {
		return fmt.Errorf("未知 Hook type %q", c.Type)
	}
	if err := validateCapabilityText("Hook command", c.Command, true); err != nil {
		return err
	}
	if c.StorageLevel != "user" && c.StorageLevel != "project" {
		return fmt.Errorf("Hook 存储级别必须是 user/project")
	}
	if c.Timeout != nil && *c.Timeout < 0 {
		return fmt.Errorf("Hook 超时不能为负数")
	}
	if c.Type == "process" && (c.Async != nil || c.Shell != nil) {
		return fmt.Errorf("process Hook 不支持 async/shell")
	}
	if c.Type == "command" && len(c.Args) > 0 {
		return fmt.Errorf("command Hook 不支持 args")
	}
	return nil
}

// NewHookFromConfig 为新建表单生成 Hook；id 仅用于本次 saveHooks 提交。
func NewHookFromConfig(config HookConfig, workspacePath, id string) (HookView, error) {
	if err := config.Validate(); err != nil {
		return HookView{}, err
	}
	scope := "user"
	if config.StorageLevel == "project" {
		scope = "project"
	}
	location := &HookLocation{Source: "zcode", Scope: scope}
	if scope == "project" {
		location.ProjectPath = workspacePath
	}
	hook := HookView{
		ID:            id,
		Event:         config.Event,
		Matcher:       strings.TrimSpace(config.Matcher),
		Type:          config.Type,
		Command:       strings.TrimSpace(config.Command),
		StatusMessage: strings.TrimSpace(config.StatusMessage),
		Enabled:       config.Enabled,
		Custom:        cloneHookCustom(config.Custom),
		Location:      location,
	}
	if config.Timeout != nil {
		hook.Timeout = *config.Timeout
	}
	if config.Type == "process" {
		hook.Args = append([]string(nil), config.Args...)
	} else {
		hook.Async = config.Async
		hook.Shell = config.Shell
	}
	return hook, nil
}

// WithConfig 用表单值覆盖可编辑字段，保留来源/gate/trust 等 Host 事实。
func (h HookView) WithConfig(config HookConfig) (HookView, error) {
	if err := config.Validate(); err != nil {
		return HookView{}, err
	}
	updated := h
	updated.Event = config.Event
	updated.Matcher = strings.TrimSpace(config.Matcher)
	updated.Type = config.Type
	updated.Command = strings.TrimSpace(config.Command)
	updated.StatusMessage = strings.TrimSpace(config.StatusMessage)
	updated.Enabled = config.Enabled
	updated.Custom = cloneHookCustom(config.Custom)
	updated.Timeout = 0
	if config.Timeout != nil {
		updated.Timeout = *config.Timeout
	}
	if config.Type == "process" {
		updated.Args = append([]string(nil), config.Args...)
		updated.Async = nil
		updated.Shell = nil
	} else {
		updated.Args = nil
		updated.Async = config.Async
		updated.Shell = config.Shell
	}
	return updated, nil
}

func cloneHookCustom(custom map[string]any) map[string]any {
	if len(custom) == 0 {
		return nil
	}
	cloned := make(map[string]any, len(custom))
	for key, value := range custom {
		cloned[key] = value
	}
	return cloned
}

// CloneHooks 返回可安全修改的副本，避免 UI 持有控制器投影的同一底层数组。
func CloneHooks(hooks []HookView) []HookView {
	cloned := make([]HookView, len(hooks))
	copy(cloned, hooks)
	for index := range cloned {
		if cloned[index].Args != nil {
			cloned[index].Args = append([]string(nil), cloned[index].Args...)
		}
		cloned[index].Custom = cloneHookCustom(cloned[index].Custom)
	}
	return cloned
}

// HooksTrustRequest 是单项授权的目标 digest。
type HooksTrustRequest struct {
	BundleDigest          string
	HookDeclarationDigest string
}

// Validate 要求两个 digest 都是 sha256。
func (r HooksTrustRequest) Validate() error {
	if !hookDigestPattern.MatchString(r.BundleDigest) {
		return fmt.Errorf("信任请求 bundleDigest 非法")
	}
	if !hookDigestPattern.MatchString(r.HookDeclarationDigest) {
		return fmt.Errorf("信任请求 hookDeclarationDigest 非法")
	}
	return nil
}

// HooksTrustResult 是 Host 授权结果；只有 accepted=true 才算成功。
type HooksTrustResult struct {
	Accepted   bool   `json:"accepted"`
	ReasonCode string `json:"reasonCode,omitempty"`
}

// Validate 校验 accepted=false 时必须给出 reasonCode。
func (r HooksTrustResult) Validate() error {
	if !r.Accepted && strings.TrimSpace(r.ReasonCode) == "" {
		return fmt.Errorf("信任结果缺少 reasonCode")
	}
	return nil
}

// HookCustomJSON 把 custom 编成表单可编辑的缩进 JSON。
func HookCustomJSON(custom map[string]any) string {
	if len(custom) == 0 {
		return ""
	}
	raw, err := json.MarshalIndent(custom, "", "  ")
	if err != nil {
		return ""
	}
	return string(raw)
}

// ParseHookCustomJSON 只接受 JSON 对象；空串表示清空 custom。
func ParseHookCustomJSON(raw string) (map[string]any, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return nil, fmt.Errorf("custom JSON 解析失败: %w", err)
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("custom JSON 必须是对象")
	}
	return object, nil
}
