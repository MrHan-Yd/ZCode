package workbench

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

func nd17ConversationFrame(rows string) []byte {
	return []byte(`{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":10,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":10,"revision":1,"control":{"canStop":false},"inputRouting":{"mode":"startNow"},
		"config":{"followupMode":"queue"},"queue":{"items":[],"autoDrain":true},
		"rows":{"window":[` + rows + `],"totalCount":7,"firstRowId":1}}}}`)
}

func nd17DeltaFrame(delta string, toSeq int) []byte {
	return []byte(`{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":10,"toSeq":` +
		itoaConversation(toSeq) + `,"payload":{"kind":"deltas","deltas":[` + delta + `]}}`)
}

func itoaConversation(value int) string {
	if value == 0 {
		return "0"
	}
	digits := [12]byte{}
	index := len(digits)
	for value > 0 {
		index--
		digits[index] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[index:])
}

func longToolOutput() string {
	lines := make([]string, 0, 80)
	for index := 0; index < 80; index++ {
		lines = append(lines, "line-"+itoaConversation(index)+"-content")
	}
	return strings.Join(lines, "\n")
}

func nd17ConversationRows(output string) string {
	return strings.Join([]string{
		`{"rowId":1,"turnId":"t1","kind":"turnHeader","origin":"userInput","executionKind":"agent",
			"state":"completedSuccess","activeMs":65000,
			"fileChanges":{"additions":5,"deletions":2,"files":1}}`,
		`{"rowId":2,"turnId":"t1","kind":"userInput","origin":"realUser","text":"帮我检查一下"}`,
		`{"rowId":3,"turnId":"t1","kind":"reasoning","assistantResponseId":"resp1",
			"state":"complete","text":"分析中","durationMs":3000}`,
		`{"rowId":4,"turnId":"t1","kind":"toolCall","assistantResponseId":"resp1",
			"toolCallId":"tc1","toolName":"Bash","status":"success","inputText":"ls",
			"output":{"text":"` + strings.ReplaceAll(output, "\n", `\n`) + `",
			"display":{"kind":"file_diff","filePath":"a.txt","additions":5,"deletions":2},
			"truncated":{"totalBytes":4096,"ref":"out"}}}`,
		`{"rowId":5,"turnId":"t1","kind":"toolCall","assistantResponseId":"resp1",
			"toolCallId":"tc2","toolName":"Read","status":"running","inputText":"b.txt"}`,
		`{"rowId":6,"turnId":"t1","kind":"subagent","subagentType":"Explore","status":"success",
			"summaryText":"找到 3 个入口","childSessionId":"child-1"}`,
		`{"rowId":7,"turnId":"t1","kind":"assistantText","state":"complete","text":"已完成修改。"}`,
		`{"rowId":8,"turnId":"t1","kind":"timelineMarker","lane":"turnTailBoundary",
			"marker":{"type":"retryNotice","attempt":2,"reasonCode":"overloaded"}}`,
	}, ",")
}

func setupConversationView(t *testing.T, rows []byte) (*View, *ui.Tester) {
	t.Helper()
	controller := app.NewSessionCommandController(nil, nil, nil)
	deps := testDeps()
	deps.Commands = controller
	deps.Shortcuts = app.NewShortcutControllerForPlatform(nil, false)
	scope := contracts.WorkspaceScope{
		WorkspacePath:    "/tmp/nd17-conversation",
		WorkspacePurpose: contracts.WorkspacePurposeProject,
	}
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatalf("登记 workspace 失败: %v", err)
	}
	view := New(deps)
	if !deps.Layout.BindDraftLeafSession(contracts.PrimaryPaneID,
		contracts.PaneWorkspaceScope{WorkspacePath: scope.WorkspacePath}, "s1") {
		t.Fatal("绑定会话失败")
	}
	if !controller.IngestConversationFrame("s1", rows) {
		t.Fatal("会话帧未生效")
	}
	tester := ui.NewTester(view.Content, 1400, 2000)
	tester.Frame()
	return view, tester
}

func TestConversationTimelineFoldsWorkAndShowsSummary(t *testing.T) {
	_, tester := setupConversationView(t, nd17ConversationFrame(nd17ConversationRows(longToolOutput())))
	for _, label := range []string{
		"帮我检查一下", "已工作 1 分 5 秒", "已完成修改。",
		"1 个文件已更改 · +5 −2", "重试第 2 次 · overloaded",
	} {
		if !tester.HasText(label) {
			t.Fatalf("缺少文本 %q，实际 %v", label, tester.Texts())
		}
	}
	if tester.HasText("Bash") {
		t.Fatal("折叠态不应渲染工具行")
	}
	if err := tester.Click("展开工作"); err != nil {
		t.Fatalf("展开工作失败: %v", err)
	}
	tester.Frame()
	for _, label := range []string{"并行工具 · 2 · Bash", "Bash", "Read", "展开思考内容", "展开工具", "展开子代理"} {
		if !tester.HasText(label) {
			t.Fatalf("展开后缺少 %q", label)
		}
	}
	if tester.HasText("分析中") {
		t.Fatal("推理应默认收起")
	}
	if err := tester.Click("展开思考内容"); err != nil {
		t.Fatalf("展开思考失败: %v", err)
	}
	tester.Frame()
	if !tester.HasText("分析中") {
		t.Fatal("展开后应显示推理正文")
	}
	if err := tester.Click("展开工具"); err != nil {
		t.Fatalf("展开工具失败: %v", err)
	}
	tester.Frame()
	if !tester.HasText("已省略") {
		t.Fatal("大输出应显示显示限额")
	}
	if !tester.HasText("输出已截断") {
		t.Fatal("终态截断事实必须保留")
	}
	if !tester.HasText("变更 a.txt · +5 −2") {
		t.Fatalf("缺少文件变更明细: %v", tester.Texts())
	}
	if err := tester.Click("查看文件变更"); err != nil {
		t.Fatalf("展开文件变更失败: %v", err)
	}
	tester.Frame()
	if !tester.HasText("a.txt  +5 −2") {
		t.Fatal("文件摘要应列出路径与行数")
	}
	if err := tester.Click("展开子代理"); err != nil {
		t.Fatalf("展开子代理失败: %v", err)
	}
	tester.Frame()
	if !tester.HasText("子会话 child-1") {
		t.Fatal("子代理应展示 childSessionId")
	}
}

func TestConversationTimelineAppliesStreamingDeltaWithoutResettingFold(t *testing.T) {
	view, tester := setupConversationView(t, nd17ConversationFrame(nd17ConversationRows("short")))
	if err := tester.Click("展开工作"); err != nil {
		t.Fatalf("展开工作失败: %v", err)
	}
	tester.Frame()
	if !view.deps.Commands.IngestConversationFrame("s1",
		nd17DeltaFrame(`{"op":"row.delta","rowId":7,"path":"text","append":"继续"}`, 11)) {
		t.Fatal("流式增量未生效")
	}
	tester.Frame()
	if !tester.HasText("已完成修改。继续") {
		t.Fatalf("流式正文未更新: %v", tester.Texts())
	}
	if !tester.HasText("并行工具 · 2 · Bash") {
		t.Fatal("流式增量不应折叠已展开的工作组")
	}
}

func TestConversationTimelineShowsToolErrorWhileFolded(t *testing.T) {
	rows := strings.Join([]string{
		`{"rowId":1,"turnId":"t1","kind":"turnHeader","origin":"userInput","state":"failed"}`,
		`{"rowId":2,"turnId":"t1","kind":"userInput","origin":"realUser","text":"执行"}`,
		`{"rowId":3,"turnId":"t1","kind":"toolCall","toolCallId":"tc","toolName":"Bash",
			"status":"error","inputText":"false","error":{"code":"E1","message":"boom"}}`,
		`{"rowId":4,"turnId":"t1","kind":"assistantText","state":"failed","text":"未能完成。"}`,
	}, ",")
	_, tester := setupConversationView(t, nd17ConversationFrame(rows))
	if !tester.HasText("Bash") {
		t.Fatalf("失败轮应默认展开异常工作历史: %v", tester.Texts())
	}
	if !tester.HasText("错误 · E1: boom") {
		t.Fatalf("失败工具的错误必须可见: %v", tester.Texts())
	}
}
