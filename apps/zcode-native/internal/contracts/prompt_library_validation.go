package contracts

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"
)

// PromptLibraryValidationError 是客户端表单校验失败；Reason 属于协议闭集。
type PromptLibraryValidationError struct {
	Reason  string
	Message string
}

func (e *PromptLibraryValidationError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// PromptLibraryErrorReason 提取客户端校验错误上的 reason；非该类型返回空串。
func PromptLibraryErrorReason(err error) string {
	var validation *PromptLibraryValidationError
	if errors.As(err, &validation) {
		return validation.Reason
	}
	return ""
}

var promptAliasPattern = regexp.MustCompile(`^[a-z0-9_-]{1,24}$`)

func promptValidationError(reason, message string) error {
	return &PromptLibraryValidationError{Reason: reason, Message: message}
}

// NormalizePromptTemplateInput 在提交前归一表单值并执行客户端校验。
//
// title 去首尾空白；content CRLF 归 LF、保留首尾空白、拒绝空白正文与 C0 控制字符；
// tags 去空白、拒绝空项/超长/超量；alias 去空白并小写，空串表示清除。
func NormalizePromptTemplateInput(input PromptTemplateInput) (PromptTemplateInput, error) {
	normalized := PromptTemplateInput{
		Title: strings.TrimSpace(input.Title),
		// 与 Host zod schema 一致：CRLF 与孤立 CR 都归一为 LF，保留首尾空白。
		Content: strings.ReplaceAll(strings.ReplaceAll(input.Content, "\r\n", "\n"), "\r", "\n"),
		Tags:    make([]string, 0, len(input.Tags)),
		Alias:   strings.ToLower(strings.TrimSpace(input.Alias)),
	}
	if normalized.Title == "" || utf8.RuneCountInString(normalized.Title) > PromptLibraryMaxTitleLength {
		return normalized, promptValidationError(PromptFailureInvalidTitle,
			fmt.Sprintf("标题不能为空且不超过 %d 字。", PromptLibraryMaxTitleLength))
	}
	if strings.TrimSpace(normalized.Content) == "" {
		return normalized, promptValidationError(PromptFailureInvalidContent, "正文不能为空。")
	}
	if utf8.RuneCountInString(normalized.Content) > PromptLibraryMaxContentLen {
		return normalized, promptValidationError(PromptFailureInvalidContent,
			fmt.Sprintf("正文不能超过 %d 字。", PromptLibraryMaxContentLen))
	}
	for _, r := range normalized.Content {
		if r == '\n' || r == '\t' {
			continue
		}
		if r < 0x20 || r == 0x7f {
			return normalized, promptValidationError(PromptFailureInvalidContent,
				"正文不能包含控制字符（换行与制表符除外）。")
		}
	}
	seenTags := make(map[string]struct{}, len(input.Tags))
	for _, raw := range input.Tags {
		tag := strings.TrimSpace(raw)
		if tag == "" || utf8.RuneCountInString(tag) > PromptLibraryMaxTagLength {
			return normalized, promptValidationError(PromptFailureInvalidTags,
				fmt.Sprintf("每个标签需为 1–%d 字。", PromptLibraryMaxTagLength))
		}
		for _, r := range tag {
			if r < 0x20 {
				return normalized, promptValidationError(PromptFailureInvalidTags, "标签不能包含控制字符。")
			}
		}
		key := strings.ToLower(tag)
		if _, exists := seenTags[key]; exists {
			continue
		}
		seenTags[key] = struct{}{}
		normalized.Tags = append(normalized.Tags, tag)
	}
	if len(normalized.Tags) > PromptLibraryMaxTags {
		return normalized, promptValidationError(PromptFailureInvalidTags,
			fmt.Sprintf("标签最多 %d 个。", PromptLibraryMaxTags))
	}
	if normalized.Alias != "" {
		if !promptAliasPattern.MatchString(normalized.Alias) {
			return normalized, promptValidationError(PromptFailureInvalidAlias,
				"别名只能包含小写字母、数字、下划线和短横线（1–24 位）。")
		}
	}
	return normalized, nil
}

// ValidatePromptTemplateInput 归一输入并检查全库别名唯一性与条目上限。
//
// editingID 为更新时的原记录 id（空表示新建）；别名比较大小写不敏感。
func ValidatePromptTemplateInput(input PromptTemplateInput, existing []PromptTemplateSummary, editingID string) (PromptTemplateInput, error) {
	normalized, err := NormalizePromptTemplateInput(input)
	if err != nil {
		return normalized, err
	}
	if editingID == "" && len(existing) >= PromptLibraryMaxItems {
		return normalized, promptValidationError(PromptFailureTooManyItems,
			fmt.Sprintf("提示词数量已达上限（%d 条）。", PromptLibraryMaxItems))
	}
	if normalized.Alias == "" {
		return normalized, nil
	}
	for _, item := range existing {
		if item.ID == editingID || item.Alias == nil {
			continue
		}
		if strings.EqualFold(*item.Alias, normalized.Alias) {
			return normalized, promptValidationError(PromptFailureAliasConflict, "该别名已被其他提示词使用。")
		}
	}
	return normalized, nil
}

// Validate 校验正文版提示词字段、上限与时间戳。
func (t PromptTemplate) Validate() error {
	if strings.TrimSpace(t.ID) == "" {
		return fmt.Errorf("提示词缺少 id")
	}
	if strings.TrimSpace(t.Title) == "" || utf8.RuneCountInString(t.Title) > PromptLibraryMaxTitleLength {
		return fmt.Errorf("提示词标题不能为空且不超过 %d 字", PromptLibraryMaxTitleLength)
	}
	if strings.TrimSpace(t.Content) == "" || utf8.RuneCountInString(t.Content) > PromptLibraryMaxContentLen {
		return fmt.Errorf("提示词正文不能为空且不超过 %d 字", PromptLibraryMaxContentLen)
	}
	if err := validatePromptTags(t.Tags); err != nil {
		return err
	}
	if err := validatePromptAliasPointer(t.Alias); err != nil {
		return err
	}
	if err := validatePromptTimestamp(t.CreatedAt, "createdAt", true); err != nil {
		return err
	}
	if err := validatePromptTimestamp(t.UpdatedAt, "updatedAt", true); err != nil {
		return err
	}
	if t.LastUsedAt != nil {
		if err := validatePromptTimestamp(*t.LastUsedAt, "lastUsedAt", false); err != nil {
			return err
		}
	}
	return nil
}

// Validate 校验摘要字段；正文预览允许为空，但不超过 200 字。
func (s PromptTemplateSummary) Validate() error {
	if strings.TrimSpace(s.ID) == "" {
		return fmt.Errorf("提示词摘要缺少 id")
	}
	if strings.TrimSpace(s.Title) == "" || utf8.RuneCountInString(s.Title) > PromptLibraryMaxTitleLength {
		return fmt.Errorf("提示词摘要标题不能为空且不超过 %d 字", PromptLibraryMaxTitleLength)
	}
	if utf8.RuneCountInString(s.ContentPreview) > PromptLibraryPreviewMaxRunes {
		return fmt.Errorf("提示词摘要 preview 不能超过 %d 字", PromptLibraryPreviewMaxRunes)
	}
	if err := validatePromptTags(s.Tags); err != nil {
		return err
	}
	if err := validatePromptAliasPointer(s.Alias); err != nil {
		return err
	}
	if err := validatePromptTimestamp(s.CreatedAt, "createdAt", true); err != nil {
		return err
	}
	if err := validatePromptTimestamp(s.UpdatedAt, "updatedAt", true); err != nil {
		return err
	}
	if s.LastUsedAt != nil {
		if err := validatePromptTimestamp(*s.LastUsedAt, "lastUsedAt", false); err != nil {
			return err
		}
	}
	return nil
}

func validatePromptTimestamp(value float64, field string, positive bool) error {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return fmt.Errorf("提示词 %s 不是有效时间戳", field)
	}
	if positive && value <= 0 {
		return fmt.Errorf("提示词 %s 必须为正数", field)
	}
	if !positive && value < 0 {
		return fmt.Errorf("提示词 %s 不能为负", field)
	}
	return nil
}

func validatePromptTags(tags []string) error {
	if len(tags) > PromptLibraryMaxTags {
		return fmt.Errorf("提示词标签最多 %d 个", PromptLibraryMaxTags)
	}
	for _, tag := range tags {
		trimmed := strings.TrimSpace(tag)
		if trimmed == "" || utf8.RuneCountInString(trimmed) > PromptLibraryMaxTagLength {
			return fmt.Errorf("提示词标签需为 1–%d 字", PromptLibraryMaxTagLength)
		}
	}
	return nil
}

func validatePromptAliasPointer(alias *string) error {
	if alias == nil {
		return nil
	}
	if !promptAliasPattern.MatchString(strings.TrimSpace(*alias)) {
		return fmt.Errorf("提示词别名需匹配 [a-z0-9_-]{1,%d}", PromptLibraryMaxAliasLength)
	}
	return nil
}
