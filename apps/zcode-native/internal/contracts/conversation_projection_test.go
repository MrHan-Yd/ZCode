package contracts

import "testing"

func snapshotFrame(inner string) []byte {
	return []byte(`{"topic":"conversation/s1","subscriptionId":"sub-1","fromSeq":0,"toSeq":10,
		"sentAt":1,"payload":{"kind":"snapshot","snapshot":` + inner + `}}`)
}

func deltaFrame(inner string, toSeq int64) []byte {
	return []byte(`{"topic":"conversation/s1","subscriptionId":"sub-1","fromSeq":10,"toSeq":` +
		itoa(toSeq) + `,"sentAt":1,"payload":{"kind":"deltas","deltas":[` + inner + `]}}`)
}

func itoa(value int64) string {
	if value == 0 {
		return "0"
	}
	buffer := [20]byte{}
	index := len(buffer)
	for value > 0 {
		index--
		buffer[index] = byte('0' + value%10)
		value /= 10
	}
	return string(buffer[index:])
}

func TestConversationProjectionSnapshot(t *testing.T) {
	projection := &ConversationProjection{}
	changed, err := projection.ApplyFrame(snapshotFrame(`{
		"protocolVersion":1,"sessionId":"s1","logEpoch":"e1","seq":10,"revision":4,
		"control":{"canStop":true},
		"inputRouting":{"mode":"enqueue","reasonCode":"x"},
		"config":{"followupMode":"guide"},
		"queue":{"items":[{"queueItemId":"q1","sourceCommandId":"c1","text":"hi","kind":"sendText",
			"delivery":{"admitted":"queue"},"order":{"admissionSeq":2},"dispatch":{"state":"queued"}}],"autoDrain":false},
		"rows":{"window":[
			{"rowId":1,"turnId":"t1","kind":"userInput","origin":"realUser","sourceCommandId":"c2"},
			{"rowId":2,"turnId":"t1","kind":"timelineMarker","lane":"assistantWork","sourceCommandId":"c3","marker":{"type":"compact","origin":"auto","status":"success"}},
			{"rowId":3,"turnId":"t1","kind":"assistantText","state":"complete","text":"hi"}
		]}}`))
	if err != nil || !changed {
		t.Fatalf("snapshot 应生效: %v", err)
	}
	state := projection.State
	if state.SessionID != "s1" || state.Revision != 4 || state.Routing != RoutingEnqueue ||
		state.FollowupMode != FollowupGuide || !state.CanStop {
		t.Fatalf("snapshot 字段解析错误: %+v", state)
	}
	if len(state.Queue.Items) != 1 || state.Queue.Items[0].QueueItemID != "q1" ||
		state.Queue.Items[0].Delivery != DeliveryQueue || state.Queue.Items[0].AdmissionSeq != 2 {
		t.Fatalf("queue 解析错误: %+v", state.Queue)
	}
	ids := state.SettledCommandIDs()
	if len(ids) != 3 {
		t.Fatalf("结算 id 应包含 queue/userInput/compact: %v", ids)
	}
}

func TestConversationProjectionDelta(t *testing.T) {
	projection := &ConversationProjection{}
	if _, err := projection.ApplyFrame(snapshotFrame(`{
		"protocolVersion":1,"sessionId":"s1","logEpoch":"e1","seq":10,"revision":1,
		"control":{"canStop":false},"inputRouting":{"mode":"startNow"},"config":{"followupMode":"queue"},
		"queue":{"items":[],"autoDrain":true},"rows":{"window":[]}}`)); err != nil {
		t.Fatalf("基线失败: %v", err)
	}
	changed, err := projection.ApplyFrame(deltaFrame(`{"op":"state.updated","patch":{
		"revision":2,"inputRouting":{"mode":"guide"},"queue":{"items":[],"autoDrain":false}}}`, 11))
	if err != nil || !changed {
		t.Fatalf("增量应生效: %v", err)
	}
	if projection.State.Revision != 2 || projection.State.Routing != RoutingGuide || projection.State.Queue.AutoDrain {
		t.Fatalf("增量字段错误: %+v", projection.State)
	}
	if changed, err := projection.ApplyFrame(deltaFrame(`{"op":"state.updated","patch":{"revision":9}}`, 11)); err != nil || changed {
		t.Fatalf("旧水位帧应忽略: %v %v", changed, err)
	}
	changed, err = projection.ApplyFrame(deltaFrame(`{"op":"row.appended","row":{"rowId":1,"turnId":"t1","kind":"userInput","origin":"realUser","sourceCommandId":"c9"}}`, 12))
	if err != nil || !changed {
		t.Fatalf("user row 应结算: %v %v", changed, err)
	}
	if ids := projection.State.SettledCommandIDs(); len(ids) != 1 || ids[0] != "c9" {
		t.Fatalf("结算 id 错误: %v", ids)
	}
}

func TestConversationProjectionRejectsInvalidSnapshot(t *testing.T) {
	projection := &ConversationProjection{}
	if _, err := projection.ApplyFrame(snapshotFrame(`{"protocolVersion":2,"sessionId":"s1"}`)); err == nil {
		t.Fatal("错误版本应拒绝")
	}
	if _, err := projection.ApplyFrame(deltaFrame(`{"op":"state.updated","patch":{"revision":1}}`, 3)); err == nil {
		t.Fatal("缺基线增量应拒绝")
	}
}

func TestConversationProjectionWorkflowRuns(t *testing.T) {
	projection := &ConversationProjection{}
	changed, err := projection.ApplyFrame(snapshotFrame(`{
		"protocolVersion":1,"sessionId":"s1","logEpoch":"e1","seq":10,"revision":1,
		"control":{"canStop":false},"inputRouting":{"mode":"startNow"},"config":{"followupMode":"queue"},
		"queue":{"items":[],"autoDrain":true},"rows":{"window":[]},
		"workflowRuns":{"revision":1,"runs":[{
			"runId":"r1","status":"running","usage":{"spentTokens":1,"nodesUsed":1},
			"actors":[{"siteId":"a","ordinal":1,"status":"running"}],
			"nodes":[{"siteId":"n","ordinal":1,"phase":"executing"}],
			"reports":[{"siteId":"rep","ordinal":1,"preview":"x"}],
			"lastEventSequence":4}]}}`))
	if err != nil || !changed {
		t.Fatalf("snapshot 应生效: %v", err)
	}
	if projection.WorkflowRuns == nil || projection.WorkflowRuns.Revision != 1 ||
		len(projection.WorkflowRuns.Runs) != 1 {
		t.Fatalf("workflowRuns 未解析: %+v", projection.WorkflowRuns)
	}

	changed, err = projection.ApplyFrame(deltaFrame(`{"op":"workflowRun.updated","runId":"r1","revision":2,
		"run":{"status":"completed","lastEventSequence":6},
		"cleared":["pendingQuestions"],
		"removedActors":[{"siteId":"a","ordinal":1}],
		"actors":[{"siteId":"b","ordinal":1,"status":"completed"}],
		"nodes":[{"siteId":"n","ordinal":1,"phase":"settled","outcome":"ok"}]}`, 11))
	if err != nil || !changed {
		t.Fatalf("run 增量应生效: %v %v", changed, err)
	}
	run := projection.WorkflowRuns.Runs[0]
	if projection.WorkflowRuns.Revision != 2 || run.Status != "completed" ||
		len(run.Actors) != 1 || run.Actors[0].SiteID != "b" ||
		len(run.Nodes) != 1 || run.Nodes[0].Phase != "settled" {
		t.Fatalf("run 增量归并错误: %+v", run)
	}

	changed, err = projection.ApplyFrame(deltaFrame(`{"op":"workflowRun.updated","runId":"r2","revision":3,
		"run":{"runId":"r2","status":"pending","usage":{"spentTokens":0,"nodesUsed":0},"lastEventSequence":0}}`, 12))
	if err != nil || !changed {
		t.Fatalf("birth 增量应生效: %v %v", changed, err)
	}
	if len(projection.WorkflowRuns.Runs) != 2 {
		t.Fatalf("birth 后应有两条 run: %+v", projection.WorkflowRuns.Runs)
	}

	changed, err = projection.ApplyFrame(deltaFrame(`{"op":"workflowRun.removed","runId":"r2","revision":4}`, 13))
	if err != nil || !changed {
		t.Fatalf("removal 增量应生效: %v %v", changed, err)
	}
	if len(projection.WorkflowRuns.Runs) != 1 || projection.WorkflowRuns.Revision != 4 {
		t.Fatalf("removal 归并错误: %+v", projection.WorkflowRuns)
	}

	if _, err := projection.ApplyFrame(deltaFrame(`{"op":"workflowRun.updated","runId":"r1","run":{"status":"running"}}`, 14)); err == nil {
		t.Fatal("缺 revision 的 run 增量应拒绝")
	}

	changed, err = projection.ApplyFrame(deltaFrame(`{"op":"state.updated","patch":{"revision":9,
		"workflowRuns":{"revision":9,"runs":[]}}}`, 15))
	if err != nil || !changed {
		t.Fatalf("state.updated 整键替换应生效: %v %v", changed, err)
	}
	if projection.WorkflowRuns == nil || len(projection.WorkflowRuns.Runs) != 0 ||
		projection.WorkflowRuns.Revision != 9 {
		t.Fatalf("workflowRuns 整键替换错误: %+v", projection.WorkflowRuns)
	}
}
