package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ND29 编排与动态工作流命令合同，对应
// packages/shared/src/zcode-protocol-v4/command.ts 与 workflow-run-settings-command.ts。
//
// 只描述 payload 形状、静态约束与拒绝词表；run 的生命周期与执行事实仍归 CLI/runtime。

// 编排团队/并发上限，与 packages/shared/src/orchestration.ts 同值。
const (
	OrchestrationMaxTeamSize           = 9
	OrchestrationMaxConcurrency        = 8
	OrchestrationDefaultMaxConcurrency = 3
	OrchestrationMaxRoleLength         = 80
)

// DefaultOrchestrationTeam 是 CLI 在 team 缺席时使用的默认团队。
//
// 仅用于启用编排但未显式选择角色的入口；团队归一化与合法性仍由 CLI 决定。
var DefaultOrchestrationTeam = []string{"general-purpose", "Explore", "bug-fixer", "reviewer"}

// OrchestrationInputMode 是活动 run 期间的输入语义。
type OrchestrationInputMode string

const (
	OrchestrationInputGuide     OrchestrationInputMode = "guide"
	OrchestrationInputQueue     OrchestrationInputMode = "queue"
	OrchestrationInputInterrupt OrchestrationInputMode = "interrupt"
)

// IsValidOrchestrationInputMode 判断输入语义是否属于协议闭集。
func IsValidOrchestrationInputMode(mode OrchestrationInputMode) bool {
	switch mode {
	case OrchestrationInputGuide, OrchestrationInputQueue, OrchestrationInputInterrupt:
		return true
	default:
		return false
	}
}

// ResolveOrchestrationInputForSend 复刻 Core 的默认投递裁决：
// 有活动 run 且显式 startNow → interrupt；其余活动 run 输入 → queue；无活动 run → 省略。
func ResolveOrchestrationInputForSend(activeRunCount int, requestedDelivery Delivery) OrchestrationInputMode {
	if activeRunCount <= 0 {
		return ""
	}
	if requestedDelivery == DeliveryStartNow {
		return OrchestrationInputInterrupt
	}
	return OrchestrationInputQueue
}

// OrchestrationConfig 是会话编排配置。
//
// createSession.config.orchestration 与 setOrchestration 共用同一形状；Team 在关闭时可为空，
// 开启时由调用方保证非空（setOrchestration 的严格规则由 SetOrchestrationPayload 校验）。
type OrchestrationConfig struct {
	Enabled        bool     `json:"enabled"`
	Team           []string `json:"team,omitempty"`
	MaxConcurrency *int     `json:"maxConcurrency,omitempty"`
}

// Validate 校验团队与并发的静态形状；不检查角色是否属于内置子代理。
func (c OrchestrationConfig) Validate() error {
	if len(c.Team) > OrchestrationMaxTeamSize {
		return fmt.Errorf("编排团队超过 %d 个角色", OrchestrationMaxTeamSize)
	}
	seen := make(map[string]struct{}, len(c.Team))
	for _, role := range c.Team {
		name := strings.TrimSpace(role)
		if name == "" {
			return fmt.Errorf("编排团队包含空角色")
		}
		if len(name) > OrchestrationMaxRoleLength {
			return fmt.Errorf("编排角色名超过 %d 字符", OrchestrationMaxRoleLength)
		}
		if _, ok := seen[name]; ok {
			return fmt.Errorf("编排团队重复列出角色 %s", name)
		}
		seen[name] = struct{}{}
	}
	if c.MaxConcurrency != nil &&
		(*c.MaxConcurrency < 1 || *c.MaxConcurrency > OrchestrationMaxConcurrency) {
		return fmt.Errorf("编排并发必须在 1..%d 之间", OrchestrationMaxConcurrency)
	}
	return nil
}

// SetOrchestrationPayload 是 setOrchestration 的 payload。
type SetOrchestrationPayload struct {
	Enabled        bool     `json:"enabled"`
	Team           []string `json:"team,omitempty"`
	MaxConcurrency *int     `json:"maxConcurrency,omitempty"`
}

// Validate 校验开启时团队非空，并复用配置形状校验。
func (p SetOrchestrationPayload) Validate() error {
	config := OrchestrationConfig{Enabled: p.Enabled, Team: p.Team, MaxConcurrency: p.MaxConcurrency}
	if err := config.Validate(); err != nil {
		return err
	}
	if p.Enabled && len(p.Team) == 0 {
		return fmt.Errorf("开启编排必须提供至少一个角色")
	}
	return nil
}

// CancelOrchestrationRunPayload 按 runId 取消指定编排 run。
type CancelOrchestrationRunPayload struct {
	RunID string `json:"runId"`
}

// Validate 校验 runId。
func (p CancelOrchestrationRunPayload) Validate() error {
	if strings.TrimSpace(p.RunID) == "" {
		return fmt.Errorf("取消编排 run 缺少 runId")
	}
	return nil
}

// ResumeWorkflowRunPayload 恢复一个已取消 / 进程死亡打断的 dwf run。
type ResumeWorkflowRunPayload struct {
	WorkID string  `json:"workId"`
	Name   *string `json:"name,omitempty"`
}

// Validate 校验 workId；name 为空串视为缺席。
func (p ResumeWorkflowRunPayload) Validate() error {
	if strings.TrimSpace(p.WorkID) == "" {
		return fmt.Errorf("恢复工作流 run 缺少 workId")
	}
	if p.Name != nil && strings.TrimSpace(*p.Name) == "" {
		return fmt.Errorf("恢复工作流 run 的 name 不能为空字符串")
	}
	return nil
}

// StartSavedWorkflowPayload 请求 agent 在新会话里启动已保存工作流。
type StartSavedWorkflowPayload struct {
	Name  string         `json:"name"`
	Scope string         `json:"scope,omitempty"`
	Args  map[string]any `json:"args,omitempty"`
}

// Validate 校验名称、作用域与实参可序列化性。
func (p StartSavedWorkflowPayload) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("启动已保存工作流缺少 name")
	}
	switch p.Scope {
	case "", "project", "global":
	default:
		return fmt.Errorf("已保存工作流作用域非法 %q", p.Scope)
	}
	if _, err := json.Marshal(p.Args); err != nil {
		return fmt.Errorf("已保存工作流实参不可序列化: %w", err)
	}
	return nil
}

// AmendWorkflowRunSettingsPayload 修改一个 run 两项设置的三态载荷。
//
// 省略 = 沿用；SetX && Value == nil = 回到默认；SetX && Value != nil = 设定。
type AmendWorkflowRunSettingsPayload struct {
	WorkID            string
	SubagentModel     *string
	SetSubagentModel  bool
	MaxConcurrency    *int
	SetMaxConcurrency bool
}

// Validate 校验 workId 与三态值的边界。
func (p AmendWorkflowRunSettingsPayload) Validate() error {
	if strings.TrimSpace(p.WorkID) == "" {
		return fmt.Errorf("修改工作流 run 设置缺少 workId")
	}
	if p.SetSubagentModel && p.SubagentModel != nil {
		if strings.TrimSpace(*p.SubagentModel) == "" {
			return fmt.Errorf("子代理模型不能为空字符串")
		}
		if len(*p.SubagentModel) > 256 {
			return fmt.Errorf("子代理模型串超过 256 字符")
		}
	}
	if p.SetMaxConcurrency && p.MaxConcurrency != nil && *p.MaxConcurrency < 1 {
		return fmt.Errorf("工作流并发必须为正")
	}
	return nil
}

// MarshalJSON 按三态输出：省略键、显式 null 或具体值。
func (p AmendWorkflowRunSettingsPayload) MarshalJSON() ([]byte, error) {
	fields := map[string]any{"workId": p.WorkID}
	if p.SetSubagentModel {
		if p.SubagentModel == nil {
			fields["subagentModel"] = nil
		} else {
			fields["subagentModel"] = *p.SubagentModel
		}
	}
	if p.SetMaxConcurrency {
		if p.MaxConcurrency == nil {
			fields["maxConcurrency"] = nil
		} else {
			fields["maxConcurrency"] = *p.MaxConcurrency
		}
	}
	return json.Marshal(fields)
}

// 动态工作流 GUI 命令的拒绝前缀，与 packages/shared 导出常量同值。
const (
	WorkflowRunResumeRejectedPrefix      = "fault.command.workflowRunResumeRejected."
	SavedWorkflowStartRejectedPrefix     = "fault.command.savedWorkflowStartRejected."
	WorkflowRunSettingsRejectedPrefix    = "fault.command.workflowRunSettingsRejected."
	BackgroundWorkCancelRejectedPrefix   = "fault.command.backgroundWorkCancelRejected."
	CommandCapabilityUnsupportedReason   = "fault.command.capabilityUnsupported"
	MaxOrchestrationStateRuns            = 8
	MaxOrchestrationStateLimit           = 16
	MaxOrchestrationStateStepCount       = 32
	MaxOrchestrationStateErrorMessageLen = 4096
)

// IsWorkflowCommandRejection 报告 reasonCode 是否属于 ND29 的领域拒绝族。
func IsWorkflowCommandRejection(reasonCode string) bool {
	return strings.HasPrefix(reasonCode, WorkflowRunResumeRejectedPrefix) ||
		strings.HasPrefix(reasonCode, SavedWorkflowStartRejectedPrefix) ||
		strings.HasPrefix(reasonCode, WorkflowRunSettingsRejectedPrefix) ||
		strings.HasPrefix(reasonCode, BackgroundWorkCancelRejectedPrefix)
}

// IsCapabilityUnsupported 报告 ACK 是否是旧 runtime 的能力缺席。
func IsCapabilityUnsupported(reasonCode string) bool {
	return reasonCode == CommandCapabilityUnsupportedReason
}
