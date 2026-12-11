package contracts

import (
	"encoding/json"
	"strings"
	"testing"
)

const hookTestDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func hookTestTrue() *bool { value := true; return &value }

func hookTestWorkspace(item string) *WorkspaceHookState {
	return &WorkspaceHookState{
		HookConfiguredState: HookConfiguredState{
			SourceRootEnabled: true, DeclarationEnabled: true, RuntimeHooksEnabled: true,
			ConfiguredEnabled: true, SourcePath: "/ws/.zcode/config.json",
		},
		ReviewItemID: item, WorkspaceIdentity: "/ws", BundleDigest: hookTestDigest,
		HookDeclarationDigest: hookTestDigest, TrustState: "pending_trust",
	}
}

func TestHookViewValidateAndClassification(t *testing.T) {
	hook := HookView{
		ID: "item-1", Event: "PreToolUse", Type: "process", Command: "lint", Args: []string{"--all"},
		Enabled: true, WorkspaceHook: hookTestWorkspace("item-1"),
		Location: &HookLocation{Source: "zcode", Scope: "project", DirectoryPath: "/ws/.zcode"},
	}
	if err := hook.Validate(); err != nil {
		t.Fatal(err)
	}
	if !hook.IsEditable() || hook.IsCompatibility() || hook.Scope() != "project" {
		t.Fatalf("可写分类错误: %+v", hook)
	}
	if !hook.RequiresTrust() || hook.TrustState() != "pending_trust" {
		t.Fatalf("待信任状态错误: %+v", hook)
	}
	if hook.CommandLine() != "lint --all" {
		t.Fatalf("命令拼接错误: %q", hook.CommandLine())
	}

	readOnly := HookView{ID: "up", Event: "Stop", Type: "command", Command: "notify", Editable: boolPointer(false)}
	if !readOnly.IsReadOnlyZCode() || readOnly.IsEditable() {
		t.Fatalf("只读 zcode 分类错误: %+v", readOnly)
	}

	legacy := HookView{ID: "legacy", Event: "Stop", Type: "command", Command: "x",
		Editable: boolPointer(false), Location: &HookLocation{Source: "agents", Scope: "user"}}
	if !legacy.IsCompatibility() || legacy.Scope() != "user" {
		t.Fatalf("legacy 分类错误: %+v", legacy)
	}

	bad := []HookView{
		{ID: "", Event: "Stop", Type: "command", Command: "x"},
		{ID: "a", Event: "Unknown", Type: "command", Command: "x"},
		{ID: "a", Event: "Stop", Type: "shell", Command: "x"},
		{ID: "a", Event: "Stop", Type: "command", Command: " "},
	}
	for _, candidate := range bad {
		if err := candidate.Validate(); err == nil {
			t.Fatalf("非法 Hook 未被拒绝: %+v", candidate)
		}
	}
	badDigest := hook
	state := hookTestWorkspace("item-1")
	state.BundleDigest = "bad"
	badDigest.WorkspaceHook = state
	if err := badDigest.Validate(); err == nil {
		t.Fatal("非法 digest 未被拒绝")
	}
}

func TestHookListValidateAndSnapshot(t *testing.T) {
	result := HookListResult{
		Hooks: []HookView{{ID: "a", Event: "Stop", Type: "command", Command: "x"}},
		WorkspaceHookSnapshot: &WorkspaceHookSnapshotRef{
			SchemaVersion: 1, WorkspaceIdentity: "/ws", BundleDigest: hookTestDigest,
			SourceFiles: []WorkspaceHookSourceFile{{CanonicalPath: "/ws/.zcode/config.json"}},
		},
		TrustStoreCorrupt: true,
	}
	if err := result.Validate(); err != nil {
		t.Fatal(err)
	}
	result.WorkspaceHookSnapshot.BundleDigest = "no"
	if err := result.Validate(); err == nil {
		t.Fatal("坏 snapshot digest 未被拒绝")
	}
}

func TestWorkspaceHookJSONFlattensConfiguredState(t *testing.T) {
	raw := []byte(`{"id":"i","event":"Stop","type":"command","command":"x","enabled":true,"workspaceHook":{"reviewItemId":"i","workspaceIdentity":"/ws","bundleDigest":"` + hookTestDigest + `","hookDeclarationDigest":"` + hookTestDigest + `","sourceFileIndex":2,"trustState":"trusted_persistent","sourceRootEnabled":true,"declarationEnabled":true,"runtimeHooksEnabled":true,"configuredEnabled":true,"sourcePath":"/ws/.zcode/config.json"}}`)
	var hook HookView
	if err := json.Unmarshal(raw, &hook); err != nil {
		t.Fatal(err)
	}
	if err := hook.Validate(); err != nil {
		t.Fatal(err)
	}
	if hook.WorkspaceHook == nil || !hook.WorkspaceHook.ConfiguredEnabled || hook.WorkspaceHook.SourceFileIndex != 2 {
		t.Fatalf("workspaceHook 平铺字段未解析: %+v", hook.WorkspaceHook)
	}
	if hook.RequiresTrust() {
		t.Fatal("已持久信任不应要求审核")
	}
}

func TestSortAndFilterHooks(t *testing.T) {
	hooks := []HookView{
		{ID: "legacy", Event: "Stop", Type: "command", Command: "z", Editable: boolPointer(false),
			Location: &HookLocation{Source: "claude", Scope: "user"}},
		{ID: "b", Event: "PostToolUse", Type: "command", Command: "b", Location: &HookLocation{Source: "zcode", Scope: "user"}},
		{ID: "readonly", Event: "Stop", Type: "command", Command: "readonly-cmd", Editable: boolPointer(false),
			Location: &HookLocation{Source: "zcode", Scope: "project"}},
		{ID: "a", Event: "PreToolUse", Type: "process", Command: "a", Args: []string{"--all"},
			Location: &HookLocation{Source: "zcode", Scope: "project"}},
	}
	SortHooks(hooks)
	order := []string{hooks[0].ID, hooks[1].ID, hooks[2].ID, hooks[3].ID}
	if strings.Join(order, ",") != "a,b,readonly,legacy" {
		t.Fatalf("排序错误: %v", order)
	}
	project := FilterHooks(hooks, "", "project")
	if len(project) != 2 {
		t.Fatalf("scope 过滤错误: %+v", project)
	}
	if got := FilterHooks(hooks, "--all", "all"); len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("搜索 args 失败: %+v", got)
	}
	if got := FilterHooks(hooks, "readonly-cmd", "all"); len(got) != 1 || got[0].ID != "readonly" {
		t.Fatalf("搜索 command 失败: %+v", got)
	}
}

func TestHookConfigBuildAndUpdate(t *testing.T) {
	timeout := 30.0
	config := HookConfig{
		Event: "PreToolUse", Matcher: "Bash", Type: "process", Command: "scan",
		Args: []string{"--fast"}, Timeout: &timeout, Enabled: true, StorageLevel: "project",
		Custom: map[string]any{"priority": "high"},
	}
	hook, err := NewHookFromConfig(config, "/ws", "hook-new")
	if err != nil {
		t.Fatal(err)
	}
	if hook.ID != "hook-new" || hook.Location == nil || hook.Location.Scope != "project" ||
		hook.Location.ProjectPath != "/ws" || hook.Timeout != 30 || hook.Custom["priority"] != "high" {
		t.Fatalf("新建 Hook 构造错误: %+v", hook)
	}

	updated, err := hook.WithConfig(HookConfig{
		Event: "Stop", Type: "command", Command: "notify", Shell: "bash", Async: hookTestTrue(),
		Enabled: false, StorageLevel: "project", Timeout: &timeout,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Type != "command" || updated.Command != "notify" || updated.Shell != "bash" ||
		updated.Async == nil || !*updated.Async || len(updated.Args) != 0 || updated.Enabled {
		t.Fatalf("编辑 Hook 覆盖错误: %+v", updated)
	}
	if updated.WorkspaceHook != hook.WorkspaceHook || updated.Location != hook.Location {
		t.Fatal("编辑不应丢失 Host 来源/信任事实")
	}

	invalid := []HookConfig{
		{Event: "Stop", Type: "command", Command: "x", StorageLevel: "global"},
		{Event: "Stop", Type: "process", Command: "x", StorageLevel: "user", Async: hookTestTrue()},
		{Event: "Stop", Type: "command", Command: "x", StorageLevel: "user", Args: []string{"a"}},
	}
	for _, candidate := range invalid {
		if err := candidate.Validate(); err == nil {
			t.Fatalf("非法 HookConfig 未被拒绝: %+v", candidate)
		}
	}
}

func TestHookCustomJSON(t *testing.T) {
	custom, err := ParseHookCustomJSON(`{"b":2,"a":1}`)
	if err != nil || custom["b"] != float64(2) {
		t.Fatalf("解析 custom 失败: %v %+v", err, custom)
	}
	if _, err := ParseHookCustomJSON(`[1]`); err == nil {
		t.Fatal("非对象 custom 未被拒绝")
	}
	if _, err := ParseHookCustomJSON(`{`); err == nil {
		t.Fatal("坏 JSON 未被拒绝")
	}
	if HookCustomJSON(nil) != "" {
		t.Fatal("空 custom 应返回空串")
	}
	if !strings.Contains(HookCustomJSON(map[string]any{"a": 1}), `"a": 1`) {
		t.Fatal("custom JSON 输出错误")
	}
}

func TestHooksTrustRequestAndResult(t *testing.T) {
	request := HooksTrustRequest{BundleDigest: hookTestDigest, HookDeclarationDigest: hookTestDigest}
	if err := request.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (HooksTrustRequest{BundleDigest: "x", HookDeclarationDigest: hookTestDigest}).Validate(); err == nil {
		t.Fatal("坏 bundleDigest 未被拒绝")
	}
	if err := (HooksTrustResult{Accepted: true}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (HooksTrustResult{Accepted: false}).Validate(); err == nil {
		t.Fatal("拒绝结果缺少 reasonCode 未被拒绝")
	}
	if text := HookTrustReasonText("workspace_hooks_bundle_changed"); !strings.Contains(text, "声明已变更") {
		t.Fatalf("reasonCode 解释错误: %q", text)
	}
	if HookTrustLabel("stale_digest") == "" {
		t.Fatal("trustState 标签为空")
	}
}

func TestCloneHooksDoesNotAlias(t *testing.T) {
	original := []HookView{{ID: "a", Args: []string{"1"}, Custom: map[string]any{"k": "v"}}}
	cloned := CloneHooks(original)
	cloned[0].Args[0] = "2"
	cloned[0].Custom["k"] = "x"
	if original[0].Args[0] != "1" || original[0].Custom["k"] != "v" {
		t.Fatal("CloneHooks 未隔离可变字段")
	}
}

func boolPointer(value bool) *bool { return &value }
