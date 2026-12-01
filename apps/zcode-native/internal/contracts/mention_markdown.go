package contracts

import (
	"regexp"
	"strings"
)

// 本文件是 ND13 mention markdown 的纯合同，对应
// packages/ui/src/mentions/mentionMarkdown.ts、packages/shared/src/mcp.ts。
// 引用身份只在 destination；label 只用于展示，解析时不做 label 猜测。

// MentionPart 是发送文本中的一段 mention 或普通文本。
type MentionPart struct {
	Type        string `json:"type"`
	Text        string `json:"text,omitempty"`
	Label       string `json:"label,omitempty"`
	Destination string `json:"destination,omitempty"`
	PluginID    string `json:"pluginId,omitempty"`
	ServerName  string `json:"serverName,omitempty"`
}

var (
	linkMentionRE = regexp.MustCompile(
		`\[((?:\\.|[^\\\]])*)\]\((?:<((?:\\.|[^>])*?)>|((?:\\.|[^)])*))\)`)
	sessionDestinationRE = regexp.MustCompile(`^#sess_[a-zA-Z0-9._-]+$`)
	pluginStableIDRE     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*@[A-Za-z0-9][A-Za-z0-9._-]*$`)
	schemeRE             = regexp.MustCompile(`^[a-zA-Z][a-zA-Z\d+.-]*:`)
	// MCP 名排除空白、控制字符与破坏 Markdown 结构的字符；不做 percent-decoding。
	mcpReferenceNameRE = regexp.MustCompile("^[^\\s\\x{00A0}\\x{3000}\\p{Cc}%()<>\"'`\\\\]{1,128}$")
)

// ValidatePluginStableID 判断 plugin 引用身份是否为 `name@marketplace`。
func ValidatePluginStableID(candidate string) bool {
	return len(candidate) <= 256 && pluginStableIDRE.MatchString(candidate)
}

// IsValidMCPReferenceName 判断 MCP 引用目的地是否为合法服务器名。
func IsValidMCPReferenceName(candidate string) bool {
	return mcpReferenceNameRE.MatchString(candidate)
}

func escapeMarkdownLabel(label string) string {
	label = strings.ReplaceAll(label, `\`, `\\`)
	label = strings.ReplaceAll(label, `[`, `\[`)
	return strings.ReplaceAll(label, `]`, `\]`)
}

func escapeMarkdownDestination(destination string) string {
	destination = strings.ReplaceAll(destination, `\`, `\\`)
	return strings.ReplaceAll(destination, `>`, `\>`)
}

func normalizeMarkdownDestination(destination string) string {
	if strings.HasPrefix(destination, "/") ||
		strings.HasPrefix(destination, "./") ||
		strings.HasPrefix(destination, "../") ||
		strings.HasPrefix(destination, "#") ||
		schemeRE.MatchString(destination) {
		return destination
	}
	// 裸路径补成相对链接，避免渲染层把它当成自定义协议。
	return "./" + destination
}

// BuildFileMentionMarkdown 构建文件/目录引用；kind 为 "directory" 时目标补结尾斜杠。
func BuildFileMentionMarkdown(relativePath, label, kind string) string {
	target := strings.TrimSpace(relativePath)
	if kind == "directory" {
		target = strings.TrimRight(target, `/\`) + "/"
	}
	return "[" + escapeMarkdownLabel(label) + "](" +
		escapeMarkdownDestination(normalizeMarkdownDestination(target)) + ")"
}

// BuildSkillMentionMarkdown 构建技能引用；无路径时退化为 `$label`。
func BuildSkillMentionMarkdown(label, skillPath string) string {
	if strings.TrimSpace(skillPath) == "" {
		return "$" + label
	}
	return "[" + escapeMarkdownLabel("$"+label) + "](" +
		escapeMarkdownDestination(normalizeMarkdownDestination(skillPath)) + ")"
}

// BuildSubagentMentionMarkdown 构建子代理引用。
func BuildSubagentMentionMarkdown(label string) string { return "@" + label }

// BuildSessionMentionMarkdown 构建会话引用；label 为空或等于 id 时用 `#id`。
func BuildSessionMentionMarkdown(sessionID, label string) string {
	trimmed := strings.TrimSpace(label)
	if trimmed == "" || trimmed == sessionID {
		return "#" + sessionID
	}
	return "[" + escapeMarkdownLabel("#"+trimmed) + "](#" +
		escapeMarkdownDestination(sessionID) + ")"
}

// BuildPluginMentionMarkdown 构建 plugin 引用，身份只在 destination。
func BuildPluginMentionMarkdown(label, pluginID string) string {
	return "[" + escapeMarkdownLabel("@"+label) + "](plugin://" +
		escapeMarkdownDestination(pluginID) + ")"
}

// BuildMCPMentionMarkdown 构建 MCP 引用，身份只在 destination。
func BuildMCPMentionMarkdown(label, serverName string) string {
	return "[" + escapeMarkdownLabel("@"+label) + "](mcp://" +
		escapeMarkdownDestination(serverName) + ")"
}

// BuildCommandMentionMarkdown 构建斜杠命令引用。
func BuildCommandMentionMarkdown(label string) string { return "/" + label }

func unescapeMarkdownText(text string) string {
	var builder strings.Builder
	builder.Grow(len(text))
	for index := 0; index < len(text); index++ {
		if text[index] == '\\' && index+1 < len(text) {
			index++
		}
		builder.WriteByte(text[index])
	}
	return builder.String()
}

func isDirectoryDestination(destination string) bool {
	return strings.HasSuffix(destination, "/") || strings.HasSuffix(destination, `\`)
}

func isMentionTokenChar(r rune, allowed string) bool {
	if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
		return true
	}
	return strings.ContainsRune(allowed, r)
}

func isSpaceRune(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || r == '\v' || r == 0x3000
}

// parseInlineMentionTokens 解析行内 `$skill`、`/command`、`@subagent`、`#sess_x`。
func parseInlineMentionTokens(segment string) []MentionPart {
	runes := []rune(segment)
	parts := make([]MentionPart, 0, 2)
	textStart := 0
	for index := 0; index < len(runes); index++ {
		if index > 0 && !isSpaceRune(runes[index-1]) {
			continue
		}
		prefix := runes[index]
		if prefix != '$' && prefix != '/' && prefix != '@' && prefix != '#' {
			continue
		}
		cursor := index + 1
		if prefix == '#' {
			if cursor+5 > len(runes) || string(runes[cursor:cursor+5]) != "sess_" {
				continue
			}
			cursor += 5
		}
		suffixStart := cursor
		allowed := "._-"
		for cursor < len(runes) && isMentionTokenChar(runes[cursor], allowed) {
			cursor++
		}
		if cursor == suffixStart || (cursor < len(runes) && !isSpaceRune(runes[cursor])) {
			continue
		}
		if index > textStart {
			parts = append(parts, MentionPart{Type: "text", Text: string(runes[textStart:index])})
		}
		token := string(runes[index:cursor])
		switch prefix {
		case '$':
			parts = append(parts, MentionPart{Type: "skill", Label: token[1:]})
		case '/':
			parts = append(parts, MentionPart{Type: "command", Label: token[1:]})
		case '@':
			parts = append(parts, MentionPart{Type: "subagent", Label: token[1:]})
		case '#':
			parts = append(parts, MentionPart{Type: "session", Label: token[1:]})
		}
		textStart = cursor
		index = cursor - 1
	}
	if textStart < len(runes) {
		parts = append(parts, MentionPart{Type: "text", Text: string(runes[textStart:])})
	}
	return parts
}

// ParseMentionMarkdown 把发送文本还原为 mention 段；非法 destination 保持 display-only。
func ParseMentionMarkdown(content string) []MentionPart {
	parts := make([]MentionPart, 0, 4)
	cursor := 0
	for _, match := range linkMentionRE.FindAllStringSubmatchIndex(content, -1) {
		fullEnd := match[1]
		if match[0] > cursor {
			parts = append(parts, parseInlineMentionTokens(content[cursor:match[0]])...)
		}
		label := unescapeMarkdownText(content[match[2]:match[3]])
		destination := ""
		if match[4] >= 0 {
			destination = unescapeMarkdownText(content[match[4]:match[5]])
		} else if match[6] >= 0 {
			destination = unescapeMarkdownText(content[match[6]:match[7]])
		}
		parts = append(parts, classifyMentionLink(label, destination))
		cursor = fullEnd
	}
	if cursor < len(content) {
		parts = append(parts, parseInlineMentionTokens(content[cursor:])...)
	}
	return parts
}

func classifyMentionLink(label, destination string) MentionPart {
	part := MentionPart{Label: label, Destination: destination}
	switch {
	case sessionDestinationRE.MatchString(destination):
		part.Type = "session"
		part.Label = strings.TrimPrefix(label, "#")
	case strings.HasPrefix(destination, "plugin://"):
		part.Type = "plugin"
		part.Label = strings.TrimPrefix(label, "@")
		id := strings.TrimPrefix(destination, "plugin://")
		if ValidatePluginStableID(id) {
			part.PluginID = id
		}
	case strings.HasPrefix(destination, "mcp://"):
		part.Type = "mcp"
		part.Label = strings.TrimPrefix(label, "@")
		name := strings.TrimPrefix(destination, "mcp://")
		if IsValidMCPReferenceName(name) {
			part.ServerName = name
		}
	case strings.HasPrefix(label, "$"):
		part.Type = "skill"
		part.Label = label[1:]
	case isDirectoryDestination(destination):
		part.Type = "directory"
		part.Label = strings.TrimPrefix(label, "@")
	default:
		part.Type = "file"
		part.Label = strings.TrimPrefix(label, "@")
	}
	return part
}
