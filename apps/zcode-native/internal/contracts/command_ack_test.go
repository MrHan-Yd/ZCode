package contracts

import (
	"strings"
	"testing"
)

func TestParseCommandAckAcceptedCreate(t *testing.T) {
	ack, err := ParseCommandAck([]byte(`{
		"commandId":"c1","status":"accepted","revisionAtDecision":4,
		"result":{"type":"createSession","sessionId":"s1","input":{"delivery":"queue","inputId":"c1"}}
	}`))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if !ack.Accepted() || ack.Result == nil || ack.Result.SessionID != "s1" {
		t.Fatalf("结果非法: %+v", ack)
	}
	if delivery := ack.Result.InputDelivery(); delivery != DeliveryQueue {
		t.Fatalf("delivery 应为 queue: %q", delivery)
	}
}

func TestParseCommandAckRequiresReasonAndRevision(t *testing.T) {
	cases := []string{
		`{"commandId":"c","status":"rejected","revisionAtDecision":1}`,
		`{"commandId":"c","status":"accepted"}`,
		`{"commandId":"","status":"accepted","revisionAtDecision":1}`,
		`{"commandId":"c","status":"unknown","revisionAtDecision":1}`,
		`{"commandId":"c","status":"accepted","revisionAtDecision":1,"result":{"type":"createSession"}}`,
		`{"commandId":"c","status":"accepted","revisionAtDecision":1,"result":{"type":"inputAccepted","delivery":"startNow"}}`,
	}
	for _, raw := range cases {
		if _, err := ParseCommandAck([]byte(raw)); err == nil {
			t.Fatalf("非法 ACK 应拒绝: %s", raw)
		}
	}
	noop, err := ParseCommandAck([]byte(`{"commandId":"c","status":"noop","reasonCode":"queue.itemMissing","revisionAtDecision":9}`))
	if err != nil || noop.Status != AckNoop {
		t.Fatalf("noop 应可解析: %+v %v", noop, err)
	}
}

func TestParseCommandsQueryResult(t *testing.T) {
	result, err := ParseCommandsQueryResult([]byte(`{
		"results":[
			{"key":{"sessionId":null,"commandId":"c1"},"result":"unknown"},
			{"key":{"sessionId":"s1","commandId":"c2"},"result":{"commandId":"c2","status":"failed",
				"reasonCode":"fault.command.inputDiscardedOnRestart","revisionAtDecision":2,
				"result":{"type":"inputDisposition","delivery":"startNow"}}}
		]
	}`))
	if err != nil {
		t.Fatalf("解析查询结果失败: %v", err)
	}
	if len(result.Results) != 2 || !result.Results[0].Unknown || result.Results[1].Ack == nil {
		t.Fatalf("查询结果非法: %+v", result)
	}
	if result.Results[1].Ack.NeedsHeldQueueConfirmation() {
		t.Fatal("discarded 不应被当成 held 确认")
	}
	if _, err := ParseCommandsQueryResult([]byte(`{"results":[]}`)); err == nil {
		t.Fatal("空批次应拒绝")
	}
}

func TestCommandsQueryParamsValidation(t *testing.T) {
	session := "s1"
	base := CommandsQueryParams{Commands: []CommandKey{{SessionID: &session, CommandID: "c1"}}}
	if err := base.Validate(); err != nil {
		t.Fatalf("合法批次被拒绝: %v", err)
	}
	tooMany := CommandsQueryParams{Commands: make([]CommandKey, 65)}
	for index := range tooMany.Commands {
		tooMany.Commands[index] = CommandKey{SessionID: &session, CommandID: "c" + string(rune('a'+index%26)) + string(rune('a'+index/26))}
	}
	if err := tooMany.Validate(); err == nil || !strings.Contains(err.Error(), "1..64") {
		t.Fatalf("超限批次应拒绝: %v", err)
	}
	duplicate := CommandsQueryParams{Commands: []CommandKey{
		{SessionID: &session, CommandID: "c1"},
		{SessionID: &session, CommandID: "c1"},
	}}
	if err := duplicate.Validate(); err == nil {
		t.Fatal("重复键应拒绝")
	}
}
