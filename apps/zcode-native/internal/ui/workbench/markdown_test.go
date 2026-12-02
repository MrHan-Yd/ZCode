package workbench

import (
	"strings"
	"testing"

	"zcode-native/internal/ui/theme"
)

func TestParseMarkdownBlocks(t *testing.T) {
	text := "# 标题\n\n段落 **粗体** 与 `code`\n\n- [x] 完成\n- [ ] 待办\n\n> 引用\n\n" +
		"| a | b |\n| --- | ---: |\n| 1 | 2 |\n\n" +
		"```go\nfmt.Println(\"x\")\n```\n\n$$E=mc^2$$\n\n" +
		"```mermaid\nA[开始] --> B{判断}\nB -->|是| C[结束]\n```\n\n<div>raw</div>"
	blocks := parseMarkdown(text)
	kinds := make([]mdBlockKind, 0, len(blocks))
	for _, block := range blocks {
		kinds = append(kinds, block.Kind)
	}
	want := []mdBlockKind{
		mdHeading, mdParagraph, mdList, mdQuote, mdTableBlock, mdCode, mdMath, mdMermaid, mdHTML,
	}
	if len(kinds) != len(want) {
		t.Fatalf("块数量 %d，期望 %d：%v", len(kinds), len(want), kinds)
	}
	for index := range want {
		if kinds[index] != want[index] {
			t.Fatalf("第 %d 块类型 %v，期望 %v", index, kinds[index], want[index])
		}
	}
	if blocks[2].Items[0].Task != 2 || blocks[2].Items[1].Task != 1 {
		t.Fatalf("任务列表状态未解析：%+v", blocks[2].Items)
	}
	if blocks[4].Table == nil || len(blocks[4].Table.Rows) != 1 {
		t.Fatal("表格行未解析")
	}
	if blocks[4].Table.Align[1] != mdAlignRight {
		t.Fatal("表格右对齐未解析")
	}
	if blocks[5].Language != "go" || len(blocks[5].Lines) != 1 {
		t.Fatalf("代码块未解析：%+v", blocks[5])
	}
	if len(blocks[7].Lines) != 2 {
		t.Fatal("mermaid 行未保留")
	}
}

func TestParseMarkdownStreamingIncompleteSyntax(t *testing.T) {
	blocks := parseMarkdown("说明\n\n```go\nfmt.Println(\"half")
	if len(blocks) != 2 || blocks[1].Kind != mdCode || !blocks[1].Incomplete {
		t.Fatalf("未闭合围栏应按流式代码块处理：%+v", blocks)
	}
	runs := parseMarkdownInline("前 **未闭合")
	if len(runs) == 0 || !strings.Contains(runs[0].Text, "**未闭合") {
		t.Fatalf("未闭合强调应按字面文本：%+v", runs)
	}
	blocks = parseMarkdown("| a | b |\n| --- | --- |\n| 1 |")
	if len(blocks) != 1 || blocks[0].Table == nil || len(blocks[0].Table.Rows) != 1 {
		t.Fatalf("流式表格应保留已解析行：%+v", blocks)
	}
}

func TestParseMarkdownInlineRuns(t *testing.T) {
	runs := parseMarkdownInline("**粗** *斜* ~~删~~ `x` [链接](https://example.com) " +
		"![图](javascript:alert(1)) $x^2$ <https://auto.example>")
	var bold, italic, strike, code, math, image bool
	var link string
	for _, run := range runs {
		bold = bold || run.Bold
		italic = italic || run.Italic
		strike = strike || run.Strike
		code = code || run.Code
		math = math || run.Math
		image = image || run.Image
		if run.Link != "" {
			link = run.Link
		}
	}
	if !bold || !italic || !strike || !code || !math || !image {
		t.Fatalf("行内标记缺失：%+v", runs)
	}
	if link != "https://auto.example" {
		t.Fatalf("后出现的自动链接应覆盖前值，实际 %q", link)
	}
}

func TestMarkdownPlainTextAndHighlights(t *testing.T) {
	plain := markdownPlainText("# 标题\n\n- [x] 完成\n\n```go\nx := 1\n```")
	for _, want := range []string{"标题", "完成", "x := 1"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("纯文本缺少 %q：%q", want, plain)
		}
	}
	if strings.Contains(plain, "```") || strings.Contains(plain, "# ") {
		t.Fatalf("纯文本不应保留标记：%q", plain)
	}
	pieces := splitFindHighlights("abcABC", "bc")
	if len(pieces) != 4 || !pieces[1].Highlight || pieces[1].Text != "bc" {
		t.Fatalf("查找高亮切分错误：%+v", pieces)
	}
}

func TestParseMermaidFlowchartEdges(t *testing.T) {
	edges, nodes := parseMermaidFlowchart([]string{
		"flowchart TD", "A[开始] --> B{判断}", "B -->|是| C[结束]", "classDef x fill:#fff",
	})
	if len(edges) != 2 {
		t.Fatalf("边数量 %d：%v", len(edges), edges)
	}
	if edges[0] != "开始 → 判断" || edges[1] != "判断 → 结束（是）" {
		t.Fatalf("边预览错误：%v", edges)
	}
	if len(nodes) != 3 {
		t.Fatalf("节点数量 %d：%v", len(nodes), nodes)
	}
}

func TestHighlightCodeKeepsText(t *testing.T) {
	spans := highlightCode("go", "func main() {\n\t// hi\n}", theme.ZaiLight())
	var text strings.Builder
	for _, span := range spans {
		text.WriteString(span.Text)
	}
	if text.String() != "func main() {\n\t// hi\n}\n" {
		t.Fatalf("高亮改变了代码文本：%q", text.String())
	}
}
