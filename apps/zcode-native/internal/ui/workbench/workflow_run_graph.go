package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// workflowRunGraphSection 展示启动时编译的静态因果图：车道顺序与交接边。
// 图只解释“脚本会怎么跑”，运行事实仍以阶段 spine 为准。
func (v *View) workflowRunGraphSection(c *ui.Context, palette theme.Palette,
	tab contracts.SidePaneTab, graph *contracts.WorkflowCausalityGraph) {
	if graph == nil || len(graph.Steps) == 0 {
		return
	}
	open := v.workflowSectionOpen(tab.ID, "graph", false)
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, "因果图").Bold().
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		v.hint(c, palette, fmt.Sprintf("%d 步 · %d 车道", len(graph.Steps), len(graph.Lanes)))
		ui.Column(c).Fill()
		label := "展开"
		if open {
			label = "收起"
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: label, Name: "切换因果图", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.setWorkflowSectionOpen(tab.ID, "graph", !open)
		}
	})
	if !open {
		return
	}
	laneNames := map[string]string{}
	for _, lane := range graph.Lanes {
		name := lane.Name
		if name == "" {
			name = lane.ID
		}
		laneNames[lane.ID] = name
		steps := make([]string, 0, 8)
		for _, step := range graph.Steps {
			if step.Lane != lane.ID {
				continue
			}
			label := step.Label
			if step.Kind == "world-read" {
				label = "workspace · " + label
			}
			steps = append(steps, label)
		}
		if len(steps) == 0 {
			continue
		}
		ui.Text(c, name+"："+strings.Join(steps, " → ")).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
	}
	for _, handoff := range graph.Handoffs {
		from, to := laneNames[handoff.From], laneNames[handoff.To]
		if from == "" {
			from = handoff.From
		}
		if to == "" {
			to = handoff.To
		}
		line := from + " → " + to
		if handoff.Back {
			line += "（回边）"
		}
		if len(handoff.Types) > 0 {
			line += " · " + strings.Join(handoff.Types, ", ")
		}
		v.hint(c, palette, line)
	}
	if graph.Truncated {
		v.hint(c, palette, "因果图已截断，仅显示部分步骤。")
	}
}
