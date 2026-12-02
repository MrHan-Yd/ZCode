package contracts

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// 本文件是 ND19 会话选区引用的纯模型，对应
// packages/ui/src/lib/conversationSelectionReference.ts。
// 选区只生成引用，不直接发送；发送时由 BuildPromptWithContextReferences 追加 userselect 尾块。

// SelectionContentType 是选区来源内容类型。
type SelectionContentType string

const (
	// SelectionContentUser 来自用户输入。
	SelectionContentUser SelectionContentType = "user"
	// SelectionContentAssistant 来自助手正文。
	SelectionContentAssistant SelectionContentType = "assistant"
	// SelectionContentReasoning 来自推理内容。
	SelectionContentReasoning SelectionContentType = "reasoning"
	// SelectionContentTool 来自工具输出。
	SelectionContentTool SelectionContentType = "tool"
)

// IsValidSelectionContentType 判断内容类型是否属于闭集。
func IsValidSelectionContentType(contentType SelectionContentType) bool {
	switch contentType {
	case SelectionContentUser, SelectionContentAssistant,
		SelectionContentReasoning, SelectionContentTool:
		return true
	default:
		return false
	}
}

// 选区上限与上游一致；超限必须显式拒绝，不能静默截断。
const (
	MaxSessionSelectionText  = 8000
	MaxSessionSelectionCount = 8
)

// SelectionLimitReason 是追加选区被拒绝的原因。
type SelectionLimitReason string

const (
	// SelectionLimitNone 表示追加成功。
	SelectionLimitNone SelectionLimitReason = ""
	// SelectionLimitEmpty 表示选区正文为空。
	SelectionLimitEmpty SelectionLimitReason = "empty"
	// SelectionLimitSingle 表示单条选区超长。
	SelectionLimitSingle SelectionLimitReason = "single"
	// SelectionLimitCount 表示选区条数已达上限。
	SelectionLimitCount SelectionLimitReason = "count"
	// SelectionLimitTotal 表示选区合计长度超限。
	SelectionLimitTotal SelectionLimitReason = "total"
)

// SelectionAppendResult 是一次追加的结论。
type SelectionAppendResult struct {
	References []DraftReference
	Reason     SelectionLimitReason
	Duplicate  bool
}

// NewSessionSelectionReference 构造一条会话选区引用。
//
// sourceRowID 是该选区在来源会话中的稳定行 id；它只用于展示与去重，
// 完整正文仍随引用尾块发送，不依赖运行时读取历史。
func NewSessionSelectionReference(
	scope ReferenceScope,
	sourceSessionID string,
	sourceRowID int64,
	contentType SelectionContentType,
	text string,
) DraftReference {
	sessionID := strings.TrimSpace(sourceSessionID)
	normalized := strings.TrimSpace(text)
	reference := DraftReference{
		Kind:        ReferenceKindSessionSelection,
		Label:       "选中内容",
		Destination: sessionID,
		Metadata: ReferenceMetadata{
			WorkspacePath:     strings.TrimSpace(scope.WorkspacePath),
			WorkspaceIdentity: strings.TrimSpace(scope.WorkspaceIdentity),
			RemoteSessionID:   strings.TrimSpace(scope.RemoteSessionID),
			Source:            "conversation-selection",
			Detail:            string(contentType),
		},
		Context: &ReferenceContext{
			SessionID:    sessionID,
			SourceRowID:  sourceRowID,
			ContentType:  string(contentType),
			Text:         normalized,
			SelectedText: normalized,
		},
	}
	reference.ID = referenceID(reference.Kind, reference.Destination, reference.Label,
		reference.Metadata.Detail)
	return reference
}

// AppendSessionSelection 追加一条选区引用并执行上限/去重规则。
//
// 去重键使用来源会话 + 行 id + 内容类型 + 正文；重复追加不改变集合。
func AppendSessionSelection(
	existing []DraftReference,
	reference DraftReference,
) SelectionAppendResult {
	if reference.Context == nil {
		return SelectionAppendResult{References: existing, Reason: SelectionLimitEmpty}
	}
	text := strings.TrimSpace(reference.Context.Text)
	if text == "" {
		return SelectionAppendResult{References: existing, Reason: SelectionLimitEmpty}
	}
	if utf8.RuneCountInString(text) > MaxSessionSelectionText {
		return SelectionAppendResult{References: existing, Reason: SelectionLimitSingle}
	}
	key := SessionSelectionDedupeKey(reference)
	for _, current := range existing {
		if current.Kind == ReferenceKindSessionSelection &&
			SessionSelectionDedupeKey(current) == key {
			return SelectionAppendResult{References: existing, Duplicate: true}
		}
	}
	count := 0
	total := 0
	for _, current := range existing {
		if current.Kind != ReferenceKindSessionSelection || current.Context == nil {
			continue
		}
		count++
		total += utf8.RuneCountInString(strings.TrimSpace(current.Context.Text))
	}
	if count >= MaxSessionSelectionCount {
		return SelectionAppendResult{References: existing, Reason: SelectionLimitCount}
	}
	if total+utf8.RuneCountInString(text) > MaxSessionSelectionTotal {
		return SelectionAppendResult{References: existing, Reason: SelectionLimitTotal}
	}
	appended := make([]DraftReference, 0, len(existing)+1)
	appended = append(appended, existing...)
	appended = append(appended, reference)
	return SelectionAppendResult{References: appended, Reason: SelectionLimitNone}
}

// SessionSelectionDedupeKey 返回选区引用的去重键。
func SessionSelectionDedupeKey(reference DraftReference) string {
	if reference.Context == nil {
		return ""
	}
	context := reference.Context
	return strings.Join([]string{
		strings.TrimSpace(context.SessionID),
		strconv.FormatInt(context.SourceRowID, 10),
		strings.TrimSpace(context.ContentType),
		strings.TrimSpace(context.Text),
	}, "\x00")
}

// SessionSelectionLimitMessage 把拒绝原因转成用户可读提示。
func SessionSelectionLimitMessage(reason SelectionLimitReason) string {
	switch reason {
	case SelectionLimitEmpty:
		return "选区没有可引用的正文。"
	case SelectionLimitSingle:
		return "单条选区超过 8000 字符，请缩短后重试。"
	case SelectionLimitCount:
		return "最多引用 8 条选中内容，请先移除部分引用。"
	case SelectionLimitTotal:
		return "选中内容合计超过 16000 字符，请先移除部分引用。"
	default:
		return ""
	}
}
