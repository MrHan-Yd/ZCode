package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
)

func statusPanelFrame() []byte {
	return []byte(`{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":2,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":2,"revision":3,"control":{"canStop":true,"activeWorks":[{"kind":"primaryTurn","foregroundExecutionId":"exec-1","startedAt":1}]},
		"inputRouting":{"mode":"enqueue"},
		"config":{"provider":"p","model":"m","thought":"high","thoughtLevels":["low","high"],"followupMode":"queue","mode":"build"},
		"availability":{"pauseGoal":{"allowed":true},"resumeGoal":{"allowed":false}},
		"usage":{"contextWindow":{"usedTokens":50,"maxTokens":500},"cumulative":{"inputTokens":1,"outputTokens":2,"cacheReadTokens":0,"cacheWriteTokens":0}},
		"goal":{"targetId":"t","objective":"目标内容","timeUsedSeconds":5,"status":"active","iteration":1,
			"verifications":[],"iterations":[]},
		"plan":{"items":[{"id":"i","content":"完成实现","status":"inProgress"}],"updatedAt":1},
		"subagents":{"revision":1,"childSessionIds":["c1"],"endedTotal":0,
			"running":[{"childSessionId":"c1","agentId":"agent-1","subagentType":"Explore","title":"探索","status":"running"}]},
		"queue":{"items":[],"autoDrain":true},
		"rows":{"window":[],"totalCount":0,"firstRowId":null}}}}`)
}

func TestStatusPanelAutoOpenAndCollapse(t *testing.T) {
	commands := app.NewSessionCommandController(nil, nil, nil)
	commands.IngestConversationFrame("s1", statusPanelFrame())
	view := New(Deps{
		Commands: commands, Shortcuts: app.NewShortcutController(nil),
		Palette: func() theme.Palette { return theme.ZaiLight() },
	})
	scope := contracts.NewDraftScope(contracts.PaneWorkspaceScope{WorkspacePath: "/w"}, "s1")
	tester := ui.NewTester(func(c *ui.Context) {
		view.statusPanel(c, view.palette(), "pane-1", scope, "s1", true)
	}, 700, 500)
	tester.Frame()
	key := statusKey("pane-1", "s1")
	if view.state.status.open[key] {
		t.Fatal("未发送前不应自动展开")
	}
	view.markStatusAutoOpen("pane-1", "s1")
	tester.Frame()
	if !view.state.status.open[key] {
		t.Fatal("接纳发送后应自动展开")
	}
	// 关闭只影响视图，不触发停止命令。
	view.state.status.open[key] = false
	tester.Frame()
	if view.state.status.open[key] {
		t.Fatal("关闭后不应再次自动展开")
	}
}

func TestGoalSectionHonorsAvailability(t *testing.T) {
	commands := app.NewSessionCommandController(nil, nil, nil)
	commands.IngestConversationFrame("s1", statusPanelFrame())
	goal := commands.Goal("s1")
	if goal == nil || !goal.Pausable() {
		t.Fatalf("目标应可暂停: %+v", goal)
	}
	availability, ok := commands.SessionAvailability("s1")
	if !ok || !availability.PauseGoal.Allowed || availability.ResumeGoal.Allowed {
		t.Fatalf("可用性错误: %+v %v", availability, ok)
	}
}
