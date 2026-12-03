package contracts

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseWorkflowRunsStateStrict(t *testing.T) {
	raw := json.RawMessage(`{"revision":3,"runs":[{
		"runId":"r1","status":"running","usage":{"spentTokens":12,"nodesUsed":2},
		"actors":[{"siteId":"a","ordinal":1,"name":"reader","status":"running","phaseName":"scan"}],
		"nodes":[{"siteId":"n","ordinal":1,"kind":"ask","phase":"executing","actorSiteId":"a","actorOrdinal":1,"turn":2,"toolCalls":3,
			"lastTool":{"name":"read","target":"src/a.ts"}}],
		"reports":[{"siteId":"rep","ordinal":1,"preview":"ok","artifactId":"art"}],
		"artifacts":[{"id":"art","kind":"chart","title":"Chart","version":2,"bytes":10,"itemCount":1}],
		"phases":[{"name":"scan","rounds":1}],"currentPhase":"scan","phaseNames":["scan"],
		"lastEventSequence":9}]}`)
	state, err := ParseWorkflowRunsState(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if state.Revision != 3 || len(state.Runs) != 1 {
		t.Fatalf("状态错误: %+v", state)
	}
	run := state.Runs[0]
	if run.RunID != "r1" || run.Status != "running" || len(run.Actors) != 1 || len(run.Nodes) != 1 ||
		!run.ReportsPresent || run.PendingQuestionsPresent {
		t.Fatalf("run 字段错误: %+v", run)
	}
	if run.Nodes[0].LastTool == nil || run.Nodes[0].LastTool.Target != "src/a.ts" {
		t.Fatalf("lastTool 未解析: %+v", run.Nodes[0])
	}

	if _, err := ParseWorkflowRunsState(json.RawMessage(`{"revision":0,"runs":[
		{"runId":"r1","status":"weird","usage":{"spentTokens":0,"nodesUsed":0},"actors":[],"nodes":[],"lastEventSequence":0}]}`)); err == nil {
		t.Fatal("非法状态应拒绝")
	}
	if _, err := ParseWorkflowRunsState(json.RawMessage(`{"revision":0,"runs":[
		{"runId":"r1","status":"running","usage":{"spentTokens":0,"nodesUsed":0},"actors":[],"nodes":[],"lastEventSequence":0},
		{"runId":"r1","status":"running","usage":{"spentTokens":0,"nodesUsed":0},"actors":[],"nodes":[],"lastEventSequence":0}]}`)); err == nil {
		t.Fatal("重复 runId 应拒绝")
	}
}

func TestApplyWorkflowRunDeltaOrdering(t *testing.T) {
	state := &WorkflowRunsState{Revision: 1, Runs: []WorkflowRunState{{
		RunID: "r1", Status: "running",
		Usage:             WorkflowRunUsage{SpentTokens: 1, NodesUsed: 1},
		Actors:            []WorkflowRunActor{{SiteID: "a", Ordinal: 1, Status: "running"}},
		Nodes:             []WorkflowRunNode{{SiteID: "n", Ordinal: 1, Phase: "executing"}},
		LastEventSequence: 2,
	}}}
	patched, err := ParseWorkflowRunDelta("workflowRun.updated", "r1", 2,
		json.RawMessage(`{"status":"completed","lastEventSequence":4,"reports":[{"siteId":"rep","ordinal":2,"preview":"done"}]}`),
		json.RawMessage(`["pendingQuestions"]`),
		json.RawMessage(`[{"siteId":"a","ordinal":1}]`),
		json.RawMessage(`[{"siteId":"n","ordinal":1}]`),
		json.RawMessage(`[{"siteId":"b","ordinal":1,"status":"completed"}]`),
		json.RawMessage(`[{"siteId":"n","ordinal":1,"phase":"settled","outcome":"ok"}]`))
	if err != nil {
		t.Fatalf("解析增量失败: %v", err)
	}
	state, err = ApplyWorkflowRunDelta(state, patched)
	if err != nil {
		t.Fatalf("归并失败: %v", err)
	}
	run := state.Runs[0]
	if state.Revision != 2 || run.Status != "completed" || run.LastEventSequence != 4 {
		t.Fatalf("header 归并错误: %+v", run)
	}
	if len(run.Actors) != 1 || run.Actors[0].SiteID != "b" {
		t.Fatalf("actors 应删除后 upsert: %+v", run.Actors)
	}
	if len(run.Nodes) != 1 || run.Nodes[0].Phase != "settled" || run.Nodes[0].Outcome != "ok" {
		t.Fatalf("nodes 应删除后 upsert: %+v", run.Nodes)
	}
	if len(run.Reports) != 1 || run.Reports[0].Ordinal != 2 {
		t.Fatalf("reports 应整键替换: %+v", run.Reports)
	}
}

func TestApplyWorkflowRunDeltaBirthAndRemoval(t *testing.T) {
	birth, err := ParseWorkflowRunDelta("workflowRun.updated", "r2", 3,
		json.RawMessage(`{"runId":"r2","status":"pending","usage":{"spentTokens":0,"nodesUsed":0},"lastEventSequence":0}`),
		nil, nil, nil,
		json.RawMessage(`[{"siteId":"x","ordinal":0,"status":"waiting"}]`),
		nil)
	if err != nil {
		t.Fatalf("解析 birth 失败: %v", err)
	}
	state, err := ApplyWorkflowRunDelta(nil, birth)
	if err != nil {
		t.Fatalf("birth 失败: %v", err)
	}
	if len(state.Runs) != 1 || state.Runs[0].RunID != "r2" || len(state.Runs[0].Actors) != 1 {
		t.Fatalf("birth 结果错误: %+v", state)
	}

	removed, err := ParseWorkflowRunDelta("workflowRun.removed", "r2", 4, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("解析 removal 失败: %v", err)
	}
	state, err = ApplyWorkflowRunDelta(state, removed)
	if err != nil {
		t.Fatalf("removal 失败: %v", err)
	}
	if len(state.Runs) != 0 || state.Revision != 4 {
		t.Fatalf("removal 结果错误: %+v", state)
	}

	incomplete, err := ParseWorkflowRunDelta("workflowRun.updated", "r3", 5,
		json.RawMessage(`{"status":"running"}`), nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("解析不完整 header 失败: %v", err)
	}
	if _, err := ApplyWorkflowRunDelta(state, incomplete); err == nil {
		t.Fatal("未知 run 的增量缺必填 header 应拒绝")
	}
}

func TestCloneWorkflowRunsStateIsDeep(t *testing.T) {
	original := &WorkflowRunsState{Revision: 1, Runs: []WorkflowRunState{{
		RunID: "r1", Status: "running", Usage: WorkflowRunUsage{}, LastEventSequence: 1,
		Actors:  []WorkflowRunActor{{SiteID: "a", Ordinal: 1, Status: "running"}},
		Nodes:   []WorkflowRunNode{{SiteID: "n", Ordinal: 1, Phase: "executing", LastTool: &WorkflowRunNodeLastTool{Name: "read"}}},
		Reports: []WorkflowRunReport{{SiteID: "rep", Ordinal: 1, Preview: "x"}},
	}}}
	clone := CloneWorkflowRunsState(original)
	clone.Runs[0].Actors[0].SiteID = "changed"
	clone.Runs[0].Nodes[0].LastTool.Name = "changed"
	clone.Runs[0].Reports[0].Preview = "changed"
	if original.Runs[0].Actors[0].SiteID != "a" ||
		original.Runs[0].Nodes[0].LastTool.Name != "read" ||
		original.Runs[0].Reports[0].Preview != "x" {
		t.Fatalf("clone 不是深拷贝: %+v", original.Runs[0])
	}
}

func TestParseOrchestrationStateResultStrict(t *testing.T) {
	raw := []byte(`{"config":{"enabled":true,"team":["general-purpose","Explore"],"maxConcurrency":3},
		"runs":[{"runId":"run1","planId":"plan1","revision":2,"generation":1,"status":"running",
			"team":["general-purpose"],"maxConcurrency":2,"startedAt":1,"updatedAt":2,"active":true,
			"steps":[{"stepId":"s1","title":"Scan","role":"general-purpose","status":"running","dependsOn":[],"attempts":1}]}]}`)
	result, err := ParseOrchestrationStateResult(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if !result.Config.Enabled || len(result.Runs) != 1 || result.Runs[0].Steps[0].StepID != "s1" {
		t.Fatalf("结果错误: %+v", result)
	}

	if _, err := ParseOrchestrationStateResult([]byte(`{"config":{"enabled":true,"team":[],"maxConcurrency":0},"runs":[]}`)); err == nil {
		t.Fatal("非法并发应拒绝")
	}
	if err := (OrchestrationStateParams{SessionID: "s1", Limit: intPtr(17)}).Validate(); err == nil {
		t.Fatal("超限 limit 应拒绝")
	}
}

func TestWorkflowRunPayloadJSONShape(t *testing.T) {
	raw, err := json.Marshal(struct {
		Text               string                 `json:"text"`
		OrchestrationInput OrchestrationInputMode `json:"orchestrationInput,omitempty"`
	}{Text: "hi", OrchestrationInput: OrchestrationInputQueue})
	if err != nil || !strings.Contains(string(raw), `"orchestrationInput":"queue"`) {
		t.Fatalf("orchestrationInput 未写出: %s %v", raw, err)
	}
	raw, err = json.Marshal(SendTextPayload{Text: "hi"})
	if err != nil || strings.Contains(string(raw), "orchestrationInput") {
		t.Fatalf("无活动 run 时不应写出 orchestrationInput: %s %v", raw, err)
	}
}

func intPtr(value int) *int { return &value }
