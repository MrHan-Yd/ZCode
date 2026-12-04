package workbench

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND30 Workspace transcript：把 journal 的 world-read/world.run 节点回放成工具卡片。
//
// 清单与正文分离：清单随 run.lastEventSequence 重查，正文只在展开时按节点读取。

const (
	workflowWorkspaceResultLines = 200
	workflowWorkspaceCopyLines   = 400
)

func (v *View) workflowWorkspacePanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab) {
	sessionID := firstNonEmptyValue(tab.ParentSessionID, tab.SessionID)
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space2)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Text(c, "Workspace").Bold().
				FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			if tab.FocusPhaseID != "" {
				v.hint(c, palette, "阶段 "+tab.FocusPhaseID)
			}
			ui.Column(c).Fill()
			if controls.Button(c, controls.ButtonOptions{
				Label: "刷新", Name: "刷新 Workspace", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				if v.deps.Workflow != nil {
					if target, ok := v.workflowTarget(sessionID); ok {
						v.state.workflow.triggers[tab.ID] = "manual"
						v.deps.Workflow.LoadWorkspace(target, tab.RunID)
					}
				}
			}
		})
		live, summary := v.workflowRunByID(sessionID, tab.RunID)
		trigger := "0"
		if live != nil {
			trigger = fmt.Sprintf("%d", live.LastEventSequence)
		}
		view := app.WorkflowWorkspaceView{Unavailable: v.deps.Workflow == nil}
		if v.deps.Workflow != nil {
			view = v.deps.Workflow.WorkspaceView(sessionID, tab.RunID)
		}
		if v.deps.Workflow != nil && (view.Loading || !view.Loaded) {
			if target, ok := v.workflowTarget(sessionID); ok {
				key := tab.ID + ":workspace"
				if v.state.workflow.triggers[key] != trigger || !view.Loaded {
					v.workflowEnsure(key, trigger+fmt.Sprintf(":%t", view.Loaded),
						func() { v.deps.Workflow.LoadWorkspace(target, tab.RunID) })
				}
			}
		}
		switch {
		case view.Loading && !view.Loaded:
			v.hint(c, palette, "正在读取 workspace 记录…")
		case view.Unavailable:
			v.hint(c, palette, "Workspace 查询能力不可用。")
		case view.Error != "":
			v.hint(c, palette, "读取 workspace 失败："+view.Error)
		case view.Loaded && len(view.Nodes) == 0:
			if live == nil && summary == nil {
				v.hint(c, palette, "实时 run 已淘汰，journal 中没有可回放的 workspace 记录。")
			} else {
				v.hint(c, palette, "该 run 还没有调用文件或世界操作。")
			}
		}
		if view.Truncated {
			v.hint(c, palette, fmt.Sprintf("仅显示前 %d 个节点。", len(view.Nodes)))
		}
		ui.Scroll(c).Fill().FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			for _, node := range view.Nodes {
				v.workflowWorkspaceCard(c, palette, tab, sessionID, node)
			}
		})
	})
}

func (v *View) workflowWorkspaceCard(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	sessionID string, node contracts.WorkflowRunWorkspaceNode) {
	key := "workspace:" + tab.ID + ":" + actorSiteKey(node.SiteID, node.Ordinal)
	open := v.state.workflow.expanded[key]
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, workflowWorkspaceKindLabel(node)).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		ui.Text(c, workflowWorkspaceTitle(node)).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground)).
			Tooltip(workflowWorkspaceDetail(node))
		ui.Column(c).Fill()
		if workflowWorkspaceReadPath(node) != "" {
			if controls.Button(c, controls.ButtonOptions{
				Label: "打开文件", Name: "打开工作区文件", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openWorkflowWorkspaceFile(sessionID, workflowWorkspaceReadPath(node))
			}
		}
		label := "展开"
		if open {
			label = "收起"
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: label, Name: "展开节点正文", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.state.workflow.expanded[key] = !open
			if !open {
				v.loadWorkflowNodeResult(sessionID, tab.RunID, node)
			}
		}
	})
	v.hint(c, palette, workflowWorkspaceSummary(node))
	if node.Error != nil {
		v.hint(c, palette, "失败："+node.Error.Code+" · "+node.Error.Message)
	}
	if !open {
		return
	}
	result := app.WorkflowNodeResultView{Unavailable: v.deps.Workflow == nil}
	if v.deps.Workflow != nil {
		result = v.deps.Workflow.NodeResultView(sessionID, tab.RunID, node.SiteID, node.Ordinal)
	}
	switch {
	case result.Loading:
		v.hint(c, palette, "正在读取节点正文…")
	case result.Unavailable:
		v.hint(c, palette, "节点正文查询能力不可用。")
	case result.Error != "":
		v.hint(c, palette, "读取节点正文失败："+result.Error)
	case !result.Loaded:
		v.loadWorkflowNodeResult(sessionID, tab.RunID, node)
	case node.Status == "running":
		v.hint(c, palette, "节点仍在运行，暂无正文。")
	default:
		v.workflowNodeResultBody(c, palette, node, result.Result)
	}
}

func (v *View) loadWorkflowNodeResult(sessionID, runID string, node contracts.WorkflowRunWorkspaceNode) {
	if v.deps.Workflow == nil {
		return
	}
	if target, ok := v.workflowTarget(sessionID); ok {
		v.deps.Workflow.LoadNodeResult(target, runID, node.SiteID, node.Ordinal)
	}
}

func (v *View) workflowNodeResultBody(c *ui.Context, palette theme.Palette,
	node contracts.WorkflowRunWorkspaceNode, result contracts.WorkflowRunNodeResult) {
	if len(result.Result) == 0 {
		v.hint(c, palette, "该节点没有正文。")
		return
	}
	var value any
	if err := json.Unmarshal(result.Result, &value); err != nil {
		v.hint(c, palette, "节点正文无法解析。")
		return
	}
	text, copyText := workflowNodeResultText(value, strings.HasPrefix(node.Op, "git-diff"))
	if text == "" {
		v.hint(c, palette, "该节点没有可展示的正文。")
		return
	}
	ui.Scroll(c).MaxHeight(260).Children(func() {
		ui.Text(c, text).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
	})
	if result.Truncated {
		v.hint(c, palette, fmt.Sprintf("正文已截断（共 %s）。", formatByteSize(result.TotalBytes)))
	}
	if copyText != "" {
		if controls.Button(c, controls.ButtonOptions{
			Label: "复制正文", Name: "复制节点正文", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			c.WriteClipboard(copyText)
		}
	}
}

func workflowWorkspaceKindLabel(node contracts.WorkflowRunWorkspaceNode) string {
	switch node.Op {
	case "read":
		return "读取"
	case "glob", "grep":
		return "搜索"
	case "run":
		return "终端"
	}
	if strings.HasPrefix(node.Op, "git-") {
		return "Git"
	}
	if node.Kind == "world-run" {
		return "运行"
	}
	return "步骤"
}

func workflowWorkspaceTitle(node contracts.WorkflowRunWorkspaceNode) string {
	if node.Op != "" {
		if len(node.Args) > 0 {
			if text := workflowArgString(node.Args[0]); text != "" {
				return node.Op + " " + text
			}
		}
		return node.Op
	}
	return node.Kind + " " + node.SiteID
}

func workflowWorkspaceDetail(node contracts.WorkflowRunWorkspaceNode) string {
	parts := make([]string, 0, len(node.Args))
	for _, arg := range node.Args {
		if text := workflowArgString(arg); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, " ")
}

func workflowWorkspaceReadPath(node contracts.WorkflowRunWorkspaceNode) string {
	if node.Op != "read" || len(node.Args) == 0 {
		return ""
	}
	value := workflowArgString(node.Args[0])
	if value == "" || strings.ContainsAny(value, "\r\n") {
		return ""
	}
	return value
}

func workflowArgString(raw json.RawMessage) string {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		if len(text) > 160 {
			text = text[:160] + "…"
		}
		return text
	}
	var number float64
	if err := json.Unmarshal(raw, &number); err == nil {
		return strconv.FormatFloat(number, 'f', -1, 64)
	}
	return ""
}

func workflowWorkspaceSummary(node contracts.WorkflowRunWorkspaceNode) string {
	parts := []string{workflowWorkspaceStatusLabel(node.Status)}
	if node.Summary != nil {
		summary := node.Summary
		if summary.ResultCount != nil {
			parts = append(parts, fmt.Sprintf("%d 条", *summary.ResultCount))
		}
		if summary.ExitCode != nil {
			parts = append(parts, fmt.Sprintf("exit %d", *summary.ExitCode))
		}
		if summary.StdoutBytes != nil && *summary.StdoutBytes > 0 {
			parts = append(parts, "stdout "+formatByteSize(*summary.StdoutBytes))
		}
		if summary.StderrBytes != nil && *summary.StderrBytes > 0 {
			parts = append(parts, "stderr "+formatByteSize(*summary.StderrBytes))
		}
		if summary.ResultBytes > 0 {
			parts = append(parts, formatByteSize(summary.ResultBytes))
		}
	}
	if node.UpdatedAt > node.CreatedAt {
		parts = append(parts, formatWorkflowDuration(node.UpdatedAt-node.CreatedAt))
	}
	return strings.Join(parts, " · ")
}

func workflowWorkspaceStatusLabel(status string) string {
	switch status {
	case "running":
		return "运行中"
	case "completed":
		return "已完成"
	case "failed":
		return "失败"
	default:
		return status
	}
}

func (v *View) openWorkflowWorkspaceFile(sessionID, relativePath string) {
	scope, ok := v.deps.Workspaces.ActiveScope()
	if !ok || v.deps.Preview == nil {
		return
	}
	path := relativePath
	if !isAbsoluteWorkspacePath(relativePath) {
		path = joinWorkspacePath(scope.WorkspacePath, relativePath)
	}
	v.openFilePreview(scope, path, 0)
}
