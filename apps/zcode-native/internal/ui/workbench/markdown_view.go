package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND17 Markdown 渲染：块级布局 + 行内 RichText。
//
// 渲染只读已解析块，不访问 Host；代码复制写系统剪贴板，
// 图片/HTML/Mermaid 默认受控（源码或结构预览），不执行外部内容。

type markdownOptions struct {
	Size  float64
	Color tokens.ColorRole
	Bold  bool
	Find  string
}

func (v *View) markdownBlocks(c *ui.Context, palette theme.Palette, blocks []mdBlock, opts markdownOptions) {
	if opts.Size == 0 {
		opts.Size = tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize)
	}
	if opts.Color == "" {
		opts.Color = tokens.ColorForeground
	}
	for _, block := range blocks {
		switch block.Kind {
		case mdParagraph:
			if text := strings.TrimSpace(block.Text); text != "" {
				v.markdownInline(c, palette, text, opts)
			}
		case mdHeading:
			levelSize := tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize)
			switch block.Level {
			case 1:
				levelSize = tokens.UIFontSize(tokens.UIFontXL, tokens.DefaultUIFontSize)
			case 2:
				levelSize = tokens.UIFontSize(tokens.UIFontLG, tokens.DefaultUIFontSize)
			case 3:
				levelSize = tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize)
			default:
				levelSize = tokens.UIFontSize(tokens.UIFontCaption, tokens.DefaultUIFontSize)
			}
			heading := opts
			heading.Size = levelSize
			heading.Bold = true
			v.markdownInline(c, palette, block.Text, heading)
		case mdCode:
			v.markdownCodeBlock(c, palette, block)
		case mdQuote:
			v.markdownQuote(c, palette, block, opts)
		case mdList:
			v.markdownList(c, palette, block, opts)
		case mdTableBlock:
			v.markdownTable(c, palette, block, opts)
		case mdRule:
			ui.Divider(c)
		case mdMath:
			v.markdownMathBlock(c, palette, block)
		case mdHTML:
			v.markdownHTMLBlock(c, palette, block)
		case mdMermaid:
			v.markdownMermaidBlock(c, palette, block)
		}
	}
}

func (v *View) markdownInline(c *ui.Context, palette theme.Palette, text string, opts markdownOptions) {
	runs := parseMarkdownInline(text)
	if len(runs) == 0 {
		return
	}
	rich := ui.RichText(c).
		FontSize(float32(opts.Size)).
		LineHeight(1.5).
		TextColor(palette.MustColor(opts.Color))
	if opts.Bold {
		rich.Bold()
	}
	rich.Children(func() {
		for _, run := range runs {
			v.markdownRun(c, palette, run, opts)
		}
	})
}

func (v *View) markdownRun(c *ui.Context, palette theme.Palette, run mdRun, opts markdownOptions) {
	if run.Image {
		label := "图片"
		if strings.TrimSpace(run.Alt) != "" {
			label += " · " + run.Alt
		}
		if ui.SafeToOpen(run.Link) {
			ui.Link(c, label, run.Link)
			return
		}
		ui.Text(c, label+"（不加载外部图片）").
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		return
	}
	if run.Link != "" {
		switch classifyMarkdownLink(run.Link) {
		case linkWeb:
			ui.Link(c, run.Text, run.Link)
		case linkFile:
			ui.Text(c, "📄 "+run.Text).Underline().
				TextColor(palette.MustColor(tokens.ColorAccent)).
				Tooltip("文件链接（打开随 ND21）")
		case linkAnchor:
			ui.Text(c, run.Text).Underline().
				TextColor(palette.MustColor(tokens.ColorForegroundSubtle)).
				Tooltip("文档内锚点")
		default:
			ui.Text(c, run.Text+"（不安全的链接已禁用）").
				TextColor(palette.MustColor(tokens.ColorWarning))
		}
		return
	}
	if run.Code {
		ui.RichText(c, ui.Span{
			Text: run.Text, Background: palette.MustColor(tokens.ColorSurface),
			Radius: 4, PaddingX: 3, Size: float32(opts.Size),
		})
		return
	}
	if run.Math {
		ui.Text(c, run.Text).
			Italic().TextColor(palette.MustColor(tokens.ColorAccent))
		return
	}
	for _, piece := range splitFindHighlights(run.Text, opts.Find) {
		element := ui.Text(c, piece.Text)
		if run.Bold || opts.Bold {
			element.Bold()
		}
		if run.Italic {
			element.Italic()
		}
		if run.Strike {
			element.Strikethrough()
		}
		if piece.Highlight {
			element.Background(palette.MustColor(tokens.ColorFindHighlight))
		}
		element.TextColor(palette.MustColor(opts.Color))
	}
}

type markdownLinkKind int

const (
	linkUnsafe markdownLinkKind = iota
	linkWeb
	linkFile
	linkAnchor
)

// classifyMarkdownLink 只把 http/https/mailto 交给系统；普通路径视为文件链接，
// 其余带 scheme 的链接（javascript:/data:/file: 等）一律禁用。
func classifyMarkdownLink(url string) markdownLinkKind {
	url = strings.TrimSpace(url)
	if url == "" {
		return linkUnsafe
	}
	if ui.SafeToOpen(url) {
		return linkWeb
	}
	if strings.HasPrefix(url, "#") {
		return linkAnchor
	}
	if colon := strings.IndexByte(url, ':'); colon > 0 && !strings.ContainsAny(url[:colon], "/\\") {
		return linkUnsafe
	}
	return linkFile
}

type findHighlightPiece struct {
	Text      string
	Highlight bool
}

// findHighlightedText 渲染纯文本并高亮任务内查找命中；用于工具输入/输出等非 Markdown 文本。
func (v *View) findHighlightedText(c *ui.Context, palette theme.Palette, text string, size float32, color tokens.ColorRole) {
	if text == "" {
		return
	}
	rich := ui.RichText(c).FontSize(size).TextColor(palette.MustColor(color))
	rich.Children(func() {
		for _, piece := range splitFindHighlights(text, v.state.conversation.findQuery) {
			element := ui.Text(c, piece.Text)
			if piece.Highlight {
				element.Background(palette.MustColor(tokens.ColorFindHighlight))
			}
			element.TextColor(palette.MustColor(color))
		}
	})
}

func splitFindHighlights(text, query string) []findHighlightPiece {
	if strings.TrimSpace(query) == "" || text == "" {
		return []findHighlightPiece{{Text: text}}
	}
	lowerText := strings.ToLower(text)
	lowerQuery := strings.ToLower(query)
	pieces := make([]findHighlightPiece, 0, 4)
	start := 0
	for {
		index := strings.Index(lowerText[start:], lowerQuery)
		if index < 0 {
			break
		}
		index += start
		if index > start {
			pieces = append(pieces, findHighlightPiece{Text: text[start:index]})
		}
		pieces = append(pieces, findHighlightPiece{
			Text: text[index : index+len(query)], Highlight: true,
		})
		start = index + len(query)
	}
	if start < len(text) {
		pieces = append(pieces, findHighlightPiece{Text: text[start:]})
	}
	if len(pieces) == 0 {
		return []findHighlightPiece{{Text: text}}
	}
	return pieces
}

func (v *View) markdownCodeBlock(c *ui.Context, palette theme.Palette, block mdBlock) {
	code := strings.Join(block.Lines, "\n")
	ui.Column(c).FillWidth().
		Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space3)).
		Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorSurface)).
		Children(func() {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				label := strings.TrimSpace(block.Language)
				if label == "" {
					label = "代码"
				}
				ui.Text(c, label).
					FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
				if block.Incomplete {
					v.hint(c, palette, "流式未闭合")
				}
				ui.Column(c).Fill()
				if controls.Button(c, controls.ButtonOptions{
					Label: "复制代码", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					c.WriteClipboard(code)
					c.Toast("代码已复制")
				}
			})
			ui.ScrollBoth(c).MaxHeight(360).Children(func() {
				ui.RichText(c, highlightCode(block.Language, code, palette)...).
					FontSize(float32(tokens.CodeDefaultFontSize))
			})
		})
}

func (v *View) markdownQuote(c *ui.Context, palette theme.Palette, block mdBlock, opts markdownOptions) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space3)).Children(func() {
		ui.Column(c).Width(2).Fill().
			Background(palette.MustColor(tokens.ColorBorder))
		ui.Column(c).Fill().Gap(float32(tokens.Space2)).Children(func() {
			quote := opts
			quote.Color = tokens.ColorForegroundSubtle
			v.markdownBlocks(c, palette, block.Blocks, quote)
		})
	})
}

func (v *View) markdownList(c *ui.Context, palette theme.Palette, block mdBlock, opts markdownOptions) {
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		for _, item := range block.Items {
			v.markdownListItem(c, palette, block, item, opts)
		}
	})
}

func (v *View) markdownListItem(c *ui.Context, palette theme.Palette, block mdBlock, item mdListItem, opts markdownOptions) {
	bullet := "•"
	if item.Ordered {
		index := item.Index
		if index <= 0 {
			index = block.Start
		}
		bullet = fmt.Sprintf("%d.", index)
	}
	if item.Task > 0 {
		bullet = "☐"
		if item.Task == 2 {
			bullet = "☑"
		}
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).
		PaddingStart(float32(item.Level) * 16).Children(func() {
		ui.Text(c, bullet).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		ui.Column(c).Fill().Children(func() {
			v.markdownInline(c, palette, item.Text, opts)
		})
	})
}

func (v *View) markdownTable(c *ui.Context, palette theme.Palette, block mdBlock, opts markdownOptions) {
	table := block.Table
	if table == nil {
		return
	}
	cellOptions := opts
	cellOptions.Size = tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize)
	row := func(cells []string, header bool) {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space3)).
			Padding(float32(tokens.Space2)).
			Children(func() {
				for _, cell := range cells {
					ui.Column(c).Fill().Children(func() {
						cellOpts := cellOptions
						cellOpts.Bold = header
						v.markdownInline(c, palette, cell, cellOpts)
					})
				}
			})
	}
	ui.Column(c).FillWidth().
		Padding(float32(tokens.Space2)).
		Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorSurface)).
		Children(func() {
			row(table.Header, true)
			ui.Divider(c)
			for _, cells := range table.Rows {
				row(cells, false)
			}
		})
}
