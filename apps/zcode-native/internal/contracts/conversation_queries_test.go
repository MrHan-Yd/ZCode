package contracts

import (
	"strings"
	"testing"
)

func TestParseRowsRangeResult(t *testing.T) {
	raw := []byte(`{"rows":[
		{"rowId":1,"turnId":"t1","kind":"userInput","origin":"realUser","text":"早"},
		{"rowId":2,"turnId":"t1","kind":"assistantText","state":"complete","text":"答"}
	],"atSeq":3,"atRevision":2,"atLogEpoch":"e1","hasMore":true}`)
	result, err := ParseRowsRangeResult(raw)
	if err != nil {
		t.Fatalf("解析行分页失败: %v", err)
	}
	if len(result.Rows) != 2 || !result.HasMore || result.AtLogEpoch != "e1" || result.AtRevision != 2 {
		t.Fatalf("行分页结果错误：%+v", result)
	}
	if _, err := ParseRowsRangeResult([]byte(`{"rows":[
		{"rowId":1,"turnId":"t1","kind":"bogus","origin":"realUser","text":"x"}
	],"atSeq":1,"atRevision":1,"atLogEpoch":"e1","hasMore":false}`)); err == nil {
		t.Fatal("未知行 kind 应拒绝整帧")
	}
	if _, err := ParseRowsRangeResult([]byte(`{"rows":[
		{"rowId":1,"turnId":"t1","kind":"userInput","origin":"realUser","text":"x"}
	],"atSeq":1,"atRevision":1,"hasMore":false}`)); err == nil {
		t.Fatal("有行却缺 logEpoch 应拒绝")
	}
}

func TestParseFileRewindPreview(t *testing.T) {
	raw := []byte(`{"canApply":true,
		"safeFiles":[{"action":"restore","operationCount":2,"path":"a.txt","toolNames":["Write"]}],
		"unsafeFiles":[{"path":"b.txt","reason":"external_modified","operationCount":1,"toolNames":["Edit"]}],
		"ignoredFiles":[{"path":"c.txt","reason":"bash_ignored","operationCount":1,"toolNames":["Bash"]}]}`)
	preview, err := ParseFileRewindPreview(raw)
	if err != nil {
		t.Fatalf("解析预检失败: %v", err)
	}
	if !preview.CanApply || len(preview.SafeFiles) != 1 || len(preview.UnsafeFiles) != 1 ||
		len(preview.IgnoredFiles) != 1 {
		t.Fatalf("预检结果错误：%+v", preview)
	}
	if _, err := ParseFileRewindPreview([]byte(`{"canApply":true,
		"safeFiles":[],"unsafeFiles":[{"path":"b.txt","reason":"weird","operationCount":1,"toolNames":[]}],
		"ignoredFiles":[]}`)); err == nil {
		t.Fatal("未知 unsafe reason 应拒绝")
	}
	if _, err := ParseFileRewindPreview([]byte(`{"canApply":false,
		"safeFiles":[{"action":"restore","operationCount":1,"path":"a.txt","toolNames":[]}],
		"unsafeFiles":[],"ignoredFiles":[]}`)); err == nil {
		t.Fatal("canApply=false 却含可执行文件应拒绝")
	}
}

func TestRowTargetCommandRequiresLogEpoch(t *testing.T) {
	session := "s1"
	revision := int64(2)
	if _, err := NewCommandEnvelope(CommandEnvelopeInput{
		CommandID: "c1", ClientID: "cl", SessionID: &session, BaseRevision: &revision,
		Type: CommandForkAssistant, Payload: RowTargetPayload{Target: ConversationRowTarget{RowID: 1, EntityID: "e1"}},
	}); err == nil || !strings.Contains(err.Error(), "baseLogEpoch") {
		t.Fatalf("行目标命令缺 baseLogEpoch 应拒绝：%v", err)
	}
	epoch := "e1"
	envelope, err := NewCommandEnvelope(CommandEnvelopeInput{
		CommandID: "c1", ClientID: "cl", SessionID: &session, BaseRevision: &revision,
		BaseLogEpoch: &epoch, Type: CommandForkAssistant,
		Payload: RowTargetPayload{Target: ConversationRowTarget{RowID: 1, EntityID: "e1"}},
	})
	if err != nil {
		t.Fatalf("完整行目标信封应通过: %v", err)
	}
	if envelope.BaseLogEpoch == nil || *envelope.BaseLogEpoch != "e1" {
		t.Fatal("信封未携带 baseLogEpoch")
	}
}

func TestParseApplyFileRewindAck(t *testing.T) {
	ack, err := ParseCommandAck([]byte(`{"commandId":"c1","status":"accepted","revisionAtDecision":3,
		"result":{"type":"applyFileRewind","applied":true,"response":"ok",
		"preview":{"canApply":true,"safeFiles":[],"unsafeFiles":[],"ignoredFiles":[]}}}`))
	if err != nil {
		t.Fatalf("解析回滚 ACK 失败: %v", err)
	}
	if ack.Result == nil || !ack.Result.Applied || ack.Result.Preview == nil || !ack.Result.Preview.CanApply {
		t.Fatalf("回滚 ACK 结果错误：%+v", ack.Result)
	}
	if _, err := ParseCommandAck([]byte(`{"commandId":"c1","status":"accepted","revisionAtDecision":3,
		"result":{"type":"applyFileRewind","applied":true}}`)); err == nil {
		t.Fatal("applyFileRewind 缺 preview 应拒绝")
	}
}

func TestApplyOlderRowsAnchorGuard(t *testing.T) {
	projection := &ConversationProjection{
		Rows:           []ConversationRow{{RowID: 10, TurnID: "t2", Kind: RowUserInput}},
		RowsTotalCount: 10,
	}
	first := int64(10)
	projection.RowsFirstRowID = &first
	older := []ConversationRow{
		{RowID: 1, TurnID: "t1", Kind: RowUserInput},
		{RowID: 2, TurnID: "t1", Kind: RowAssistantText},
	}
	if !projection.ApplyOlderRows(10, older) {
		t.Fatal("锚点一致时应合并历史行")
	}
	if len(projection.Rows) != 3 || projection.Rows[0].RowID != 1 || *projection.RowsFirstRowID != 1 {
		t.Fatalf("历史行未前插：%+v", projection.Rows)
	}
	if projection.ApplyOlderRows(10, older) {
		t.Fatal("锚点已变化时应丢弃整批")
	}
}
