package app

import (
	"context"
	"testing"

	"zcode-native/internal/contracts"
)

func TestCreateSelectionSideSessionBindsChild(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{
			CommandID: envelope.CommandID, Status: contracts.AckAccepted,
			Result: &contracts.CommandResult{Type: "createSelectionSideSession", SessionID: "child-1"},
		}, nil
	}
	controller := newTestController(gateway, nil)
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "parent-1"}
	outcome, err := controller.CreateSelectionSideSession(context.Background(), target,
		contracts.CreateSelectionSideSessionPayload{})
	if err != nil {
		t.Fatalf("创建侧聊失败: %v", err)
	}
	if outcome.Status != SubmitCreated || outcome.SessionID != "child-1" {
		t.Fatalf("侧聊结论错误: %+v", outcome)
	}
	if types := gateway.submittedTypes(); len(types) != 1 ||
		types[0] != contracts.CommandCreateSelectionSideSession {
		t.Fatalf("命令类型错误: %v", types)
	}
	if envelope := gateway.submits[0].envelope; envelope.SessionID == nil ||
		*envelope.SessionID != "parent-1" {
		t.Fatalf("createSelectionSideSession 应指向父会话: %+v", envelope)
	}
	if pending := controller.PendingFor(target, &target.SessionID); len(pending) != 0 {
		t.Fatalf("有终局 ACK 的侧聊命令不应保留账本: %+v", pending)
	}
	if _, ok := controller.SessionState("child-1"); !ok {
		t.Fatalf("child 状态骨架应登记")
	}
}

func TestSubmitSendTextCarriesSharedContextRef(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{
			CommandID: envelope.CommandID, Status: contracts.AckAccepted,
			Result: &contracts.CommandResult{
				Type: "inputAccepted", Delivery: contracts.DeliveryStartNow, InputID: envelope.CommandID,
			},
		}, nil
	}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 2, Routing: contracts.RoutingStartNow,
	})
	reference, err := contracts.NewSharedContextRef("ctx-1")
	if err != nil {
		t.Fatalf("构造 context ref 失败: %v", err)
	}
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	if _, err := controller.Submit(context.Background(), SubmitRequest{
		Target: target, Text: "继续", Intent: testIntent(t),
		ContextRefs: []contracts.SharedContextRef{reference},
	}); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	payload := decodePayload[contracts.SendTextPayload](t, gateway.submits[0].envelope)
	if len(payload.ContextRefs) != 1 || payload.ContextRefs[0].ContextID != "ctx-1" ||
		payload.ContextRefs[0].Kind != "shared_context_import" {
		t.Fatalf("sendText 未携带 context_refs: %+v", payload.ContextRefs)
	}
}

func TestSubmitRejectsMultipleSharedContextRefs(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 2, Routing: contracts.RoutingStartNow,
	})
	reference, _ := contracts.NewSharedContextRef("ctx-1")
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	if _, err := controller.Submit(context.Background(), SubmitRequest{
		Target: target, Text: "继续", Intent: testIntent(t),
		ContextRefs: []contracts.SharedContextRef{reference, reference},
	}); err == nil {
		t.Fatalf("超过 1 条 context ref 应拒绝")
	}
	if len(gateway.submits) != 0 {
		t.Fatalf("被拒绝的输入不应提交命令")
	}
}
