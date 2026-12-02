package contracts

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func pendingEnvelope(t *testing.T, typ CommandType, session *string, payload any) CommandEnvelope {
	t.Helper()
	envelope, err := NewCommandEnvelope(CommandEnvelopeInput{
		CommandID: "c1", ClientID: "client-1", SessionID: session, Type: typ,
		Payload: payload, IssuedAt: 1000,
	})
	if err != nil {
		t.Fatalf("构造信封失败: %v", err)
	}
	return envelope
}

func testPendingTarget() AttachmentTarget {
	return AttachmentTarget{WorkspacePath: "/w", WorkspaceIdentity: "id-1"}
}

func TestReplayForEnvelope(t *testing.T) {
	session := "s1"
	if replay := ReplayForEnvelope(pendingEnvelope(t, CommandSendText, &session, SendTextPayload{Text: "hi"})); replay == nil || replay.Kind != "input" {
		t.Fatal("sendText 应可重放")
	}
	if replay := ReplayForEnvelope(pendingEnvelope(t, CommandCreateSession, nil, CreateSessionPayload{WorkspaceID: "ws"})); replay != nil {
		t.Fatal("空创建不可重放")
	}
	created := ReplayForEnvelope(pendingEnvelope(t, CommandCreateSession, nil, CreateSessionPayload{
		WorkspaceID: "ws", FirstInput: &CreateSessionFirstInput{Text: "hi"},
	}))
	if created == nil || created.Type != CommandCreateSession {
		t.Fatal("带 firstInput 的创建应可重放")
	}
	revision := int64(1)
	queueEnvelope, err := NewCommandEnvelope(CommandEnvelopeInput{
		CommandID: "c2", ClientID: "client-1", SessionID: &session, BaseRevision: &revision,
		Type: CommandDeleteQueueItem, Payload: DeleteQueueItemPayload{QueueItemID: "q"}, IssuedAt: 1000,
	})
	if err != nil {
		t.Fatalf("构造队列信封失败: %v", err)
	}
	if replay := ReplayForEnvelope(queueEnvelope); replay != nil {
		t.Fatal("队列命令不进入重放账本")
	}
}

func TestPendingCommandTTLAndExpiry(t *testing.T) {
	session := "s1"
	envelope := pendingEnvelope(t, CommandSendText, &session, SendTextPayload{Text: "hi"})
	now := time.UnixMilli(10_000)
	entry := NewPendingCommand(envelope, testPendingTarget(), now, nil)
	if entry.ExpiresAt != now.Add(PendingCommandTTL).UnixMilli() {
		t.Fatalf("TTL 锚定失败: %d", entry.ExpiresAt)
	}
	later := now.Add(time.Hour)
	again := NewPendingCommand(envelope, testPendingTarget(), later, &entry)
	if again.ExpiresAt != entry.ExpiresAt {
		t.Fatal("重复登记不得续期")
	}
	if !entry.Expired(now.Add(PendingCommandTTL)) {
		t.Fatal("到期应失效")
	}
	if entry.Expired(now) {
		t.Fatal("未到期不应失效")
	}
}

func TestPendingCommandApplyAck(t *testing.T) {
	session := "s1"
	envelope := pendingEnvelope(t, CommandSendText, &session, SendTextPayload{Text: "hi"})
	entry := NewPendingCommand(envelope, testPendingTarget(), time.UnixMilli(1000), nil)

	settle, _ := entry.ApplyAck(CommandAck{CommandID: "c1", Status: AckAccepted, RevisionAtDecision: 3})
	if settle || entry.Recovery != "" {
		t.Fatalf("accepted 应保留且无恢复: %+v", entry)
	}
	settle, _ = entry.ApplyAck(CommandAck{CommandID: "c1", Status: AckRejected, ReasonCode: "guard.x", RevisionAtDecision: 3})
	if !settle {
		t.Fatal("rejected 应结算")
	}

	for _, delivery := range []Delivery{DeliveryQueue, DeliveryGuide} {
		local := NewPendingCommand(envelope, testPendingTarget(), time.UnixMilli(1000), nil)
		settle, _ = local.ApplyAck(CommandAck{CommandID: "c1", Status: AckFailed,
			ReasonCode: ReasonInputDiscardedOnRestart, RevisionAtDecision: 3,
			Result: &CommandResult{Type: "inputDisposition", Delivery: delivery}})
		if !settle {
			t.Fatalf("%s 被重启丢弃应直接收口", delivery)
		}
	}
	startNow := NewPendingCommand(envelope, testPendingTarget(), time.UnixMilli(1000), nil)
	settle, _ = startNow.ApplyAck(CommandAck{CommandID: "c1", Status: AckFailed,
		ReasonCode: ReasonInputDiscardedOnRestart, RevisionAtDecision: 3,
		Result: &CommandResult{Type: "inputDisposition", Delivery: DeliveryStartNow}})
	if settle || !startNow.Recoverable() {
		t.Fatalf("startNow 丢弃应进入恢复面: %+v", startNow)
	}
	startNow.RecoveryDismissed = true
	if startNow.Recoverable() {
		t.Fatal("忽略后不应再展示")
	}
}

func TestPendingCommandRemapCreatedSession(t *testing.T) {
	envelope := pendingEnvelope(t, CommandCreateSession, nil, CreateSessionPayload{
		WorkspaceID: "ws", FirstInput: &CreateSessionFirstInput{Text: "hi"},
	})
	entry := NewPendingCommand(envelope, testPendingTarget(), time.UnixMilli(1000), nil)
	settle, remapped := entry.ApplyAck(CommandAck{CommandID: "c1", Status: AckAccepted,
		RevisionAtDecision: 2, Result: &CommandResult{Type: "createSession", SessionID: "s9"}})
	if settle || !remapped || entry.SessionID == nil || *entry.SessionID != "s9" {
		t.Fatalf("create 应重映射到新 session: %+v", entry)
	}
}

func TestPendingCommandApplyQuery(t *testing.T) {
	session := "s1"
	envelope := pendingEnvelope(t, CommandSendText, &session, SendTextPayload{Text: "hi"})
	entry := NewPendingCommand(envelope, testPendingTarget(), time.UnixMilli(1000), nil)
	settle, _ := entry.ApplyQueryItem(CommandQueryItem{Unknown: true})
	if !settle {
		t.Fatal("unknown 应静默收口")
	}
	keep := NewPendingCommand(envelope, testPendingTarget(), time.UnixMilli(1000), nil)
	ack := CommandAck{CommandID: "c1", Status: AckFailed, ReasonCode: ReasonQueryUnavailable, RevisionAtDecision: 1}
	settle, _ = keep.ApplyQueryItem(CommandQueryItem{Ack: &ack})
	if settle {
		t.Fatal("queryUnavailable 应保留")
	}
}

func TestPendingCommandsPersistenceRoundTrip(t *testing.T) {
	session := "s1"
	envelope := pendingEnvelope(t, CommandSendText, &session, SendTextPayload{Text: "hi"})
	entry := NewPendingCommand(envelope, testPendingTarget(), time.UnixMilli(1000), nil)
	raw, err := MarshalPendingCommands([]PendingCommand{entry, PendingCommand{CommandID: "bad"}})
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	parsed, err := ParsePendingCommands(raw)
	if err != nil || len(parsed) != 1 || parsed[0].CommandID != "c1" {
		t.Fatalf("损坏条目应被过滤: %+v %v", parsed, err)
	}
	if _, err := ParsePendingCommands([]byte("not json")); err == nil {
		t.Fatal("损坏文件应报错")
	}
	empty, err := ParsePendingCommands(nil)
	if err != nil || empty != nil {
		t.Fatalf("空账本应返回 nil: %+v %v", empty, err)
	}
	if raw, err := MarshalPendingCommands(nil); err != nil || raw != nil {
		t.Fatalf("空账本序列化应为 nil: %q %v", raw, err)
	}
}

func TestPendingReplayPayloadIsStable(t *testing.T) {
	session := "s1"
	envelope := pendingEnvelope(t, CommandSendText, &session, SendTextPayload{Text: "hi"})
	entry := NewPendingCommand(envelope, testPendingTarget(), time.UnixMilli(1000), nil)
	if entry.Replay == nil || !json.Valid(entry.Replay.Payload) || !strings.Contains(string(entry.Replay.Payload), `"hi"`) {
		t.Fatalf("重放快照应保留原 payload: %+v", entry.Replay)
	}
}
