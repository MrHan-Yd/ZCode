package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type recordedSubmit struct {
	target   contracts.AttachmentTarget
	envelope contracts.CommandEnvelope
}

type fakeCommandGateway struct {
	mu      sync.Mutex
	submits []recordedSubmit
	queries []contracts.CommandsQueryParams
	submit  func(contracts.CommandEnvelope) (contracts.CommandAck, error)
	query   func(contracts.CommandsQueryParams) (contracts.CommandsQueryResult, error)
}

func (f *fakeCommandGateway) SubmitCommand(_ context.Context, target contracts.AttachmentTarget, envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
	f.mu.Lock()
	f.submits = append(f.submits, recordedSubmit{target: target, envelope: envelope})
	f.mu.Unlock()
	if f.submit != nil {
		return f.submit(envelope)
	}
	return contracts.CommandAck{CommandID: envelope.CommandID, Status: contracts.AckAccepted, RevisionAtDecision: 1}, nil
}

func (f *fakeCommandGateway) QueryCommands(_ context.Context, _ contracts.AttachmentTarget, params contracts.CommandsQueryParams) (contracts.CommandsQueryResult, error) {
	f.mu.Lock()
	f.queries = append(f.queries, params)
	f.mu.Unlock()
	if f.query != nil {
		return f.query(params)
	}
	return contracts.CommandsQueryResult{}, nil
}

func (f *fakeCommandGateway) submittedTypes() []contracts.CommandType {
	f.mu.Lock()
	defer f.mu.Unlock()
	types := make([]contracts.CommandType, 0, len(f.submits))
	for _, submit := range f.submits {
		types = append(types, submit.envelope.Type)
	}
	return types
}

type fakePendingStore struct {
	mu   sync.Mutex
	data []byte
}

func (s *fakePendingStore) Load(context.Context) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.data...), nil
}

func (s *fakePendingStore) Save(_ context.Context, data []byte) error {
	s.mu.Lock()
	s.data = append([]byte(nil), data...)
	s.mu.Unlock()
	return nil
}

func testIntent(t *testing.T) contracts.SubmissionIntent {
	t.Helper()
	intent, err := contracts.NewSubmissionIntent(contracts.CommandModelSelection{ProviderID: "p", ModelID: "m"}, "build", false)
	if err != nil {
		t.Fatalf("构造意图失败: %v", err)
	}
	return intent
}

func newTestController(gateway ports.CommandGateway, store ports.PendingCommandStore) *SessionCommandController {
	controller := NewSessionCommandController(gateway, store, nil)
	controller.now = func() time.Time { return time.UnixMilli(1000) }
	counter := 0
	controller.newID = func() string {
		counter++
		return "cmd-" + string(rune('a'+counter))
	}
	return controller
}

func createAck(envelope contracts.CommandEnvelope, sessionID string, input *contracts.AcceptedInput) contracts.CommandAck {
	return contracts.CommandAck{
		CommandID: envelope.CommandID, Status: contracts.AckAccepted, RevisionAtDecision: 2,
		Result: &contracts.CommandResult{Type: "createSession", SessionID: sessionID, Input: input},
	}
}

func TestSubmitHeldQueueConfirmation(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{CommandID: envelope.CommandID, Status: contracts.AckAccepted, RevisionAtDecision: 6,
			Result: &contracts.CommandResult{Type: "inputAccepted", Delivery: contracts.DeliveryStartNow, InputID: envelope.CommandID}}, nil
	}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 5, Routing: contracts.RoutingChoice,
		Queue: contracts.QueueState{Items: []contracts.QueueItem{
			{QueueItemID: "q1", DispatchState: contracts.QueueDispatchQueued},
			{QueueItemID: "q2", DispatchState: contracts.QueueDispatchQueued},
		}},
	})
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}

	outcome, err := controller.Submit(context.Background(), SubmitRequest{Target: target, Text: "hi", Intent: testIntent(t)})
	if err != nil || outcome.Status != SubmitConfirmationRequired || len(outcome.QueueItemIDs) != 2 {
		t.Fatalf("缺处置应要求确认: %+v %v", outcome, err)
	}
	if len(gateway.submits) != 0 {
		t.Fatal("确认前不应发送")
	}

	stale := &contracts.HeldQueueDecision{Disposition: contracts.HeldQueueClear, ExpectedQueueItemIDs: []string{"q1"}}
	outcome, err = controller.Submit(context.Background(), SubmitRequest{Target: target, Text: "hi", Intent: testIntent(t), HeldQueue: stale})
	if err != nil || outcome.Status != SubmitConfirmationRequired || outcome.ReasonCode != contracts.ReasonHeldQueueConfirmationStale {
		t.Fatalf("过期确认应要求重新确认: %+v %v", outcome, err)
	}

	clear := &contracts.HeldQueueDecision{Disposition: contracts.HeldQueueClear, ExpectedQueueItemIDs: []string{"q2", "q1"}}
	outcome, err = controller.Submit(context.Background(), SubmitRequest{Target: target, Text: "hi", Intent: testIntent(t), HeldQueue: clear})
	if err != nil || outcome.Status != SubmitAccepted {
		t.Fatalf("一致确认应发送: %+v %v", outcome, err)
	}
	send := decodePayload[contracts.SendTextPayload](t, gateway.submits[0].envelope)
	if send.HeldQueueDisposition != contracts.HeldQueueClear || len(send.ExpectedHeldQueueItemIDs) != 2 {
		t.Fatalf("sendText 应携带处置与期望集合: %+v", send)
	}
}

func TestQueueCommandsUseCurrentRevision(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{CommandID: envelope.CommandID, Status: contracts.AckStale,
			ReasonCode: "proto.staleRevision", RevisionAtDecision: 9}, nil
	}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 7, Routing: contracts.RoutingStartNow,
		Queue: contracts.QueueState{Items: []contracts.QueueItem{{QueueItemID: "q1", DispatchState: contracts.QueueDispatchQueued}}},
	})
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	outcome, err := controller.DeleteQueueItem(context.Background(), target, "q1")
	if err != nil || outcome.Status != SubmitStale {
		t.Fatalf("stale 应回报: %+v %v", outcome, err)
	}
	if len(gateway.submits) != 1 || gateway.submits[0].envelope.BaseRevision == nil || *gateway.submits[0].envelope.BaseRevision != 7 {
		t.Fatalf("队列命令应带当前 revision: %+v", gateway.submits)
	}
	state, ok := controller.SessionState("s1")
	if !ok || state.Revision != 9 {
		t.Fatalf("stale ACK 应把 revision 收敛到 revisionAtDecision: %+v", state)
	}
	before := "q2"
	if _, err := controller.MoveQueueItem(context.Background(), target, "q1", &before); err != nil {
		t.Fatalf("重排失败: %v", err)
	}
	payload := decodePayload[contracts.ReorderQueueItemPayload](t, gateway.submits[1].envelope)
	if payload.BeforeQueueItemID == nil || *payload.BeforeQueueItemID != "q2" {
		t.Fatalf("重排 payload 错误: %+v", payload)
	}
}

func TestResumeQueueSkipsWhenAlreadyRunning(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 3, Routing: contracts.RoutingStartNow,
		Queue: contracts.QueueState{Items: []contracts.QueueItem{{QueueItemID: "q1"}}, AutoDrain: true},
	})
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	outcome, err := controller.ResumeQueue(context.Background(), target)
	if err != nil || outcome.Status != SubmitNoop || len(gateway.submits) != 0 {
		t.Fatalf("已自动消费时不应发命令: %+v %v %+v", outcome, err, gateway.submits)
	}
}

func TestReconcileAndResend(t *testing.T) {
	gateway := &fakeCommandGateway{}
	sendErr := true
	gateway.submit = func(envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
		if sendErr {
			return contracts.CommandAck{}, errors.New("offline")
		}
		return contracts.CommandAck{CommandID: envelope.CommandID, Status: contracts.AckAccepted, RevisionAtDecision: 2,
			Result: &contracts.CommandResult{Type: "inputAccepted", Delivery: contracts.DeliveryStartNow, InputID: envelope.CommandID}}, nil
	}
	gateway.query = func(params contracts.CommandsQueryParams) (contracts.CommandsQueryResult, error) {
		results := make([]contracts.CommandQueryItem, 0, len(params.Commands))
		for _, key := range params.Commands {
			ack := contracts.CommandAck{CommandID: key.CommandID, Status: contracts.AckFailed,
				ReasonCode: contracts.ReasonInputDiscardedOnRestart, RevisionAtDecision: 2,
				Result: &contracts.CommandResult{Type: "inputDisposition", Delivery: contracts.DeliveryStartNow}}
			results = append(results, contracts.CommandQueryItem{Key: key, Ack: &ack})
		}
		return contracts.CommandsQueryResult{Results: results}, nil
	}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{SessionID: "s1", Revision: 1, Routing: contracts.RoutingStartNow})
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	outcome, err := controller.Submit(context.Background(), SubmitRequest{Target: target, Text: "hi", Intent: testIntent(t)})
	if err != nil || outcome.Status != SubmitUnknown {
		t.Fatalf("首次发送应未知: %+v %v", outcome, err)
	}
	if err := controller.Reconcile(context.Background(), target); err != nil {
		t.Fatalf("对账失败: %v", err)
	}
	session := "s1"
	recoverable := controller.RecoverableFor(target, &session)
	if len(recoverable) != 1 {
		t.Fatalf("discarded startNow 应进入恢复面: %+v", recoverable)
	}
	oldID := recoverable[0].CommandID

	sendErr = false
	resend, found, err := controller.Resend(context.Background(), target, oldID)
	if err != nil || !found {
		t.Fatalf("显式重发失败: %+v %v", resend, err)
	}
	if resend.CommandID == oldID {
		t.Fatal("重发必须使用新 commandId")
	}
	if pending := controller.PendingFor(target, &session); len(pending) != 1 || pending[0].CommandID != resend.CommandID {
		t.Fatalf("重发后账本应换成新条目: %+v", pending)
	}
	if _, _, err := controller.Resend(context.Background(), target, oldID); !errors.Is(err, ErrPendingCommandNotFound) {
		t.Fatalf("旧条目应已消费: %v", err)
	}
}

func TestReconcileUnknownSettlesSilently(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{}, errors.New("offline")
	}
	gateway.query = func(params contracts.CommandsQueryParams) (contracts.CommandsQueryResult, error) {
		results := make([]contracts.CommandQueryItem, 0, len(params.Commands))
		for _, key := range params.Commands {
			results = append(results, contracts.CommandQueryItem{Key: key, Unknown: true})
		}
		return contracts.CommandsQueryResult{Results: results}, nil
	}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{SessionID: "s1", Revision: 1, Routing: contracts.RoutingStartNow})
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	if _, err := controller.Submit(context.Background(), SubmitRequest{Target: target, Text: "hi", Intent: testIntent(t)}); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if err := controller.Reconcile(context.Background(), target); err != nil {
		t.Fatalf("对账失败: %v", err)
	}
	session := "s1"
	if pending := controller.PendingFor(target, &session); len(pending) != 0 {
		t.Fatalf("unknown 应静默收口: %+v", pending)
	}
}

func TestPendingIdentityIsolation(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{}, errors.New("offline")
	}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{SessionID: "s1", Revision: 1, Routing: contracts.RoutingStartNow})
	first := contracts.AttachmentTarget{WorkspacePath: "/w", WorkspaceIdentity: "id-a", SessionID: "s1"}
	second := contracts.AttachmentTarget{WorkspacePath: "/w", WorkspaceIdentity: "id-b", SessionID: "s1"}
	if _, err := controller.Submit(context.Background(), SubmitRequest{Target: first, Text: "hi", Intent: testIntent(t)}); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	session := "s1"
	if pending := controller.PendingFor(second, &session); len(pending) != 0 {
		t.Fatalf("同路径不同 identity 不应串账本: %+v", pending)
	}
	if pending := controller.PendingFor(first, &session); len(pending) != 1 {
		t.Fatalf("原 identity 应保留条目: %+v", pending)
	}
}

func TestIngestConversationFrameSettlesPending(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{}, errors.New("offline")
	}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{SessionID: "s1", Revision: 1, Routing: contracts.RoutingStartNow})
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	outcome, err := controller.Submit(context.Background(), SubmitRequest{Target: target, Text: "hi", Intent: testIntent(t)})
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	frame := `{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":5,"sentAt":1,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1","seq":5,"revision":2,
		"control":{"canStop":false},"inputRouting":{"mode":"startNow"},"config":{"followupMode":"queue"},
		"queue":{"items":[],"autoDrain":true},
		"rows":{"window":[{"rowId":1,"turnId":"t1","kind":"userInput","origin":"realUser","sourceCommandId":"` + outcome.CommandID + `"}]}}}}`
	if !controller.IngestConversationFrame("s1", []byte(frame)) {
		t.Fatal("snapshot 应改变状态")
	}
	session := "s1"
	if pending := controller.PendingFor(target, &session); len(pending) != 0 {
		t.Fatalf("投影 userInput 应结算账本: %+v", pending)
	}
	if state, ok := controller.SessionState("s1"); !ok || state.Revision != 2 {
		t.Fatalf("会话状态应更新: %+v", state)
	}
}

func TestPendingLedgerPersistsAcrossControllers(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{}, errors.New("offline")
	}
	store := &fakePendingStore{}
	controller := newTestController(gateway, store)
	controller.IngestSessionState(contracts.SessionCommandState{SessionID: "s1", Revision: 1, Routing: contracts.RoutingStartNow})
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	if _, err := controller.Submit(context.Background(), SubmitRequest{Target: target, Text: "hi", Intent: testIntent(t)}); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	restored := newTestController(gateway, store)
	if err := restored.Load(context.Background()); err != nil {
		t.Fatalf("恢复失败: %v", err)
	}
	session := "s1"
	if pending := restored.PendingFor(target, &session); len(pending) != 1 {
		t.Fatalf("重启后应恢复账本: %+v", pending)
	}
}

func decodePayload[T any](t *testing.T, envelope contracts.CommandEnvelope) T {
	t.Helper()
	var payload T
	decoder := json.NewDecoder(strings.NewReader(string(envelope.Payload)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil {
		t.Fatalf("解析 payload %s 失败: %v (%s)", envelope.Type, err, envelope.Payload)
	}
	return payload
}
