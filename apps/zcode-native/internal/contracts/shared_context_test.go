package contracts

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseSharedContextImport(t *testing.T) {
	raw := json.RawMessage(`{"contextId":"ctx-1","title":"分享会话","shareUrl":"https://z.ai/cn/share/abc","status":"pending"}`)
	parsed, err := ParseSharedContextImport(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if parsed == nil || parsed.ContextID != "ctx-1" || parsed.Status != SharedContextPending {
		t.Fatalf("解析结果错误: %+v", parsed)
	}
	if !parsed.Attachable() {
		t.Fatalf("pending 应可附加")
	}
	parsed.Status = SharedContextDiscarded
	if parsed.Attachable() {
		t.Fatalf("discarded 不应附加")
	}
}

func TestParseSharedContextImportLegacyAndInvalid(t *testing.T) {
	legacy, err := ParseSharedContextImport(json.RawMessage(`{"title":"旧分享"}`))
	if err != nil || legacy == nil || !legacy.Legacy || legacy.Attachable() {
		t.Fatalf("legacy 形状错误: %+v %v", legacy, err)
	}
	for name, raw := range map[string]string{
		"unknown field": `{"contextId":"c","title":"t","shareUrl":"https://z.ai/cn/share/x","status":"pending","extra":1}`,
		"bad url":       `{"contextId":"c","title":"t","shareUrl":"https://z.ai/share/x?y=1","status":"pending"}`,
		"bad status":    `{"contextId":"c","title":"t","shareUrl":"https://z.ai/cn/share/x","status":"nope"}`,
	} {
		if _, err := ParseSharedContextImport(json.RawMessage(raw)); err == nil {
			t.Fatalf("%s 应被拒绝", name)
		}
	}
	if parsed, err := ParseSharedContextImport(nil); err != nil || parsed != nil {
		t.Fatalf("空值应返回 nil: %+v %v", parsed, err)
	}
}

func TestSharedContextRefValidation(t *testing.T) {
	reference, err := NewSharedContextRef(" ctx-1 ")
	if err != nil || reference.Kind != "shared_context_import" || reference.ContextID != "ctx-1" {
		t.Fatalf("构造失败: %+v %v", reference, err)
	}
	if err := reference.Validate(); err != nil {
		t.Fatalf("引用应合法: %v", err)
	}
	if _, err := NewSharedContextRef("  "); err == nil {
		t.Fatalf("空 contextId 应拒绝")
	}
	if err := (SharedContextRef{Kind: "other", ContextID: "x"}).Validate(); err == nil ||
		!strings.Contains(err.Error(), "kind") {
		t.Fatalf("非法 kind 应拒绝: %v", err)
	}
}
