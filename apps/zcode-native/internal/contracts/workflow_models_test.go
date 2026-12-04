package contracts

import (
	"encoding/json"
	"testing"
)

func artifactItems(values ...string) []WorkflowRunArtifactDataItem {
	items := make([]WorkflowRunArtifactDataItem, 0, len(values))
	for index, value := range values {
		items = append(items, WorkflowRunArtifactDataItem{
			Sequence: int64(index + 1), SiteID: "report", Ordinal: int64(index), Item: json.RawMessage(value),
		})
	}
	return items
}

func TestBuildArtifactChart(t *testing.T) {
	spec := json.RawMessage(`{"type":"line","x":"t","y":[{"field":"latency","label":"延迟","unit":"ms"},"error"]}`)
	model := BuildArtifactPreset("chart", spec, artifactItems(
		`{"t":3,"latency":30,"error":1}`,
		`{"t":1,"latency":10,"error":2}`,
		`{"t":2,"latency":20,"error":3}`,
	))
	if model.Err != "" || model.Chart == nil || model.Empty {
		t.Fatalf("chart 构建失败: %+v", model)
	}
	chart := model.Chart
	if len(chart.Series) != 2 || chart.Series[0].Field.Label != "延迟" {
		t.Fatalf("序列错误: %+v", chart.Series)
	}
	if !chart.XNumeric || chart.Points[0].X != 1 || chart.Points[2].X != 3 {
		t.Fatalf("数值 x 应排序: %+v", chart.Points)
	}
	if !chart.Series[0].HasLast || chart.Series[0].Last != 30 {
		t.Fatalf("最后值错误: %+v", chart.Series[0])
	}
}

func TestBuildArtifactChartLogDropsNonPositive(t *testing.T) {
	spec := json.RawMessage(`{"x":"t","y":"v","scale":"log"}`)
	model := BuildArtifactPreset("chart", spec, artifactItems(`{"t":1,"v":10}`, `{"t":2,"v":0}`, `{"t":3,"v":100}`))
	if model.Chart == nil || len(model.Chart.Points) != 3 {
		t.Fatalf("点表错误: %+v", model.Chart)
	}
	if model.Chart.Points[1].Present[0] {
		t.Fatal("log 尺度下非正值应视为缺失")
	}
}

func TestBuildArtifactTableKeyedUpsert(t *testing.T) {
	spec := json.RawMessage(`{"key":"id","columns":["id","state"]}`)
	model := BuildArtifactPreset("table", spec, artifactItems(
		`{"id":"a","state":"running"}`,
		`{"id":"b","state":"done"}`,
		`{"id":"a","state":"done"}`,
	))
	if model.Table == nil || len(model.Table.Rows) != 2 {
		t.Fatalf("keyed upsert 错误: %+v", model.Table)
	}
	if model.Table.Rows[0].Cells[1] != "done" {
		t.Fatalf("重复 key 应更新原位置: %+v", model.Table.Rows)
	}
}

func TestBuildArtifactMetricsUsesLastFieldOwner(t *testing.T) {
	spec := json.RawMessage(`{"metrics":["cpu","mem"]}`)
	model := BuildArtifactPreset("metrics", spec, artifactItems(
		`{"cpu":10,"mem":20}`,
		`{"cpu":15}`,
	))
	if model.Metrics == nil || model.Metrics.Metrics[0].Value != "15" || model.Metrics.Metrics[1].Value != "20" {
		t.Fatalf("指标应取各自最后一条: %+v", model.Metrics)
	}
}

func TestBuildArtifactBoardOtherColumn(t *testing.T) {
	spec := json.RawMessage(`{"key":"id","status":"state","columns":["todo","done"],"detail":["owner"]}`)
	model := BuildArtifactPreset("board", spec, artifactItems(
		`{"id":"a","state":"todo","owner":"甲"}`,
		`{"id":"b","state":"done","owner":"乙"}`,
		`{"id":"c","state":"blocked","owner":"丙"}`,
	))
	if model.Board == nil || len(model.Board.Columns) != 3 {
		t.Fatalf("未知状态应进其他列: %+v", model.Board)
	}
	other := model.Board.Columns[2]
	if other.Status != "__other__" || len(other.Cards) != 1 || other.Cards[0].Title != "c" {
		t.Fatalf("其他列错误: %+v", other)
	}
}

func TestBuildWorkflowTimelineStationsAndQuestions(t *testing.T) {
	question := WorkflowRunPendingQuestion{QID: "q1", ActorSiteID: "ask#1", ActorOrdinal: int64Ptr(0), Question: "确认？"}
	orphan := WorkflowRunPendingQuestion{QID: "q2", Question: "无归属"}
	run := &WorkflowRunState{
		RunID: "r1", Status: "running", CurrentPhase: "review",
		Usage:  WorkflowRunUsage{NodesUsed: 2, NodesUnlisted: 3, NodesUnlistedSettled: 1},
		Phases: []WorkflowRunPhase{{Name: "research", Rounds: 1}, {Name: "review", Rounds: 1}},
		Actors: []WorkflowRunActor{
			{SiteID: "ask#1", Ordinal: 0, Name: "分析", Status: "running", PhaseName: "research"},
			{SiteID: "ask#2", Ordinal: 1, Name: "复核", Status: "completed", PhaseName: "review"},
		},
		Nodes: []WorkflowRunNode{
			{SiteID: "n1", Ordinal: 0, Phase: "settled", Outcome: "ok", ActorSiteID: "ask#1", ActorOrdinal: int64Ptr(0), PhaseName: "research"},
			{SiteID: "n2", Ordinal: 1, Phase: "executing", ActorSiteID: "ask#2", ActorOrdinal: int64Ptr(1), PhaseName: "review"},
			{SiteID: "w1", Ordinal: 2, Phase: "settled", Kind: "world-read", PhaseName: "research"},
		},
		PendingQuestions: []WorkflowRunPendingQuestion{question, orphan},
		UnlistedByPhase:  []WorkflowRunUnlistedPhase{{PhaseName: "research", Actors: 2, ActorsSettled: 1, Settled: 2}},
	}
	model := BuildWorkflowTimeline(run, nil)
	if model.PhaseSource != "entered" || len(model.Stations) != 2 {
		t.Fatalf("站点顺序错误: %+v", model)
	}
	if model.Stations[0].Questions[0].QID != "q1" {
		t.Fatalf("问题应挂到 actor 所在阶段: %+v", model.Stations[0])
	}
	if len(model.OrphanQuestions) != 1 || model.OrphanQuestions[0].QID != "q2" {
		t.Fatalf("孤儿问题错误: %+v", model.OrphanQuestions)
	}
	if !model.Stations[0].HasWorkspace || model.Stations[0].UnlistedActors != 2 {
		t.Fatalf("workspace/unlisted 计数错误: %+v", model.Stations[0])
	}
	if model.RunningIndex != 1 || model.Stations[1].Status != WorkflowStepRunning {
		t.Fatalf("运行阶段错误: %+v", model)
	}
}

func TestBuildWorkflowTimelineGraphOrder(t *testing.T) {
	graph := &WorkflowCausalityGraph{Phases: []WorkflowGraphPhase{
		{ID: "p1", Name: "准备"}, {ID: "p2", Name: "执行"},
	}}
	run := &WorkflowRunState{RunID: "r", Status: "completed", Phases: []WorkflowRunPhase{{Name: "执行", Rounds: 1}}}
	model := BuildWorkflowTimeline(run, graph)
	if !model.GraphPhased || len(model.Stations) != 2 || model.Stations[0].Name != "准备" {
		t.Fatalf("图阶段顺序错误: %+v", model)
	}
	if model.Stations[1].Status != WorkflowStepDone {
		t.Fatalf("已进入且无节点的阶段应为完成: %+v", model.Stations[1])
	}
}

func int64Ptr(value int64) *int64 { return &value }
