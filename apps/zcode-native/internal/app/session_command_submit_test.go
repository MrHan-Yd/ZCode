package app

import (
	"context"
	"errors"
	"testing"

	"zcode-native/internal/contracts"
)

func TestSubmitCreatesSessionWithFirstInput(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return createAck(envelope, "s-new", &contracts.AcceptedInput{Delivery: contracts.DeliveryStartNow, InputID: envelope.CommandID}), nil
	}
	controller := newTestController(gateway, nil)
	target := contracts.AttachmentTarget{WorkspacePath: "/w", WorkspaceIdentity: "id-1"}
	outcome, err := controller.Submit(context.Background(), SubmitRequest{
		Target: target, Text: "hello", Intent: testIntent(t),
	})
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if outcome.Status != SubmitCreated || outcome.SessionID != "s-new" || outcome.Delivery != contracts.DeliveryStartNow {
		t.Fatalf("创建结论错误: %+v", outcome)
	}
	types := gateway.submittedTypes()
	if len(types) != 1 || types[0] != contracts.CommandCreateSession {
		t.Fatalf("只应提交 createSession: %v", types)
	}
	payload := decodePayload[contracts.CreateSessionPayload](t, gateway.submits[0].envelope)
	if payload.FirstInput == nil || payload.FirstInput.Text != "hello" || payload.Config == nil || payload.Config.ModelSelection == nil {
		t.Fatalf("create payload 应携带 firstInput 与配置: %+v", payload)
	}
	if pending := controller.PendingFor(target, nil); len(pending) != 0 {
		t.Fatalf("create 条目应重映射到 session: %+v", pending)
	}
	session := "s-new"
	if pending := controller.PendingFor(target, &session); len(pending) != 1 || pending[0].Replay == nil {
		t.Fatalf("create 条目应保留并可对账: %+v", pending)
	}
}

func TestSubmitNewSessionWithAttachmentsSplitsCreateAndSend(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
		switch envelope.Type {
		case contracts.CommandCreateSession:
			return createAck(envelope, "s-2", nil), nil
		case contracts.CommandSendText:
			return contracts.CommandAck{CommandID: envelope.CommandID, Status: contracts.AckAccepted, RevisionAtDecision: 3,
				Result: &contracts.CommandResult{Type: "inputAccepted", Delivery: contracts.DeliveryQueue, InputID: envelope.CommandID}}, nil
		}
		return contracts.CommandAck{}, errors.New("unexpected")
	}
	controller := newTestController(gateway, nil)
	target := contracts.AttachmentTarget{WorkspacePath: "/w"}
	outcome, err := controller.Submit(context.Background(), SubmitRequest{
		Target: target, Text: "with file", Intent: testIntent(t),
		Attachments: []contracts.AttachmentRef{{Ref: "/tmp/a.png", FileName: "a.png", MIMEType: "image/png"}},
	})
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if outcome.Status != SubmitAccepted || outcome.SessionID != "s-2" || outcome.Delivery != contracts.DeliveryQueue {
		t.Fatalf("两段式结论错误: %+v", outcome)
	}
	types := gateway.submittedTypes()
	if len(types) != 2 || types[0] != contracts.CommandCreateSession || types[1] != contracts.CommandSendText {
		t.Fatalf("应先创建再发送: %v", types)
	}
	createPayload := decodePayload[contracts.CreateSessionPayload](t, gateway.submits[0].envelope)
	if createPayload.FirstInput != nil {
		t.Fatal("带附件时应空创建")
	}
	if gateway.submits[1].envelope.SessionID == nil || *gateway.submits[1].envelope.SessionID != "s-2" {
		t.Fatalf("sendText 应指向新会话: %+v", gateway.submits[1].envelope)
	}
	sendPayload := decodePayload[contracts.SendTextPayload](t, gateway.submits[1].envelope)
	if len(sendPayload.Attachments) != 1 {
		t.Fatalf("sendText 应携带 ready ref: %+v", sendPayload)
	}
	if _, ok := controller.SessionState("s-2"); !ok {
		t.Fatal("创建成功后应登记会话状态骨架")
	}
}

func TestSubmitCreateTransportErrorKeepsPending(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{}, errors.New("connection reset")
	}
	controller := newTestController(gateway, nil)
	target := contracts.AttachmentTarget{WorkspacePath: "/w"}
	outcome, err := controller.Submit(context.Background(), SubmitRequest{Target: target, Text: "hi", Intent: testIntent(t)})
	if err != nil {
		t.Fatalf("传输错误应返回未知结论: %v", err)
	}
	if outcome.Status != SubmitUnknown || outcome.SessionID != "" {
		t.Fatalf("未知结果不应带 session: %+v", outcome)
	}
	if pending := controller.PendingFor(target, nil); len(pending) != 1 {
		t.Fatalf("未知创建必须保留对账条目: %+v", pending)
	}
}

func TestSubmitSendTransportErrorKeepsPending(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{}, errors.New("timeout")
	}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 4, Routing: contracts.RoutingStartNow,
	})
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	outcome, err := controller.Submit(context.Background(), SubmitRequest{Target: target, Text: "hi", Intent: testIntent(t)})
	if err != nil || outcome.Status != SubmitUnknown || outcome.SessionID != "s1" {
		t.Fatalf("未知发送结论错误: %+v %v", outcome, err)
	}
	session := "s1"
	if pending := controller.PendingFor(target, &session); len(pending) != 1 {
		t.Fatalf("未知发送必须保留对账条目: %+v", pending)
	}
}

func TestSubmitRequiresSessionStateForExistingSession(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	if _, err := controller.Submit(context.Background(), SubmitRequest{Target: target, Text: "hi", Intent: testIntent(t)}); !errors.Is(err, ErrSessionStateUnavailable) {
		t.Fatalf("缺会话状态应拒绝: %v", err)
	}
	if len(gateway.submits) != 0 {
		t.Fatal("缺状态不应发起命令")
	}
}

func TestCreateSessionExplicit(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return createAck(envelope, "s-9", nil), nil
	}
	controller := newTestController(gateway, nil)
	target := contracts.AttachmentTarget{WorkspacePath: "/w"}
	outcome, err := controller.CreateSession(context.Background(), target, nil)
	if err != nil || outcome.Status != SubmitCreated || outcome.SessionID != "s-9" {
		t.Fatalf("空创建失败: %+v %v", outcome, err)
	}
	if pending := controller.PendingFor(target, nil); len(pending) != 0 {
		t.Fatalf("空创建条目应重映射: %+v", pending)
	}
	session := "s-9"
	pending := controller.PendingFor(target, &session)
	if len(pending) != 1 || pending[0].Replay != nil {
		t.Fatalf("空创建不可重放: %+v", pending)
	}
}

func TestSubmitHonorsRequestedDeliveryOverride(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 2, Routing: contracts.RoutingEnqueue, FollowupMode: contracts.FollowupQueue,
	})
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	outcome, err := controller.Submit(context.Background(), SubmitRequest{
		Target: target, Text: "now", Intent: testIntent(t), RequestedDelivery: contracts.DeliveryStartNow,
	})
	if err != nil || outcome.Status != SubmitAccepted {
		t.Fatalf("覆盖投递失败: %+v %v", outcome, err)
	}
	payload := decodePayload[contracts.SendTextPayload](t, gateway.submits[0].envelope)
	if payload.RequestedDelivery != contracts.DeliveryStartNow {
		t.Fatalf("应携带单次覆盖: %+v", payload)
	}

	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s2", Revision: 3, Routing: contracts.RoutingChoice,
		Queue: contracts.QueueState{Items: []contracts.QueueItem{{QueueItemID: "q1"}}},
	})
	held := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s2"}
	outcome, err = controller.Submit(context.Background(), SubmitRequest{
		Target: held, Text: "now", Intent: testIntent(t), RequestedDelivery: contracts.DeliveryStartNow,
	})
	if err != nil || outcome.Status != SubmitConfirmationRequired {
		t.Fatalf("覆盖不得绕过 held 确认: %+v %v", outcome, err)
	}
	if len(gateway.submits) != 1 {
		t.Fatalf("held 确认前不应再发命令: %d", len(gateway.submits))
	}
}

func TestCreateAcceptedWithoutSessionIdIsUnknown(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{CommandID: envelope.CommandID, Status: contracts.AckAccepted, RevisionAtDecision: 1}, nil
	}
	controller := newTestController(gateway, nil)
	target := contracts.AttachmentTarget{WorkspacePath: "/w"}
	outcome, err := controller.Submit(context.Background(), SubmitRequest{Target: target, Text: "hi", Intent: testIntent(t)})
	if err != nil || outcome.Status != SubmitUnknown || outcome.SessionID != "" {
		t.Fatalf("缺 sessionId 的 accepted 应按未知处理: %+v %v", outcome, err)
	}
	if pending := controller.PendingFor(target, nil); len(pending) != 1 {
		t.Fatalf("未知创建必须保留对账条目: %+v", pending)
	}
}
