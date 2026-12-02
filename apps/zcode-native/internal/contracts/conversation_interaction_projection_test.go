package contracts

import "testing"

func TestConversationProjectionInteractionsSnapshot(t *testing.T) {
	projection := &ConversationProjection{}
	changed, err := projection.ApplyFrame(snapshotFrame(`{
		"protocolVersion":1,"sessionId":"s1","logEpoch":"e1","seq":10,"revision":2,
		"control":{"canStop":false},"inputRouting":{"mode":"startNow"},"config":{"followupMode":"queue"},
		"queue":{"items":[],"autoDrain":true},
		"pendingInteractions":[
			{"interactionId":"i1","kind":"permission","anchorRowId":3,"createdAt":10,
			 "payload":{"kind":"permission","toolCallId":"tc","toolName":"Bash","summary":"run",
			 "options":[{"optionId":"allowOnce","label":"Allow","kind":"allowOnce"}]}}
		],
		"workspaceHookAdmission":{"pendingCount":2,"bundleDigest":"` + testDigest + `","workspaceIdentity":"w1"},
		"rows":{"window":[]}}`))
	if err != nil || !changed {
		t.Fatalf("snapshot 应生效: %v", err)
	}
	if len(projection.Interactions) != 1 || projection.Interactions[0].InteractionID != "i1" {
		t.Fatalf("交互未解析: %+v", projection.Interactions)
	}
	if projection.HookAdmission == nil || projection.HookAdmission.PendingCount != 2 {
		t.Fatalf("软门禁未解析: %+v", projection.HookAdmission)
	}
}

func TestConversationProjectionInteractionsDelta(t *testing.T) {
	projection := &ConversationProjection{}
	if _, err := projection.ApplyFrame(snapshotFrame(`{
		"protocolVersion":1,"sessionId":"s1","logEpoch":"e1","seq":10,"revision":1,
		"control":{"canStop":false},"inputRouting":{"mode":"startNow"},"config":{"followupMode":"queue"},
		"queue":{"items":[],"autoDrain":true},
		"pendingInteractions":[
			{"interactionId":"i1","kind":"userInput","anchorRowId":null,"createdAt":10,
			 "payload":{"kind":"userInput","prompt":"q","freeText":true}}
		],
		"workspaceHookAdmission":{"pendingCount":1,"bundleDigest":"` + testDigest + `"},
		"rows":{"window":[]}}`)); err != nil {
		t.Fatalf("基线失败: %v", err)
	}
	changed, err := projection.ApplyFrame(deltaFrame(`{"op":"state.updated","patch":{
		"revision":2,"pendingInteractions":[],"workspaceHookAdmission":null}}`, 11))
	if err != nil || !changed {
		t.Fatalf("交互补丁应生效: %v %v", changed, err)
	}
	if len(projection.Interactions) != 0 || projection.HookAdmission != nil {
		t.Fatalf("交互补丁应整体替换并清空软门禁: %+v %+v", projection.Interactions, projection.HookAdmission)
	}
	if changed, err := projection.ApplyFrame(deltaFrame(`{"op":"state.updated","patch":{"revision":3}}`, 11)); err != nil || changed {
		t.Fatalf("旧水位应忽略: %v %v", changed, err)
	}
}

func TestConversationProjectionRejectsInvalidInteractionDelta(t *testing.T) {
	projection := &ConversationProjection{}
	if _, err := projection.ApplyFrame(snapshotFrame(`{
		"protocolVersion":1,"sessionId":"s1","logEpoch":"e1","seq":10,"revision":1,
		"control":{"canStop":false},"inputRouting":{"mode":"startNow"},"config":{"followupMode":"queue"},
		"queue":{"items":[],"autoDrain":true},"rows":{"window":[]}}`)); err != nil {
		t.Fatalf("基线失败: %v", err)
	}
	_, err := projection.ApplyFrame(deltaFrame(`{"op":"state.updated","patch":{"revision":2,
		"pendingInteractions":[{"interactionId":"i1","kind":"permission","createdAt":1,
		"payload":{"kind":"userInput"}}]}}`, 11))
	if err == nil {
		t.Fatal("kind 不一致的交互应拒绝整帧")
	}
	if len(projection.Interactions) != 0 || projection.State.Revision != 1 {
		t.Fatalf("损坏帧不应改变状态: %+v", projection.State)
	}
}
