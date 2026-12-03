package contracts

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// ParseContextReferenceBlocks 从发送文本剥离并解析四类尾块；解析顺序与序列化相反。
func ParseContextReferenceBlocks(content string, scope ReferenceScope) (string, []DraftReference) {
	references := make([]DraftReference, 0, 4)
	visible := content
	visible, pptx := parsePptxBlock(visible)
	references = append(references, pptx...)
	visible, web := parseWebElementBlock(visible, scope)
	references = append(references, web...)
	visible, comments := parseCodeCommentBlock(visible, scope)
	references = append(references, comments...)
	visible, selections := parseSessionSelectionBlock(visible, scope)
	references = append(references, selections...)
	return visible, references
}

func stripBlock(content string, match []int) string {
	if match == nil || match[0] < 0 {
		return content
	}
	return strings.TrimRightFunc(content[:match[0]], func(r rune) bool {
		return r == ' ' || r == '\n' || r == '\t' || r == '\r'
	})
}

func splitHeadingItems(block string, heading *regexp.Regexp) []string {
	locs := heading.FindAllStringIndex(block, -1)
	items := make([]string, 0, len(locs))
	for index, loc := range locs {
		end := len(block)
		if index+1 < len(locs) {
			end = locs[index+1][0]
		}
		if item := strings.TrimSpace(block[loc[1]:end]); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func fieldLine(item, label string) string {
	prefix := label + ":"
	for _, line := range strings.Split(item, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return ""
}

func fencedSection(item, label string) string {
	marker := label + ":\n```"
	start := strings.Index(item, marker)
	if start < 0 {
		return ""
	}
	start += len(marker)
	if newline := strings.IndexByte(item[start:], '\n'); newline >= 0 {
		start += newline + 1
	}
	end := strings.Index(item[start:], "\n```")
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(item[start : start+end])
}

func parsedCodeComment(item string, index int, scope ReferenceScope) (DraftReference, bool) {
	path := fieldLine(item, "File")
	rangeText := strings.TrimPrefix(fieldLine(item, "Lines"), "L")
	match := linesFieldRE.FindStringSubmatch(rangeText)
	selected := fencedSection(item, "Selected text")
	commentIndex := strings.Index(item, "Comment:")
	if path == "" || match == nil || selected == "" || commentIndex < 0 {
		return DraftReference{}, false
	}
	startLine, endLine := parseLineRange(match)
	comment := strings.TrimSpace(item[commentIndex+len("Comment:"):])
	reference := DraftReference{
		ID:          fmt.Sprintf("parsed-code-comment-%d-%d-%d", index+1, startLine, endLine),
		Kind:        ReferenceKindCodeComment,
		Label:       fmt.Sprintf("%s:%d", path, startLine),
		Destination: path,
		Metadata: ReferenceMetadata{
			WorkspacePath: scope.WorkspacePath, WorkspaceIdentity: scope.WorkspaceIdentity,
			RemoteSessionID: scope.RemoteSessionID, Source: "code-comment",
		},
		Context: &ReferenceContext{
			SourcePath: path, StartLine: startLine, EndLine: endLine,
			SelectedText: selected, Comment: comment,
		},
	}
	return reference, reference.Validate() == nil
}

func parseLineRange(match []string) (int, int) {
	start := 0
	fmt.Sscan(match[1], &start)
	end := start
	if len(match) > 2 && match[2] != "" {
		fmt.Sscan(match[2], &end)
	}
	return start, end
}

func parseCodeCommentBlock(content string, scope ReferenceScope) (string, []DraftReference) {
	match := codeCommentBlockRE.FindStringSubmatchIndex(content)
	if match == nil || match[2] < 0 {
		return content, nil
	}
	block := content[match[2]:match[3]]
	references := make([]DraftReference, 0, 2)
	for index, item := range splitHeadingItems(block, codeCommentHeadingRE) {
		if reference, ok := parsedCodeComment(item, index, scope); ok {
			references = append(references, reference)
		}
	}
	if len(references) == 0 {
		return content, nil
	}
	return stripBlock(content, match), references
}

func parsedWebElement(item string, index int, scope ReferenceScope) (DraftReference, bool) {
	url := fieldLine(item, "URL")
	tag := fieldLine(item, "Tag")
	if url == "" || tag == "" {
		return DraftReference{}, false
	}
	title := fieldLine(item, "Title")
	if title == "(untitled)" {
		title = ""
	}
	reference := DraftReference{
		ID:          fmt.Sprintf("parsed-web-element-%d-%s", index+1, tag),
		Kind:        ReferenceKindWebElement,
		Label:       strings.ToLower(tag) + " · " + firstNonEmpty(title, url),
		Destination: url,
		Metadata: ReferenceMetadata{
			WorkspacePath: scope.WorkspacePath, WorkspaceIdentity: scope.WorkspaceIdentity,
			RemoteSessionID: scope.RemoteSessionID, Source: "web-element",
		},
		Context: &ReferenceContext{
			PageURL: url, PageTitle: title, TagName: strings.ToLower(tag),
			Role: fieldLine(item, "Role"), AccessibleName: fieldLine(item, "Accessible name"),
			Selector: fieldLine(item, "Selector"), Text: fencedSection(item, "Text"),
		},
	}
	return reference, reference.Validate() == nil
}

func parseWebElementBlock(content string, scope ReferenceScope) (string, []DraftReference) {
	match := webElementBlockRE.FindStringSubmatchIndex(content)
	if match == nil || match[2] < 0 {
		return content, nil
	}
	block := content[match[2]:match[3]]
	references := make([]DraftReference, 0, 2)
	for index, item := range splitHeadingItems(block, webElementHeadingRE) {
		if reference, ok := parsedWebElement(item, index, scope); ok {
			references = append(references, reference)
		}
	}
	if len(references) == 0 {
		return content, nil
	}
	return stripBlock(content, match), references
}

func parsePptxBlock(content string) (string, []DraftReference) {
	pattern := regexp.MustCompile(`(?s)(?:^|\n\n)` + regexp.QuoteMeta(pptxBlockTitle) +
		`\s*\n\n` + regexp.QuoteMeta(pptxBlockDirective) + `\s*\n\n` + "```json" + `\n(.*?)\n` + "```" + `\s*$`)
	match := pattern.FindStringSubmatchIndex(content)
	if match == nil || match[2] < 0 {
		return content, nil
	}
	var payload []persistedPptxReference
	if err := json.Unmarshal([]byte(content[match[2]:match[3]]), &payload); err != nil || len(payload) == 0 {
		return content, nil
	}
	references := make([]DraftReference, 0, len(payload))
	for _, item := range payload {
		reference := DraftReference{
			ID: item.ID, Kind: ReferenceKindPptxElement,
			Label:       firstNonEmpty(item.SourceTitle, item.SourcePath),
			Destination: item.SourcePath,
			Metadata: ReferenceMetadata{
				WorkspacePath: item.WorkspacePath, WorkspaceIdentity: item.WorkspaceIdentity,
				RemoteSessionID: item.RemoteSessionID, Source: "pptx-element",
			},
			Context: &ReferenceContext{
				SourcePath: item.SourcePath, SlideIndex: item.SlideIndex, SlidePart: item.SlidePart,
				ElementID: item.NodeID, NodeName: item.NodeName, NodeType: item.NodeType,
				NodePath: item.NodePath, Text: item.Text,
				BoundsX: item.Bounds.X, BoundsY: item.Bounds.Y,
				BoundsWidth: item.Bounds.Width, BoundsHeight: item.Bounds.Height,
				ZIndex: item.ZIndex, RowIndex: item.RowIndex, CellIndex: item.CellIndex,
				SourceFingerprint: item.SourceFingerprint, TextFingerprint: item.TextFingerprint,
				SelectedText: item.SelectedText, Comment: item.Comment,
			},
			CapturedAt: item.CapturedAt,
		}
		if reference.Validate() != nil {
			return content, nil
		}
		references = append(references, reference)
	}
	return stripBlock(content, match), references
}

func parseSessionSelectionBlock(content string, scope ReferenceScope) (string, []DraftReference) {
	match := sessionSelectBlockRE.FindStringSubmatchIndex(content)
	if match == nil {
		match = legacySelectBlockRE.FindStringSubmatchIndex(content)
	}
	if match == nil || match[2] < 0 {
		return content, nil
	}
	var payload []persistedSessionSelection
	if err := json.Unmarshal([]byte(content[match[2]:match[3]]), &payload); err != nil || len(payload) == 0 {
		return content, nil
	}
	references := make([]DraftReference, 0, len(payload))
	total := 0
	for index, item := range payload {
		text := strings.TrimSpace(item.Text)
		if text == "" || index >= 8 || total+len(text) > MaxSessionSelectionTotal {
			continue
		}
		total += len(text)
		destination := item.Path
		if destination == "" {
			destination = firstNonEmpty(scope.RemoteSessionID, "local")
		}
		reference := DraftReference{
			ID:          fmt.Sprintf("parsed-selection-%d", index+1),
			Kind:        ReferenceKindSessionSelection,
			Label:       truncateLabel(text, 40),
			Destination: destination,
			Metadata: ReferenceMetadata{
				WorkspacePath: scope.WorkspacePath, WorkspaceIdentity: scope.WorkspaceIdentity,
				RemoteSessionID: scope.RemoteSessionID, Source: "conversation",
			},
			Context: &ReferenceContext{
				SessionID: scope.RemoteSessionID, Path: item.Path, Text: text,
			},
		}
		if reference.Validate() == nil {
			references = append(references, reference)
		}
	}
	if len(references) == 0 {
		return content, nil
	}
	return stripBlock(content, match), references
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func truncateLabel(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
