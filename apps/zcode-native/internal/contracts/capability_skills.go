package contracts

import (
	"fmt"
	"sort"
	"strings"
)

// SkillMetadata 对应 classic SkillSummary.metadata；只保留原生展示需要的字段。
type SkillMetadata struct {
	Slug        string `json:"slug,omitempty"`
	Version     string `json:"version,omitempty"`
	OwnerID     string `json:"ownerId,omitempty"`
	PublishedAt int64  `json:"publishedAt,omitempty"`
}

// SkillView 是 skills.list 的单条投影。
type SkillView struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Body        string         `json:"body"`
	Path        string         `json:"path"`
	SourcePath  string         `json:"sourcePath,omitempty"`
	Scope       string         `json:"scope"`
	Enabled     bool           `json:"enabled"`
	PluginName  string         `json:"pluginName,omitempty"`
	PluginID    string         `json:"pluginId,omitempty"`
	Metadata    *SkillMetadata `json:"metadata,omitempty"`
}

// SkillDiagnostic 是 Host 发现阶段的诊断。
type SkillDiagnostic struct {
	Code      string `json:"code"`
	Severity  string `json:"severity"`
	Message   string `json:"message"`
	Path      string `json:"path,omitempty"`
	SkillName string `json:"skillName,omitempty"`
}

// SkillsCapability 表示 Host 是否允许用户级技能。
type SkillsCapability struct {
	UserScopeAvailable bool   `json:"userScopeAvailable"`
	UserScopeReason    string `json:"userScopeReason,omitempty"`
}

// SkillsListResult 是 skills.list 的严格投影。
type SkillsListResult struct {
	Skills      []SkillView       `json:"skills"`
	Capability  SkillsCapability  `json:"capability"`
	Diagnostics []SkillDiagnostic `json:"diagnostics"`
}

// SkillView 的 scope 只允许 Host 契约中的三种。
func IsValidSkillScope(scope string) bool {
	switch scope {
	case "workspace", "user", "plugin":
		return true
	default:
		return false
	}
}

// Validate 校验技能条目的必填字段与长度。
func (s SkillView) Validate() error {
	if strings.TrimSpace(s.ID) == "" || strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("技能缺少 id/name")
	}
	if !IsValidSkillScope(s.Scope) {
		return fmt.Errorf("未知技能 scope %q", s.Scope)
	}
	if err := validateCapabilityText("技能 path", s.Path, true); err != nil {
		return err
	}
	return validateCapabilityText("技能描述", s.Description, false)
}

// Validate 校验诊断字段，坏诊断由调用方决定是否丢弃。
func (d SkillDiagnostic) Validate() error {
	if strings.TrimSpace(d.Code) == "" || strings.TrimSpace(d.Message) == "" {
		return fmt.Errorf("技能诊断缺少 code/message")
	}
	if d.Severity != "warning" && d.Severity != "error" {
		return fmt.Errorf("未知技能诊断级别 %q", d.Severity)
	}
	return nil
}

// Validate 校验列表结果；单条非法会让整次读取失败，避免半套列表。
func (r SkillsListResult) Validate() error {
	for _, skill := range r.Skills {
		if err := skill.Validate(); err != nil {
			return err
		}
	}
	for _, diagnostic := range r.Diagnostics {
		if err := diagnostic.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// IsPluginSkill 判断技能是否来自插件（只读文件，不能删除/复制）。
func (s SkillView) IsPluginSkill() bool { return s.Scope == "plugin" }

// SortSkills 稳定排序：workspace → user → plugin，再按名称与 id。
func SortSkills(skills []SkillView) {
	sort.SliceStable(skills, func(i, j int) bool {
		left, right := skills[i], skills[j]
		if rankLeft, rankRight := capabilityScopeRank(left.Scope), capabilityScopeRank(right.Scope); rankLeft != rankRight {
			return rankLeft < rankRight
		}
		if nameLeft, nameRight := strings.ToLower(left.Name), strings.ToLower(right.Name); nameLeft != nameRight {
			return nameLeft < nameRight
		}
		return left.ID < right.ID
	})
}

// FilterSkills 按 query 与 scope 过滤；scope 为空或 all 表示全部。
func FilterSkills(skills []SkillView, query, scope string) []SkillView {
	filtered := make([]SkillView, 0, len(skills))
	for _, skill := range skills {
		if scope != "" && scope != "all" && skill.Scope != scope {
			continue
		}
		if !capabilitySearchMatch(query, skill.Name, skill.Description, skill.ID, skill.Path, skill.PluginName) {
			continue
		}
		filtered = append(filtered, skill)
	}
	return filtered
}

// SkillScopeLabel 返回中文作用域标签；UI 负责 en 翻译时使用 scope 原值。
func SkillScopeLabel(scope string) string {
	switch scope {
	case "workspace":
		return "工作区"
	case "user":
		return "用户"
	case "plugin":
		return "插件"
	default:
		return scope
	}
}

// SkillEnabledChange 是启停写操作参数。
type SkillEnabledChange struct {
	SkillID string
	Scope   string
	Enabled bool
}

// Validate 要求 skillID 非空，scope 若给出必须是合法值。
func (c SkillEnabledChange) Validate() error {
	if strings.TrimSpace(c.SkillID) == "" {
		return fmt.Errorf("技能 id 不能为空")
	}
	if c.Scope != "" && !IsValidSkillScope(c.Scope) {
		return fmt.Errorf("未知技能 scope %q", c.Scope)
	}
	return nil
}
