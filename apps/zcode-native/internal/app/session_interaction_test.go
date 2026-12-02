package app

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"zcode-native/internal/contracts"
)

const interactionTestDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

type interactionGateway struct {
	mu        sync.Mutex
	envelopes []contracts.CommandEnvelope
	ack       contracts.CommandAck
	fail      bool
}

func (g *interactionGateway) SubmitCommand(_ context.Context, _ contracts.AttachmentTarget, envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
	g.mu.Lock()
	g.envelopes = append(g.envelopes, envelope)
	ack, fail := g.ack, g.fail
	g.mu.Unlock()
	if fail {
		return contracts.CommandAck{}, errors.New("offline")
	}
	ack.CommandID = envelope.CommandID
	if ack.Status == "" {
		ack.Status = contracts.AckAccepted
	}
	return ack, nil
}

func (g *interactionGateway) QueryCommands(_ context.Context, _ contracts.AttachmentTarget, _ contracts.CommandsQueryParams) (contracts.CommandsQueryResult, error) {
	return contracts.CommandsQueryResult{}, nil
}

func interactionTarget() contracts.AttachmentTarget {
	return contracts.AttachmentTarget{WorkspacePath: "F:/w", SessionID: "s1"}
}

func TestResolveInteractionSubmitsAnswer(t *testing.T) {
	gateway := &interactionGateway{}
	controller := NewSessionCommandController(gateway, nil, nil)
	outcome, err := controller.ResolveInteraction(context.Background(), interactionTarget(), "i1",
		contracts.InteractionAnswer{OptionID: "allowOnce", FreeText: "ok"})
	if err != nil || outcome.Status != InteractionAccepted {
		t.Fatalf("应答失败: %+v %v", outcome, err)
	}
	if len(gateway.envelopes) != 1 {
		t.Fatalf("应提交一条命令: %d", len(gateway.envelopes))
	}
	envelope := gateway.envelopes[0]
	if envelope.Type != contracts.CommandResolveInteraction || envelope.BaseRevision != nil ||
		envelope.SessionID == nil || *envelope.SessionID != "s1" {
		t.Fatalf("信封形状错误: %+v", envelope)
	}
	var payload contracts.ResolveInteractionPayload
	if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
		t.Fatalf("payload 解码失败: %v", err)
	}
	if payload.InteractionID != "i1" || payload.Answer.OptionID != "allowOnce" || payload.Answer.FreeText != "ok" {
		t.Fatalf("payload 字段错误: %+v", payload)
	}
}

func TestResolveInteractionAckMapping(t *testing.T) {
	cases := []struct {
		name   string
		ack    contracts.CommandAck
		fail   bool
		status InteractionStatus
	}{
		{name: "duplicate", ack: contracts.CommandAck{Status: contracts.AckDuplicate}, status: InteractionAccepted},
		{name: "noop", ack: contracts.CommandAck{Status: contracts.AckNoop, ReasonCode: "proto.alreadyResolved"}, status: InteractionAccepted},
		{name: "rejected", ack: contracts.CommandAck{Status: contracts.AckRejected, ReasonCode: "guard.x"}, status: InteractionRejected},
		{name: "stale", ack: contracts.CommandAck{Status: contracts.AckStale, ReasonCode: "stale"}, status: InteractionStale},
		{name: "failed", ack: contracts.CommandAck{Status: contracts.AckFailed, ReasonCode: "fault"}, status: InteractionFailed},
		{name: "transport", fail: true, status: InteractionUnknown},
	}
	for _, tc := range cases {
		gateway := &interactionGateway{ack: tc.ack, fail: tc.fail}
		controller := NewSessionCommandController(gateway, nil, nil)
		outcome, err := controller.ResolveInteraction(context.Background(), interactionTarget(), "i1",
			contracts.InteractionAnswer{OptionID: "allowOnce"})
		if err != nil || outcome.Status != tc.status {
			t.Fatalf("%s: %+v %v", tc.name, outcome, err)
		}
	}
	if _, err := NewSessionCommandController(nil, nil, nil).ResolveInteraction(
		context.Background(), interactionTarget(), "i1", contracts.InteractionAnswer{OptionID: "x"}); err == nil {
		t.Fatal("无网关应报错")
	}
	if _, err := NewSessionCommandController(&interactionGateway{}, nil, nil).ResolveInteraction(
		context.Background(), interactionTarget(), "i1", contracts.InteractionAnswer{}); err == nil {
		t.Fatal("空应答应报错")
	}
}

func interactionReview() contracts.WorkspaceHookReview {
	return contracts.WorkspaceHookReview{
		Kind: "workspaceHookReview", ReviewFlowID: "flow-1", Generation: 1, InteractionID: "hook-1",
		SessionID: "s1", TaskID: "t1", RunID: "r1", WorkspaceIdentity: "w1", WorkspaceLabel: "demo",
		BundleDigest: interactionTestDigest,
		Items: []contracts.HookReviewItem{
			{ReviewItemID: "item-1", Event: "PreToolUse", TrustState: "pending_trust"},
		},
	}
}

func TestInteractionHookCommands(t *testing.T) {
	gateway := &interactionGateway{}
	controller := NewSessionCommandController(gateway, nil, nil)
	review := interactionReview()
	if _, err := controller.RespondWorkspaceHookReview(context.Background(), interactionTarget(), review,
		[]string{"missing"}); err == nil {
		t.Fatal("未知审查项应拒绝且不提交")
	}
	if len(gateway.envelopes) != 0 {
		t.Fatalf("非法请求不应提交: %d", len(gateway.envelopes))
	}
	if _, err := controller.RespondWorkspaceHookReview(context.Background(), interactionTarget(), review,
		[]string{"item-1"}); err != nil {
		t.Fatalf("信任失败: %v", err)
	}
	if _, err := controller.ToggleWorkspaceHookReviewItem(context.Background(), interactionTarget(), review,
		"item-1", false); err != nil {
		t.Fatalf("启停失败: %v", err)
	}
	revoke, err := contracts.NewRevokeWorkspaceHookTrustPayload(review, []string{"item-1"})
	if err != nil {
		t.Fatalf("撤销 payload 失败: %v", err)
	}
	if _, err := controller.RevokeWorkspaceHookTrust(context.Background(), interactionTarget(), revoke); err != nil {
		t.Fatalf("撤销失败: %v", err)
	}
	if _, err := controller.RequestWorkspaceHookReview(context.Background(), interactionTarget(), "w1",
		interactionTestDigest); err != nil {
		t.Fatalf("请求审核失败: %v", err)
	}
	if len(gateway.envelopes) != 4 {
		t.Fatalf("命令数量错误: %d", len(gateway.envelopes))
	}
	types := []contracts.CommandType{
		contracts.CommandRespondWorkspaceHookReview,
		contracts.CommandToggleWorkspaceHookReviewItem,
		contracts.CommandRevokeWorkspaceHookTrust,
		contracts.CommandRequestWorkspaceHookReview,
	}
	for index, typ := range types {
		if gateway.envelopes[index].Type != typ {
			t.Fatalf("第 %d 条命令类型错误: %s", index, gateway.envelopes[index].Type)
		}
	}
	var respond contracts.RespondWorkspaceHookReviewPayload
	if err := json.Unmarshal(gateway.envelopes[0].Payload, &respond); err != nil {
		t.Fatalf("信任 payload 解码失败: %v", err)
	}
	if respond.Decision.Action != "trust_selected" || len(respond.Decision.ReviewItemIDs) != 1 {
		t.Fatalf("信任 payload 字段错误: %+v", respond)
	}
	if _, err := controller.RespondWorkspaceHookReview(context.Background(),
		contracts.AttachmentTarget{WorkspacePath: "F:/w", SessionID: "other"}, review,
		[]string{"item-1"}); err == nil {
		t.Fatal("会话不一致应拒绝")
	}
}

func TestInteractionGettersFromProjection(t *testing.T) {
	controller := NewSessionCommandController(&interactionGateway{}, nil, nil)
	frame := []byte(`{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":5,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":5,"revision":1,"control":{"canStop":false},"inputRouting":{"mode":"startNow"},
		"config":{"followupMode":"queue"},"queue":{"items":[],"autoDrain":true},
		"pendingInteractions":[{"interactionId":"i1","kind":"permission","anchorRowId":null,"createdAt":1,
		"payload":{"kind":"permission","toolCallId":"tc","toolName":"Bash","summary":"run",
		"options":[{"optionId":"allowOnce","label":"Allow","kind":"allowOnce"}]}}],
		"workspaceHookAdmission":{"pendingCount":3,"bundleDigest":"` + interactionTestDigest + `"},
		"rows":{"window":[]}}}}`)
	if !controller.IngestConversationFrame("s1", frame) {
		t.Fatal("帧应生效")
	}
	interactions := controller.PendingInteractions("s1")
	if len(interactions) != 1 || interactions[0].Permission == nil {
		t.Fatalf("交互快照错误: %+v", interactions)
	}
	admission := controller.HookAdmission("s1")
	if admission == nil || admission.PendingCount != 3 {
		t.Fatalf("软门禁快照错误: %+v", admission)
	}
	delta := []byte(`{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":5,"toSeq":6,
		"payload":{"kind":"deltas","deltas":[{"op":"state.updated","patch":{"revision":2,
		"pendingInteractions":[],"workspaceHookAdmission":null}}]}}`)
	if !controller.IngestConversationFrame("s1", delta) {
		t.Fatal("补丁应生效")
	}
	if len(controller.PendingInteractions("s1")) != 0 || controller.HookAdmission("s1") != nil {
		t.Fatal("补丁应清空交互与软门禁")
	}
}
