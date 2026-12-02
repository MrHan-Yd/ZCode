package contracts

import (
	"strings"
	"testing"
)

func hookReviewJSON(items string, summary string) string {
	return `{"kind":"workspaceHookReview","reviewFlowId":"flow-1","generation":2,
		"interactionId":"hook-1","sessionId":"s1","taskId":"t1","runId":"r1",
		"workspaceIdentity":"w1","workspaceLabel":"demo","bundleDigest":"` + testDigest + `",
		"createdAt":10,"deadlineAt":20,"sourceFiles":[{"path":"/w/hooks.json","displayPath":"hooks.json","editable":true}],
		"summary":` + summary + `,"items":[` + items + `],"warningCode":"workspace_hooks_execute_code"}`
}

func hookItemJSON(id, trust string) string {
	return `{"reviewItemId":"` + id + `","event":"PreToolUse","type":"command",
		"displayName":"lint","displayCommand":"npm run lint","sourcePath":"/w/hooks.json",
		"resolvedTimeoutMs":1000,"resolvedMaxOutputBytes":2048,"executionMode":"foreground",
		"configuredEnabled":true,"editable":true,"trustState":"` + trust + `"}`
}

func TestParseWorkspaceHookReview(t *testing.T) {
	raw := hookReviewJSON(hookItemJSON("item-1", "pending_trust")+","+hookItemJSON("item-2", "trusted_persistent"),
		`{"eventCount":1,"hookCount":2,"pendingCount":1}`)
	review, err := ParseWorkspaceHookReviewPayload([]byte(raw))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if review.InteractionID != "hook-1" || len(review.Items) != 2 || !review.Items[0].Trustable() ||
		review.Items[1].Trustable() || review.Summary.PendingCount != 1 {
		t.Fatalf("审查载荷字段错误: %+v", review)
	}
	target := review.TargetOf()
	if err := target.Validate(); err != nil {
		t.Fatalf("target 非法: %v", err)
	}
}

func TestParseWorkspaceHookReviewRejectsInvalid(t *testing.T) {
	cases := []string{
		hookReviewJSON(hookItemJSON("a", "pending_trust"), `{"eventCount":1,"hookCount":2,"pendingCount":1}`),
		hookReviewJSON(hookItemJSON("a", "pending_trust"), `{"eventCount":1,"hookCount":1,"pendingCount":0}`),
		hookReviewJSON(hookItemJSON("a", "pending_trust")+","+hookItemJSON("a", "pending_trust"),
			`{"eventCount":1,"hookCount":2,"pendingCount":2}`),
		hookReviewJSON(hookItemJSON("a", "unknown_state"), `{"eventCount":1,"hookCount":1,"pendingCount":1}`),
		strings.Replace(hookReviewJSON(hookItemJSON("a", "pending_trust"),
			`{"eventCount":1,"hookCount":1,"pendingCount":1}`), `"deadlineAt":20`, `"deadlineAt":5`, 1),
		strings.Replace(hookReviewJSON(hookItemJSON("a", "pending_trust"),
			`{"eventCount":1,"hookCount":1,"pendingCount":1}`), `"warningCode":"workspace_hooks_execute_code"`, `"warningCode":"other"`, 1),
	}
	for index, raw := range cases {
		if _, err := ParseWorkspaceHookReviewPayload([]byte(raw)); err == nil {
			t.Fatalf("非法审查载荷 %d 应拒绝", index)
		}
	}
}

func TestHookReviewCommandPayloads(t *testing.T) {
	raw := hookReviewJSON(hookItemJSON("item-1", "pending_trust")+","+hookItemJSON("item-2", "trusted_persistent"),
		`{"eventCount":1,"hookCount":2,"pendingCount":1}`)
	review, err := ParseWorkspaceHookReviewPayload([]byte(raw))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	respond, err := NewRespondWorkspaceHookReviewPayload(*review, []string{"item-1"})
	if err != nil || respond.Decision.Action != "trust_selected" || respond.InteractionID != "hook-1" {
		t.Fatalf("信任 payload 错误: %+v %v", respond, err)
	}
	if _, err := NewRespondWorkspaceHookReviewPayload(*review, []string{"missing"}); err == nil {
		t.Fatal("未知审查项应拒绝")
	}
	if _, err := NewRespondWorkspaceHookReviewPayload(*review, []string{"item-1", "item-1"}); err == nil {
		t.Fatal("重复审查项应拒绝")
	}
	if _, err := NewRespondWorkspaceHookReviewPayload(*review, nil); err == nil {
		t.Fatal("空选择应拒绝")
	}
	if _, err := NewToggleWorkspaceHookReviewItemPayload(*review, "missing", true); err == nil {
		t.Fatal("未知启停项应拒绝")
	}
	if toggle, err := NewToggleWorkspaceHookReviewItemPayload(*review, "item-1", false); err != nil || toggle.Enabled {
		t.Fatalf("启停 payload 错误: %+v %v", toggle, err)
	}
	revoke, err := NewRevokeWorkspaceHookTrustPayload(*review, []string{"item-1"})
	if err != nil || len(revoke.ReviewItemIDs) != 1 || len(revoke.HookDeclarationDigests) != 0 {
		t.Fatalf("flow 撤销错误: %+v %v", revoke, err)
	}
	nonFlow, err := NewRevokeWorkspaceHookTrustNonFlowPayload("s1", "", "w1", testDigest, []string{testDigest})
	if err != nil || len(nonFlow.HookDeclarationDigests) != 1 {
		t.Fatalf("non-flow 撤销错误: %+v %v", nonFlow, err)
	}
	if _, err := NewRevokeWorkspaceHookTrustNonFlowPayload("s1", "", "w1", testDigest, []string{"bad"}); err == nil {
		t.Fatal("非法摘要应拒绝")
	}
	both := revoke
	both.HookDeclarationDigests = []string{testDigest}
	if err := both.Validate(); err == nil {
		t.Fatal("两种 target 形态并存应拒绝")
	}
	if request, err := NewRequestWorkspaceHookReviewPayload("s1", "", "w1", testDigest); err != nil || request.SessionID != "s1" {
		t.Fatalf("请求审核 payload 错误: %+v %v", request, err)
	}
	if _, err := NewRequestWorkspaceHookReviewPayload("s1", "", "w1", "bad"); err == nil {
		t.Fatal("非法 bundleDigest 应拒绝")
	}
}
