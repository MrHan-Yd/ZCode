package contracts

import (
	"fmt"
	"strings"
)

// 本文件是 ND37 提示词库的纯合同，对应
// packages/shared/src/prompt-library.ts、packages/ui/src/lib/promptLibrarySearch.ts
// 与 packages/services/src/prompt-library/promptLibrary.ts。
//
// 唯一数据所有者是 Host 侧 prompt-library 服务；原生只消费摘要/正文、
// 生成表单校验结果与本地搜索排序。

// Prompt library 上限；客户端校验与服务端保持一致，最终裁决仍在 Host。
const (
	PromptLibraryMaxItems        = 500
	PromptLibraryMaxTitleLength  = 60
	PromptLibraryMaxContentLen   = 8000
	PromptLibraryMaxTags         = 5
	PromptLibraryMaxTagLength    = 20
	PromptLibraryMaxAliasLength  = 24
	PromptLibraryMaxFileBytes    = 8 * 1024 * 1024
	PromptLibraryPreviewMaxRunes = 200
)

// 提示词库读取/写入失败原因闭集；与 Host 返回值逐字一致。
const (
	PromptFailureInvalidTitle       = "invalid-title"
	PromptFailureInvalidContent     = "invalid-content"
	PromptFailureInvalidTags        = "invalid-tags"
	PromptFailureInvalidAlias       = "invalid-alias"
	PromptFailureAliasConflict      = "alias-conflict"
	PromptFailureTooManyItems       = "too-many-items"
	PromptFailureNotFound           = "not-found"
	PromptFailureConflict           = "conflict"
	PromptFailureUnsupportedVersion = "unsupported-version"
	PromptFailureCorrupt            = "corrupt"
	PromptFailureIOError            = "io-error"
)

// 读取降级提示码闭集。
const (
	PromptWarningCorruptRecovered   = "corrupt-recovered"
	PromptWarningCorruptQuarantined = "corrupt-quarantined"
	PromptWarningUnsupportedVersion = "unsupported-version"
)

// PromptFetchPurpose 区分编辑器取正文与 composer 插入取正文。
const (
	PromptFetchDetail = "detail"
	PromptFetchInsert = "insert"
)

// IsKnownPromptFailureReason 判断 reason 是否属于协议闭集。
func IsKnownPromptFailureReason(reason string) bool {
	switch reason {
	case PromptFailureInvalidTitle, PromptFailureInvalidContent, PromptFailureInvalidTags,
		PromptFailureInvalidAlias, PromptFailureAliasConflict, PromptFailureTooManyItems,
		PromptFailureNotFound, PromptFailureConflict, PromptFailureUnsupportedVersion,
		PromptFailureCorrupt, PromptFailureIOError:
		return true
	default:
		return false
	}
}

// IsKnownPromptWarningCode 判断降级提示码是否属于协议闭集。
func IsKnownPromptWarningCode(code string) bool {
	switch code {
	case PromptWarningCorruptRecovered, PromptWarningCorruptQuarantined, PromptWarningUnsupportedVersion:
		return true
	default:
		return false
	}
}

// PromptTemplate 是提示词正文版；ID 由 Host 生成，客户端提交的 id 一律忽略。
type PromptTemplate struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Content string   `json:"content"`
	Tags    []string `json:"tags"`
	Alias   *string  `json:"alias"`
	Pinned  bool     `json:"pinned"`
	// LastUsedAt 为 epoch ms；从未使用为 nil。
	LastUsedAt *float64 `json:"lastUsedAt"`
	CreatedAt  float64  `json:"createdAt"`
	UpdatedAt  float64  `json:"updatedAt"`
}

// PromptTemplateSummary 是列表摘要：无正文，带正文预览。
type PromptTemplateSummary struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	ContentPreview string   `json:"contentPreview"`
	Tags           []string `json:"tags"`
	Alias          *string  `json:"alias"`
	Pinned         bool     `json:"pinned"`
	LastUsedAt     *float64 `json:"lastUsedAt"`
	CreatedAt      float64  `json:"createdAt"`
	UpdatedAt      float64  `json:"updatedAt"`
}

// PromptLibraryWarning 是读取降级提示；message 面向用户，quarantinePath 由 Host 给出。
type PromptLibraryWarning struct {
	Code           string  `json:"code"`
	Message        string  `json:"message"`
	QuarantinePath *string `json:"quarantinePath"`
	Version        *int    `json:"version"`
}

// Validate 校验提示码与消息；unsupported-version 必须携带 version。
func (w PromptLibraryWarning) Validate() error {
	if !IsKnownPromptWarningCode(w.Code) {
		return fmt.Errorf("提示词库警告 code 无效: %s", w.Code)
	}
	if strings.TrimSpace(w.Message) == "" {
		return fmt.Errorf("提示词库警告 message 不能为空")
	}
	if w.Code == PromptWarningUnsupportedVersion && w.Version == nil {
		return fmt.Errorf("unsupported-version 警告必须携带 version")
	}
	if w.Version != nil && *w.Version <= 0 {
		return fmt.Errorf("提示词库警告 version 必须为正数")
	}
	return nil
}

// PromptLibraryListResult 是 list 的返回；readOnly 表示损坏隔离或未来版本。
type PromptLibraryListResult struct {
	Items    []PromptTemplateSummary `json:"items"`
	Warning  *PromptLibraryWarning   `json:"warning"`
	ReadOnly bool                    `json:"readOnly"`
}

// Validate 校验列表：每条摘要合法，warning 合法。
func (r PromptLibraryListResult) Validate() error {
	for index, item := range r.Items {
		if err := item.Validate(); err != nil {
			return fmt.Errorf("提示词列表第 %d 项: %w", index+1, err)
		}
	}
	if r.Warning != nil {
		if err := r.Warning.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// PromptLibraryMutationResult 统一承载 get/create/update/remove/reset 的联合结果。
//
// ok:true 必须携带合法 Item；ok:false 必须给出闭集内 reason，
// update 冲突时 Current 为服务端当前摘要。
type PromptLibraryMutationResult struct {
	Ok      bool                   `json:"ok"`
	Reason  string                 `json:"reason"`
	Message string                 `json:"message"`
	Item    *PromptTemplate        `json:"item"`
	Current *PromptTemplateSummary `json:"current"`
}

// Get/Remove/Reset 与 Mutation 共用同一联合形状。
type (
	PromptLibraryGetResult    = PromptLibraryMutationResult
	PromptLibraryRemoveResult = PromptLibraryMutationResult
	PromptLibraryResetResult  = PromptLibraryMutationResult
)

// Validate 校验联合结果：ok:true 必须携带合法 Item（get/create/update/setPinned）。
//
// remove/reset 的成功结果不带 item，调用方改用 ValidateWithoutItem。
func (r PromptLibraryMutationResult) Validate() error {
	if r.Ok {
		if r.Reason != "" {
			return fmt.Errorf("成功结果不得携带 reason")
		}
		if r.Current != nil {
			return fmt.Errorf("成功结果不得携带 current")
		}
		if r.Item == nil {
			return fmt.Errorf("成功结果缺少 item")
		}
		return r.Item.Validate()
	}
	return r.validateFailure()
}

// ValidateWithItem 是 Validate 的语义化别名。
func (r PromptLibraryMutationResult) ValidateWithItem() error { return r.Validate() }

// ValidateWithoutItem 校验 remove/reset 的成功结果：item 可缺省，其余规则与 Validate 相同。
func (r PromptLibraryMutationResult) ValidateWithoutItem() error {
	if r.Ok {
		if r.Reason != "" {
			return fmt.Errorf("成功结果不得携带 reason")
		}
		if r.Current != nil {
			return fmt.Errorf("成功结果不得携带 current")
		}
		if r.Item != nil {
			return r.Item.Validate()
		}
		return nil
	}
	return r.validateFailure()
}

func (r PromptLibraryMutationResult) validateFailure() error {
	if !IsKnownPromptFailureReason(r.Reason) {
		return fmt.Errorf("提示词失败 reason 无效: %s", r.Reason)
	}
	if r.Item != nil {
		return fmt.Errorf("失败结果不得携带 item")
	}
	if r.Current != nil {
		if err := r.Current.Validate(); err != nil {
			return fmt.Errorf("失败结果 current 无效: %w", err)
		}
	}
	return nil
}

// PromptTemplateInput 是 create/update 的表单输入；alias 空串表示清除别名。
type PromptTemplateInput struct {
	Title   string   `json:"title"`
	Content string   `json:"content"`
	Tags    []string `json:"tags"`
	Alias   string   `json:"alias"`
}
