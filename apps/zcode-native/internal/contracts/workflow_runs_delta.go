package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

func ApplyWorkflowRunDelta(state *WorkflowRunsState, delta WorkflowRunDelta) (*WorkflowRunsState, error) {
	if state == nil {
		state = &WorkflowRunsState{}
	}
	switch delta.Op {
	case "workflowRun.removed":
		if strings.TrimSpace(delta.RunID) == "" {
			return nil, fmt.Errorf("workflowRun.removed 缺少 runId")
		}
		runs := state.Runs[:0]
		for _, run := range state.Runs {
			if run.RunID != delta.RunID {
				runs = append(runs, run)
			}
		}
		state.Runs = runs
		state.Revision = delta.Revision
		return state, nil
	case "workflowRun.updated":
		return applyWorkflowRunUpdated(state, delta)
	default:
		return nil, fmt.Errorf("未知 workflow run 增量 %q", delta.Op)
	}
}

func applyWorkflowRunUpdated(state *WorkflowRunsState, delta WorkflowRunDelta) (*WorkflowRunsState, error) {
	if strings.TrimSpace(delta.RunID) == "" {
		return nil, fmt.Errorf("workflowRun.updated 缺少 runId")
	}
	index := -1
	for i, run := range state.Runs {
		if run.RunID == delta.RunID {
			index = i
			break
		}
	}
	birth := index < 0
	if birth {
		if _, ok := delta.HeaderPatch["runId"]; !ok {
			return nil, fmt.Errorf("未知 run %s 的增量缺少 runId", delta.RunID)
		}
		for _, required := range []string{"status", "usage", "lastEventSequence"} {
			if _, ok := delta.HeaderPatch[required]; !ok {
				return nil, fmt.Errorf("未知 run %s 的增量缺少 %s", delta.RunID, required)
			}
		}
		if len(state.Runs) >= WorkflowRunsMaxRuns {
			return nil, fmt.Errorf("workflowRuns 超过 %d 条", WorkflowRunsMaxRuns)
		}
		state.Runs = append(state.Runs, WorkflowRunState{RunID: delta.RunID})
		index = len(state.Runs) - 1
	}
	run := &state.Runs[index]
	for key, raw := range delta.HeaderPatch {
		if err := applyWorkflowRunHeaderKey(run, delta.RunID, key, raw); err != nil {
			return nil, err
		}
	}
	for _, key := range delta.Cleared {
		clearWorkflowRunHeaderKey(run, key)
	}
	run.Actors = removeWorkflowRunEntries(run.Actors, delta.RemovedActors)
	run.Nodes = removeWorkflowRunEntries(run.Nodes, delta.RemovedNodes)
	for _, actor := range delta.Actors {
		if err := actor.validate(); err != nil {
			return nil, err
		}
		run.Actors = upsertWorkflowRunActor(run.Actors, actor)
	}
	for _, node := range delta.Nodes {
		if err := node.validate(); err != nil {
			return nil, err
		}
		run.Nodes = upsertWorkflowRunNode(run.Nodes, node)
	}
	if err := run.Validate(); err != nil {
		return nil, err
	}
	state.Revision = delta.Revision
	return state, nil
}

func applyWorkflowRunHeaderKey(run *WorkflowRunState, runID, key string, raw json.RawMessage) error {
	if key == "actors" || key == "nodes" {
		return fmt.Errorf("workflow run header 不应携带 %s", key)
	}
	switch key {
	case "runId":
		var value string
		if err := json.Unmarshal(raw, &value); err != nil || value != runID {
			return fmt.Errorf("workflow run 增量 runId 与目标不一致")
		}
		run.RunID = value
	case "toolCallId":
		return decodeString(raw, &run.ToolCallID)
	case "status":
		return decodeString(raw, &run.Status)
	case "stopReason":
		return decodeString(raw, &run.StopReason)
	case "resumedFrom":
		return decodeString(raw, &run.ResumedFrom)
	case "supersededBy":
		return decodeString(raw, &run.SupersededBy)
	case "usage":
		return json.Unmarshal(raw, &run.Usage)
	case "error":
		return decodeString(raw, &run.Error)
	case "resumable":
		return json.Unmarshal(raw, &run.Resumable)
	case "resultPreview":
		return decodeString(raw, &run.ResultPreview)
	case "reports":
		if string(raw) == "null" {
			run.Reports = nil
			run.ReportsPresent = false
			return nil
		}
		if err := json.Unmarshal(raw, &run.Reports); err != nil {
			return fmt.Errorf("解析 workflow run reports 失败: %w", err)
		}
		run.ReportsPresent = true
	case "pendingQuestions":
		if string(raw) == "null" {
			run.PendingQuestions = nil
			run.PendingQuestionsPresent = false
			return nil
		}
		if err := json.Unmarshal(raw, &run.PendingQuestions); err != nil {
			return fmt.Errorf("解析 workflow run pendingQuestions 失败: %w", err)
		}
		run.PendingQuestionsPresent = true
	case "concurrency":
		if string(raw) == "null" {
			run.Concurrency = nil
			return nil
		}
		var value WorkflowRunConcurrency
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("解析 workflow run concurrency 失败: %w", err)
		}
		run.Concurrency = &value
	case "concurrencyCeiling":
		if string(raw) == "null" {
			run.ConcurrencyCeiling = nil
			return nil
		}
		var value int64
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("解析 workflow run concurrencyCeiling 失败: %w", err)
		}
		run.ConcurrencyCeiling = &value
	case "subagentModel":
		return decodeString(raw, &run.SubagentModel)
	case "artifacts":
		return json.Unmarshal(raw, &run.Artifacts)
	case "phases":
		return json.Unmarshal(raw, &run.Phases)
	case "currentPhase":
		return decodeString(raw, &run.CurrentPhase)
	case "phaseNames":
		return json.Unmarshal(raw, &run.PhaseNames)
	case "phaseAlongside":
		return json.Unmarshal(raw, &run.PhaseAlongside)
	case "unlistedByPhase":
		return json.Unmarshal(raw, &run.UnlistedByPhase)
	case "truncated":
		return json.Unmarshal(raw, &run.Truncated)
	case "lastEventSequence":
		return json.Unmarshal(raw, &run.LastEventSequence)
	default:
		// 未知 header 键按协议版本偏斜忽略。
		return nil
	}
	return nil
}

func clearWorkflowRunHeaderKey(run *WorkflowRunState, key string) {
	switch key {
	case "toolCallId":
		run.ToolCallID = ""
	case "stopReason":
		run.StopReason = ""
	case "resumedFrom":
		run.ResumedFrom = ""
	case "supersededBy":
		run.SupersededBy = ""
	case "error":
		run.Error = ""
	case "resumable":
		run.Resumable = false
	case "resultPreview":
		run.ResultPreview = ""
	case "reports":
		run.Reports = nil
		run.ReportsPresent = false
	case "pendingQuestions":
		run.PendingQuestions = nil
		run.PendingQuestionsPresent = false
	case "concurrency":
		run.Concurrency = nil
	case "concurrencyCeiling":
		run.ConcurrencyCeiling = nil
	case "subagentModel":
		run.SubagentModel = ""
	case "artifacts":
		run.Artifacts = nil
	case "phases":
		run.Phases = nil
	case "currentPhase":
		run.CurrentPhase = ""
	case "phaseNames":
		run.PhaseNames = nil
	case "phaseAlongside":
		run.PhaseAlongside = nil
	case "unlistedByPhase":
		run.UnlistedByPhase = nil
	case "truncated":
		run.Truncated = false
	}
}

func decodeString(raw json.RawMessage, target *string) error {
	if string(raw) == "null" {
		*target = ""
		return nil
	}
	return json.Unmarshal(raw, target)
}

func removeWorkflowRunEntries[T interface{ entryRef() WorkflowRunEntryRef }](items []T, removed []WorkflowRunEntryRef) []T {
	if len(removed) == 0 {
		return items
	}
	drop := make(map[string]struct{}, len(removed))
	for _, ref := range removed {
		drop[actorKey(ref.SiteID, ref.Ordinal)] = struct{}{}
	}
	kept := items[:0]
	for _, item := range items {
		if _, ok := drop[actorKey(item.entryRef().SiteID, item.entryRef().Ordinal)]; ok {
			continue
		}
		kept = append(kept, item)
	}
	return kept
}

func upsertWorkflowRunActor(items []WorkflowRunActor, actor WorkflowRunActor) []WorkflowRunActor {
	for i := range items {
		if items[i].SiteID == actor.SiteID && items[i].Ordinal == actor.Ordinal {
			items[i] = actor
			return items
		}
	}
	return append(items, actor)
}

func upsertWorkflowRunNode(items []WorkflowRunNode, node WorkflowRunNode) []WorkflowRunNode {
	for i := range items {
		if items[i].SiteID == node.SiteID && items[i].Ordinal == node.Ordinal {
			items[i] = node
			return items
		}
	}
	return append(items, node)
}

// entryRef 让泛型删除函数同时适用于 actor 与 node（两者身份字段相同）。
func (a WorkflowRunActor) entryRef() WorkflowRunEntryRef {
	return WorkflowRunEntryRef{SiteID: a.SiteID, Ordinal: a.Ordinal}
}

func (n WorkflowRunNode) entryRef() WorkflowRunEntryRef {
	return WorkflowRunEntryRef{SiteID: n.SiteID, Ordinal: n.Ordinal}
}

// ParseWorkflowRunDelta 解析一条 run 级增量。
func ParseWorkflowRunDelta(op, runID string, revision int64, run, cleared, removedActors, removedNodes, actors, nodes json.RawMessage) (WorkflowRunDelta, error) {
	delta := WorkflowRunDelta{Op: op, RunID: runID, Revision: revision}
	if revision < 0 {
		return delta, fmt.Errorf("workflow run 增量 revision 不能为负")
	}
	if op != "workflowRun.updated" && op != "workflowRun.removed" {
		return delta, fmt.Errorf("未知 workflow run 增量 %q", op)
	}
	if len(run) > 0 && string(run) != "null" {
		if err := json.Unmarshal(run, &delta.HeaderPatch); err != nil {
			return delta, fmt.Errorf("解析 workflow run header 失败: %w", err)
		}
	}
	if len(cleared) > 0 {
		if err := json.Unmarshal(cleared, &delta.Cleared); err != nil {
			return delta, fmt.Errorf("解析 workflow run cleared 失败: %w", err)
		}
	}
	if len(removedActors) > 0 {
		if err := json.Unmarshal(removedActors, &delta.RemovedActors); err != nil {
			return delta, fmt.Errorf("解析 workflow run removedActors 失败: %w", err)
		}
	}
	if len(removedNodes) > 0 {
		if err := json.Unmarshal(removedNodes, &delta.RemovedNodes); err != nil {
			return delta, fmt.Errorf("解析 workflow run removedNodes 失败: %w", err)
		}
	}
	if len(actors) > 0 {
		if err := json.Unmarshal(actors, &delta.Actors); err != nil {
			return delta, fmt.Errorf("解析 workflow run actors 失败: %w", err)
		}
	}
	if len(nodes) > 0 {
		if err := json.Unmarshal(nodes, &delta.Nodes); err != nil {
			return delta, fmt.Errorf("解析 workflow run nodes 失败: %w", err)
		}
	}
	if len(delta.Actors) > WorkflowRunsMaxActors || len(delta.Nodes) > WorkflowRunsMaxNodes {
		return delta, fmt.Errorf("workflow run 增量条目超过上限")
	}
	return delta, nil
}
