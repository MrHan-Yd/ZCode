package contracts

import (
	"fmt"
)

// ExitIntent 是一次退出的原因，决定需要执行的清理步骤。
type ExitIntent string

const (
	// ExitQuit 是用户或系统退出应用。
	ExitQuit ExitIntent = "quit"
	// ExitRestart 是退出后重新拉起（更新/重载）。
	ExitRestart ExitIntent = "restart"
	// ExitReconnect 只解除 attachment，进程继续运行。
	ExitReconnect ExitIntent = "reconnect"
	// ExitCloseWindow 只关闭窗口，进程按平台策略继续运行。
	ExitCloseWindow ExitIntent = "close-window"
	// ExitHideToTray 隐藏窗口，不执行清理。
	ExitHideToTray ExitIntent = "hide-to-tray"
)

// ExitStep 是退出清理的规范步骤。
type ExitStep string

const (
	// ExitBlockNewWork 停止接受新工作与新写入。
	ExitBlockNewWork ExitStep = "block-new-work"
	// ExitDetachAttachments 解除窗口级 attachment（ND08 接入）。
	ExitDetachAttachments ExitStep = "detach-attachments"
	// ExitPersistState 完成必要持久化。
	ExitPersistState ExitStep = "persist-state"
	// ExitStopChildren 停止子进程（ND08 接入）。
	ExitStopChildren ExitStep = "stop-children"
)

// ExitStepsFor 返回意图对应的规范步骤顺序。
func ExitStepsFor(intent ExitIntent) []ExitStep {
	switch intent {
	case ExitQuit, ExitRestart:
		return []ExitStep{ExitBlockNewWork, ExitDetachAttachments, ExitPersistState, ExitStopChildren}
	case ExitReconnect:
		return []ExitStep{ExitBlockNewWork, ExitDetachAttachments}
	case ExitCloseWindow, ExitHideToTray:
		return nil
	default:
		return nil
	}
}

// ExitPlan 是一次退出请求的计划。
type ExitPlan struct {
	Intent        ExitIntent `json:"intent"`
	Steps         []ExitStep `json:"steps"`
	SessionEnding bool       `json:"sessionEnding,omitempty"`
}

// NewExitPlan 生成规范步骤的退出计划。
func NewExitPlan(intent ExitIntent, sessionEnding bool) ExitPlan {
	return ExitPlan{Intent: intent, Steps: ExitStepsFor(intent), SessionEnding: sessionEnding}
}

// Validate 校验意图已知且步骤与规范顺序完全一致。
func (p ExitPlan) Validate() error {
	switch p.Intent {
	case ExitQuit, ExitRestart, ExitReconnect, ExitCloseWindow, ExitHideToTray:
	default:
		return fmt.Errorf("未知退出意图 %q", p.Intent)
	}
	expected := ExitStepsFor(p.Intent)
	if len(p.Steps) != len(expected) {
		return fmt.Errorf("退出步骤数量不符: 期望 %d，实际 %d", len(expected), len(p.Steps))
	}
	for index := range expected {
		if p.Steps[index] != expected[index] {
			return fmt.Errorf("退出步骤顺序不符: 第 %d 步期望 %s，实际 %s", index+1, expected[index], p.Steps[index])
		}
	}
	return nil
}
