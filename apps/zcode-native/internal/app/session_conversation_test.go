package app

import (
	"testing"

	"zcode-native/internal/contracts"
)

func nd17ControllerFrame(sessionID, rows string) []byte {
	return []byte(`{"topic":"conversation/` + sessionID + `","subscriptionId":"sub","fromSeq":0,"toSeq":3,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"` + sessionID + `",
		"logEpoch":"e1","seq":3,"revision":1,"control":{"canStop":false},
		"inputRouting":{"mode":"startNow"},"config":{"followupMode":"queue"},
		"queue":{"items":[],"autoDrain":true},"rows":{"window":[` + rows + `],
		"totalCount":1,"firstRowId":1}}}}`)
}

func TestSessionCommandControllerExposesConversationRows(t *testing.T) {
	notifications := 0
	controller := NewSessionCommandController(nil, nil, func() { notifications++ })
	frame := nd17ControllerFrame("s1",
		`{"rowId":1,"turnId":"t1","kind":"userInput","origin":"realUser","text":"hi","sourceCommandId":"c1"}`)
	if !controller.IngestConversationFrame("s1", frame) {
		t.Fatal("行帧应生效")
	}
	rows, total, first := controller.ConversationRows("s1")
	if len(rows) != 1 || rows[0].BodyText() != "hi" || total != 1 || first == nil || *first != 1 {
		t.Fatalf("行快照错误: %+v total=%d first=%v", rows, total, first)
	}
	if notifications == 0 {
		t.Fatal("行变化应触发重绘通知")
	}
	if got, _, _ := controller.ConversationRows("missing"); got != nil {
		t.Fatalf("未知会话应返回 nil: %+v", got)
	}
}

func TestSessionCommandControllerRowsAreSessionScoped(t *testing.T) {
	controller := NewSessionCommandController(nil, nil, nil)
	if !controller.IngestConversationFrame("s1", nd17ControllerFrame("s1",
		`{"rowId":1,"turnId":"t1","kind":"assistantText","state":"complete","text":"one"}`)) {
		t.Fatal("s1 帧未生效")
	}
	if !controller.IngestConversationFrame("s2", nd17ControllerFrame("s2",
		`{"rowId":1,"turnId":"t2","kind":"assistantText","state":"complete","text":"two"}`)) {
		t.Fatal("s2 帧未生效")
	}
	first, _, _ := controller.ConversationRows("s1")
	second, _, _ := controller.ConversationRows("s2")
	if len(first) != 1 || first[0].BodyText() != "one" {
		t.Fatalf("s1 行错误: %+v", first)
	}
	if len(second) != 1 || second[0].BodyText() != "two" {
		t.Fatalf("s2 行错误: %+v", second)
	}
	if _, ok := controller.SessionState("s1"); !ok {
		t.Fatal("s1 命令状态应保留")
	}
	if _, ok := controller.SessionState("s2"); !ok {
		t.Fatal("s2 命令状态应保留")
	}
}

func TestSessionCommandControllerRowsSurviveWithoutGateway(t *testing.T) {
	controller := NewSessionCommandController(nil, nil, nil)
	frame := nd17ControllerFrame("s9",
		`{"rowId":1,"turnId":"t","kind":"toolCall","toolCallId":"tc","toolName":"Bash","status":"success","inputText":"ls","output":{"text":"ok"}}`)
	if !controller.IngestConversationFrame("s9", frame) {
		t.Fatal("无网关时仍应解码投影")
	}
	rows, _, _ := controller.ConversationRows("s9")
	if len(rows) != 1 || rows[0].Kind != contracts.RowToolCall || rows[0].Output == nil || rows[0].Output.Text != "ok" {
		t.Fatalf("工具行快照错误: %+v", rows)
	}
}
