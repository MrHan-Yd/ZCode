package workbench

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

type conversationActionGateway struct {
	mu        sync.Mutex
	envelopes []contracts.CommandEnvelope
	calls     chan string
	stale     bool
	rows      contracts.RowsRangeResult
	preview   contracts.FileRewindPreview
}

func newConversationActionGateway() *conversationActionGateway {
	return &conversationActionGateway{calls: make(chan string, 16)}
}

func (g *conversationActionGateway) SubmitCommand(_ context.Context, _ contracts.AttachmentTarget, envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
	g.mu.Lock()
	g.envelopes = append(g.envelopes, envelope)
	stale := g.stale
	g.mu.Unlock()
	g.notify(string(envelope.Type))
	status := contracts.AckAccepted
	reason := ""
	if stale {
		status = contracts.AckStale
		reason = "guard.stale"
	}
	ack := contracts.CommandAck{
		CommandID: envelope.CommandID, Status: status, ReasonCode: reason, RevisionAtDecision: 2,
	}
	if stale {
		return ack, nil
	}
	switch envelope.Type {
	case contracts.CommandForkAssistant:
		ack.Result = &contracts.CommandResult{Type: "forkAssistant", SessionID: "child-1"}
	case contracts.CommandEditUserQuery:
		ack.Result = &contracts.CommandResult{
			Type: "editUserQuery", Disposition: "rewind", SessionID: "s1",
		}
	case contracts.CommandApplyFileRewind:
		ack.Result = &contracts.CommandResult{
			Type: "applyFileRewind", Applied: true, Response: "已恢复 2 个文件", Preview: &g.preview,
		}
	}
	return ack, nil
}

func (g *conversationActionGateway) QueryCommands(context.Context, contracts.AttachmentTarget, contracts.CommandsQueryParams) (contracts.CommandsQueryResult, error) {
	return contracts.CommandsQueryResult{}, nil
}

func (g *conversationActionGateway) RowsRange(_ context.Context, _ contracts.AttachmentTarget, _ contracts.RowsRangeParams) (contracts.RowsRangeResult, error) {
	g.notify("rowsRange")
	return g.rows, nil
}

func (g *conversationActionGateway) PreviewFileRewind(_ context.Context, _ contracts.AttachmentTarget, _ string, _ contracts.ConversationRowTarget, _ int64, _ string) (contracts.FileRewindPreview, error) {
	g.notify("preview")
	return g.preview, nil
}

func (g *conversationActionGateway) OrchestrationState(context.Context, contracts.AttachmentTarget, contracts.OrchestrationStateParams) (contracts.OrchestrationStateResult, error) {
	return contracts.OrchestrationStateResult{
		Config: contracts.OrchestrationConfigState{MaxConcurrency: contracts.OrchestrationDefaultMaxConcurrency},
	}, nil
}

func (g *conversationActionGateway) notify(call string) {
	select {
	case g.calls <- call:
	default:
	}
}

func (g *conversationActionGateway) wait(t *testing.T, call string) {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case got := <-g.calls:
			if got == call {
				return
			}
		case <-deadline:
			t.Fatalf("等待 %s 超时", call)
		}
	}
}

func (g *conversationActionGateway) lastEnvelope() contracts.CommandEnvelope {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.envelopes) == 0 {
		return contracts.CommandEnvelope{}
	}
	return g.envelopes[len(g.envelopes)-1]
}

func actionRows() string {
	answer := "# 标题\\n\\n- [x] 完成\\n\\n" + "```go\\nfmt.Println(1)\\n```" +
		"\\n\\n[坏链接](javascript:alert(1))\\n\\n[源码](src/main.ts)"
	return strings.Join([]string{
		`{"rowId":1,"turnId":"t1","kind":"turnHeader","entityId":"turn-1","origin":"userInput",` +
			`"state":"completedSuccess","activeMs":1000,` +
			`"actions":{"canRetry":true,"canRewindFiles":true}}`,
		`{"rowId":2,"turnId":"t1","kind":"userInput","entityId":"user-1","origin":"realUser",` +
			`"text":"原始问题","actions":{"canEdit":true}}`,
		`{"rowId":3,"turnId":"t1","kind":"assistantText","entityId":"answer-1","state":"complete",` +
			`"feedback":"like","text":"` + answer + `","actions":{"canFork":true}}`,
	}, ",")
}

func setupActionConversation(t *testing.T, gateway *conversationActionGateway, frame []byte) (*View, *ui.Tester) {
	t.Helper()
	controller := app.NewSessionCommandController(gateway, nil, nil)
	deps := testDeps()
	deps.Commands = controller
	deps.Shortcuts = app.NewShortcutControllerForPlatform(nil, false)
	scope := contracts.WorkspaceScope{
		WorkspacePath: "/tmp/nd18-actions", WorkspacePurpose: contracts.WorkspacePurposeProject,
	}
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatalf("登记 workspace 失败: %v", err)
	}
	view := New(deps)
	if !deps.Layout.BindDraftLeafSession(contracts.PrimaryPaneID,
		contracts.PaneWorkspaceScope{WorkspacePath: scope.WorkspacePath}, "s1") {
		t.Fatal("绑定会话失败")
	}
	if !controller.IngestConversationFrame("s1", frame) {
		t.Fatal("会话帧未生效")
	}
	tester := ui.NewTester(view.Content, 1400, 2200)
	tester.Frame()
	return view, tester
}

func TestConversationMarkdownActionsAndCopy(t *testing.T) {
	gateway := newConversationActionGateway()
	_, tester := setupActionConversation(t, gateway, nd17ConversationFrame(actionRows()))
	for _, label := range []string{
		"标题", "完成", "复制代码", "复制 Markdown", "复制纯文本",
		"分叉会话", "编辑提问", "重试此轮", "回滚文件", "👍 已赞", "坏链接（不安全的链接已禁用）",
		"📄 源码",
	} {
		if !tester.HasText(label) {
			t.Fatalf("缺少 %q：%v", label, tester.Texts())
		}
	}
	if err := tester.Click("复制 Markdown"); err != nil {
		t.Fatalf("复制 Markdown 失败: %v", err)
	}
	tester.Frame()
	if !strings.Contains(tester.Clipboard(), "# 标题") {
		t.Fatalf("剪贴板缺少 Markdown：%q", tester.Clipboard())
	}
	if err := tester.Click("复制代码"); err != nil {
		t.Fatalf("复制代码失败: %v", err)
	}
	tester.Frame()
	if !strings.Contains(tester.Clipboard(), "fmt.Println(1)") {
		t.Fatalf("剪贴板缺少代码：%q", tester.Clipboard())
	}
}

func TestConversationContextMenuCopiesTurn(t *testing.T) {
	gateway := newConversationActionGateway()
	view, tester := setupActionConversation(t, gateway, nd17ConversationFrame(actionRows()))
	if err := tester.RightClick("标题"); err != nil {
		t.Fatalf("右键消息失败: %v", err)
	}
	if err := tester.ChooseMenuItem("复制整轮"); err != nil {
		t.Fatalf("选择复制整轮失败: %v", err)
	}
	tester.Frame()
	if !strings.Contains(tester.Clipboard(), "原始问题") {
		t.Fatalf("整轮复制缺少用户输入：%q", tester.Clipboard())
	}
	_ = view
}

func TestConversationForkBindsChildSession(t *testing.T) {
	gateway := newConversationActionGateway()
	view, tester := setupActionConversation(t, gateway, nd17ConversationFrame(actionRows()))
	if err := tester.Click("分叉会话"); err != nil {
		t.Fatalf("点击分叉失败: %v", err)
	}
	gateway.wait(t, "forkAssistant")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		binding := view.deps.Layout.PaneLayout().Panes[contracts.PrimaryPaneID]
		if binding.SessionID == "child-1" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if binding := view.deps.Layout.PaneLayout().Panes[contracts.PrimaryPaneID]; binding.SessionID != "child-1" {
		t.Fatalf("分叉后未绑定 child session：%+v message=%q", binding, view.state.conversation.actionMessage)
	}
	envelope := gateway.lastEnvelope()
	if envelope.Type != contracts.CommandForkAssistant || envelope.BaseRevision == nil ||
		envelope.BaseLogEpoch == nil || *envelope.BaseLogEpoch != "e1" {
		t.Fatalf("分叉信封缺少 CAS 水位：%+v", envelope)
	}
}

func TestConversationEditAndRewindFlows(t *testing.T) {
	gateway := newConversationActionGateway()
	gateway.preview = contracts.FileRewindPreview{
		CanApply:  true,
		SafeFiles: []contracts.FileRewindSafeFile{{Action: "restore", Path: "a.txt"}},
	}
	_, tester := setupActionConversation(t, gateway, nd17ConversationFrame(actionRows()))
	if err := tester.Click("编辑提问"); err != nil {
		t.Fatalf("打开编辑失败: %v", err)
	}
	tester.Frame()
	if err := tester.Click("保存并重跑（保留文件）"); err != nil {
		t.Fatalf("提交编辑失败: %v", err)
	}
	gateway.wait(t, "editUserQuery")
	tester.Frame()
	if !tester.HasText("已替换该轮并回滚文件") {
		t.Fatalf("编辑结果缺失：%v", tester.Texts())
	}
	envelope := gateway.lastEnvelope()
	if envelope.Type != contracts.CommandEditUserQuery ||
		!strings.Contains(string(envelope.Payload), `"workspaceMode":"preserve"`) {
		t.Fatalf("编辑 payload 错误：%s", string(envelope.Payload))
	}

	if err := tester.Click("回滚文件"); err != nil {
		t.Fatalf("打开回滚失败: %v", err)
	}
	gateway.wait(t, "preview")
	tester.Frame()
	if !tester.HasText("可回滚") || !tester.HasText("可恢复 · a.txt") {
		t.Fatalf("回滚预检未展示：%v", tester.Texts())
	}
	if err := tester.Click("确认回滚"); err != nil {
		t.Fatalf("确认回滚失败: %v", err)
	}
	gateway.wait(t, "applyFileRewind")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if tester.HasText("已恢复 2 个文件") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("回滚结果缺失：%v", tester.Texts())
}

func TestConversationStaleActionShowsExpired(t *testing.T) {
	gateway := newConversationActionGateway()
	gateway.stale = true
	_, tester := setupActionConversation(t, gateway, nd17ConversationFrame(actionRows()))
	if err := tester.Click("重试此轮"); err != nil {
		t.Fatalf("点击重试失败: %v", err)
	}
	gateway.wait(t, "retryTurn")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if tester.HasText("重试已过期（会话已更新），请重新操作") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("stale 未显示：%v", tester.Texts())
}

func TestConversationFindAndLoadOlder(t *testing.T) {
	gateway := newConversationActionGateway()
	gateway.rows = contracts.RowsRangeResult{
		Rows: []contracts.ConversationRow{{
			RowID: 1, TurnID: "t0", Kind: contracts.RowUserInput,
			Origin: "realUser", Text: "更早的问题",
		}},
		AtSeq: 5, AtRevision: 1, AtLogEpoch: "e1", HasMore: false,
	}
	frame := []byte(`{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":10,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":10,"revision":1,"control":{"canStop":false},"inputRouting":{"mode":"startNow"},
		"config":{"followupMode":"queue"},"queue":{"items":[],"autoDrain":true},
		"rows":{"window":[` + actionRows() + `],"totalCount":20,"firstRowId":10}}}}`)
	_, tester := setupActionConversation(t, gateway, frame)
	tester.Key(ui.Ctrl, ui.KeyF)
	tester.Frame()
	tester.Type("原始问题")
	tester.Frame()
	if !tester.HasText("在已加载消息中匹配 1 处（历史边界内）") {
		t.Fatalf("查找命中数缺失：%v", tester.Texts())
	}
	if err := tester.Click("加载更早消息"); err != nil {
		t.Fatalf("点击加载更早失败: %v", err)
	}
	gateway.wait(t, "rowsRange")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if tester.HasText("更早的问题") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("历史行未合并：%v", tester.Texts())
}
