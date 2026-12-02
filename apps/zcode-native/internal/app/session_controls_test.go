package app

import (
	"context"
	"testing"

	"zcode-native/internal/contracts"
)

func TestSendGoalFreezesIntentAndHeldQueue(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{CommandID: envelope.CommandID, Status: contracts.AckAccepted,
			RevisionAtDecision: 4, Result: &contracts.CommandResult{Type: "inputAccepted",
				Delivery: contracts.DeliveryQueue, InputID: envelope.CommandID}}, nil
	}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 3, Routing: contracts.RoutingChoice,
		Queue: contracts.QueueState{Items: []contracts.QueueItem{
			{QueueItemID: "q1", DispatchState: contracts.QueueDispatchQueued},
		}},
	})
	intent, err := contracts.NewSubmissionIntent(
		contracts.CommandModelSelection{ProviderID: "p", ModelID: "m"}, "plan", false)
	if err != nil {
		t.Fatalf("构造意图失败: %v", err)
	}
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}

	outcome, err := controller.SendGoal(context.Background(), target, "ship it", "/goal ship it", intent, nil)
	if err != nil || outcome.Status != SubmitConfirmationRequired {
		t.Fatalf("held 状态应要求确认: %+v %v", outcome, err)
	}
	if len(gateway.submits) != 0 {
		t.Fatal("确认前不应发送目标")
	}

	decision := &contracts.HeldQueueDecision{
		Disposition: contracts.HeldQueueClear, ExpectedQueueItemIDs: []string{"q1"},
	}
	outcome, err = controller.SendGoal(context.Background(), target, "ship it", "/goal ship it", intent, decision)
	if err != nil || outcome.Status != SubmitAccepted {
		t.Fatalf("确认后应发送: %+v %v", outcome, err)
	}
	payload := decodePayload[contracts.SendGoalPayload](t, gateway.submits[0].envelope)
	if payload.Text != "ship it" || payload.DisplayText != "/goal ship it" ||
		payload.Mode != "build" || payload.PlanEnabled == nil || !*payload.PlanEnabled {
		t.Fatalf("目标 payload 意图冻结错误: %+v", payload)
	}
	if payload.HeldQueueDisposition != contracts.HeldQueueClear || len(payload.ExpectedHeldQueueItemIDs) != 1 {
		t.Fatalf("目标 held 面缺失: %+v", payload)
	}
}

func TestStopCarriesForegroundExecutionID(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	frame := `{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":2,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":2,"revision":5,"control":{"canStop":true,"activeWorks":[
			{"kind":"compact","startedAt":1},
			{"kind":"primaryTurn","foregroundExecutionId":"exec-9","startedAt":1}]},
		"inputRouting":{"mode":"enqueue"},"config":{"followupMode":"queue"},
		"queue":{"items":[],"autoDrain":true},
		"rows":{"window":[],"totalCount":0,"firstRowId":null}}}}`
	if !controller.IngestConversationFrame("s1", []byte(frame)) {
		t.Fatal("snapshot 应被接纳")
	}
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	outcome, err := controller.Stop(context.Background(), target)
	if err != nil || outcome.Status != SubmitAccepted {
		t.Fatalf("停止失败: %+v %v", outcome, err)
	}
	payload := decodePayload[contracts.StopPayload](t, gateway.submits[0].envelope)
	if payload.ExpectedForegroundExecutionID != "exec-9" {
		t.Fatalf("停止应携带前台执行 id: %+v", payload)
	}
}

func TestStopSkipsWhenNotStoppable(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 2, Routing: contracts.RoutingStartNow, CanStop: false,
	})
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	outcome, err := controller.Stop(context.Background(), target)
	if err != nil || outcome.Status != SubmitNoop || len(gateway.submits) != 0 {
		t.Fatalf("不可停止时不应发命令: %+v %v %+v", outcome, err, gateway.submits)
	}
}

func TestPauseGoalHonorsAvailabilityAndCAS(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	frame := `{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":2,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":2,"revision":8,"control":{"canStop":false},
		"inputRouting":{"mode":"enqueue"},"config":{"followupMode":"queue"},
		"availability":{"pauseGoal":{"allowed":false,"reasonCode":"guard.goalNotActive"}},
		"queue":{"items":[],"autoDrain":true},
		"rows":{"window":[],"totalCount":0,"firstRowId":null}}}}`
	controller.IngestConversationFrame("s1", []byte(frame))
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	outcome, err := controller.PauseGoal(context.Background(), target)
	if err != nil || outcome.Status != SubmitRejected || outcome.ReasonCode != "guard.goalNotActive" {
		t.Fatalf("不可用时应在本地拒绝: %+v %v", outcome, err)
	}
	if len(gateway.submits) != 0 {
		t.Fatal("不可用时不应发命令")
	}

	allowed := `{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":2,"toSeq":3,
		"payload":{"kind":"deltas","deltas":[{"op":"state.updated","patch":{"revision":9,
		"availability":{"pauseGoal":{"allowed":true}}}}]}}`
	controller.IngestConversationFrame("s1", []byte(allowed))
	outcome, err = controller.PauseGoal(context.Background(), target)
	if err != nil || outcome.Status != SubmitAccepted {
		t.Fatalf("可用时应发送: %+v %v", outcome, err)
	}
	if len(gateway.submits) != 1 || gateway.submits[0].envelope.BaseRevision == nil ||
		*gateway.submits[0].envelope.BaseRevision != 9 {
		t.Fatalf("pauseGoal 应带当前 revision: %+v", gateway.submits)
	}
}

func TestCancelBackgroundWorkPayload(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 1, Routing: contracts.RoutingStartNow,
	})
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	if _, err := controller.CancelBackgroundWork(context.Background(), target, "agent-1"); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	payload := decodePayload[contracts.CancelBackgroundWorkPayload](t, gateway.submits[0].envelope)
	if payload.WorkID != "agent-1" {
		t.Fatalf("取消 workId 错误: %+v", payload)
	}
	if gateway.submits[0].envelope.BaseRevision != nil {
		t.Fatal("cancelBackgroundWork 不应带 baseRevision")
	}
}

func TestSessionStatusAccessorsReturnProjectionFacts(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	frame := `{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":2,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":2,"revision":4,"control":{"canStop":true},"inputRouting":{"mode":"enqueue"},
		"config":{"provider":"p","model":"m","thought":"h","followupMode":"guide","mode":"build"},
		"usage":{"contextWindow":{"usedTokens":10,"maxTokens":100},"cumulative":{"inputTokens":1,"outputTokens":2,"cacheReadTokens":0,"cacheWriteTokens":0}},
		"plan":{"items":[{"id":"i","content":"c","status":"pending"}],"updatedAt":1},
		"queue":{"items":[],"autoDrain":true},
		"rows":{"window":[],"totalCount":0,"firstRowId":null}}}}`
	controller.IngestConversationFrame("s1", []byte(frame))
	if config, ok := controller.SessionConfig("s1"); !ok || config.Model != "m" {
		t.Fatalf("配置访问器错误: %+v %v", config, ok)
	}
	if plan := controller.Plan("s1"); plan == nil || len(plan.Items) != 1 {
		t.Fatalf("计划访问器错误: %+v", plan)
	}
	if usage := controller.Usage("s1"); usage.ContextWindow == nil || usage.ContextWindow.UsedTokens != 10 {
		t.Fatalf("用量访问器错误: %+v", usage)
	}
}
