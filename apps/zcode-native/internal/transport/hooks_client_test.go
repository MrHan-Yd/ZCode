package transport

import (
	"context"
	"encoding/json"
	"testing"

	"zcode-native/internal/contracts"
)

const hooksLoadFixture = `{
  "hooks": [
    {"id":"item-1","event":"PreToolUse","matcher":"Bash","type":"process","command":"scan","args":["--fast"],"enabled":true,"editable":true,
     "configuredState":{"sourceRootEnabled":true,"declarationEnabled":true,"runtimeHooksEnabled":true,"configuredEnabled":true,"sourcePath":"/ws/.zcode/config.json"},
     "workspaceHook":{"reviewItemId":"item-1","workspaceIdentity":"ws-1","bundleDigest":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","hookDeclarationDigest":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","sourceFileIndex":0,"trustState":"pending_trust","sourceRootEnabled":true,"declarationEnabled":true,"runtimeHooksEnabled":true,"configuredEnabled":true,"sourcePath":"/ws/.zcode/config.json"},
     "location":{"source":"zcode","scope":"project","directoryPath":"/ws/.zcode","projectPath":"/ws"}},
    {"id":"hook-agents-user-0","event":"Stop","type":"command","command":"notify","enabled":false,"editable":false,
     "location":{"source":"agents","scope":"user","directoryPath":"/home/u/.agents"}}
  ],
  "hooksEnabled": true,
  "workspaceHookSnapshot":{"schemaVersion":1,"workspaceIdentity":"ws-1","bundleDigest":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","sourceFiles":[{"canonicalPath":"/ws/.zcode/config.json","baseDir":"/ws","discoveryOrder":0,"configFileKind":"zcode.json","explicitProjectConfig":false,"editable":true}]},
  "trustStoreCorrupt": true
}`

func TestHooksClientLoadSaveAndGrant(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"hooks.loadHooks":               json.RawMessage(hooksLoadFixture),
		"hooks.saveHooks":               json.RawMessage(`null`),
		"hooks.grantWorkspaceHookTrust": json.RawMessage(`{"accepted":false,"reasonCode":"workspace_hooks_bundle_changed"}`),
	}}
	client, err := NewHooksClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Load(context.Background(), capabilityTargetFixture())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hooks) != 2 || !result.TrustStoreCorrupt || result.WorkspaceHookSnapshot == nil ||
		result.WorkspaceHookSnapshot.BundleDigest == "" {
		t.Fatalf("Hooks 解码错误: %+v", result)
	}
	if !result.Hooks[0].RequiresTrust() || result.Hooks[0].TrustState() != "pending_trust" {
		t.Fatalf("workspace trustState 未解析: %+v", result.Hooks[0])
	}
	if args := conn.calls[0].args[0].(map[string]any); args["workspacePath"] != "C:/ws" || args["workspaceIdentity"] != "ws-1" {
		t.Fatalf("Hooks 列表参数错误: %#v", args)
	}

	updated := contracts.CloneHooks(result.Hooks)
	updated[0].Enabled = false
	if err := client.Save(context.Background(), capabilityTargetFixture(), updated); err != nil {
		t.Fatal(err)
	}
	saveArgs := conn.calls[1].args[0].(map[string]any)
	saved, ok := saveArgs["hooks"].([]contracts.HookView)
	if !ok || len(saved) != 2 {
		t.Fatalf("saveHooks 未提交完整列表: %#v", saveArgs["hooks"])
	}
	if saved[0].ID != "item-1" || saved[0].Enabled || saved[0].WorkspaceHook == nil {
		t.Fatalf("saveHooks 丢失 Host 字段: %+v", saved[0])
	}

	granted, err := client.GrantTrust(context.Background(), capabilityTargetFixture(), contracts.HooksTrustRequest{
		BundleDigest:          result.WorkspaceHookSnapshot.BundleDigest,
		HookDeclarationDigest: result.Hooks[0].WorkspaceHook.HookDeclarationDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	if granted.Accepted || granted.ReasonCode != "workspace_hooks_bundle_changed" {
		t.Fatalf("grant 结果错误: %+v", granted)
	}
	grantArgs := conn.calls[2].args[0].(map[string]any)
	if grantArgs["bundleDigest"] != result.WorkspaceHookSnapshot.BundleDigest ||
		grantArgs["hookDeclarationDigest"] != result.Hooks[0].WorkspaceHook.HookDeclarationDigest {
		t.Fatalf("grant 参数错误: %#v", grantArgs)
	}
}

func TestHooksClientRejectsBadResults(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"hooks.loadHooks":               json.RawMessage(`{"hooks":[{"id":"","event":"Stop","type":"command","command":"x"}],"hooksEnabled":false}`),
		"hooks.grantWorkspaceHookTrust": json.RawMessage(`{"accepted":false}`),
	}}
	client, err := NewHooksClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Load(context.Background(), capabilityTargetFixture()); err == nil {
		t.Fatal("非法 Hook 列表未被拒绝")
	}
	if _, err := client.GrantTrust(context.Background(), capabilityTargetFixture(), contracts.HooksTrustRequest{
		BundleDigest:          hooksDigestFixture,
		HookDeclarationDigest: hooksDigestFixture,
	}); err == nil {
		t.Fatal("缺少 reasonCode 的拒绝结果未被拒绝")
	}
}

func TestHooksChannelAllowlisted(t *testing.T) {
	if !DefaultAllowlist().Allows(ChannelHooks) {
		t.Fatal("默认 allowlist 缺少 hooks")
	}
}

const hooksDigestFixture = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
