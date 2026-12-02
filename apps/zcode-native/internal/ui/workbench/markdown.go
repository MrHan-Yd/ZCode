package workbench

import "strings"

// ND17 Markdown 块解析：只覆盖消息正文实际使用的 GFM 子集。
//
// 解析必须容忍流式未闭合语法：未闭合围栏按“到结尾的代码块”，
// 未闭合强调/链接/图片按字面文本，未完成的表格只渲染已解析行。
// 解析不访问 Host，也不修改权威内容。

type mdBlockKind int

const (
	mdParagraph mdBlockKind = iota
	mdHeading
	mdCode
	mdQuote
	mdList
	mdTableBlock
	mdRule
	mdMath
	mdHTML
	mdMermaid
)

type mdBlock struct {
	Kind       mdBlockKind
	Level      int
	Text       string
	Lines      []string
	Language   string
	Ordered    bool
	Start      int
	Items      []mdListItem
	Table      *mdTable
	Blocks     []mdBlock
	Incomplete bool
}

type mdListItem struct {
	Level   int
	Ordered bool
	Index   int
	Task    int // 0 非任务，1 未完成，2 已完成
	Text    string
}

type mdTable struct {
	Header []string
	Align  []mdAlign
	Rows   [][]string
}

type mdAlign int

const (
	mdAlignNone mdAlign = iota
	mdAlignLeft
	mdAlignCenter
	mdAlignRight
)

// parseMarkdown 把正文拆成块。空文本返回 nil。
func parseMarkdown(text string) []mdBlock {
	lines := splitMarkdownLines(text)
	blocks := make([]mdBlock, 0, len(lines)/2+1)
	for index := 0; index < len(lines); {
		line := lines[index]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			index++
			continue
		}
		if fence, language, ok := markdownFence(trimmed); ok {
			block, next := parseMarkdownFence(lines, index, fence, language)
			blocks = append(blocks, block)
			index = next
			continue
		}
		if level, heading := markdownHeading(trimmed); level > 0 {
			blocks = append(blocks, mdBlock{Kind: mdHeading, Level: level, Text: heading})
			index++
			continue
		}
		if trimmed == "$$" || strings.HasPrefix(trimmed, "$$") {
			block, next := parseMarkdownMath(lines, index)
			blocks = append(blocks, block)
			index = next
			continue
		}
		if isMarkdownRule(trimmed) {
			blocks = append(blocks, mdBlock{Kind: mdRule})
			index++
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			block, next := parseMarkdownQuote(lines, index)
			blocks = append(blocks, block)
			index = next
			continue
		}
		if table, next, ok := parseMarkdownTable(lines, index); ok {
			blocks = append(blocks, mdBlock{Kind: mdTableBlock, Table: table})
			index = next
			continue
		}
		if parseMarkdownListMarker(line) != nil {
			block, next := parseMarkdownList(lines, index)
			blocks = append(blocks, block)
			index = next
			continue
		}
		if looksLikeHTMLBlock(trimmed) {
			block, next := parseMarkdownHTMLBlock(lines, index)
			blocks = append(blocks, block)
			index = next
			continue
		}
		block, next := parseMarkdownParagraph(lines, index)
		blocks = append(blocks, block)
		index = next
	}
	return blocks
}

func splitMarkdownLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Split(text, "\n")
}

func markdownFence(trimmed string) (fence, language string, ok bool) {
	for _, candidate := range []string{"```", "~~~"} {
		if strings.HasPrefix(trimmed, candidate) {
			return candidate, strings.TrimSpace(trimmed[len(candidate):]), true
		}
	}
	return "", "", false
}

func parseMarkdownFence(lines []string, index int, fence, language string) (mdBlock, int) {
	kind := mdCode
	name := ""
	if fields := strings.Fields(language); len(fields) > 0 {
		name = strings.ToLower(fields[0])
	}
	if name == "mermaid" {
		kind = mdMermaid
	}
	block := mdBlock{Kind: kind, Language: language}
	start := index + 1
	for index = start; index < len(lines); index++ {
		if strings.TrimSpace(lines[index]) == fence {
			block.Lines = append([]string(nil), lines[start:index]...)
			return block, index + 1
		}
	}
	// 流式未闭合：剩余行仍按代码块显示，并标记 incomplete。
	block.Incomplete = true
	block.Lines = append([]string(nil), lines[start:]...)
	return block, len(lines)
}

func markdownHeading(trimmed string) (int, string) {
	level := 0
	for level < len(trimmed) && trimmed[level] == '#' {
		level++
	}
	if level == 0 || level > 6 {
		return 0, ""
	}
	if level < len(trimmed) && trimmed[level] != ' ' && trimmed[level] != '\t' {
		return 0, ""
	}
	return level, strings.TrimSpace(trimmed[level:])
}

func parseMarkdownMath(lines []string, index int) (mdBlock, int) {
	trimmed := strings.TrimSpace(lines[index])
	block := mdBlock{Kind: mdMath}
	rest := strings.TrimPrefix(trimmed, "$$")
	if strings.HasSuffix(rest, "$$") && rest != trimmed {
		content := strings.TrimSpace(strings.TrimSuffix(rest, "$$"))
		block.Lines = splitMarkdownLines(content)
		return block, index + 1
	}
	if strings.TrimSpace(rest) != "" {
		block.Lines = append(block.Lines, rest)
	}
	for index = index + 1; index < len(lines); index++ {
		line := lines[index]
		if strings.TrimSpace(line) == "$$" {
			return block, index + 1
		}
		if strings.HasSuffix(strings.TrimSpace(line), "$$") {
			block.Lines = append(block.Lines, strings.TrimSuffix(line, "$$"))
			return block, index + 1
		}
		block.Lines = append(block.Lines, line)
	}
	block.Incomplete = true
	return block, len(lines)
}

func isMarkdownRule(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	for _, char := range []byte{'-', '*', '_'} {
		count := 0
		valid := true
		for index := 0; index < len(trimmed); index++ {
			switch trimmed[index] {
			case char:
				count++
			case ' ', '\t':
			default:
				valid = false
			}
		}
		if valid && count >= 3 {
			return true
		}
	}
	return false
}

func parseMarkdownQuote(lines []string, index int) (mdBlock, int) {
	content := make([]string, 0, 4)
	for index < len(lines) {
		trimmed := strings.TrimSpace(lines[index])
		if trimmed == "" {
			content = append(content, "")
			index++
			continue
		}
		if !strings.HasPrefix(trimmed, ">") {
			break
		}
		line := strings.TrimPrefix(trimmed, ">")
		content = append(content, strings.TrimPrefix(line, " "))
		index++
	}
	return mdBlock{Kind: mdQuote, Blocks: parseMarkdown(strings.Join(content, "\n"))}, index
}

func parseMarkdownParagraph(lines []string, index int) (mdBlock, int) {
	content := make([]string, 0, 4)
	for index < len(lines) {
		line := lines[index]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			break
		}
		if len(content) > 0 && startsMarkdownBlock(line) {
			break
		}
		content = append(content, strings.TrimSpace(line))
		index++
	}
	return mdBlock{Kind: mdParagraph, Text: strings.Join(content, "\n")}, index
}

// startsMarkdownBlock 判断一行是否开启新块，用于段落中断。
func startsMarkdownBlock(line string) bool {
	trimmed := strings.TrimSpace(line)
	if _, _, ok := markdownFence(trimmed); ok {
		return true
	}
	if level, _ := markdownHeading(trimmed); level > 0 {
		return true
	}
	if trimmed == "$$" || strings.HasPrefix(trimmed, "$$") ||
		isMarkdownRule(trimmed) || strings.HasPrefix(trimmed, ">") {
		return true
	}
	return parseMarkdownListMarker(line) != nil || looksLikeHTMLBlock(trimmed)
}
