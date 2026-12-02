package workbench

import "strings"

type markdownListMarker struct {
	Level   int
	Ordered bool
	Index   int
	Content string
}

// parseMarkdownListMarker 解析顶层/缩进列表项；4 空格或 1 tab 为一级缩进。
func parseMarkdownListMarker(line string) *markdownListMarker {
	indent := 0
	for indent < len(line) && (line[indent] == ' ' || line[indent] == '\t') {
		if line[indent] == '\t' {
			indent += 4
		} else {
			indent++
		}
	}
	if indent >= len(line) {
		return nil
	}
	rest := line[indent:]
	level := indent / 2
	if level > 6 {
		level = 6
	}
	for _, bullet := range []string{"- ", "* ", "+ "} {
		if strings.HasPrefix(rest, bullet) {
			return &markdownListMarker{Level: level, Content: strings.TrimSpace(rest[len(bullet):])}
		}
	}
	digits := 0
	for digits < len(rest) && rest[digits] >= '0' && rest[digits] <= '9' {
		digits++
	}
	if digits > 0 && digits < len(rest) && (rest[digits] == '.' || rest[digits] == ')') &&
		digits+1 < len(rest) && (rest[digits+1] == ' ' || rest[digits+1] == '\t') {
		value := 0
		for index := 0; index < digits; index++ {
			value = value*10 + int(rest[index]-'0')
		}
		return &markdownListMarker{
			Level: level, Ordered: true, Index: value,
			Content: strings.TrimSpace(rest[digits+2:]),
		}
	}
	return nil
}

func parseMarkdownList(lines []string, index int) (mdBlock, int) {
	block := mdBlock{Kind: mdList}
	start := index
	for index < len(lines) {
		line := lines[index]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			// 空行只在前方仍有列表时保留为项间分隔；连续空行结束列表。
			if index+1 < len(lines) && parseMarkdownListMarker(lines[index+1]) != nil {
				index++
				continue
			}
			break
		}
		marker := parseMarkdownListMarker(line)
		if marker == nil {
			// 缩进续行并入最后一个列表项。
			if len(block.Items) > 0 && (strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t")) {
				last := &block.Items[len(block.Items)-1]
				last.Text = strings.TrimSpace(last.Text + "\n" + trimmed)
				index++
				continue
			}
			break
		}
		item := mdListItem{Level: marker.Level, Ordered: marker.Ordered, Index: marker.Index}
		content := marker.Content
		lower := strings.ToLower(content)
		if strings.HasPrefix(lower, "[ ] ") {
			item.Task, content = 1, content[4:]
		} else if strings.HasPrefix(lower, "[x] ") {
			item.Task, content = 2, content[4:]
		}
		item.Text = strings.TrimSpace(content)
		block.Ordered = block.Ordered || marker.Ordered
		block.Items = append(block.Items, item)
		index++
	}
	if block.Ordered && len(block.Items) > 0 {
		block.Start = block.Items[0].Index
		if block.Start == 0 {
			block.Start = 1
		}
	}
	if start == index {
		return mdBlock{Kind: mdParagraph, Text: strings.TrimSpace(lines[start])}, start + 1
	}
	return block, index
}

func parseMarkdownTable(lines []string, index int) (*mdTable, int, bool) {
	if index+1 >= len(lines) || !strings.Contains(lines[index], "|") {
		return nil, index, false
	}
	header := splitMarkdownTableRow(lines[index])
	aligns, ok := parseMarkdownTableDelimiter(lines[index+1])
	if !ok || len(header) != len(aligns) {
		return nil, index, false
	}
	table := &mdTable{Header: header, Align: aligns}
	index += 2
	for index < len(lines) {
		trimmed := strings.TrimSpace(lines[index])
		if trimmed == "" || !strings.Contains(trimmed, "|") {
			break
		}
		row := splitMarkdownTableRow(trimmed)
		for len(row) < len(header) {
			row = append(row, "")
		}
		if len(row) > len(header) {
			row = row[:len(header)]
		}
		table.Rows = append(table.Rows, row)
		index++
	}
	return table, index, true
}

func splitMarkdownTableRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	parts := strings.Split(line, "|")
	cells := make([]string, 0, len(parts))
	for _, part := range parts {
		cells = append(cells, strings.TrimSpace(part))
	}
	return cells
}

func parseMarkdownTableDelimiter(line string) ([]mdAlign, bool) {
	cells := splitMarkdownTableRow(line)
	if len(cells) == 0 {
		return nil, false
	}
	aligns := make([]mdAlign, 0, len(cells))
	for _, cell := range cells {
		if len(cell) < 1 {
			return nil, false
		}
		left := strings.HasPrefix(cell, ":")
		right := strings.HasSuffix(cell, ":")
		body := strings.TrimSuffix(strings.TrimPrefix(cell, ":"), ":")
		if body == "" {
			return nil, false
		}
		for index := 0; index < len(body); index++ {
			if body[index] != '-' {
				return nil, false
			}
		}
		switch {
		case left && right:
			aligns = append(aligns, mdAlignCenter)
		case right:
			aligns = append(aligns, mdAlignRight)
		case left:
			aligns = append(aligns, mdAlignLeft)
		default:
			aligns = append(aligns, mdAlignNone)
		}
	}
	return aligns, true
}

// looksLikeHTMLBlock 只识别块级 HTML 起始标签；行内标签仍按普通文本解析。
func looksLikeHTMLBlock(trimmed string) bool {
	if !strings.HasPrefix(trimmed, "<") || len(trimmed) < 3 {
		return false
	}
	rest := trimmed[1:]
	if strings.HasPrefix(rest, "!") || strings.HasPrefix(rest, "?") {
		return false
	}
	index := 0
	for index < len(rest) && (isASCIILetter(rest[index]) || rest[index] == '/') {
		index++
	}
	if index == 0 {
		return false
	}
	for _, block := range []string{
		"div", "p", "table", "thead", "tbody", "tr", "td", "th", "ul", "ol", "li",
		"h1", "h2", "h3", "h4", "h5", "h6", "pre", "code", "blockquote", "section",
		"article", "header", "footer", "nav", "aside", "main", "details", "summary",
	} {
		name := strings.TrimPrefix(rest[:index], "/")
		if strings.EqualFold(name, block) {
			return true
		}
	}
	return false
}

func parseMarkdownHTMLBlock(lines []string, index int) (mdBlock, int) {
	content := make([]string, 0, 4)
	for index < len(lines) {
		line := lines[index]
		if len(content) > 0 && strings.TrimSpace(line) == "" {
			break
		}
		content = append(content, line)
		index++
	}
	return mdBlock{Kind: mdHTML, Lines: content}, index
}

func isASCIILetter(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
}
