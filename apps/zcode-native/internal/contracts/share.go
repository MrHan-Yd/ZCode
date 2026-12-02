package contracts

import (
	"fmt"
	"strings"
	"time"
)

// 本文件是 ND19 会话分享的纯模型，对应
// packages/shared/src/conversation-share.ts 与 services/conversation-share/conversationShare.ts。
// 只描述原生需要提交/展示的最小面；结果物上传与公开投影由 Node service 负责。

// ShareAccessMode 是分享访问模式闭集。
type ShareAccessMode string

const (
	// ShareAccessPrivate 仅自己可见。
	ShareAccessPrivate ShareAccessMode = "private"
	// ShareAccessPublicReadonly 公开只读。
	ShareAccessPublicReadonly ShareAccessMode = "public_readonly"
	// ShareAccessPublicImportable 公开可导入。
	ShareAccessPublicImportable ShareAccessMode = "public_importable"
)

// IsValidShareAccessMode 判断访问模式是否属于本端认识的值。
func IsValidShareAccessMode(mode ShareAccessMode) bool {
	switch mode {
	case ShareAccessPrivate, ShareAccessPublicReadonly, ShareAccessPublicImportable:
		return true
	default:
		return false
	}
}

// ShareAccessModeLabel 返回界面文案。
func ShareAccessModeLabel(mode ShareAccessMode) string {
	switch mode {
	case ShareAccessPrivate:
		return "私有"
	case ShareAccessPublicReadonly:
		return "公开只读"
	case ShareAccessPublicImportable:
		return "公开可导入"
	default:
		return string(mode)
	}
}

// ShareSelectionKind 是分享选择方式。
type ShareSelectionKind string

const (
	// ShareSelectionAll 分享整个会话。
	ShareSelectionAll ShareSelectionKind = "all"
	// ShareSelectionProductTurns 只分享选中的产品轮。
	ShareSelectionProductTurns ShareSelectionKind = "productTurns"
	// ShareSelectionRowAnchors 只分享行锚点。
	ShareSelectionRowAnchors ShareSelectionKind = "rowAnchors"
)

// ShareSelection 是一次分享选择；值随选择方式生效。
type ShareSelection struct {
	Kind           ShareSelectionKind
	ProductTurnIDs []string
	RowIDs         []int64
}

// NewShareSelectionAll 返回整段分享。
func NewShareSelectionAll() ShareSelection {
	return ShareSelection{Kind: ShareSelectionAll}
}

// NewShareSelectionProductTurns 校验并构造按轮分享。
func NewShareSelectionProductTurns(ids []string) (ShareSelection, error) {
	cleaned := make([]string, 0, len(ids))
	seen := map[string]struct{}{}
	for _, id := range ids {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		if _, duplicate := seen[trimmed]; duplicate {
			continue
		}
		seen[trimmed] = struct{}{}
		cleaned = append(cleaned, trimmed)
	}
	if len(cleaned) == 0 {
		return ShareSelection{}, fmt.Errorf("至少选择一轮分享")
	}
	return ShareSelection{Kind: ShareSelectionProductTurns, ProductTurnIDs: cleaned}, nil
}

// Validate 校验选择形状。
func (s ShareSelection) Validate() error {
	switch s.Kind {
	case ShareSelectionAll:
		return nil
	case ShareSelectionProductTurns:
		if len(s.ProductTurnIDs) == 0 {
			return fmt.Errorf("按轮分享缺少 productTurnId")
		}
		for _, id := range s.ProductTurnIDs {
			if strings.TrimSpace(id) == "" {
				return fmt.Errorf("productTurnId 不得为空")
			}
		}
		return nil
	case ShareSelectionRowAnchors:
		if len(s.RowIDs) == 0 {
			return fmt.Errorf("按行分享缺少 rowId")
		}
		for _, id := range s.RowIDs {
			if id <= 0 {
				return fmt.Errorf("rowId 必须为正")
			}
		}
		return nil
	default:
		return fmt.Errorf("未知分享选择 %q", s.Kind)
	}
}

// ToWire 生成 RPC 参数；字段名与 service 合同一致。
func (s ShareSelection) ToWire() (map[string]any, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	wire := map[string]any{"kind": string(s.Kind)}
	switch s.Kind {
	case ShareSelectionProductTurns:
		wire["productTurnIds"] = append([]string(nil), s.ProductTurnIDs...)
	case ShareSelectionRowAnchors:
		wire["rowIds"] = append([]int64(nil), s.RowIDs...)
	}
	return wire, nil
}

// ShareIssue 是预检/发布中的一条问题或警告；只保留可展示字段。
type ShareIssue struct {
	Code                string
	Scope               string
	RowID               *int64
	TurnOrdinal         *int
	ProductTurnID       string
	ArtifactDisplayName string
	ArtifactType        string
	Extension           string
	MimeType            string
	Phase               string
	Availability        string
}

// Describe 返回一行用户可读说明。
func (i ShareIssue) Describe() string {
	label := i.displayName()
	switch i.Code {
	case "running_turn":
		return "存在运行中的轮次：" + label
	case "streaming_row":
		return "存在仍在流式输出的内容：" + label
	case "active_tool_call":
		return "存在执行中的工具调用：" + label
	case "active_subagent":
		return "存在运行中的子代理：" + label
	case "input_attachment":
		return "用户输入含附件，需先移除：" + label
	case "unsafe_url":
		return "正文含本地或内联链接：" + label
	case "artifact_type_not_allowed":
		return "结果物类型不被允许：" + label
	case "artifact_extension_missing":
		return "结果物缺少扩展名：" + label
	case "artifact_outside_workspace":
		return "结果物位于工作区外：" + label
	case "artifact_changed":
		return "结果物在发布前发生变化：" + label
	case "artifact_size_limit":
		return "结果物超过大小上限：" + label
	case "payload_limit", "rows_limit":
		return "分享内容超过服务端上限：" + label
	case "no_shareable_content":
		return "没有可分享的内容：" + label
	default:
		raw := i.Code
		if label != "" {
			return raw + "：" + label
		}
		return raw
	}
}

func (i ShareIssue) displayName() string {
	for _, value := range []string{i.ArtifactDisplayName, i.ProductTurnID} {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	if i.RowID != nil {
		return fmt.Sprintf("row %d", *i.RowID)
	}
	if i.TurnOrdinal != nil {
		return fmt.Sprintf("第 %d 轮", *i.TurnOrdinal)
	}
	return "会话"
}

// ShareArtifactType 是能力发现中的可上传结果物类型。
type ShareArtifactType struct {
	Type       string
	Extensions []string
	MimeTypes  []string
}

// ShareCapabilities 是本端窄化后的能力发现。
type ShareCapabilities struct {
	SchemaVersion    int
	TTLMs            int64
	MaxRows          int64
	MaxPayloadBytes  int64
	MaxArtifactCount int
	MaxArtifactBytes int64
	MaxTotalBytes    int64
	AccessModes      []ShareAccessMode
	AllowedArtifacts []ShareArtifactType
}

// SupportsAccessMode 判断服务端是否允许该访问模式。
func (c ShareCapabilities) SupportsAccessMode(mode ShareAccessMode) bool {
	for _, candidate := range c.AccessModes {
		if candidate == mode {
			return true
		}
	}
	return false
}

// ShareTurnPreflight 是单轮预检结果。
type ShareTurnPreflight struct {
	ProductTurnID string
	Blocking      []ShareIssue
	Warnings      []ShareIssue
	Deferred      []ShareIssue
}

// SharePreflight 是发布前预检结论。
type SharePreflight struct {
	Revision                int64
	LogEpoch                string
	CapabilitiesFingerprint string
	Blocking                []ShareIssue
	Warnings                []ShareIssue
	Deferred                []ShareIssue
	SupportedArtifacts      []ShareArtifactType
	Turns                   []ShareTurnPreflight
}

// CanPublish 报告预检是否允许发布。
func (p SharePreflight) CanPublish() bool {
	return len(p.Blocking) == 0
}

// ShareRecord 是发布成功后的分享记录。
type ShareRecord struct {
	ShareCode  string
	ShareURL   string
	AccessMode ShareAccessMode
	ExpiresAt  int64
}

// ExpiresAtTime 返回过期时间；0 表示不适用。
func (r ShareRecord) ExpiresAtTime() time.Time {
	if r.ExpiresAt <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(r.ExpiresAt)
}

// SharePublishProgress 是发布进度事件。
type SharePublishProgress struct {
	OperationID        string
	Phase              string
	CompletedArtifacts int
	TotalArtifacts     int
	Warnings           []ShareIssue
	OmittedWarnings    int
}

// ShareImportProgress 是导入进度事件。
type ShareImportProgress struct {
	OperationID        string
	Phase              string
	CompletedArtifacts int
	TotalArtifacts     int
}

// ShareImportResult 是导入分享的结论。
type ShareImportResult struct {
	WorkspacePath     string
	WorkspaceIdentity string
	SessionID         string
	ContextID         string
	ShareURL          string
	Title             string
	Reused            bool
	FallbackReason    string
}

// SharePreviewArtifact 是只读回放中的结果物描述。
type SharePreviewArtifact struct {
	ArtifactID   string
	DisplayName  string
	MimeType     string
	ArtifactType string
	Extension    string
	SizeBytes    int64
	URL          string
}

// SharePreview 是只读回放数据；Rows 已逐行降级。
type SharePreview struct {
	SchemaVersion       int
	Title               string
	AccessMode          ShareAccessMode
	CreatedAt           int64
	ExpiresAt           int64
	Rows                []ConversationRow
	UnsupportedRowCount int
	Artifacts           []SharePreviewArtifact
}

// ShareFailure 是发布/导入失败的可见结论。
type ShareFailure struct {
	RequestID  string
	StatusCode int
	Code       int
	ReasonCode string
	Message    string
	Issues     []ShareIssue
}

// Describe 返回用户可读失败说明。
func (f ShareFailure) Describe() string {
	if f.Message != "" {
		if f.RequestID != "" {
			return fmt.Sprintf("%s（requestId %s）", f.Message, f.RequestID)
		}
		return f.Message
	}
	if f.ReasonCode != "" {
		return "分享失败：" + f.ReasonCode
	}
	return "分享失败"
}
