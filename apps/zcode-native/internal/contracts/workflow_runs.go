package contracts

import (
	"encoding/json"
	"fmt"
)

// ND29 workflowRuns 只读投影，对应 packages/shared/src/zcode-protocol-v4/workflow-runs.ts
// 与 workflow-runs-delta.ts。
//
// 这里只做有界展示投影与键级归并；run/journal/产物的权威事实仍在 CLI。

// 与 WORKFLOW_RUNS_LIMITS 同值的线上边界。
const (
	WorkflowRunsMaxRuns               = 8
	WorkflowRunsMaxActors             = 1024
	WorkflowRunsMaxNodes              = 1024
	WorkflowRunsMaxReports            = 64
	WorkflowRunsMaxPendingQuestions   = 32
	WorkflowRunsMaxArtifacts          = 32
	WorkflowRunsMaxPhases             = 32
	WorkflowRunsMaxPhaseNameLength    = 128
	WorkflowRunsMaxActorNameLength    = 128
	WorkflowRunsMaxQuestionLength     = 2048
	WorkflowRunsMaxErrorLength        = 2048
	WorkflowRunsMaxResultPreview      = 2048
	WorkflowRunsMaxReportPreview      = 2048
	WorkflowRunsMaxConcurrencyKey     = 256
	WorkflowRunsMaxSubagentModel      = 256
	WorkflowRunsMaxConcurrencyCeiling = 1024
	WorkflowRunsMaxInstructionsHead   = 240
	WorkflowRunsMaxLastToolName       = 64
	WorkflowRunsMaxLastToolTarget     = 120
	WorkflowRunsMaxRunIDLength        = 128
	WorkflowRunsMaxSiteIDLength       = 64
	WorkflowRunsMaxArtifactIDLength   = 64
	WorkflowRunsMaxArtifactTitle      = 120
	WorkflowRunsMaxArtifactType       = 128
	WorkflowRunsMaxVersions           = 16
	WorkflowRunsMaxQuestionIDLength   = 128
)

// WorkflowRunStatus 是 run 的闭集状态。
type WorkflowRunStatus string

const (
	WorkflowRunPending   WorkflowRunStatus = "pending"
	WorkflowRunRunning   WorkflowRunStatus = "running"
	WorkflowRunCompleted WorkflowRunStatus = "completed"
	WorkflowRunErrored   WorkflowRunStatus = "errored"
	WorkflowRunStopped   WorkflowRunStatus = "stopped"
)

func isValidWorkflowRunStatus(status string) bool {
	switch WorkflowRunStatus(status) {
	case WorkflowRunPending, WorkflowRunRunning, WorkflowRunCompleted, WorkflowRunErrored, WorkflowRunStopped:
		return true
	default:
		return false
	}
}

// WorkflowRunUsage 是 run 的 token/节点用量。
type WorkflowRunUsage struct {
	SpentTokens          int64 `json:"spentTokens"`
	NodesUsed            int64 `json:"nodesUsed"`
	NodesUnlisted        int64 `json:"nodesUnlisted,omitempty"`
	NodesUnlistedSettled int64 `json:"nodesUnlistedSettled,omitempty"`
}

// WorkflowRunActor 是一个子代理实例。
type WorkflowRunActor struct {
	SiteID    string `json:"siteId"`
	Ordinal   int64  `json:"ordinal"`
	Name      string `json:"name,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
	Status    string `json:"status"`
	PhaseName string `json:"phaseName,omitempty"`
}

// WorkflowRunNodeLastTool 是节点最近一次工具调用。
type WorkflowRunNodeLastTool struct {
	Name   string `json:"name"`
	Target string `json:"target,omitempty"`
}

// WorkflowRunNode 是一个 ask / world-read 实例。
type WorkflowRunNode struct {
	SiteID           string                   `json:"siteId"`
	Ordinal          int64                    `json:"ordinal"`
	Kind             string                   `json:"kind,omitempty"`
	Phase            string                   `json:"phase"`
	Outcome          string                   `json:"outcome,omitempty"`
	Cached           bool                     `json:"cached,omitempty"`
	ActorSiteID      string                   `json:"actorSiteId,omitempty"`
	ActorOrdinal     *int64                   `json:"actorOrdinal,omitempty"`
	PhaseName        string                   `json:"phaseName,omitempty"`
	InstructionsHead string                   `json:"instructionsHead,omitempty"`
	Turn             int64                    `json:"turn,omitempty"`
	ToolCalls        int64                    `json:"toolCalls,omitempty"`
	LastTool         *WorkflowRunNodeLastTool `json:"lastTool,omitempty"`
}

// WorkflowRunConcurrency 是 run 的并发现状。
type WorkflowRunConcurrency struct {
	Key        string `json:"key,omitempty"`
	Cap        int64  `json:"cap"`
	Ceiling    int64  `json:"ceiling"`
	Limit      *int64 `json:"limit,omitempty"`
	CooldownMs int64  `json:"cooldownMs,omitempty"`
}

// WorkflowRunReport 是脚本 report(item) 交出的一行渐进产物。
type WorkflowRunReport struct {
	SiteID     string `json:"siteId"`
	Ordinal    int64  `json:"ordinal"`
	Preview    string `json:"preview"`
	ArtifactID string `json:"artifactId,omitempty"`
}

// WorkflowRunPendingQuestion 是一个停驻中的升级问题。
type WorkflowRunPendingQuestion struct {
	QID          string `json:"qid"`
	ActorSiteID  string `json:"actorSiteId,omitempty"`
	ActorOrdinal *int64 `json:"actorOrdinal,omitempty"`
	ActorName    string `json:"actorName,omitempty"`
	Question     string `json:"question"`
	Context      string `json:"context,omitempty"`
	AskedAt      *int64 `json:"askedAt,omitempty"`
}

// WorkflowRunArtifactSummary 是用户面产物的最新版摘要。
type WorkflowRunArtifactSummary struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Title       string `json:"title,omitempty"`
	Version     int64  `json:"version"`
	ContentType string `json:"contentType,omitempty"`
	Bytes       *int64 `json:"bytes,omitempty"`
	ItemCount   *int64 `json:"itemCount,omitempty"`
	Primary     bool   `json:"primary,omitempty"`
}

// WorkflowRunPhase 是被进入过的阶段。
type WorkflowRunPhase struct {
	Name   string `json:"name"`
	Rounds int64  `json:"rounds"`
}

// WorkflowRunUnlistedPhase 是某个出生阶段上被拒之表外的条目计数。
type WorkflowRunUnlistedPhase struct {
	PhaseName     string `json:"phaseName,omitempty"`
	Actors        int64  `json:"actors"`
	ActorsSettled int64  `json:"actorsSettled,omitempty"`
	ActorsFailed  int64  `json:"actorsFailed,omitempty"`
	Settled       int64  `json:"settled"`
}

// WorkflowRunState 是一条 dwf run 的实时运行态。
type WorkflowRunState struct {
	RunID              string                       `json:"runId"`
	ToolCallID         string                       `json:"toolCallId,omitempty"`
	Status             string                       `json:"status"`
	StopReason         string                       `json:"stopReason,omitempty"`
	ResumedFrom        string                       `json:"resumedFrom,omitempty"`
	SupersededBy       string                       `json:"supersededBy,omitempty"`
	Usage              WorkflowRunUsage             `json:"usage"`
	Error              string                       `json:"error,omitempty"`
	Resumable          bool                         `json:"resumable,omitempty"`
	ResultPreview      string                       `json:"resultPreview,omitempty"`
	Actors             []WorkflowRunActor           `json:"actors"`
	Nodes              []WorkflowRunNode            `json:"nodes"`
	Reports            []WorkflowRunReport          `json:"reports,omitempty"`
	PendingQuestions   []WorkflowRunPendingQuestion `json:"pendingQuestions,omitempty"`
	Concurrency        *WorkflowRunConcurrency      `json:"concurrency,omitempty"`
	ConcurrencyCeiling *int64                       `json:"concurrencyCeiling,omitempty"`
	SubagentModel      string                       `json:"subagentModel,omitempty"`
	Artifacts          []WorkflowRunArtifactSummary `json:"artifacts,omitempty"`
	Phases             []WorkflowRunPhase           `json:"phases,omitempty"`
	CurrentPhase       string                       `json:"currentPhase,omitempty"`
	PhaseNames         []string                     `json:"phaseNames,omitempty"`
	PhaseAlongside     [][]int64                    `json:"phaseAlongside,omitempty"`
	UnlistedByPhase    []WorkflowRunUnlistedPhase   `json:"unlistedByPhase,omitempty"`
	Truncated          bool                         `json:"truncated,omitempty"`
	LastEventSequence  int64                        `json:"lastEventSequence"`

	// ReportsPresent / PendingQuestionsPresent 记录可选数组是否到场；
	// 归并时用来区分「键缺席」与「零条」，避免把已清空的状态误当成旧值。
	ReportsPresent          bool `json:"-"`
	PendingQuestionsPresent bool `json:"-"`
}

// WorkflowRunsState 是会话 snapshot 的 workflowRuns 键。
type WorkflowRunsState struct {
	Revision int64              `json:"revision"`
	Runs     []WorkflowRunState `json:"runs"`
}

// WorkflowRunEntryRef 是 actor/node 的去重身份。
type WorkflowRunEntryRef struct {
	SiteID  string `json:"siteId"`
	Ordinal int64  `json:"ordinal"`
}

// WorkflowRunDelta 是一条 workflowRun.updated / workflowRun.removed 增量。
type WorkflowRunDelta struct {
	Op            string
	RunID         string
	Revision      int64
	HeaderPatch   map[string]json.RawMessage
	Cleared       []string
	RemovedActors []WorkflowRunEntryRef
	RemovedNodes  []WorkflowRunEntryRef
	Actors        []WorkflowRunActor
	Nodes         []WorkflowRunNode
}

type workflowRunStateWire struct {
	RunID              string                        `json:"runId"`
	ToolCallID         string                        `json:"toolCallId"`
	Status             string                        `json:"status"`
	StopReason         string                        `json:"stopReason"`
	ResumedFrom        string                        `json:"resumedFrom"`
	SupersededBy       string                        `json:"supersededBy"`
	Usage              WorkflowRunUsage              `json:"usage"`
	Error              string                        `json:"error"`
	Resumable          bool                          `json:"resumable"`
	ResultPreview      string                        `json:"resultPreview"`
	Actors             []WorkflowRunActor            `json:"actors"`
	Nodes              []WorkflowRunNode             `json:"nodes"`
	Reports            *[]WorkflowRunReport          `json:"reports"`
	PendingQuestions   *[]WorkflowRunPendingQuestion `json:"pendingQuestions"`
	Concurrency        *WorkflowRunConcurrency       `json:"concurrency"`
	ConcurrencyCeiling *int64                        `json:"concurrencyCeiling"`
	SubagentModel      string                        `json:"subagentModel"`
	Artifacts          []WorkflowRunArtifactSummary  `json:"artifacts"`
	Phases             []WorkflowRunPhase            `json:"phases"`
	CurrentPhase       string                        `json:"currentPhase"`
	PhaseNames         []string                      `json:"phaseNames"`
	PhaseAlongside     [][]int64                     `json:"phaseAlongside"`
	UnlistedByPhase    []WorkflowRunUnlistedPhase    `json:"unlistedByPhase"`
	Truncated          bool                          `json:"truncated"`
	LastEventSequence  int64                         `json:"lastEventSequence"`
}

// ParseWorkflowRunsState 严格解析快照中的 workflowRuns；nil/null 返回 (nil, nil)。
func ParseWorkflowRunsState(raw json.RawMessage) (*WorkflowRunsState, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var wire struct {
		Revision int64                  `json:"revision"`
		Runs     []workflowRunStateWire `json:"runs"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析 workflowRuns 失败: %w", err)
	}
	if wire.Revision < 0 {
		return nil, fmt.Errorf("workflowRuns revision 不能为负")
	}
	if len(wire.Runs) > WorkflowRunsMaxRuns {
		return nil, fmt.Errorf("workflowRuns 超过 %d 条", WorkflowRunsMaxRuns)
	}
	state := &WorkflowRunsState{Revision: wire.Revision, Runs: make([]WorkflowRunState, 0, len(wire.Runs))}
	seen := make(map[string]struct{}, len(wire.Runs))
	for _, item := range wire.Runs {
		run := runStateOf(item)
		if err := run.Validate(); err != nil {
			return nil, err
		}
		if _, ok := seen[run.RunID]; ok {
			return nil, fmt.Errorf("workflowRuns 包含重复 runId %s", run.RunID)
		}
		seen[run.RunID] = struct{}{}
		state.Runs = append(state.Runs, run)
	}
	return state, nil
}

func runStateOf(wire workflowRunStateWire) WorkflowRunState {
	run := WorkflowRunState{
		RunID: wire.RunID, ToolCallID: wire.ToolCallID, Status: wire.Status,
		StopReason: wire.StopReason, ResumedFrom: wire.ResumedFrom, SupersededBy: wire.SupersededBy,
		Usage: wire.Usage, Error: wire.Error, Resumable: wire.Resumable,
		ResultPreview: wire.ResultPreview, Actors: wire.Actors, Nodes: wire.Nodes,
		Concurrency: wire.Concurrency, ConcurrencyCeiling: wire.ConcurrencyCeiling,
		SubagentModel: wire.SubagentModel, Artifacts: wire.Artifacts, Phases: wire.Phases,
		CurrentPhase: wire.CurrentPhase, PhaseNames: wire.PhaseNames,
		PhaseAlongside: wire.PhaseAlongside, UnlistedByPhase: wire.UnlistedByPhase,
		Truncated: wire.Truncated, LastEventSequence: wire.LastEventSequence,
	}
	if wire.Reports != nil {
		run.Reports = *wire.Reports
		run.ReportsPresent = true
	}
	if wire.PendingQuestions != nil {
		run.PendingQuestions = *wire.PendingQuestions
		run.PendingQuestionsPresent = true
	}
	return run
}

// Validate 校验单条 run 的闭集、上限与必填字段。
func actorKey(siteID string, ordinal int64) string {
	return siteID + "\x00" + fmt.Sprintf("%d", ordinal)
}

// ApplyWorkflowRunDelta 把一条 run 级增量归并进状态。
//
// 施加序固定为 header → removed → upsert；state 为 nil 时允许一条完整 header 的 birth 增量建表。
