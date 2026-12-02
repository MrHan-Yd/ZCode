package contracts

import (
	"encoding/json"
	"strings"
	"testing"
)

type jsonRawMessage = json.RawMessage

func jsonRaw(value string) json.RawMessage {
	return json.RawMessage(value)
}

func nd17SnapshotFrame(rows string, totalCount int, firstRowID int) []byte {
	return []byte(`{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":10,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":10,"revision":2,"control":{"canStop":true},"inputRouting":{"mode":"startNow"},
		"config":{"followupMode":"queue"},"queue":{"items":[],"autoDrain":true},
		"rows":{"window":[` + rows + `],"totalCount":` + itoa(int64(totalCount)) +
		`,"firstRowId":` + itoa(int64(firstRowID)) + `}}}}`)
}

func nd17RowFixtures() string {
	return strings.Join([]string{
		`{"rowId":1,"turnId":"t1","kind":"turnHeader","origin":"userInput","executionKind":"agent",
			"state":"completedSuccess","startedAt":1000,"endedAt":66000,"activeMs":65000,
			"fileChanges":{"additions":5,"deletions":2,"files":1}}`,
		`{"rowId":2,"turnId":"t1","kind":"userInput","origin":"realUser","text":"帮我检查一下\n引擎尾注",
			"epilogueStart":6,"sourceCommandId":"c1",
			"attachments":[{"ref":"att1","fileName":"a.png","mime":"image/png","bytes":2048}]}`,
		`{"rowId":3,"turnId":"t1","kind":"reasoning","assistantResponseId":"resp1",
			"state":"complete","text":"分析中","durationMs":3000}`,
		`{"rowId":4,"turnId":"t1","kind":"toolCall","assistantResponseId":"resp1",
			"toolCallId":"tc1","toolName":"Bash","status":"success","inputText":"ls",
			"startedAt":1500,"endedAt":4500,
			"output":{"text":"total 1\nfile","display":{"kind":"file_diff","filePath":"a.txt",
			"additions":5,"deletions":2},"truncated":{"totalBytes":100,"ref":"out-ref"}},
			"display":{"kind":"mcp_tool","serverName":"srv","toolName":"t"}}`,
		`{"rowId":5,"turnId":"t1","kind":"toolCall","assistantResponseId":"resp1",
			"toolCallId":"tc2","toolName":"Read","status":"running","inputText":"b.txt"}`,
		`{"rowId":6,"turnId":"t1","kind":"assistantText","state":"complete","text":"已完成修改。"}`,
		`{"rowId":7,"turnId":"t1","kind":"timelineMarker","lane":"turnTailBoundary",
			"marker":{"type":"retryNotice","attempt":2,"reasonCode":"overloaded"}}`,
		`{"rowId":8,"turnId":"t1","kind":"subagent","subagentType":"Explore","status":"success",
			"summaryText":"找到 3 个入口","childSessionId":"child-1","backgrounded":true}`,
		`{"rowId":9,"turnId":"t1","kind":"hookInvocation","hookInvocationId":"h1",
			"hookEventName":"PostToolUse","hookCount":1,"state":"completed","lane":"toolAfter",
			"executions":[{"hookRunId":"hr1","hookIndex":0,"didExecute":true,"state":"completed",
			"outcome":"success","displayName":"fmt"}]}`,
	}, ",")
}

func TestDecodeConversationRowsAllKinds(t *testing.T) {
	rows, err := DecodeConversationRows([]jsonRawMessage{
		jsonRaw(`{"rowId":1,"turnId":"t1","kind":"turnHeader","origin":"userInput","state":"running","activeMs":1200,"fileChanges":{"additions":2,"deletions":1,"files":1}}`),
		jsonRaw(`{"rowId":2,"turnId":"t1","kind":"userInput","origin":"realUser","text":"hi","epilogueStart":0,"attachments":[{"ref":"a","fileName":"a.txt","mime":"text/plain","bytes":3}]}`),
		jsonRaw(`{"rowId":3,"turnId":"t1","kind":"assistantText","state":"streaming","text":"part"}`),
		jsonRaw(`{"rowId":4,"turnId":"t1","kind":"reasoning","state":"interrupted","text":"think","durationMs":500}`),
		jsonRaw(`{"rowId":5,"turnId":"t1","kind":"toolCall","toolCallId":"tc","toolName":"Edit","status":"error","inputText":"x","error":{"code":"E1","message":"boom"},"progress":{"bytes":12,"previewLine":"p","updatedAt":1}}`),
		jsonRaw(`{"rowId":6,"turnId":"t1","kind":"subagent","subagentType":"Plan","status":"running","summaryText":"s","backgrounded":true,"workId":"w"}`),
		jsonRaw(`{"rowId":7,"turnId":"t1","kind":"timelineMarker","lane":"lightBoundary","marker":{"type":"modelChange","toProvider":"p","toModel":"m","toThought":"high"}}`),
		jsonRaw(`{"rowId":8,"turnId":"t1","kind":"artifact","artifactVersionId":"v","logicalArtifactKey":"k","displayName":"report.md","artifactType":"md","mimeType":"text/markdown","sizeBytes":10,"sha256":"` + strings.Repeat("a", 64) + `","ref":"r","state":"current"}`),
		jsonRaw(`{"rowId":9,"turnId":"t1","kind":"hookInvocation","hookInvocationId":"h","hookEventName":"Stop","hookCount":1,"state":"completed","lane":"assistantWork","executions":[]}`),
	})
	if err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if len(rows) != 9 {
		t.Fatalf("行数错误: %d", len(rows))
	}
	if rows[0].FileChanges == nil || rows[0].FileChanges.Additions != 2 || rows[0].ActiveMs == nil {
		t.Fatalf("轮头字段丢失: %+v", rows[0])
	}
	if len(rows[1].Attachments) != 1 || rows[1].Attachments[0].FileName != "a.txt" {
		t.Fatalf("附件字段丢失: %+v", rows[1])
	}
	if rows[3].DurationMs == nil || *rows[3].DurationMs != 500 {
		t.Fatalf("推理耗时丢失: %+v", rows[3])
	}
	if rows[4].Error == nil || rows[4].Error.Code != "E1" || rows[4].Progress == nil {
		t.Fatalf("工具错误/进度丢失: %+v", rows[4])
	}
	if rows[5].ChildSessionID != "" || !rows[5].Backgrounded || rows[5].WorkID != "w" {
		t.Fatalf("子代理字段丢失: %+v", rows[5])
	}
	if rows[6].Marker == nil || rows[6].Marker.ToModel != "m" {
		t.Fatalf("marker 字段丢失: %+v", rows[6])
	}
	if rows[7].Artifact == nil || rows[7].Artifact.Type != "md" {
		t.Fatalf("产物字段丢失: %+v", rows[7])
	}
	if rows[8].HookState != "completed" {
		t.Fatalf("Hook 状态丢失: %+v", rows[8])
	}
}

func TestDecodeConversationRowIsolatesDisplayFailure(t *testing.T) {
	row, err := DecodeConversationRow(jsonRaw(`{"rowId":1,"turnId":"t1","kind":"toolCall",
		"toolCallId":"tc","toolName":"Bash","status":"success","inputText":"ls",
		"display":"not-an-object","output":{"text":"ok","display":{"kind":42}}}`))
	if err != nil {
		t.Fatalf("装饰载荷失败不应拒绝行: %v", err)
	}
	if row.Display != nil || row.Output == nil || row.Output.Display != nil {
		t.Fatalf("损坏 display 应只清空子载荷: %+v", row)
	}
	if row.Output.Text != "ok" {
		t.Fatalf("输出文本应保留: %+v", row.Output)
	}
}

func TestDecodeConversationRowRejectsStructuralDamage(t *testing.T) {
	cases := []string{
		`{"rowId":1,"turnId":"t1","kind":"unknown"}`,
		`{"rowId":1,"kind":"assistantText","state":"complete"}`,
		`{"rowId":2,"turnId":"t1","kind":"assistantText"}`,
		`{"rowId":3,"turnId":"t1","kind":"toolCall","toolName":"Bash","status":"error"}`,
		`{"rowId":4,"turnId":"t1","kind":"userInput","origin":"nope"}`,
	}
	for _, raw := range cases {
		if _, err := DecodeConversationRow(jsonRaw(raw)); err == nil {
			t.Fatalf("应拒绝非法行: %s", raw)
		}
	}
}

func TestConversationProjectionRowsSnapshotAndDeltas(t *testing.T) {
	projection := &ConversationProjection{}
	if _, err := projection.ApplyFrame(nd17SnapshotFrame(nd17RowFixtures(), 9, 1)); err != nil {
		t.Fatalf("snapshot 失败: %v", err)
	}
	rows, total, first := projection.RowsSnapshot()
	if len(rows) != 9 || total != 9 || first == nil || *first != 1 {
		t.Fatalf("行窗口错误: len=%d total=%d first=%v", len(rows), total, first)
	}
	if ids := projection.State.SettledCommandIDs(); len(ids) != 1 || ids[0] != "c1" {
		t.Fatalf("userInput 结算 id 错误: %v", ids)
	}
	if _, err := projection.ApplyFrame(deltaFrame(
		`{"op":"row.delta","rowId":6,"path":"text","append":"继续"}`, 11)); err != nil {
		t.Fatalf("文本增量失败: %v", err)
	}
	rows, _, _ = projection.RowsSnapshot()
	if rows[5].Text != "已完成修改。继续" {
		t.Fatalf("文本增量未应用: %q", rows[5].Text)
	}
	if _, err := projection.ApplyFrame(deltaFrame(
		`{"op":"row.upserted","row":{"rowId":5,"turnId":"t1","kind":"toolCall","toolCallId":"tc2",
		"toolName":"Read","status":"error","error":{"code":"E","message":"boom"}}}`, 12)); err != nil {
		t.Fatalf("整行替换失败: %v", err)
	}
	rows, _, _ = projection.RowsSnapshot()
	if rows[4].ToolStatus != "error" || rows[4].Error == nil {
		t.Fatalf("状态迁移未生效: %+v", rows[4])
	}
	changed, err := projection.ApplyFrame(deltaFrame(
		`{"op":"row.upserted","row":{"rowId":99,"turnId":"t1","kind":"assistantText","state":"complete","text":"x"}}`, 13))
	if err != nil || changed {
		t.Fatalf("未加载行替换应 no-op: %v %v", changed, err)
	}
	if _, err := projection.ApplyFrame(deltaFrame(`{"op":"row.removed","fromRowId":5}`, 14)); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	rows, total, _ = projection.RowsSnapshot()
	if len(rows) != 4 || total != 4 {
		t.Fatalf("删除后行窗口错误: len=%d total=%d", len(rows), total)
	}
}

func TestConversationProjectionRowsDeltaPaths(t *testing.T) {
	projection := &ConversationProjection{}
	if _, err := projection.ApplyFrame(nd17SnapshotFrame(
		`{"rowId":1,"turnId":"t1","kind":"reasoning","state":"streaming","text":""},`+
			`{"rowId":2,"turnId":"t1","kind":"toolCall","toolCallId":"tc","toolName":"Bash","status":"running","inputText":"","output":{"text":""}},`+
			`{"rowId":3,"turnId":"t1","kind":"subagent","subagentType":"Plan","status":"running","summaryText":""}`,
		3, 1)); err != nil {
		t.Fatalf("snapshot 失败: %v", err)
	}
	for index, delta := range []string{
		`{"op":"row.delta","rowId":1,"path":"text","append":"a"}`,
		`{"op":"row.delta","rowId":2,"path":"inputText","append":"ls"}`,
		`{"op":"row.delta","rowId":2,"path":"output.text","append":"out"}`,
		`{"op":"row.delta","rowId":3,"path":"summaryText","append":"sum"}`,
	} {
		if _, err := projection.ApplyFrame(deltaFrame(delta, int64(11+index))); err != nil {
			t.Fatalf("增量失败 %s: %v", delta, err)
		}
	}
	rows, _, _ := projection.RowsSnapshot()
	if rows[0].Text != "a" || rows[1].InputText != "ls" || rows[1].Output.Text != "out" || rows[2].SummaryText != "sum" {
		t.Fatalf("增量路径应用错误: %+v", rows)
	}
	if _, err := projection.ApplyFrame(deltaFrame(
		`{"op":"row.delta","rowId":3,"path":"text","append":"x"}`, 15)); err != nil {
		t.Fatalf("路径不匹配应 no-op 而非报错: %v", err)
	}
	if _, err := projection.ApplyFrame(deltaFrame(
		`{"op":"row.delta","rowId":1,"path":"bogus","append":"x"}`, 16)); err == nil {
		t.Fatal("非法流式路径应拒绝")
	}
}

func TestConversationProjectionRowsRemovedResetsBranchAnchor(t *testing.T) {
	projection := &ConversationProjection{}
	if _, err := projection.ApplyFrame(nd17SnapshotFrame(
		`{"rowId":1,"turnId":"t1","kind":"userInput","origin":"realUser","text":"a","sourceCommandId":"c1"},`+
			`{"rowId":2,"turnId":"t1","kind":"assistantText","state":"complete","text":"b"}`,
		5, 1)); err != nil {
		t.Fatalf("snapshot 失败: %v", err)
	}
	if _, err := projection.ApplyFrame(deltaFrame(`{"op":"row.removed","fromRowId":2}`, 11)); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	rows, total, first := projection.RowsSnapshot()
	if len(rows) != 1 || total != 4 || first == nil || *first != 1 {
		t.Fatalf("部分删除计数错误: len=%d total=%d first=%v", len(rows), total, first)
	}
	if _, err := projection.ApplyFrame(deltaFrame(`{"op":"row.removed","fromRowId":1}`, 12)); err != nil {
		t.Fatalf("整支删除失败: %v", err)
	}
	rows, total, first = projection.RowsSnapshot()
	if len(rows) != 0 || total != 0 || first != nil {
		t.Fatalf("整支删除应清空锚点: len=%d total=%d first=%v", len(rows), total, first)
	}
	if ids := projection.State.SettledCommandIDs(); len(ids) != 0 {
		t.Fatalf("删除后旧 commandId 不应继续结算: %v", ids)
	}
}

func TestConversationProjectionRejectsDamagedRowFrame(t *testing.T) {
	projection := &ConversationProjection{}
	if _, err := projection.ApplyFrame(nd17SnapshotFrame(
		`{"rowId":1,"turnId":"t1","kind":"assistantText","state":"complete","text":"ok"}`, 1, 1)); err != nil {
		t.Fatalf("基线失败: %v", err)
	}
	if _, err := projection.ApplyFrame(nd17SnapshotFrame(
		`{"rowId":2,"turnId":"t1","kind":"assistantText"}`, 2, 1)); err == nil {
		t.Fatal("损坏行应拒绝整帧")
	}
	rows, total, _ := projection.RowsSnapshot()
	if len(rows) != 1 || total != 1 || rows[0].Text != "ok" {
		t.Fatalf("损坏帧不应改变已有行: %+v", rows)
	}
}
