package contracts

import (
	"fmt"
	"strings"
)

// 本文件是 ND13 候选的纯合同，对应
// packages/ui/src/mentions/mentionSearch.ts、mentionTypes.ts 与 mentionPanelRouting.ts。

// MentionCategory 是候选分组。
type MentionCategory string

const (
	MentionCategoryFiles      MentionCategory = "files"
	MentionCategorySkills     MentionCategory = "skills"
	MentionCategoryCommands   MentionCategory = "commands"
	MentionCategorySubagents  MentionCategory = "subagents"
	MentionCategoryWhiteboard MentionCategory = "whiteboards"
	MentionCategorySessions   MentionCategory = "sessions"
	MentionCategoryPlugins    MentionCategory = "plugins"
	MentionCategoryMCP        MentionCategory = "mcp"
	MentionCategoryPrompts    MentionCategory = "prompts"
)

// 候选数量与字段上限；超限候选被丢弃，避免损坏目录造成无界内存。
const (
	MaxMentionCandidates     = 500
	MaxMentionFieldBytes     = 4 << 10
	MentionGroupPreviewLimit = 3
)

// IsValidMentionCategory 判断候选分组是否属于当前协议。
func IsValidMentionCategory(category MentionCategory) bool {
	switch category {
	case MentionCategoryFiles, MentionCategorySkills, MentionCategoryCommands,
		MentionCategorySubagents, MentionCategoryWhiteboard, MentionCategorySessions,
		MentionCategoryPlugins, MentionCategoryMCP, MentionCategoryPrompts:
		return true
	default:
		return false
	}
}

// MentionCategoriesForTrigger 返回触发词对应的分组顺序；`@` 不再返回会话，会话统一走 `#`。
func MentionCategoriesForTrigger(trigger MentionTrigger) []MentionCategory {
	switch trigger {
	case MentionTriggerFile:
		return []MentionCategory{MentionCategoryPlugins, MentionCategoryFiles, MentionCategoryWhiteboard}
	case MentionTriggerSession:
		return []MentionCategory{MentionCategorySessions}
	case MentionTriggerSkill:
		return []MentionCategory{MentionCategorySkills}
	case MentionTriggerSlash:
		return []MentionCategory{MentionCategoryCommands}
	case MentionTriggerPrompt:
		return []MentionCategory{MentionCategoryPrompts}
	default:
		return nil
	}
}

// MentionCandidate 是一个可选择候选。
type MentionCandidate struct {
	ID             string          `json:"id"`
	Category       MentionCategory `json:"category"`
	Label          string          `json:"label"`
	Description    string          `json:"description,omitempty"`
	Value          string          `json:"value"`
	Markdown       string          `json:"markdown"`
	Token          string          `json:"token,omitempty"`
	Keywords       []string        `json:"keywords,omitempty"`
	Kind           string          `json:"kind,omitempty"`
	Path           string          `json:"path,omitempty"`
	RelativePath   string          `json:"relativePath,omitempty"`
	Source         string          `json:"source,omitempty"`
	PluginID       string          `json:"pluginId,omitempty"`
	ServerName     string          `json:"serverName,omitempty"`
	Model          string          `json:"model,omitempty"`
	Disabled       bool            `json:"disabled,omitempty"`
	DisabledReason string          `json:"disabledReason,omitempty"`
}

// Validate 校验分组、必填字段与长度；空 label 或 value 视为非法。
func (c MentionCandidate) Validate() error {
	if !IsValidMentionCategory(c.Category) {
		return fmt.Errorf("未知候选分组 %q", c.Category)
	}
	if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Label) == "" || strings.TrimSpace(c.Value) == "" {
		return fmt.Errorf("候选缺少 id/label/value")
	}
	for _, field := range []string{c.ID, c.Label, c.Description, c.Value, c.Markdown, c.Token,
		c.Kind, c.Path, c.RelativePath, c.Source, c.PluginID, c.ServerName, c.Model, c.DisabledReason} {
		if len(field) > MaxMentionFieldBytes {
			return fmt.Errorf("候选字段超过长度上限")
		}
	}
	if c.Category == MentionCategoryPlugins && c.PluginID != "" && !ValidatePluginStableID(c.PluginID) {
		return fmt.Errorf("plugin 候选身份非法")
	}
	if c.Category == MentionCategoryMCP && c.ServerName != "" && !IsValidMCPReferenceName(c.ServerName) {
		return fmt.Errorf("mcp 候选身份非法")
	}
	return nil
}

// InsertionText 返回选择候选后写入正文的可见 token；提示词候选直接插入正文内容。
func (c MentionCandidate) InsertionText() string {
	if c.Category == MentionCategoryPrompts {
		return c.Markdown
	}
	if c.Token != "" {
		return c.Token
	}
	switch c.Category {
	case MentionCategoryFiles:
		return "@" + c.Label
	case MentionCategorySkills:
		return "$" + c.Value
	case MentionCategorySubagents:
		return "@" + c.Value
	case MentionCategorySessions:
		return "#" + c.Value
	case MentionCategoryPlugins, MentionCategoryMCP:
		return "@" + c.Label
	case MentionCategoryCommands:
		return "/" + c.Value
	default:
		return c.Label
	}
}

// CanonicalMarkdown 返回发送时的 canonical 载体；提示词候选是正文本身，没有额外载体。
func (c MentionCandidate) CanonicalMarkdown() string {
	if c.Category == MentionCategoryPrompts {
		return ""
	}
	return c.Markdown
}

// ReferenceKind 返回候选对应的结构化引用类型。
func (c MentionCandidate) ReferenceKind() ReferenceKind {
	switch c.Category {
	case MentionCategoryFiles:
		if c.Kind == "directory" {
			return ReferenceKindDirectory
		}
		return ReferenceKindFile
	case MentionCategorySkills:
		return ReferenceKindSkill
	case MentionCategoryCommands:
		return ReferenceKindCommand
	case MentionCategorySubagents:
		return ReferenceKindSubagent
	case MentionCategoryWhiteboard:
		return ReferenceKindWhiteboard
	case MentionCategorySessions:
		return ReferenceKindSession
	case MentionCategoryPlugins:
		return ReferenceKindPlugin
	case MentionCategoryMCP:
		return ReferenceKindMCP
	case MentionCategoryPrompts:
		return ReferenceKindPrompt
	default:
		return ReferenceKindFile
	}
}

// ReferenceDestination 返回引用身份：plugin/mcp 用 stable id，文件用 relativePath。
func (c MentionCandidate) ReferenceDestination() string {
	switch c.Category {
	case MentionCategoryFiles:
		return c.RelativePath
	case MentionCategoryPlugins:
		return c.PluginID
	case MentionCategoryMCP:
		return c.ServerName
	case MentionCategorySkills:
		return c.Path
	default:
		return c.Value
	}
}

// CandidateFromFile 把 Host 文件条目映射为候选；label 只用 basename，路径只作为身份/描述。
func CandidateFromFile(entry FileEntry) MentionCandidate {
	kind := "file"
	if !entry.IsFile() {
		kind = "directory"
	}
	label := strings.TrimSpace(entry.Name)
	if label == "" {
		label = entry.RelativePath
	}
	return MentionCandidate{
		ID:           "file:" + entry.RelativePath,
		Category:     MentionCategoryFiles,
		Label:        label,
		Description:  entry.RelativePath,
		Value:        entry.RelativePath,
		Markdown:     BuildFileMentionMarkdown(entry.RelativePath, label, kind),
		Token:        "@" + label,
		Keywords:     []string{entry.RelativePath, entry.Path},
		Kind:         kind,
		Path:         entry.Path,
		RelativePath: entry.RelativePath,
	}
}

// CandidateFromCommand 把命令中心条目映射为斜杠候选。
func CandidateFromCommand(command Command) MentionCandidate {
	return MentionCandidate{
		ID:             "command:" + command.ID,
		Category:       MentionCategoryCommands,
		Label:          command.Title,
		Description:    command.ID,
		Value:          command.ID,
		Markdown:       BuildCommandMentionMarkdown(command.ID),
		Token:          "/" + command.ID,
		Keywords:       command.Keywords,
		Source:         "built-in",
		Disabled:       command.Disabled,
		DisabledReason: "",
	}
}

// CandidateFromPrompt 把提示词摘要映射为 prompts 候选。
//
// Markdown 留空：正文由 composer 选择后的异步 Fetch 补全，避免候选列表加载全文。
func CandidateFromPrompt(summary PromptTemplateSummary) MentionCandidate {
	id := strings.TrimSpace(summary.ID)
	keywords := make([]string, 0, 2+len(summary.Tags))
	if title := strings.TrimSpace(summary.Title); title != "" {
		keywords = append(keywords, title)
	}
	if summary.Alias != nil {
		if alias := strings.TrimSpace(*summary.Alias); alias != "" {
			keywords = append(keywords, alias)
		}
	}
	keywords = append(keywords, summary.Tags...)
	return MentionCandidate{
		ID:          "prompt:" + id,
		Category:    MentionCategoryPrompts,
		Label:       summary.Title,
		Description: summary.ContentPreview,
		Value:       id,
		Markdown:    "",
		Keywords:    keywords,
		Source:      "prompt-library",
	}
}

// CandidateFromTask 把任务行映射为会话候选；label 只用于展示，destination 是 taskId。
func CandidateFromTask(item TaskListItem) MentionCandidate {
	return MentionCandidate{
		ID:           "session:" + item.TaskID,
		Category:     MentionCategorySessions,
		Label:        item.Title,
		Description:  item.WorkspacePath,
		Value:        item.TaskID,
		Markdown:     BuildSessionMentionMarkdown(item.TaskID, item.Title),
		Token:        "#" + item.TaskID,
		Keywords:     []string{item.Title, item.TaskID, item.WorkspacePath},
		Source:       "workspace",
		RelativePath: item.WorkspacePath,
	}
}

// MentionGroup 是一组候选的当前状态。
type MentionGroup struct {
	Category MentionCategory
	Title    string
	Items    []MentionCandidate
	Loading  bool
	Error    string
	Empty    string
}

// Visible 判断分组是否应显示：有候选、加载中或出错。
func (g MentionGroup) Visible() bool {
	return len(g.Items) > 0 || g.Loading || g.Error != ""
}

func mentionGroupTitle(category MentionCategory) string {
	switch category {
	case MentionCategoryFiles:
		return "文件"
	case MentionCategorySkills:
		return "Skills"
	case MentionCategoryCommands:
		return "命令"
	case MentionCategorySubagents:
		return "Subagents"
	case MentionCategoryWhiteboard:
		return "白板"
	case MentionCategorySessions:
		return "会话"
	case MentionCategoryPlugins:
		return "插件"
	case MentionCategoryMCP:
		return "MCP"
	case MentionCategoryPrompts:
		return "提示词"
	default:
		return string(category)
	}
}

func mentionGroupEmpty(category MentionCategory) string {
	return "没有匹配的" + mentionGroupTitle(category) + "候选"
}
