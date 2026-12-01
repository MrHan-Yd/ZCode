package contracts

import (
	"fmt"
	"strings"
)

// 本文件是 ND11 composer 草稿的纯模型，对应
// packages/ui/src/v4/composer/composerDraftStore.ts 与 newTaskDraft.ts。
// 草稿按 workspace 身份 key + scope id 隔离；scope id 为 sessionId，未首发为 __draft__。

// DraftScopeRoot 是未首发草稿的 scope id。
const DraftScopeRoot = "__draft__"

// 草稿字段上限；超限的实时更新被拒绝，损坏的持久化条目被丢弃。
const (
	MaxDraftTextBytes         = 1 << 20
	MaxDraftEditorStateBytes  = 4 << 20
	MaxDraftMentionFieldBytes = 8 << 10
	MaxDraftSubagentRoles     = 8
)

// ComposerMode 是提交模式；plan 在读回时归一为 build + planEnabled。
type ComposerMode string

const (
	// ComposerModeBuild 是默认构建模式。
	ComposerModeBuild ComposerMode = "build"
	// ComposerModeEdit 是编辑模式。
	ComposerModeEdit ComposerMode = "edit"
	// ComposerModePlan 是计划模式；与 planEnabled 分开保存。
	ComposerModePlan ComposerMode = "plan"
	// ComposerModeYolo 是免确认模式。
	ComposerModeYolo ComposerMode = "yolo"
)

// IsValidComposerMode 判断模式是否属于当前协议。
func IsValidComposerMode(mode ComposerMode) bool {
	switch mode {
	case ComposerModeBuild, ComposerModeEdit, ComposerModePlan, ComposerModeYolo:
		return true
	default:
		return false
	}
}

// DraftModelSelection 是用户在草稿中表达的模型意图。
//
// 与 packages/shared/src/model-selection.ts 对应：provider/model 必填，
// reasoningLevel 是唯一允许的 option。
type DraftModelSelection struct {
	ProviderID     string `json:"providerId"`
	ModelID        string `json:"modelId"`
	ReasoningLevel string `json:"reasoningLevel,omitempty"`
}

// Validate 校验 provider/model 非空。
func (s DraftModelSelection) Validate() error {
	if strings.TrimSpace(s.ProviderID) == "" || strings.TrimSpace(s.ModelID) == "" {
		return fmt.Errorf("草稿模型选择缺少 provider/model")
	}
	return nil
}

// Equal 按归一后的字段比较。
func (s DraftModelSelection) Equal(other DraftModelSelection) bool {
	return s == other
}

// composerMentionCategories 是 mention 的合法类别。
var composerMentionCategories = map[string]struct{}{
	"files": {}, "skills": {}, "commands": {}, "subagents": {},
	"whiteboards": {}, "sessions": {}, "plugins": {}, "mcp": {},
}

// ComposerMention 是尚未挂到编辑器上的预填 mention。
type ComposerMention struct {
	ID          string `json:"id"`
	Category    string `json:"category"`
	Label       string `json:"label"`
	Value       string `json:"value"`
	Markdown    string `json:"markdown"`
	Description string `json:"description,omitempty"`
}

// Validate 校验类别与字段长度；内容可以为空字符串。
func (m ComposerMention) Validate() error {
	if _, ok := composerMentionCategories[m.Category]; !ok {
		return fmt.Errorf("未知 mention 类别 %q", m.Category)
	}
	for _, field := range []string{m.ID, m.Label, m.Value, m.Markdown, m.Description} {
		if len(field) > MaxDraftMentionFieldBytes {
			return fmt.Errorf("mention 字段超过长度上限")
		}
	}
	return nil
}

// Equal 按字段比较。
func (m ComposerMention) Equal(other ComposerMention) bool { return m == other }

// ComposerDraft 是一个 scope 的完整草稿。
//
// 正文之外保留编辑器状态、mention、模式/计划、模型选择、编排意图与变更标记；
// 不包含附件：附件对象不可序列化，且重启后的归属需要单独校验（见 ND11 记录）。
type ComposerDraft struct {
	Text                  string
	EditorStateJSON       string
	Mention               *ComposerMention
	References            []DraftReference
	Mode                  ComposerMode
	PlanEnabled           bool
	ModelSelection        *DraftModelSelection
	OrchestrationEnabled  bool
	SubagentPool          []string
	OrchestrationTouched  bool
	LastPlanTransitionID  string
	LastPermissionGrantID string
	InitializeFromNewTask bool
	UpdatedAt             int64
}

// IsEmpty 判断草稿是否没有需要持久化的内容。
//
// 与 composerDraftStore 的删除条件一致：planEnabled 不单独构成草稿。
func (d ComposerDraft) IsEmpty() bool {
	return strings.TrimSpace(d.Text) == "" &&
		d.EditorStateJSON == "" &&
		d.Mention == nil &&
		len(d.References) == 0 &&
		d.Mode == "" &&
		d.ModelSelection == nil &&
		!d.OrchestrationEnabled &&
		len(d.SubagentPool) == 0 &&
		!d.InitializeFromNewTask
}

// Clone 返回可安全修改的副本。
func (d ComposerDraft) Clone() ComposerDraft {
	cloned := d
	if d.Mention != nil {
		mention := *d.Mention
		cloned.Mention = &mention
	}
	if d.ModelSelection != nil {
		selection := *d.ModelSelection
		cloned.ModelSelection = &selection
	}
	if d.SubagentPool != nil {
		cloned.SubagentPool = append([]string(nil), d.SubagentPool...)
	}
	if d.References != nil {
		cloned.References = cloneReferences(d.References)
	}
	return cloned
}

// Equal 按字段比较，包括 UpdatedAt；引用按业务字段比较，token 位置不参与。
func (d ComposerDraft) Equal(other ComposerDraft) bool {
	if d.Text != other.Text ||
		d.EditorStateJSON != other.EditorStateJSON ||
		d.Mode != other.Mode ||
		d.PlanEnabled != other.PlanEnabled ||
		d.OrchestrationEnabled != other.OrchestrationEnabled ||
		d.OrchestrationTouched != other.OrchestrationTouched ||
		d.LastPlanTransitionID != other.LastPlanTransitionID ||
		d.LastPermissionGrantID != other.LastPermissionGrantID ||
		d.InitializeFromNewTask != other.InitializeFromNewTask ||
		d.UpdatedAt != other.UpdatedAt ||
		len(d.SubagentPool) != len(other.SubagentPool) ||
		len(d.References) != len(other.References) {
		return false
	}
	if (d.Mention == nil) != (other.Mention == nil) {
		return false
	}
	if d.Mention != nil && !d.Mention.Equal(*other.Mention) {
		return false
	}
	if (d.ModelSelection == nil) != (other.ModelSelection == nil) {
		return false
	}
	if d.ModelSelection != nil && !d.ModelSelection.Equal(*other.ModelSelection) {
		return false
	}
	for index, role := range d.SubagentPool {
		if other.SubagentPool[index] != role {
			return false
		}
	}
	for index, reference := range d.References {
		if !reference.Equal(other.References[index]) {
			return false
		}
	}
	return true
}

// NormalizeComposerDraft 归一对实时草稿字段，并拒绝超过上限的正文/编辑器状态。
//
// 无效模式、mention、模型选择被丢弃而不是连带清空整份草稿；已有模式时不能保留
// 首次导入初始化标记。
func NormalizeComposerDraft(draft ComposerDraft) (ComposerDraft, bool) {
	if len(draft.Text) > MaxDraftTextBytes || len(draft.EditorStateJSON) > MaxDraftEditorStateBytes {
		return ComposerDraft{}, false
	}
	if draft.Mode != "" && !IsValidComposerMode(draft.Mode) {
		draft.Mode = ""
	}
	if draft.Mention != nil {
		mention := *draft.Mention
		if mention.Validate() != nil {
			draft.Mention = nil
		} else {
			draft.Mention = &mention
		}
	}
	if draft.ModelSelection != nil {
		selection := *draft.ModelSelection
		selection.ProviderID = strings.TrimSpace(selection.ProviderID)
		selection.ModelID = strings.TrimSpace(selection.ModelID)
		selection.ReasoningLevel = strings.TrimSpace(selection.ReasoningLevel)
		if selection.Validate() != nil {
			draft.ModelSelection = nil
		} else {
			draft.ModelSelection = &selection
		}
	}
	draft.SubagentPool = normalizeSubagentPool(draft.SubagentPool)
	draft.References = NormalizeDraftReferences(draft.References, draft.Text)
	if draft.Mode != "" {
		draft.InitializeFromNewTask = false
	}
	if draft.UpdatedAt < 0 {
		draft.UpdatedAt = 0
	}
	return draft, true
}

func normalizeSubagentPool(pool []string) []string {
	if len(pool) == 0 {
		return nil
	}
	normalized := make([]string, 0, min(len(pool), MaxDraftSubagentRoles))
	seen := make(map[string]struct{}, len(pool))
	for _, role := range pool {
		trimmed := strings.TrimSpace(role)
		if trimmed == "" {
			continue
		}
		if _, duplicate := seen[trimmed]; duplicate {
			continue
		}
		seen[trimmed] = struct{}{}
		normalized = append(normalized, trimmed)
		if len(normalized) == MaxDraftSubagentRoles {
			break
		}
	}
	return normalized
}
