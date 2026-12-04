package workbench

import (
	"context"
	"sync"
	"testing"
	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

type settingsFollowupGateway struct {
	uiCommandGateway
	muCalls sync.Mutex
	calls   []contracts.CommandEnvelope
}

func (g *settingsFollowupGateway) SubmitCommand(_ context.Context, _ contracts.AttachmentTarget, envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
	g.muCalls.Lock()
	g.calls = append(g.calls, envelope)
	g.muCalls.Unlock()
	return contracts.CommandAck{CommandID: envelope.CommandID, Status: contracts.AckAccepted, RevisionAtDecision: 4}, nil
}
func (g *settingsFollowupGateway) count() int {
	g.muCalls.Lock()
	defer g.muCalls.Unlock()
	return len(g.calls)
}
func TestSettingsFollowupSyncUsesExistingCASAndDoesNotRewriteProjection(t *testing.T) {
	service := newSettingsUIService()
	service.settings.ZcodeInteractionBehavior = "guide"
	settings := settingsUITestController(t, service)
	gateway := &settingsFollowupGateway{}
	commands := app.NewSessionCommandController(gateway, nil, nil)
	t.Cleanup(commands.Close)
	deps := testDeps()
	deps.Settings = settings
	deps.Commands = commands
	view := New(deps)
	target := contracts.AttachmentTarget{WorkspacePath: "/tmp/shared", WorkspaceIdentity: "realm-a", SessionID: "s1"}
	view.syncSettingsFollowupTarget(target)
	if gateway.count() != 0 {
		t.Fatal("没有会话投影不能同步")
	}
	commands.IngestSessionState(contracts.SessionCommandState{SessionID: "s1", Revision: 3, LogEpoch: "e1", Routing: contracts.RoutingChoice, FollowupMode: contracts.FollowupQueue})
	for i := 0; i < 5; i++ {
		view.syncSettingsFollowupTarget(target)
	}
	waitSettingsUI(t, func() bool { view.drainSettingsFollowupResults(); return gateway.count() == 1 })
	for i := 0; i < 5; i++ {
		view.syncSettingsFollowupTarget(target)
		view.drainSettingsFollowupResults()
	}
	if gateway.count() != 1 {
		t.Fatal("同revision或ACK-only重复提交")
	}
	state, _ := commands.SessionState("s1")
	if state.FollowupMode != contracts.FollowupQueue || state.Routing != contracts.RoutingChoice {
		t.Fatal("ACK不得改写followup/held投影")
	}
	gateway.muCalls.Lock()
	envelope := gateway.calls[0]
	gateway.muCalls.Unlock()
	if envelope.Type != contracts.CommandSetFollowupMode || envelope.BaseRevision == nil || *envelope.BaseRevision != 3 {
		t.Fatalf("未使用既有CAS=%+v", envelope)
	}
	commands.IngestSessionState(contracts.SessionCommandState{SessionID: "s1", Revision: 5, LogEpoch: "e1", Routing: contracts.RoutingReject, FollowupMode: contracts.FollowupGuide})
	view.syncSettingsFollowupTarget(target)
	if gateway.count() != 1 {
		t.Fatal("匹配投影仍重复同步")
	}
	if !settings.Update(contracts.SettingsPatch{"zcodeInteractionBehavior": "queue"}) {
		t.Fatal("更改偏好未接受")
	}
	settingsUIWaitSave(t, settings)
	view.syncSettingsFollowupTarget(target)
	waitSettingsUI(t, func() bool { view.drainSettingsFollowupResults(); return gateway.count() == 2 })
	state, _ = commands.SessionState("s1")
	if state.Routing != contracts.RoutingReject || state.FollowupMode != contracts.FollowupGuide {
		t.Fatal("更改偏好不得覆盖reject或ACK伪造生效")
	}
}
