package contracts

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// 本文件是 ND19 分享导入 handover 的严格模型，对应
// packages/shared/src/zcode-protocol-v4/shared-context-import.ts 与 shared-context-ref.ts。
// 会话快照只下发脱敏元数据；完整正文由 runtime provenance 解析。

// SharedContextStatus 是导入上下文生命周期。
type SharedContextStatus string

const (
	// SharedContextPending 等待首条输入认领。
	SharedContextPending SharedContextStatus = "pending"
	// SharedContextReserved 已被一条输入预留。
	SharedContextReserved SharedContextStatus = "reserved"
	// SharedContextAttached 已附加到模型上下文。
	SharedContextAttached SharedContextStatus = "attached"
	// SharedContextDiscarded 用户已丢弃，不再附加。
	SharedContextDiscarded SharedContextStatus = "discarded"
)

// IsValidSharedContextStatus 判断生命周期取值。
func IsValidSharedContextStatus(status SharedContextStatus) bool {
	switch status {
	case SharedContextPending, SharedContextReserved,
		SharedContextAttached, SharedContextDiscarded:
		return true
	default:
		return false
	}
}

// SharedContextImport 是会话快照中的导入来源元数据。
type SharedContextImport struct {
	ContextID string
	Title     string
	ShareURL  string
	Status    SharedContextStatus
	// Legacy 为真表示只有 title 的旧形状，无法附加。
	Legacy bool
}

// Attachable 报告该导入上下文是否应随发送附加。
func (s SharedContextImport) Attachable() bool {
	return !s.Legacy && strings.TrimSpace(s.ContextID) != "" &&
		s.Status != SharedContextDiscarded
}

var sharedContextSharePathRE = regexp.MustCompile(`^/cn/share/[^/]+$`)

// ParseSharedContextImport 解析 snapshot/delta 中的 sharedContextImport。
//
// V2 形状严格拒绝未知字段；legacy 形状只有 title，解析成功但不可附加。
func ParseSharedContextImport(raw json.RawMessage) (*SharedContextImport, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("解析 sharedContextImport 失败: %w", err)
	}
	_, hasContextID := fields["contextId"]
	if !hasContextID {
		var legacy struct {
			Title string `json:"title"`
		}
		if err := json.Unmarshal(raw, &legacy); err != nil {
			return nil, fmt.Errorf("解析 legacy sharedContextImport 失败: %w", err)
		}
		title := strings.TrimSpace(legacy.Title)
		if title == "" || len(fields) != 1 {
			return nil, fmt.Errorf("sharedContextImport 形状非法")
		}
		return &SharedContextImport{Title: title, Legacy: true}, nil
	}
	allowed := map[string]struct{}{
		"contextId": {}, "title": {}, "shareUrl": {}, "status": {},
	}
	for key := range fields {
		if _, ok := allowed[key]; !ok {
			return nil, fmt.Errorf("sharedContextImport 含未知字段 %q", key)
		}
	}
	var wire struct {
		ContextID string `json:"contextId"`
		Title     string `json:"title"`
		ShareURL  string `json:"shareUrl"`
		Status    string `json:"status"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析 sharedContextImport 失败: %w", err)
	}
	contextID := strings.TrimSpace(wire.ContextID)
	title := strings.TrimSpace(wire.Title)
	status := SharedContextStatus(strings.TrimSpace(wire.Status))
	if contextID == "" || title == "" || !IsValidSharedContextStatus(status) {
		return nil, fmt.Errorf("sharedContextImport 缺少 contextId/title 或状态非法")
	}
	if err := validateSharedContextShareURL(wire.ShareURL); err != nil {
		return nil, err
	}
	return &SharedContextImport{
		ContextID: contextID,
		Title:     title,
		ShareURL:  strings.TrimSpace(wire.ShareURL),
		Status:    status,
	}, nil
}

func validateSharedContextShareURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("shareUrl 非法: %w", err)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return fmt.Errorf("shareUrl 协议非法")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("shareUrl 不得带查询或片段")
	}
	if !sharedContextSharePathRE.MatchString(parsed.Path) {
		return fmt.Errorf("shareUrl 必须使用规范 /cn/share/<code> 路径")
	}
	return nil
}

// SharedContextRef 是 sendText.context_refs 的唯一允许形状。
type SharedContextRef struct {
	Kind      string `json:"kind"`
	ContextID string `json:"context_id"`
}

const (
	sharedContextRefKind       = "shared_context_import"
	MaxSharedContextRefsPerMsg = 1
)

// NewSharedContextRef 构造并校验一条 handover 引用。
func NewSharedContextRef(contextID string) (SharedContextRef, error) {
	trimmed := strings.TrimSpace(contextID)
	if trimmed == "" {
		return SharedContextRef{}, fmt.Errorf("shared context 缺少 contextId")
	}
	return SharedContextRef{Kind: sharedContextRefKind, ContextID: trimmed}, nil
}

// Validate 校验引用形状。
func (r SharedContextRef) Validate() error {
	if r.Kind != sharedContextRefKind {
		return fmt.Errorf("shared context ref kind 非法 %q", r.Kind)
	}
	if strings.TrimSpace(r.ContextID) == "" {
		return fmt.Errorf("shared context ref 缺少 contextId")
	}
	return nil
}
