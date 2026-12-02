package workbench

import (
	"context"
	"testing"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

func TestParseGoalCommand(t *testing.T) {
	cases := []struct {
		text      string
		kind      goalCommandKind
		objective string
	}{
		{"/goal ship it", goalCommandSend, "ship it"},
		{"/target  ship  it ", goalCommandSend, "ship  it"},
		{"/GOAL replace new target", goalCommandSend, "new target"},
		{"/goal resume", goalCommandResume, ""},
		{"/goal pause", goalCommandUnsupported, ""},
		{"/goal", goalCommandEmpty, ""},
		{"ship it", goalCommandNone, ""},
		{"/other ship", goalCommandNone, ""},
	}
	for _, tc := range cases {
		got := parseGoalCommand(tc.text)
		if got.Kind != tc.kind || got.Objective != tc.objective {
			t.Fatalf("%q 解析错误: %+v", tc.text, got)
		}
	}
}

type staticCommandGateway struct {
	envelope contracts.CommandEnvelope
}

func (g *staticCommandGateway) SubmitCommand(_ context.Context, _ contracts.AttachmentTarget, envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
	g.envelope = envelope
	return contracts.CommandAck{CommandID: envelope.CommandID, Status: contracts.AckAccepted, RevisionAtDecision: 3}, nil
}

func (g *staticCommandGateway) QueryCommands(context.Context, contracts.AttachmentTarget, contracts.CommandsQueryParams) (contracts.CommandsQueryResult, error) {
	return contracts.CommandsQueryResult{}, nil
}

func TestIntentForFallsBackToSessionConfig(t *testing.T) {
	commands := app.NewSessionCommandController(&staticCommandGateway{}, nil, nil)
	frame := `{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":1,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":1,"revision":2,"control":{"canStop":false},"inputRouting":{"mode":"enqueue"},
		"config":{"provider":"p","model":"m","thought":"high","followupMode":"queue","mode":"edit","planEnabled":true},
		"queue":{"items":[],"autoDrain":true},
		"rows":{"window":[],"totalCount":0,"firstRowId":null}}}}`
	commands.IngestConversationFrame("s1", []byte(frame))
	view := New(Deps{Commands: commands, Drafts: app.NewDraftController(nil, nil), Shortcuts: app.NewShortcutController(nil)})
	scope := contracts.NewDraftScope(contracts.PaneWorkspaceScope{WorkspacePath: "/w"}, "s1")
	intent, err := view.intentFor(scope, contracts.ComposerDraft{})
	if err != nil {
		t.Fatalf("应回退会话配置: %v", err)
	}
	if intent.ModelSelection.ProviderID != "p" || intent.ModelSelection.Options == nil ||
		intent.ModelSelection.Options.ReasoningLevel != "high" {
		t.Fatalf("模型回退错误: %+v", intent)
	}
	if intent.Mode != "edit" || !intent.PlanEnabled {
		t.Fatalf("模式/Plan 回退错误: %+v", intent)
	}
}

func TestEnsureDraftIntentSeedsOnce(t *testing.T) {
	commands := app.NewSessionCommandController(&staticCommandGateway{}, nil, nil)
	frame := `{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":1,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":1,"revision":2,"control":{"canStop":false},"inputRouting":{"mode":"enqueue"},
		"config":{"provider":"p","model":"m","thought":"high","followupMode":"queue","mode":"yolo","planEnabled":true},
		"queue":{"items":[],"autoDrain":true},
		"rows":{"window":[],"totalCount":0,"firstRowId":null}}}}`
	commands.IngestConversationFrame("s1", []byte(frame))
	drafts := app.NewDraftController(nil, nil)
	view := New(Deps{Commands: commands, Drafts: drafts, Shortcuts: app.NewShortcutController(nil)})
	scope := contracts.NewDraftScope(contracts.PaneWorkspaceScope{WorkspacePath: "/w"}, "s1")
	view.ensureDraftIntent(scope)
	draft := drafts.Snapshot(scope)
	if draft.ModelSelection == nil || draft.ModelSelection.ProviderID != "p" ||
		draft.Mode != contracts.ComposerModeYolo || !draft.PlanEnabled {
		t.Fatalf("草稿播种错误: %+v", draft)
	}
	// 用户改为 edit 后，再次播种不得覆盖。
	drafts.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.Mode = contracts.ComposerModeEdit
		return draft
	})
	view.ensureDraftIntent(scope)
	if got := drafts.Snapshot(scope).Mode; got != contracts.ComposerModeEdit {
		t.Fatalf("用户选择被覆盖: %s", got)
	}
}
