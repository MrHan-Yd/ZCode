package contracts

import (
	"fmt"
	"strings"
)

// StartupPhase 是原生启动阶段。写操作只允许在 Ready 之后。
type StartupPhase string

const (
	// PhaseBooting 是解析身份与根布局的最初阶段。
	PhaseBooting StartupPhase = "booting"
	// PhaseLoading 在创建窗口与基础资源期间。
	PhaseLoading StartupPhase = "loading"
	// PhaseWorkspacePending 表示窗口可用但首个工作区尚未就绪。
	PhaseWorkspacePending StartupPhase = "workspace-pending"
	// PhaseReady 表示可以接受写操作与新工作。
	PhaseReady StartupPhase = "ready"
	// PhaseFailed 表示启动阶段失败，写门禁保持关闭。
	PhaseFailed StartupPhase = "failed"
	// PhaseShuttingDown 表示退出已经开始，不再接受新工作。
	PhaseShuttingDown StartupPhase = "shutting-down"
)

var startupTransitions = map[StartupPhase]map[StartupPhase]bool{
	PhaseBooting:          {PhaseLoading: true, PhaseFailed: true, PhaseShuttingDown: true},
	PhaseLoading:          {PhaseWorkspacePending: true, PhaseReady: true, PhaseFailed: true, PhaseShuttingDown: true},
	PhaseWorkspacePending: {PhaseReady: true, PhaseFailed: true, PhaseShuttingDown: true},
	PhaseReady:            {PhaseFailed: true, PhaseShuttingDown: true},
	PhaseFailed:           {PhaseShuttingDown: true},
	PhaseShuttingDown:     {},
}

// StartupFailure 描述启动失败所在阶段与原因。
type StartupFailure struct {
	Phase  StartupPhase
	Reason string
}

func (f StartupFailure) Error() string {
	return fmt.Sprintf("启动阶段 %s 失败: %s", f.Phase, f.Reason)
}

// StartupState 是启动阶段状态值，所有迁移都返回新值。
type StartupState struct {
	Phase   StartupPhase `json:"phase"`
	Failure string       `json:"failure,omitempty"`
}

// NewStartupState 返回最初的启动状态。
func NewStartupState() StartupState {
	return StartupState{Phase: PhaseBooting}
}

// Advance 迁移到下一阶段；同阶段重复调用视为幂等。
func (s StartupState) Advance(to StartupPhase) (StartupState, error) {
	if s.Phase == to {
		return s, nil
	}
	if !startupTransitions[s.Phase][to] {
		return s, fmt.Errorf("非法启动阶段迁移 %s -> %s", s.Phase, to)
	}
	return StartupState{Phase: to}, nil
}

// Fail 把当前阶段标记为失败并记录原因。
func (s StartupState) Fail(reason string) (StartupState, error) {
	if !startupTransitions[s.Phase][PhaseFailed] {
		return s, fmt.Errorf("启动阶段 %s 不可标记失败", s.Phase)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "未知错误"
	}
	return StartupState{Phase: PhaseFailed, Failure: reason}, nil
}

// BeginShutdown 进入退出阶段。
func (s StartupState) BeginShutdown() (StartupState, error) {
	return s.Advance(PhaseShuttingDown)
}

// CanWrite 表示是否允许写操作；只有 Ready 为真。
func (s StartupState) CanWrite() bool { return s.Phase == PhaseReady }

// CanStartWork 表示是否允许启动新的工作。
func (s StartupState) CanStartWork() bool { return s.Phase == PhaseReady }

// Terminal 表示状态不再接受新的启动行为。
func (s StartupState) Terminal() bool {
	return s.Phase == PhaseFailed || s.Phase == PhaseShuttingDown
}

// Err 在失败阶段返回可诊断错误。
func (s StartupState) Err() error {
	if s.Phase != PhaseFailed {
		return nil
	}
	return StartupFailure{Phase: PhaseFailed, Reason: s.Failure}
}
