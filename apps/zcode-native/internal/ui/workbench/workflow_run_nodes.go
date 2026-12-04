package workbench

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND30 阶段节点明细：展开阶段时列出该阶段的 ask 节点。
//
// 节点正文属于 Workspace 标签；这里只展示投影已有的有界状态与最近工具。

const workflowStationNodeLimit = 50

func (v *View) workflowStationNodes(c *ui.Context, palette theme.Palette,
	tab contracts.SidePaneTab, live *contracts.WorkflowRunState, station contracts.WorkflowTimelineStation) {
	if live == nil {
		return
	}
	shown := 0
	total := 0
	for _, node := range live.Nodes {
		if node.Kind == "world-read" {
			continue
		}
		if node.PhaseName != station.ID && node.PhaseName != station.Name {
			continue
		}
		total++
		if shown >= workflowStationNodeLimit {
			continue
		}
		shown++
		status := workflowNodePhaseLabel(node)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Text(c, status).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(workflowNodePhaseColor(node)))
			label := node.Kind
			if label == "" {
				label = "ask"
			}
			ui.Text(c, label).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			if node.LastTool != nil {
				tool := node.LastTool.Name
				if node.LastTool.Target != "" {
					tool += " " + node.LastTool.Target
				}
				v.hint(c, palette, tool)
			}
			if node.Turn > 0 {
				v.hint(c, palette, fmt.Sprintf("第 %d 轮 · %d 次工具", node.Turn, node.ToolCalls))
			}
			if node.Cached {
				v.hint(c, palette, "重放")
			}
		})
		if node.InstructionsHead != "" {
			v.hint(c, palette, truncateRunes(node.InstructionsHead, 160))
		}
		if node.Outcome == "failed" && node.LastTool != nil {
			v.hint(c, palette, "最近工具 "+node.LastTool.Name+" 失败")
		}
	}
	if total > shown {
		v.hint(c, palette, fmt.Sprintf("仅显示 %d/%d 个节点。", shown, total))
	}
}

func workflowNodePhaseLabel(node contracts.WorkflowRunNode) string {
	switch node.Phase {
	case "queued", "dispatched", "waiting":
		return "等待"
	case "executing", "repairing", "nudged":
		return "运行中"
	case "settled":
		if node.Outcome == "failed" {
			return "失败"
		}
		if node.Outcome == "cancelled" {
			return "已取消"
		}
		return "完成"
	default:
		return node.Phase
	}
}

func workflowNodePhaseColor(node contracts.WorkflowRunNode) tokens.ColorRole {
	switch node.Phase {
	case "executing", "repairing", "nudged":
		return tokens.ColorWarning
	case "settled":
		switch node.Outcome {
		case "failed":
			return tokens.ColorDestructive
		case "cancelled":
			return tokens.ColorForegroundSubtle
		default:
			return tokens.ColorSuccess
		}
	default:
		return tokens.ColorForegroundSubtle
	}
}
