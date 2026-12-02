package contracts

import (
	"fmt"
	"strings"
)

// ND20 新增命令面：目标、运行配置切换、协作模式与后台子代理取消。
// 对应 command.ts 的 sendGoalCommand/switchModelConfig/switchCollaborationMode/
// pauseGoal/resumeGoal/cancelBackgroundWork。

const (
	// CommandSwitchModelConfig 切换会话运行模型（不是下一次提交意图）。
	CommandSwitchModelConfig CommandType = "switchModelConfig"
	// CommandSwitchCollaborationMode 切换 agent 协作模式。
	CommandSwitchCollaborationMode CommandType = "switchCollaborationMode"
	// CommandPauseGoal 暂停当前目标。
	CommandPauseGoal CommandType = "pauseGoal"
	// CommandResumeGoal 恢复已暂停目标。
	CommandResumeGoal CommandType = "resumeGoal"
	// CommandCancelBackgroundWork 取消后台 work；子代理 workId 即 agentId。
	CommandCancelBackgroundWork CommandType = "cancelBackgroundWork"
)

func init() {
	for _, typ := range []CommandType{
		CommandSwitchModelConfig, CommandSwitchCollaborationMode,
		CommandPauseGoal, CommandResumeGoal, CommandCancelBackgroundWork,
	} {
		commandTypes[typ] = struct{}{}
	}
	// 与上游 COMMANDS_REQUIRING_BASE_REVISION 一致。
	for _, typ := range []CommandType{
		CommandSwitchModelConfig, CommandSwitchCollaborationMode,
		CommandPauseGoal, CommandResumeGoal,
	} {
		casCommandTypes[typ] = struct{}{}
	}
}

// SwitchModelConfigPayload 切换会话运行配置。
type SwitchModelConfigPayload struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Thought  string `json:"thought"`
}

// Validate 校验 provider/model/thought 非空。
func (p SwitchModelConfigPayload) Validate() error {
	if strings.TrimSpace(p.Provider) == "" || strings.TrimSpace(p.Model) == "" ||
		strings.TrimSpace(p.Thought) == "" {
		return fmt.Errorf("运行模型切换需要 provider/model/thought")
	}
	return nil
}

// SwitchCollaborationModePayload 切换 agent 协作模式。
type SwitchCollaborationModePayload struct {
	Mode string `json:"mode"`
}

// Validate 校验可切换模式闭集（auto 不可由用户切换）。
func (p SwitchCollaborationModePayload) Validate() error {
	switch strings.TrimSpace(p.Mode) {
	case "build", "edit", "plan", "yolo":
		return nil
	default:
		return fmt.Errorf("非法协作模式 %q", p.Mode)
	}
}

// CancelBackgroundWorkPayload 取消后台 work。
type CancelBackgroundWorkPayload struct {
	WorkID string `json:"workId"`
}

// Validate 校验 workId。
func (p CancelBackgroundWorkPayload) Validate() error {
	if strings.TrimSpace(p.WorkID) == "" {
		return fmt.Errorf("取消后台任务需要 workId")
	}
	return nil
}

// EmptyPayload 是 pauseGoal/resumeGoal 的空对象 payload。
type EmptyPayload struct{}
