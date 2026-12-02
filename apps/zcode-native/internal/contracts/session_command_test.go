package contracts

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCommandEnvelopeCreateSessionSerializesNullSession(t *testing.T) {
	envelope, err := NewCommandEnvelope(CommandEnvelopeInput{
		CommandID: "c1",
		ClientID:  "client-1",
		Type:      CommandCreateSession,
		Payload:   CreateSessionPayload{WorkspaceID: "ws-1"},
		IssuedAt:  100,
	})
	if err != nil {
		t.Fatalf("构造信封失败: %v", err)
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	text := string(raw)
	for _, want := range []string{`"commandId":"c1"`, `"clientId":"client-1"`, `"sessionId":null`, `"type":"createSession"`, `"issuedAt":100`, `"workspaceId":"ws-1"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("信封缺少 %s: %s", want, text)
		}
	}
}

func TestCommandEnvelopeRejectsInvalidShapes(t *testing.T) {
	session := "s1"
	revision := int64(3)
	cases := []struct {
		name  string
		input CommandEnvelopeInput
	}{
		{
			name: "createSession 带 sessionId",
			input: CommandEnvelopeInput{CommandID: "c", ClientID: "cl", SessionID: &session,
				Type: CommandCreateSession, Payload: CreateSessionPayload{WorkspaceID: "w"}, IssuedAt: 1},
		},
		{
			name: "sendText 缺 sessionId",
			input: CommandEnvelopeInput{CommandID: "c", ClientID: "cl",
				Type: CommandSendText, Payload: SendTextPayload{Text: "hi"}, IssuedAt: 1},
		},
		{
			name: "CAS 缺 baseRevision",
			input: CommandEnvelopeInput{CommandID: "c", ClientID: "cl", SessionID: &session,
				Type: CommandDeleteQueueItem, Payload: DeleteQueueItemPayload{QueueItemID: "q"}, IssuedAt: 1},
		},
		{
			name: "未知命令",
			input: CommandEnvelopeInput{CommandID: "c", ClientID: "cl", SessionID: &session,
				Type: CommandType("resolveInteraction"), Payload: map[string]any{"x": 1}, IssuedAt: 1},
		},
	}
	for _, tc := range cases {
		if _, err := NewCommandEnvelope(tc.input); err == nil {
			t.Fatalf("%s 应被拒绝", tc.name)
		}
	}
	valid, err := NewCommandEnvelope(CommandEnvelopeInput{CommandID: "c", ClientID: "cl", SessionID: &session,
		BaseRevision: &revision, Type: CommandDeleteQueueItem,
		Payload: DeleteQueueItemPayload{QueueItemID: "q"}, IssuedAt: 1})
	if err != nil || valid.BaseRevision == nil || *valid.BaseRevision != 3 {
		t.Fatalf("合法 CAS 信封被拒绝: %+v %v", valid, err)
	}
}

func TestCommandPayloadShapes(t *testing.T) {
	raw, err := json.Marshal(SendTextPayload{
		Text:                     "hi",
		RequestedDelivery:        DeliveryStartNow,
		HeldQueueDisposition:     HeldQueueKeep,
		ExpectedHeldQueueItemIDs: []string{"q1", "q2"},
		ModelSelection: &CommandModelSelection{ProviderID: "p", ModelID: "m",
			Options: &CommandSelectionOptions{ReasoningLevel: "high"}},
		Mode: "build", PlanEnabled: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`"requestedDelivery":"startNow"`, `"heldQueueDisposition":"keepQueueAndSend"`,
		`"expectedHeldQueueItemIds":["q1","q2"]`, `"providerId":"p"`, `"reasoningLevel":"high"`,
		`"mode":"build"`, `"planEnabled":true`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("sendText payload 缺少 %s: %s", want, text)
		}
	}
	reorder, err := json.Marshal(ReorderQueueItemPayload{QueueItemID: "q1"})
	if err != nil || !strings.Contains(string(reorder), `"beforeQueueItemId":null`) {
		t.Fatalf("reorder 队尾必须显式 null: %s %v", reorder, err)
	}
}

func TestValidateSendTextInput(t *testing.T) {
	if err := ValidateSendTextInput("  ", nil); err == nil {
		t.Fatal("空文本且无附件应拒绝")
	}
	if err := ValidateSendTextInput("", []AttachmentRef{{Ref: "a", FileName: "a.txt", MIMEType: "text/plain"}}); err != nil {
		t.Fatalf("仅附件应允许: %v", err)
	}
	if err := ValidateSendTextInput("hi", []AttachmentRef{{Ref: ""}}); err == nil {
		t.Fatal("非法附件应拒绝")
	}
}

func TestCommandRequiresBaseRevision(t *testing.T) {
	for _, typ := range []CommandType{CommandDeleteQueueItem, CommandEditQueueItem, CommandReorderQueueItem,
		CommandSendQueuedNow, CommandSetAutoDrain, CommandSetFollowupMode} {
		if !CommandRequiresBaseRevision(typ) {
			t.Fatalf("%s 应为 CAS 命令", typ)
		}
	}
	for _, typ := range []CommandType{CommandCreateSession, CommandSendText, CommandSendGoal, CommandStop} {
		if CommandRequiresBaseRevision(typ) {
			t.Fatalf("%s 不应为 CAS 命令", typ)
		}
	}
}

func boolPtr(value bool) *bool { return &value }
