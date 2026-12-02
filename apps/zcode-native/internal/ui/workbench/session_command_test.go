package workbench

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type uiCommandGateway struct {
	mu             sync.Mutex
	submits        int
	fail           bool
	queryDiscarded bool
}

func (g *uiCommandGateway) SubmitCommand(_ context.Context, _ contracts.AttachmentTarget, envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
	g.mu.Lock()
	g.submits++
	fail := g.fail
	g.mu.Unlock()
	if fail {
		return contracts.CommandAck{}, errors.New("offline")
	}
	if envelope.Type == contracts.CommandCreateSession {
		return contracts.CommandAck{
			CommandID: envelope.CommandID, Status: contracts.AckAccepted, RevisionAtDecision: 2,
			Result: &contracts.CommandResult{Type: "createSession", SessionID: "s-new",
				Input: &contracts.AcceptedInput{Delivery: contracts.DeliveryStartNow, InputID: envelope.CommandID}},
		}, nil
	}
	return contracts.CommandAck{
		CommandID: envelope.CommandID, Status: contracts.AckAccepted, RevisionAtDecision: 2,
		Result: &contracts.CommandResult{Type: "inputAccepted", Delivery: contracts.DeliveryStartNow, InputID: envelope.CommandID},
	}, nil
}

func (g *uiCommandGateway) QueryCommands(_ context.Context, _ contracts.AttachmentTarget, params contracts.CommandsQueryParams) (contracts.CommandsQueryResult, error) {
	g.mu.Lock()
	discarded := g.queryDiscarded
	g.mu.Unlock()
	if !discarded {
		return contracts.CommandsQueryResult{}, nil
	}
	results := make([]contracts.CommandQueryItem, 0, len(params.Commands))
	for _, key := range params.Commands {
		ack := contracts.CommandAck{
			CommandID: key.CommandID, Status: contracts.AckFailed,
			ReasonCode: contracts.ReasonInputDiscardedOnRestart, RevisionAtDecision: 2,
			Result: &contracts.CommandResult{Type: "inputDisposition", Delivery: contracts.DeliveryStartNow},
		}
		results = append(results, contracts.CommandQueryItem{Key: key, Ack: &ack})
	}
	return contracts.CommandsQueryResult{Results: results}, nil
}

var _ ports.CommandGateway = (*uiCommandGateway)(nil)

func seedDraftSubmission(t *testing.T, deps *Deps) {
	t.Helper()
	scope, ok := deps.Workspaces.ActiveScope()
	if !ok {
		t.Fatal("缺少活动 workspace")
	}
	draftScope := contracts.NewDraftScope(contracts.PaneWorkspaceScope{WorkspacePath: scope.WorkspacePath}, "")
	deps.Drafts.Update(draftScope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.ModelSelection = &contracts.DraftModelSelection{ProviderID: "p", ModelID: "m"}
		draft.Mode = contracts.ComposerModeBuild
		return draft
	})
}

func TestDraftAsyncSubmitClearsOnAccepted(t *testing.T) {
	gateway := &uiCommandGateway{}
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		seedDraftSubmission(t, deps)
		deps.Commands = app.NewSessionCommandController(gateway, nil, nil)
	})
	tester.Type("异步发送")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && draftSnapshot(view.deps, scope).Text != "" {
		tester.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if got := draftSnapshot(view.deps, scope).Text; got != "" {
		t.Fatalf("发送成功后草稿应清空: %q", got)
	}
	if gateway.submits != 1 {
		t.Fatalf("应只提交一次: %d", gateway.submits)
	}
	outcome, ok := view.deps.Commands.LastOutcome(contracts.AttachmentTarget{WorkspacePath: scope.WorkspacePath, SessionID: "s-new"})
	if !ok || outcome.Status != app.SubmitCreated || outcome.SessionID != "s-new" {
		t.Fatalf("状态条结论错误: %+v", outcome)
	}
}

func TestDraftAsyncSubmitKeepsDraftOnUnknown(t *testing.T) {
	gateway := &uiCommandGateway{fail: true}
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		seedDraftSubmission(t, deps)
		deps.Commands = app.NewSessionCommandController(gateway, nil, nil)
	})
	tester.Type("保留草稿")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	time.Sleep(20 * time.Millisecond)
	tester.Frame()
	if got := draftSnapshot(view.deps, scope).Text; got != "保留草稿" {
		t.Fatalf("未知结果必须保留草稿: %q", got)
	}
	outcome, ok := view.deps.Commands.LastOutcome(contracts.AttachmentTarget{WorkspacePath: scope.WorkspacePath})
	if !ok || outcome.Status != app.SubmitUnknown {
		t.Fatalf("未知结论错误: %+v", outcome)
	}
}

func TestCommandPanelShowsHeldQueueConfirmation(t *testing.T) {
	gateway := &uiCommandGateway{}
	controller := app.NewSessionCommandController(gateway, nil, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 3, Routing: contracts.RoutingChoice,
		Queue: contracts.QueueState{Items: []contracts.QueueItem{
			{QueueItemID: "q1", DispatchState: contracts.QueueDispatchQueued},
			{QueueItemID: "q2", DispatchState: contracts.QueueDispatchQueued},
		}},
	})
	intent, err := contracts.NewSubmissionIntent(contracts.CommandModelSelection{ProviderID: "p", ModelID: "m"}, "build", false)
	if err != nil {
		t.Fatalf("意图失败: %v", err)
	}
	if _, err := controller.Submit(context.Background(), app.SubmitRequest{
		Target: contracts.AttachmentTarget{WorkspacePath: "/tmp/held", SessionID: "s1"},
		Text:   "hi", Intent: intent,
	}); err != nil {
		t.Fatalf("提交失败: %v", err)
	}

	deps := testDeps()
	if err := deps.Workspaces.AddScope(contracts.WorkspaceScope{
		WorkspacePath: "/tmp/held", WorkspacePurpose: contracts.WorkspacePurposeProject,
	}); err != nil {
		t.Fatalf("登记失败: %v", err)
	}
	if !deps.Layout.BindDraftLeafSession(contracts.PrimaryPaneID, contracts.PaneWorkspaceScope{WorkspacePath: "/tmp/held"}, "s1") {
		t.Fatal("绑定会话失败")
	}
	deps.Commands = controller
	view := New(deps)
	tester := ui.NewTester(view.Content, 1100, 900)
	tester.Frame()
	for _, label := range []string{"清空队列并发送", "保留队列并发送"} {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("缺少 held 确认按钮 %q", label)
		}
	}
}

func TestCommandPanelShowsRecoveryActions(t *testing.T) {
	gateway := &uiCommandGateway{fail: true, queryDiscarded: true}
	controller := app.NewSessionCommandController(gateway, nil, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 1, Routing: contracts.RoutingStartNow,
	})
	intent, err := contracts.NewSubmissionIntent(contracts.CommandModelSelection{ProviderID: "p", ModelID: "m"}, "build", false)
	if err != nil {
		t.Fatalf("意图失败: %v", err)
	}
	target := contracts.AttachmentTarget{WorkspacePath: "/tmp/recover", SessionID: "s1"}
	if _, err := controller.Submit(context.Background(), app.SubmitRequest{Target: target, Text: "hi", Intent: intent}); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if err := controller.Reconcile(context.Background(), target); err != nil {
		t.Fatalf("对账失败: %v", err)
	}

	deps := testDeps()
	if err := deps.Workspaces.AddScope(contracts.WorkspaceScope{
		WorkspacePath: "/tmp/recover", WorkspacePurpose: contracts.WorkspacePurposeProject,
	}); err != nil {
		t.Fatalf("登记失败: %v", err)
	}
	if !deps.Layout.BindDraftLeafSession(contracts.PrimaryPaneID, contracts.PaneWorkspaceScope{WorkspacePath: "/tmp/recover"}, "s1") {
		t.Fatal("绑定会话失败")
	}
	deps.Commands = controller
	view := New(deps)
	tester := ui.NewTester(view.Content, 1100, 900)
	tester.Frame()
	for _, label := range []string{"重发", "忽略"} {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("缺少恢复按钮 %q", label)
		}
	}
}
