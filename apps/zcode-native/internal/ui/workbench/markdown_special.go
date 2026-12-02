package workbench

import (
	"fmt"
	"hash/fnv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND17 特殊内容独立 renderer：Mermaid / 公式 / HTML。
//
// B03 内容引擎放行之前，原生端不执行 HTML、不引入图形/排版引擎：
// - Mermaid 给出结构预览（节点/边）与源码回退；
// - 公式以源码卡片呈现；
// - HTML 只显示源码，绝不执行脚本或加载外部资源。

func (v *View) markdownMathBlock(c *ui.Context, palette theme.Palette, block mdBlock) {
	source := strings.Join(block.Lines, "\n")
	v.specialSourceCard(c, palette, "公式", "受控渲染 · 源码", source, block.Incomplete)
}

func (v *View) markdownHTMLBlock(c *ui.Context, palette theme.Palette, block mdBlock) {
	source := strings.Join(block.Lines, "\n")
	v.specialSourceCard(c, palette, "HTML", "沙箱未启用 · 源码", source, false)
}

func (v *View) specialSourceCard(c *ui.Context, palette theme.Palette, kind, detail, source string, incomplete bool) {
	ui.Column(c).FillWidth().
		Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space3)).
		Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorSurface)).
		Children(func() {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				ui.Text(c, kind).Bold().
					FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForeground))
				ui.Text(c, detail).
					FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
				if incomplete {
					v.hint(c, palette, "流式未闭合")
				}
				ui.Column(c).Fill()
				if controls.Button(c, controls.ButtonOptions{
					Label: "复制源码", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					c.WriteClipboard(source)
					c.Toast(kind + "源码已复制")
				}
			})
			ui.ScrollBoth(c).MaxHeight(240).Children(func() {
				ui.Text(c, source).
					FontSize(float32(tokens.CodeDefaultFontSize)).
					TextColor(palette.MustColor(tokens.ColorForeground))
			})
		})
}

func (v *View) markdownMermaidBlock(c *ui.Context, palette theme.Palette, block mdBlock) {
	source := strings.Join(block.Lines, "\n")
	edges, nodes := parseMermaidFlowchart(block.Lines)
	key := fmt.Sprintf("mermaid:%x", hashText(source))
	open := v.expandedState(key, false)
	ui.Column(c).FillWidth().
		Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space3)).
		Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorSurface)).
		Children(func() {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				ui.Text(c, "Mermaid").Bold().
					FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForeground))
				ui.Text(c, "受控结构预览 · B03").
					FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
				if block.Incomplete {
					v.hint(c, palette, "流式未闭合")
				}
				ui.Column(c).Fill()
				if controls.Button(c, controls.ButtonOptions{
					Label: toggleMermaidLabel(open), ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					v.setExpanded(key, !open)
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "复制源码", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					c.WriteClipboard(source)
					c.Toast("Mermaid 源码已复制")
				}
			})
			if len(edges) == 0 {
				v.hint(c, palette, "当前源码无法在受控模式下结构化预览；可查看源码。")
			}
			for _, edge := range edges {
				ui.Text(c, edge).
					FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForeground))
			}
			if len(nodes) > 0 {
				v.hint(c, palette, fmt.Sprintf("节点 %d · 边 %d", len(nodes), len(edges)))
			}
			if open {
				ui.ScrollBoth(c).MaxHeight(240).Children(func() {
					ui.Text(c, source).
						FontSize(float32(tokens.CodeDefaultFontSize)).
						TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
				})
			}
		})
}

func toggleMermaidLabel(open bool) string {
	if open {
		return "收起源码"
	}
	return "显示源码"
}

// parseMermaidFlowchart 从 flowchart/graph 源码中抽取节点与边，供文本结构预览。
func parseMermaidFlowchart(lines []string) (edges []string, nodes map[string]string) {
	nodes = map[string]string{}
	type parsedEdge struct {
		from, to string
		label    string
	}
	parsed := make([]parsedEdge, 0, 4)
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		lower := strings.ToLower(line)
		if line == "" || strings.HasPrefix(line, "%%") ||
			strings.HasPrefix(lower, "graph ") || strings.HasPrefix(lower, "flowchart ") ||
			strings.HasPrefix(lower, "classdef ") || strings.HasPrefix(lower, "class ") ||
			strings.HasPrefix(lower, "style ") || strings.HasPrefix(lower, "subgraph") ||
			lower == "end" {
			continue
		}
		separator, left, right, ok := splitMermaidEdge(line)
		if !ok {
			continue
		}
		leftLabel := mermaidEndpoint(left, nodes)
		rightLabel := mermaidEndpoint(right, nodes)
		if leftLabel == "" || rightLabel == "" {
			continue
		}
		parsed = append(parsed, parsedEdge{from: leftLabel, to: rightLabel, label: separator})
	}
	edges = make([]string, 0, len(parsed))
	for _, edge := range parsed {
		text := edge.from + " → " + edge.to
		if edge.label != "" {
			text += "（" + edge.label + "）"
		}
		edges = append(edges, text)
	}
	return edges, nodes
}

func splitMermaidEdge(line string) (label, left, right string, ok bool) {
	for _, separator := range []string{"-.->", "==>", "-->", "---"} {
		index := strings.Index(line, separator)
		if index < 0 {
			continue
		}
		left = strings.TrimSpace(line[:index])
		right = strings.TrimSpace(line[index+len(separator):])
		if strings.HasPrefix(right, "|") {
			if close := strings.IndexByte(right[1:], '|'); close >= 0 {
				label = strings.TrimSpace(right[1 : 1+close])
				right = strings.TrimSpace(right[1+close+1:])
			}
		}
		return label, left, right, left != "" && right != ""
	}
	return "", "", "", false
}

// mermaidEndpoint 解析 id[Label] / id(Label) / id{Label}，无标签时用 id。
func mermaidEndpoint(raw string, nodes map[string]string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	open := strings.IndexAny(raw, "([{")
	if open <= 0 {
		id := strings.TrimSpace(raw)
		if label, ok := nodes[id]; ok {
			return label
		}
		return id
	}
	id := strings.TrimSpace(raw[:open])
	closeIndex := strings.LastIndexAny(raw, ")]}")
	if closeIndex <= open {
		return id
	}
	label := strings.TrimSpace(raw[open+1 : closeIndex])
	label = strings.Trim(label, `"`)
	if label == "" {
		return id
	}
	nodes[id] = label
	return label
}

func hashText(text string) uint64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(text))
	return hash.Sum64()
}
