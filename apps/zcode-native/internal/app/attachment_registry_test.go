package app

import (
	"testing"

	"zcode-native/internal/contracts"
)

func remoteAttachment(id, remoteSessionID, path, identity string, generation int) contracts.Attachment {
	return contracts.Attachment{
		RequestID:    "req-" + id,
		AttachmentID: id,
		ClientMode:   contracts.ClientModeDesktopContinuous,
		Generation:   generation,
		Scope: contracts.AttachmentScope{
			Kind:              contracts.ScopeRemote,
			RemoteSessionID:   remoteSessionID,
			WorkspacePath:     path,
			WorkspaceIdentity: identity,
		},
	}
}

func localAttachment(id string) contracts.Attachment {
	return contracts.Attachment{
		RequestID:    "req-" + id,
		AttachmentID: id,
		ClientMode:   contracts.ClientModeDesktopContinuous,
		Scope:        contracts.AttachmentScope{Kind: contracts.ScopeLocal},
	}
}

func TestAttachmentRegistryAttachValidates(t *testing.T) {
	registry := NewAttachmentRegistry()
	if err := registry.Attach(contracts.Attachment{AttachmentID: "bad"}, nil); err == nil {
		t.Fatal("非法 attachment 应被拒绝")
	}
	if registry.Size() != 0 {
		t.Fatalf("校验失败不应登记，size=%d", registry.Size())
	}
	if err := registry.Attach(localAttachment("a"), nil); err != nil {
		t.Fatalf("合法本地 attachment 应登记: %v", err)
	}
	if registry.Size() != 1 {
		t.Fatalf("登记后 size=%d", registry.Size())
	}
}

func TestAttachmentRegistryReplaceDisposesPrevious(t *testing.T) {
	registry := NewAttachmentRegistry()
	disposed := 0
	if err := registry.Attach(localAttachment("a"), func() { disposed++ }); err != nil {
		t.Fatalf("首次登记失败: %v", err)
	}
	if err := registry.Attach(localAttachment("a"), func() { disposed += 100 }); err != nil {
		t.Fatalf("重挂失败: %v", err)
	}
	if disposed != 1 {
		t.Fatalf("重挂应只释放旧端口一次，disposed=%d", disposed)
	}
	registry.Dispose()
	if disposed != 101 {
		t.Fatalf("Dispose 释放新端口，disposed=%d", disposed)
	}
	registry.Dispose()
	if disposed != 101 {
		t.Fatalf("重复 Dispose 不得重复释放，disposed=%d", disposed)
	}
}

func TestAttachmentRegistryDetachIdempotent(t *testing.T) {
	registry := NewAttachmentRegistry()
	disposed := 0
	if err := registry.Attach(localAttachment("a"), func() { disposed++ }); err != nil {
		t.Fatalf("登记失败: %v", err)
	}
	registry.Detach("a")
	registry.Detach("a")
	if disposed != 1 {
		t.Fatalf("重复 Detach 只释放一次，disposed=%d", disposed)
	}
}

func TestAttachmentRegistryDetachRemoteSessionAndStale(t *testing.T) {
	registry := NewAttachmentRegistry()
	for _, att := range []contracts.Attachment{
		remoteAttachment("old", "s1", "/w", "id1", 1),
		remoteAttachment("new", "s1", "/w", "id1", 2),
		remoteAttachment("other", "s2", "/w", "id2", 1),
		localAttachment("local"),
	} {
		if err := registry.Attach(att, nil); err != nil {
			t.Fatalf("登记 %s 失败: %v", att.AttachmentID, err)
		}
	}
	// 只清 s1 的过期 generation。
	registry.DetachStaleRemoteSession("s1", 2)
	if registry.Size() != 3 {
		t.Fatalf("stale 清理后 size=%d", registry.Size())
	}
	if _, ok := findAttachment(registry.List(), "old"); ok {
		t.Fatal("过期代 attachment 应被清理")
	}
	// 清 s1 余下全部。
	registry.DetachRemoteSession("s1")
	if _, ok := findAttachment(registry.List(), "new"); ok {
		t.Fatal("s1 剩余 attachment 应被清理")
	}
	if _, ok := findAttachment(registry.List(), "other"); !ok {
		t.Fatal("其它 session 不应被误清")
	}
	if _, ok := findAttachment(registry.List(), "local"); !ok {
		t.Fatal("本地 attachment 不应被误清")
	}
}

func TestAttachmentRegistryRouteByIdentityNoCrossTalk(t *testing.T) {
	registry := NewAttachmentRegistry()
	samePathA := remoteAttachment("a", "s1", "/same", "identity-a", 1)
	samePathB := remoteAttachment("b", "s2", "/same", "identity-b", 1)
	if err := registry.Attach(samePathA, nil); err != nil {
		t.Fatalf("登记 a 失败: %v", err)
	}
	if err := registry.Attach(samePathB, nil); err != nil {
		t.Fatalf("登记 b 失败: %v", err)
	}
	routed := registry.RouteByIdentity("identity-a")
	if len(routed) != 1 || routed[0].AttachmentID != "a" {
		t.Fatalf("同路径不同 identity 不应串线: %+v", routed)
	}
	if routed := registry.RouteByIdentity("identity-b"); len(routed) != 1 || routed[0].AttachmentID != "b" {
		t.Fatalf("identity-b 路由错误: %+v", routed)
	}
}

func findAttachment(list []contracts.Attachment, id string) (contracts.Attachment, bool) {
	for _, att := range list {
		if att.AttachmentID == id {
			return att, true
		}
	}
	return contracts.Attachment{}, false
}
