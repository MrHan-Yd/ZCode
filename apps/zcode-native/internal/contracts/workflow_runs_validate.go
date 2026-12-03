package contracts

import (
	"fmt"
	"strings"
)

func (r WorkflowRunState) Validate() error {
	if strings.TrimSpace(r.RunID) == "" || len(r.RunID) > WorkflowRunsMaxRunIDLength {
		return fmt.Errorf("workflow run 缺少合法 runId")
	}
	if !isValidWorkflowRunStatus(r.Status) {
		return fmt.Errorf("workflow run %s 状态非法 %q", r.RunID, r.Status)
	}
	switch r.StopReason {
	case "", "user", "model", "provider", "interrupted", "superseded":
	default:
		return fmt.Errorf("workflow run %s stopReason 非法 %q", r.RunID, r.StopReason)
	}
	if r.Usage.SpentTokens < 0 || r.Usage.NodesUsed < 0 ||
		r.Usage.NodesUnlisted < 0 || r.Usage.NodesUnlistedSettled < 0 {
		return fmt.Errorf("workflow run %s usage 不能为负", r.RunID)
	}
	if len(r.Error) > WorkflowRunsMaxErrorLength {
		return fmt.Errorf("workflow run %s error 超过上限", r.RunID)
	}
	if len(r.ResultPreview) > WorkflowRunsMaxResultPreview {
		return fmt.Errorf("workflow run %s resultPreview 超过上限", r.RunID)
	}
	if r.LastEventSequence < 0 {
		return fmt.Errorf("workflow run %s lastEventSequence 不能为负", r.RunID)
	}
	if len(r.Actors) > WorkflowRunsMaxActors || len(r.Nodes) > WorkflowRunsMaxNodes {
		return fmt.Errorf("workflow run %s actors/nodes 超过上限", r.RunID)
	}
	if len(r.Reports) > WorkflowRunsMaxReports ||
		len(r.PendingQuestions) > WorkflowRunsMaxPendingQuestions ||
		len(r.Artifacts) > WorkflowRunsMaxArtifacts ||
		len(r.Phases) > WorkflowRunsMaxPhases ||
		len(r.PhaseNames) > WorkflowRunsMaxPhases ||
		len(r.UnlistedByPhase) > WorkflowRunsMaxPhases+1 {
		return fmt.Errorf("workflow run %s 可选表超过上限", r.RunID)
	}
	seenActors := make(map[string]struct{}, len(r.Actors))
	for _, actor := range r.Actors {
		if err := actor.validate(); err != nil {
			return err
		}
		key := actorKey(actor.SiteID, actor.Ordinal)
		if _, ok := seenActors[key]; ok {
			return fmt.Errorf("workflow run %s actors 重复 %s", r.RunID, key)
		}
		seenActors[key] = struct{}{}
	}
	seenNodes := make(map[string]struct{}, len(r.Nodes))
	for _, node := range r.Nodes {
		if err := node.validate(); err != nil {
			return err
		}
		key := actorKey(node.SiteID, node.Ordinal)
		if _, ok := seenNodes[key]; ok {
			return fmt.Errorf("workflow run %s nodes 重复 %s", r.RunID, key)
		}
		seenNodes[key] = struct{}{}
	}
	for _, report := range r.Reports {
		if err := report.validate(); err != nil {
			return err
		}
	}
	for _, question := range r.PendingQuestions {
		if err := question.validate(); err != nil {
			return err
		}
	}
	for _, artifact := range r.Artifacts {
		if err := artifact.validate(); err != nil {
			return err
		}
	}
	for _, phase := range r.Phases {
		if strings.TrimSpace(phase.Name) == "" || len(phase.Name) > WorkflowRunsMaxPhaseNameLength || phase.Rounds < 1 {
			return fmt.Errorf("workflow run %s phase 非法", r.RunID)
		}
	}
	for _, name := range r.PhaseNames {
		if strings.TrimSpace(name) == "" || len(name) > WorkflowRunsMaxPhaseNameLength {
			return fmt.Errorf("workflow run %s phaseNames 非法", r.RunID)
		}
	}
	for _, alongside := range r.PhaseAlongside {
		if len(alongside) > WorkflowRunsMaxPhases {
			return fmt.Errorf("workflow run %s phaseAlongside 超过上限", r.RunID)
		}
		for _, index := range alongside {
			if index < 0 || index >= int64(len(r.PhaseNames)) {
				return fmt.Errorf("workflow run %s phaseAlongside 下标越界", r.RunID)
			}
		}
	}
	for _, unlisted := range r.UnlistedByPhase {
		if len(unlisted.PhaseName) > WorkflowRunsMaxPhaseNameLength ||
			unlisted.Actors < 0 || unlisted.ActorsSettled < 0 ||
			unlisted.ActorsFailed < 0 || unlisted.Settled < 0 {
			return fmt.Errorf("workflow run %s unlistedByPhase 非法", r.RunID)
		}
	}
	if r.Concurrency != nil {
		if r.Concurrency.Cap < 1 || r.Concurrency.Ceiling < 1 ||
			(r.Concurrency.Limit != nil && *r.Concurrency.Limit < 1) ||
			r.Concurrency.CooldownMs < 0 ||
			len(r.Concurrency.Key) > WorkflowRunsMaxConcurrencyKey {
			return fmt.Errorf("workflow run %s concurrency 非法", r.RunID)
		}
	}
	if r.ConcurrencyCeiling != nil &&
		(*r.ConcurrencyCeiling < 1 || *r.ConcurrencyCeiling > WorkflowRunsMaxConcurrencyCeiling) {
		return fmt.Errorf("workflow run %s concurrencyCeiling 非法", r.RunID)
	}
	if len(r.SubagentModel) > WorkflowRunsMaxSubagentModel {
		return fmt.Errorf("workflow run %s subagentModel 超过上限", r.RunID)
	}
	if len(r.CurrentPhase) > WorkflowRunsMaxPhaseNameLength {
		return fmt.Errorf("workflow run %s currentPhase 超过上限", r.RunID)
	}
	return nil
}

func (a WorkflowRunActor) validate() error {
	if strings.TrimSpace(a.SiteID) == "" || len(a.SiteID) > WorkflowRunsMaxSiteIDLength || a.Ordinal < 0 {
		return fmt.Errorf("workflow actor 身份非法")
	}
	switch a.Status {
	case "waiting", "running", "completed":
	default:
		return fmt.Errorf("workflow actor %s.%d 状态非法 %q", a.SiteID, a.Ordinal, a.Status)
	}
	if len(a.Name) > WorkflowRunsMaxActorNameLength || len(a.SessionID) > 256 ||
		len(a.PhaseName) > WorkflowRunsMaxPhaseNameLength {
		return fmt.Errorf("workflow actor %s.%d 字段超过上限", a.SiteID, a.Ordinal)
	}
	return nil
}

func (n WorkflowRunNode) validate() error {
	if strings.TrimSpace(n.SiteID) == "" || len(n.SiteID) > WorkflowRunsMaxSiteIDLength || n.Ordinal < 0 {
		return fmt.Errorf("workflow node 身份非法")
	}
	switch n.Phase {
	case "queued", "dispatched", "executing", "waiting", "repairing", "nudged", "settled":
	default:
		return fmt.Errorf("workflow node %s.%d phase 非法 %q", n.SiteID, n.Ordinal, n.Phase)
	}
	switch n.Kind {
	case "", "ask", "world-read":
	default:
		return fmt.Errorf("workflow node %s.%d kind 非法 %q", n.SiteID, n.Ordinal, n.Kind)
	}
	switch n.Outcome {
	case "", "ok", "failed", "cancelled":
	default:
		return fmt.Errorf("workflow node %s.%d outcome 非法 %q", n.SiteID, n.Ordinal, n.Outcome)
	}
	if n.ActorOrdinal != nil && *n.ActorOrdinal < 0 {
		return fmt.Errorf("workflow node %s.%d actorOrdinal 非法", n.SiteID, n.Ordinal)
	}
	if len(n.ActorSiteID) > WorkflowRunsMaxSiteIDLength ||
		len(n.PhaseName) > WorkflowRunsMaxPhaseNameLength ||
		len(n.InstructionsHead) > WorkflowRunsMaxInstructionsHead ||
		n.Turn < 0 || n.ToolCalls < 0 {
		return fmt.Errorf("workflow node %s.%d 字段超过上限", n.SiteID, n.Ordinal)
	}
	if n.LastTool != nil {
		if strings.TrimSpace(n.LastTool.Name) == "" ||
			len(n.LastTool.Name) > WorkflowRunsMaxLastToolName ||
			len(n.LastTool.Target) > WorkflowRunsMaxLastToolTarget {
			return fmt.Errorf("workflow node %s.%d lastTool 非法", n.SiteID, n.Ordinal)
		}
	}
	return nil
}

func (r WorkflowRunReport) validate() error {
	if strings.TrimSpace(r.SiteID) == "" || len(r.SiteID) > WorkflowRunsMaxSiteIDLength || r.Ordinal < 0 {
		return fmt.Errorf("workflow report 身份非法")
	}
	if len(r.Preview) > WorkflowRunsMaxReportPreview ||
		len(r.ArtifactID) > WorkflowRunsMaxArtifactIDLength {
		return fmt.Errorf("workflow report 字段超过上限")
	}
	return nil
}

func (q WorkflowRunPendingQuestion) validate() error {
	if strings.TrimSpace(q.QID) == "" || len(q.QID) > WorkflowRunsMaxQuestionIDLength {
		return fmt.Errorf("workflow pending question 缺少合法 qid")
	}
	if strings.TrimSpace(q.Question) == "" || len(q.Question) > WorkflowRunsMaxQuestionLength ||
		len(q.Context) > WorkflowRunsMaxQuestionLength ||
		len(q.ActorName) > WorkflowRunsMaxActorNameLength {
		return fmt.Errorf("workflow pending question 字段非法")
	}
	if q.ActorOrdinal != nil && *q.ActorOrdinal < 0 {
		return fmt.Errorf("workflow pending question actorOrdinal 非法")
	}
	if q.AskedAt != nil && *q.AskedAt < 0 {
		return fmt.Errorf("workflow pending question askedAt 非法")
	}
	return nil
}

func (a WorkflowRunArtifactSummary) validate() error {
	if strings.TrimSpace(a.ID) == "" || len(a.ID) > WorkflowRunsMaxArtifactIDLength {
		return fmt.Errorf("workflow artifact 缺少合法 id")
	}
	switch a.Kind {
	case "file", "markdown", "chart", "table", "metrics", "board":
	default:
		return fmt.Errorf("workflow artifact %s kind 非法 %q", a.ID, a.Kind)
	}
	if a.Version < 1 || a.Version > WorkflowRunsMaxVersions ||
		len(a.Title) > WorkflowRunsMaxArtifactTitle ||
		len(a.ContentType) > WorkflowRunsMaxArtifactType ||
		(a.Bytes != nil && *a.Bytes < 0) ||
		(a.ItemCount != nil && *a.ItemCount < 0) {
		return fmt.Errorf("workflow artifact %s 字段非法", a.ID)
	}
	return nil
}
