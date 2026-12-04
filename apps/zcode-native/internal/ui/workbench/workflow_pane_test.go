package workbench

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
)

func workflowRunFrame() []byte {
	return []byte(`{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":2,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":2,"revision":3,"control":{"canStop":true},"inputRouting":{"mode":"enqueue"},
		"config":{"followupMode":"queue"},"queue":{"items":[],"autoDrain":true},
		"rows":{"window":[{"rowId":1,"turnId":"t1","kind":"turnHeader","origin":"workflowLaunch",
			"state":"completedSuccess","workflowLaunch":{"runId":"r1","toolCallId":"launch-1","name":"调研"}}],"totalCount":1,"firstRowId":1},
		"workflowRuns":{"revision":1,"runs":[{"runId":"r1","toolCallId":"launch-1","status":"running",
			"usage":{"spentTokens":10,"nodesUsed":1},
			"actors":[{"siteId":"ask#1","ordinal":0,"name":"分析","status":"running","phaseName":"research","sessionId":"child-1"}],
			"nodes":[{"siteId":"n1","ordinal":0,"phase":"executing","actorSiteId":"ask#1","actorOrdinal":0,"phaseName":"research"}],
			"pendingQuestions":[{"qid":"q1","actorSiteId":"ask#1","actorOrdinal":0,"question":"继续吗？"}],
			"artifacts":[{"id":"a1","kind":"chart","title":"趋势","version":1,"itemCount":2,"primary":true}],
			"phases":[{"name":"research","rounds":1}],"currentPhase":"research",
			"lastEventSequence":5}]}}}}`)
}

func workflowTestView(t *testing.T) *View {
	t.Helper()
	commands := app.NewSessionCommandController(nil, nil, nil)
	commands.IngestConversationFrame("s1", workflowRunFrame())
	return New(Deps{
		Commands: commands, Shortcuts: app.NewShortcutController(nil),
		Palette: func() theme.Palette { return theme.ZaiLight() },
	})
}

func TestWorkflowRunPanelColdLiveRender(t *testing.T) {
	view := workflowTestView(t)
	tab := contracts.SidePaneTab{
		ID: "workflow-run:s1:r1", Type: contracts.SidePaneWorkflowRun,
		ParentSessionID: "s1", SessionID: "s1", RunID: "r1",
	}
	tester := ui.NewTester(func(c *ui.Context) {
		view.workflowRunPanel(c, view.palette(), tab)
	}, 420, 600)
	tester.Frame()
	live, _ := view.workflowRunByID("s1", "r1")
	if live == nil || live.RunID != "r1" {
		t.Fatalf("实时 run 未接入: %+v", live)
	}
}

func TestWorkflowArtifactPresetRender(t *testing.T) {
	view := New(Deps{Shortcuts: app.NewShortcutController(nil), Palette: func() theme.Palette { return theme.ZaiLight() }})
	spec := json.RawMessage(`{"type":"line","x":"t","y":"v"}`)
	items := []contracts.WorkflowRunArtifactDataItem{
		{Sequence: 1, SiteID: "report", Item: json.RawMessage(`{"t":1,"v":2}`)},
		{Sequence: 2, SiteID: "report", Item: json.RawMessage(`{"t":2,"v":3}`)},
	}
	chart := contracts.BuildArtifactPreset("chart", spec, items)
	tableSpec := json.RawMessage(`{"columns":["t","v"],"key":"t"}`)
	table := contracts.BuildArtifactPreset("table", tableSpec, items)
	metricsSpec := json.RawMessage(`{"metrics":["v"]}`)
	metrics := contracts.BuildArtifactPreset("metrics", metricsSpec, items)
	boardSpec := json.RawMessage(`{"key":"t","status":"v","columns":["2","3"]}`)
	board := contracts.BuildArtifactPreset("board", boardSpec, items)
	tester := ui.NewTester(func(c *ui.Context) {
		view.renderArtifactPreset(c, view.palette(), chart)
		view.renderArtifactPreset(c, view.palette(), table)
		view.renderArtifactPreset(c, view.palette(), metrics)
		view.renderArtifactPreset(c, view.palette(), board)
	}, 480, 700)
	tester.Frame()
	if chart.Err != "" || table.Err != "" || metrics.Err != "" || board.Err != "" {
		t.Fatalf("看板模型错误: %+v %+v %+v %+v", chart, table, metrics, board)
	}
}
