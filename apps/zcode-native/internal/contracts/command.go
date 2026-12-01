package contracts

import "strings"

// 本文件定义 Command Center 的纯模型：命令、分区顺序、搜索 scope 与前缀解析。
// 规则对齐 packages/ui/src/command-center/CommandCenterDialog.tsx 与 quickPickCommands.ts。

// CommandSection 是命令分区。
type CommandSection string

const (
	// CommandSectionSuggested 是建议命令。
	CommandSectionSuggested CommandSection = "suggested"
	// CommandSectionChat 是聊天命令。
	CommandSectionChat CommandSection = "chat"
	// CommandSectionNavigation 是导航命令。
	CommandSectionNavigation CommandSection = "navigation"
	// CommandSectionPanels 是面板命令。
	CommandSectionPanels CommandSection = "panels"
	// CommandSectionConfigure 是配置命令。
	CommandSectionConfigure CommandSection = "configure"
	// CommandSectionApp 是应用命令。
	CommandSectionApp CommandSection = "app"
)

// CommandSectionOrder 是命令分区的稳定展示顺序。
var CommandSectionOrder = []CommandSection{
	CommandSectionSuggested,
	CommandSectionChat,
	CommandSectionNavigation,
	CommandSectionPanels,
	CommandSectionConfigure,
	CommandSectionApp,
}

// Command 是可搜索、可执行的命令。
//
// Disabled 命令仍可见但不可执行，与原版一致。
type Command struct {
	ID       string
	Section  CommandSection
	Title    string
	Keywords []string
	Shortcut string
	Disabled bool
}

// Matches 判断命令是否命中查询：空格分词后每段都需出现在标题或关键词中。
func (c Command) Matches(query string) bool {
	normalized := strings.ToLower(strings.TrimSpace(query))
	if normalized == "" {
		return true
	}
	searchText := strings.ToLower(c.Title + " " + strings.Join(c.Keywords, " "))
	for _, part := range strings.Fields(normalized) {
		if !strings.Contains(searchText, part) {
			return false
		}
	}
	return true
}

// SearchScope 是 Command Center 的结果范围。
type SearchScope string

const (
	// SearchScopeAll 是全部结果。
	SearchScopeAll SearchScope = "all"
	// SearchScopeCommands 是命令结果。
	SearchScopeCommands SearchScope = "commands"
	// SearchScopeConversations 是会话结果。
	SearchScopeConversations SearchScope = "conversations"
	// SearchScopeFiles 是文件结果。
	SearchScopeFiles SearchScope = "files"
)

// IsValidSearchScope 判断 scope 是否属于当前合同。
func IsValidSearchScope(scope SearchScope) bool {
	switch scope {
	case SearchScopeAll, SearchScopeCommands, SearchScopeConversations, SearchScopeFiles:
		return true
	default:
		return false
	}
}

// ResolvedQuery 是去掉前缀后的查询与显式范围。
type ResolvedQuery struct {
	Query       string
	PrefixScope SearchScope
	Explicit    bool
}

// ResolveQueryScope 解析 `>`、`#`、`@` 前缀；无前缀时返回全部范围。
func ResolveQueryScope(raw string) ResolvedQuery {
	trimmed := strings.TrimLeft(raw, " \t\r\n")
	if trimmed == "" {
		return ResolvedQuery{PrefixScope: SearchScopeAll}
	}
	switch trimmed[0] {
	case '>':
		return ResolvedQuery{Query: strings.TrimSpace(trimmed[1:]), PrefixScope: SearchScopeCommands, Explicit: true}
	case '#':
		return ResolvedQuery{Query: strings.TrimSpace(trimmed[1:]), PrefixScope: SearchScopeConversations, Explicit: true}
	case '@':
		return ResolvedQuery{Query: strings.TrimSpace(trimmed[1:]), PrefixScope: SearchScopeFiles, Explicit: true}
	default:
		return ResolvedQuery{Query: strings.TrimSpace(raw), PrefixScope: SearchScopeAll}
	}
}

// ActiveSearchScope 返回当前生效范围：显式前缀优先，否则用手工选择的分区。
func ActiveSearchScope(manual SearchScope, resolved ResolvedQuery) SearchScope {
	if resolved.Explicit {
		return resolved.PrefixScope
	}
	if !IsValidSearchScope(manual) {
		return SearchScopeAll
	}
	return manual
}

// PrefixForScope 返回分区对应的输入前缀。
func PrefixForScope(scope SearchScope) string {
	switch scope {
	case SearchScopeCommands:
		return ">"
	case SearchScopeConversations:
		return "#"
	case SearchScopeFiles:
		return "@"
	default:
		return ""
	}
}
