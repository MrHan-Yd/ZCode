package contracts

import "testing"

func TestConversationProjectionSharedContextSnapshotAndDelta(t *testing.T) {
	projection := &ConversationProjection{}
	changed, err := projection.ApplyFrame(snapshotFrame(`{
		"protocolVersion":1,"sessionId":"s1","logEpoch":"e1","seq":10,"revision":4,
		"control":{"canStop":false},"inputRouting":{"mode":"startNow"},
		"config":{"followupMode":"queue"},"queue":{"items":[],"autoDrain":false},
		"rows":{"window":[]},
		"sharedContextImport":{"contextId":"ctx-1","title":"分享","shareUrl":"https://z.ai/cn/share/abc","status":"pending"}
	}`))
	if err != nil || !changed {
		t.Fatalf("snapshot 应生效: %v", err)
	}
	shared := projection.SharedContextImport
	if shared == nil || shared.ContextID != "ctx-1" || shared.Status != SharedContextPending ||
		!shared.Attachable() {
		t.Fatalf("sharedContextImport 解析错误: %+v", shared)
	}
	changed, err = projection.ApplyFrame(deltaFrame(`{
		"op":"state.updated","patch":{"sharedContextImport":{
			"contextId":"ctx-1","title":"分享","shareUrl":"https://z.ai/cn/share/abc","status":"discarded"}}
	}`, 11))
	if err != nil || !changed {
		t.Fatalf("delta 应生效: %v", err)
	}
	if projection.SharedContextImport == nil ||
		projection.SharedContextImport.Status != SharedContextDiscarded ||
		projection.SharedContextImport.Attachable() {
		t.Fatalf("discarded 应更新且不可附加: %+v", projection.SharedContextImport)
	}
}
