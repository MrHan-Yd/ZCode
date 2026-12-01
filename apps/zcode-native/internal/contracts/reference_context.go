package contracts

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// 本文件序列化 ND13 四类上下文引用尾块，对应
// packages/ui/src/v4/composer/composerPromptContexts.ts 与四个 lib/*Context*.ts。
// 序列化顺序：会话选区 → 代码评论 → Web 元素 → PPTX；解析严格逆序剥离。

const (
	codeCommentBlockTitle = "# Code comments:"
	webElementBlockTitle  = "# Web page elements:"
	pptxBlockTitle        = "# Presentation element comments:"
	pptxBlockDirective    = "Each item below is an independent comment on one presentation element. " +
		"Treat every non-empty `comment` as the user's instruction for that element, process all of " +
		"them, and never apply one item's comment to another reference."
	sessionSelectBlockTitle = "# userselect:"
)

var (
	codeCommentBlockRE   = regexp.MustCompile(`(?s)(?:^|\n\n)# Code comments:\s*\n\n(.*?)\s*$`)
	webElementBlockRE    = regexp.MustCompile(`(?s)(?:^|\n\n)# Web page elements:\s*\n\n(.*?)\s*$`)
	sessionSelectBlockRE = regexp.MustCompile(
		`(?s)(?:\n\n)?# userselect:\n` + "```userselect" + `\n(.*?)\n` + "```" + `\s*$`)
	legacySelectBlockRE = regexp.MustCompile(
		`(?s)(?:\n\n)?# Conversation selections:\n` + "```zcode-conversation-selections" +
			`\n(.*?)\n` + "```" + `\s*$`)
	codeCommentHeadingRE = regexp.MustCompile(`(?m)^## Comment(?:\s+\d+)?\s*$`)
	webElementHeadingRE  = regexp.MustCompile(`(?m)^## Element(?:\s+\d+)?\s*$`)
	linesFieldRE         = regexp.MustCompile(`^(\d+)(?:\s*-\s*L?(\d+))?$`)
)

func appendPromptBlock(text, block string) string {
	if block == "" {
		return strings.TrimSpace(text)
	}
	content := strings.TrimRightFunc(text, unicode.IsSpace)
	return strings.TrimSpace(content + func() string {
		if content == "" {
			return ""
		}
		return "\n\n"
	}() + block)
}

// BuildPromptWithContextReferences 按原版顺序追加四类上下文尾块。
func BuildPromptWithContextReferences(text string, references []DraftReference) string {
	selections, comments, web, pptx := splitContextReferences(references)
	result := appendPromptBlock(text, buildSessionSelectionBlock(selections))
	result = appendPromptBlock(result, buildCodeCommentBlock(comments))
	result = appendPromptBlock(result, buildWebElementBlock(web))
	return appendPromptBlock(result, buildPptxBlock(pptx))
}

func splitContextReferences(references []DraftReference) (selections, comments, web, pptx []DraftReference) {
	for _, reference := range references {
		if !IsContextReferenceKind(reference.Kind) || reference.Context == nil || reference.Validate() != nil {
			continue
		}
		switch reference.Kind {
		case ReferenceKindSessionSelection:
			selections = append(selections, reference)
		case ReferenceKindCodeComment:
			comments = append(comments, reference)
		case ReferenceKindWebElement:
			web = append(web, reference)
		case ReferenceKindPptxElement:
			pptx = append(pptx, reference)
		}
	}
	return selections, comments, web, pptx
}

func buildCodeCommentBlock(references []DraftReference) string {
	if len(references) == 0 {
		return ""
	}
	items := make([]string, 0, len(references))
	for index, reference := range references {
		context := reference.Context
		lines := fmt.Sprint(context.StartLine)
		if context.EndLine != context.StartLine {
			lines = fmt.Sprintf("%d-%d", context.StartLine, context.EndLine)
		}
		items = append(items, fmt.Sprintf(
			"## Comment %d\nFile: %s\nSide: R\nLines: %s\nSelected text:\n```\n%s\n```\nComment:\n%s\n",
			index+1, context.SourcePath, lines, strings.TrimSpace(context.SelectedText),
			strings.TrimSpace(context.Comment)))
	}
	return codeCommentBlockTitle + "\n\n" + strings.Join(items, "\n")
}

func buildWebElementBlock(references []DraftReference) string {
	if len(references) == 0 {
		return ""
	}
	items := make([]string, 0, len(references))
	for index, reference := range references {
		context := reference.Context
		title := context.PageTitle
		if strings.TrimSpace(title) == "" {
			title = "(untitled)"
		}
		lines := []string{
			fmt.Sprintf("## Element %d", index+1),
			"URL: " + context.PageURL,
			"Title: " + title,
			"Tag: " + strings.ToLower(context.TagName),
		}
		appendOptionalLine(&lines, "Role", context.Role)
		appendOptionalLine(&lines, "Accessible name", context.AccessibleName)
		appendOptionalLine(&lines, "Selector", context.Selector)
		if text := strings.TrimSpace(context.Text); text != "" {
			lines = append(lines, "", "Text:", "```", text, "```")
		}
		items = append(items, strings.Join(lines, "\n"))
	}
	return webElementBlockTitle + "\n\n" + strings.Join(items, "\n\n")
}

func appendOptionalLine(lines *[]string, label, value string) {
	if normalized := strings.TrimSpace(value); normalized != "" {
		*lines = append(*lines, label+": "+normalized)
	}
}

type persistedPptxReference struct {
	ID                string `json:"id"`
	WorkspacePath     string `json:"workspacePath,omitempty"`
	WorkspaceIdentity string `json:"workspaceIdentity,omitempty"`
	RemoteSessionID   string `json:"remoteSessionId,omitempty"`
	SourcePath        string `json:"sourcePath"`
	SourceTitle       string `json:"sourceTitle,omitempty"`
	SlideIndex        int    `json:"slideIndex"`
	ElementID         string `json:"elementId"`
	SelectedText      string `json:"selectedText,omitempty"`
	Comment           string `json:"comment,omitempty"`
	CapturedAt        int64  `json:"capturedAt,omitempty"`
}

func buildPptxBlock(references []DraftReference) string {
	if len(references) == 0 {
		return ""
	}
	payload := make([]persistedPptxReference, 0, len(references))
	for _, reference := range references {
		context := reference.Context
		payload = append(payload, persistedPptxReference{
			ID: reference.ID, WorkspacePath: reference.Metadata.WorkspacePath,
			WorkspaceIdentity: reference.Metadata.WorkspaceIdentity,
			RemoteSessionID:   reference.Metadata.RemoteSessionID,
			SourcePath:        context.SourcePath, SourceTitle: reference.Label,
			SlideIndex: context.SlideIndex, ElementID: context.ElementID,
			SelectedText: context.SelectedText, Comment: context.Comment,
			CapturedAt: reference.CapturedAt,
		})
	}
	body, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return ""
	}
	return pptxBlockTitle + "\n\n" + pptxBlockDirective + "\n\n```json\n" + string(body) + "\n```"
}

type persistedSessionSelection struct {
	Text string `json:"text"`
	Path string `json:"path,omitempty"`
}

func buildSessionSelectionBlock(references []DraftReference) string {
	if len(references) == 0 {
		return ""
	}
	payload := make([]persistedSessionSelection, 0, len(references))
	total := 0
	for _, reference := range references {
		text := strings.TrimSpace(reference.Context.Text)
		if text == "" || len(payload) >= 8 {
			continue
		}
		if total+len(text) > MaxSessionSelectionTotal {
			break
		}
		total += len(text)
		payload = append(payload, persistedSessionSelection{Text: text, Path: reference.Context.Path})
	}
	if len(payload) == 0 {
		return ""
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return sessionSelectBlockTitle + "\n```userselect\n" + string(body) + "\n```"
}
