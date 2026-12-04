package workbench

import "zcode-native/internal/contracts"

func sidePanePlaceholder(tabType contracts.SidePaneTabType) string {
	switch tabType {
	case contracts.SidePaneTerminal:
		return "从底部或 Header 打开终端。"
	case contracts.SidePaneBrowser, contracts.SidePaneBrowserUse:
		return "浏览器与 CDP 随 ND28。"
	case contracts.SidePaneCodeViewer:
		return "从左侧文件视图打开文件。"
	case contracts.SidePanePlanDetail:
		return "计划详情随 ND29。"
	case contracts.SidePaneWorkflowRun, contracts.SidePaneWorkflowRunDir,
		contracts.SidePaneWorkflowActor, contracts.SidePaneWorkflowWorkspace,
		contracts.SidePaneWorkflowArtifact:
		return "从会话中的工作流卡或工作流目录打开。"
	case contracts.SidePaneBashOutput:
		return "从后台工具行打开输出。"
	case contracts.SidePaneWhiteboard, contracts.SidePaneModelTrajectory:
		return "该视图随 ND43。"
	case contracts.SidePaneSelectionSideChat:
		return "选区侧聊随 ND19。"
	default:
		return "该标签的正文尚未迁移。"
	}
}
