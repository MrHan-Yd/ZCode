package contracts

import (
	"strings"
	"testing"
)

func TestAttachmentScopeValidate(t *testing.T) {
	if err := (AttachmentScope{Kind: ScopeLocal}).Validate(); err != nil {
		t.Fatalf("local scope 应合法: %v", err)
	}
	if err := (AttachmentScope{Kind: ScopeLocal, WorkspacePath: "x"}).Validate(); err == nil {
		t.Fatal("local scope 带远程字段应失败")
	}
	remote := AttachmentScope{Kind: ScopeRemote, RemoteSessionID: "s1", WorkspacePath: "/w", WorkspaceIdentity: "id-1"}
	if err := remote.Validate(); err != nil {
		t.Fatalf("remote scope 应合法: %v", err)
	}
	cases := []AttachmentScope{
		{Kind: ScopeRemote},
		{Kind: ScopeRemote, RemoteSessionID: "s1"},
		{Kind: ScopeRemote, RemoteSessionID: "s1", WorkspacePath: "/w"},
		{Kind: "unknown"},
	}
	for _, scope := range cases {
		if err := scope.Validate(); err == nil {
			t.Fatalf("scope 应校验失败: %+v", scope)
		}
	}
}

func TestIdentityKeyTrimAndFallback(t *testing.T) {
	if got := IdentityKey("  id-1  ", "/w"); got != "id-1" {
		t.Fatalf("identity 应优先并 trim: %q", got)
	}
	if got := IdentityKey("   ", "  /w  "); got != "/w" {
		t.Fatalf("identity 为空应回退 path 并 trim: %q", got)
	}
	if got := IdentityKey("", ""); got != "" {
		t.Fatalf("都为空应返回空: %q", got)
	}
	scope := AttachmentScope{Kind: ScopeRemote, RemoteSessionID: "s", WorkspacePath: "/w", WorkspaceIdentity: "id-2"}
	if got := scope.ScopeIdentityKey(); got != "id-2" {
		t.Fatalf("scope identity = %q", got)
	}
}

func TestAttachmentValidate(t *testing.T) {
	valid := Attachment{
		RequestID:    "req",
		AttachmentID: "att",
		ClientMode:   ClientModeDesktopContinuous,
		Scope:        AttachmentScope{Kind: ScopeLocal},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法 attachment 校验失败: %v", err)
	}
	if IsValidClientMode("bogus") {
		t.Fatal("未知 clientMode 应无效")
	}

	bad := valid
	bad.RequestID = " "
	if err := bad.Validate(); err == nil {
		t.Fatal("缺 requestId 应失败")
	}

	remoteWithoutGen := valid
	remoteWithoutGen.Scope = AttachmentScope{Kind: ScopeRemote, RemoteSessionID: "s", WorkspacePath: "/w", WorkspaceIdentity: "id"}
	remoteWithoutGen.Generation = 0
	if err := remoteWithoutGen.Validate(); err == nil || !strings.Contains(err.Error(), "generation") {
		t.Fatalf("远程缺 generation 应失败: %v", err)
	}
}
