package workbench

import (
	"context"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

const hooksUIDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

const hooksUIWorkspace = "/tmp/nd36-workspace"

type workbenchHooksFake struct {
	mu     sync.Mutex
	result contracts.HookListResult
	saves  [][]contracts.HookView
	grants []contracts.HooksTrustRequest
	loads  int
	grant  contracts.HooksTrustResult
}

func (f *workbenchHooksFake) Load(context.Context, contracts.CapabilityTarget) (contracts.HookListResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loads++
	return f.result, nil
}

func (f *workbenchHooksFake) Save(_ context.Context, _ contracts.CapabilityTarget, hooks []contracts.HookView) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saves = append(f.saves, contracts.CloneHooks(hooks))
	f.result.Hooks = contracts.CloneHooks(hooks)
	return nil
}

func (f *workbenchHooksFake) GrantTrust(_ context.Context, _ contracts.CapabilityTarget, request contracts.HooksTrustRequest) (contracts.HooksTrustResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.grants = append(f.grants, request)
	return f.grant, nil
}

type hooksUITest struct {
	view       *View
	tester     *ui.Tester
	controller *app.HooksSettingsController
	api        *workbenchHooksFake
}

func newHooksUITest(t *testing.T, corrupt bool) *hooksUITest {
	t.Helper()
	workspaceHook := contracts.HookView{
		ID: "item-1", Event: "PreToolUse", Type: "process", Command: "scan", Args: []string{"--fast"}, Enabled: true,
		Location: &contracts.HookLocation{Source: "zcode", Scope: "project", DirectoryPath: hooksUIWorkspace + "/.zcode"},
		ConfiguredState: &contracts.HookConfiguredState{
			SourceRootEnabled: true, DeclarationEnabled: true, RuntimeHooksEnabled: true,
			ConfiguredEnabled: true, SourcePath: hooksUIWorkspace + "/.zcode/config.json",
		},
		WorkspaceHook: &contracts.WorkspaceHookState{
			HookConfiguredState: contracts.HookConfiguredState{
				SourceRootEnabled: true, DeclarationEnabled: true, RuntimeHooksEnabled: true, ConfiguredEnabled: true,
				SourcePath: hooksUIWorkspace + "/.zcode/config.json",
			},
			ReviewItemID: "item-1", WorkspaceIdentity: hooksUIWorkspace,
			BundleDigest: hooksUIDigest, HookDeclarationDigest: hooksUIDigest, TrustState: "pending_trust",
		},
	}
	api := &workbenchHooksFake{
		result: contracts.HookListResult{
			Hooks: []contracts.HookView{
				{ID: "user-1", Event: "Stop", Type: "command", Command: "notify", Enabled: true,
					Location: &contracts.HookLocation{Source: "zcode", Scope: "user"}},
				workspaceHook,
				{ID: "legacy", Event: "Stop", Type: "command", Command: "legacy-cmd", Enabled: false,
					Editable: boolPtrHooks(false), Location: &contracts.HookLocation{Source: "agents", Scope: "user"}},
			},
			HooksEnabled: true,
			WorkspaceHookSnapshot: &contracts.WorkspaceHookSnapshotRef{
				SchemaVersion: 1, WorkspaceIdentity: hooksUIWorkspace, BundleDigest: hooksUIDigest,
			},
			TrustStoreCorrupt: corrupt,
		},
		grant: contracts.HooksTrustResult{Accepted: true},
	}
	deps := testDeps()
	if err := deps.Workspaces.AddScope(contracts.WorkspaceScope{
		WorkspacePath:    hooksUIWorkspace,
		WorkspacePurpose: contracts.WorkspacePurposeProject,
	}); err != nil {
		t.Fatal(err)
	}
	deps.Hooks = app.NewHooksSettingsController(api, nil)
	view := New(deps)
	view.openSettings("hooks")
	tester := ui.NewTester(view.Content, 1280, 1900)
	tester.Frame()
	return &hooksUITest{view: view, tester: tester, controller: deps.Hooks, api: api}
}

func (c *hooksUITest) close() { c.controller.Close() }

func (c *hooksUITest) switchScope(scope string) {
	c.view.state.settings.hooks.scope = scope
	c.tester.Frame()
}

func waitHooksUI(t *testing.T, tester *ui.Tester, condition func() bool) {
	t.Helper()
	waitCapability(t, tester, condition)
}

func TestHooksSettingsListTrustAndDetail(t *testing.T) {
	c := newHooksUITest(t, false)
	defer c.close()
	waitHooksUI(t, c.tester, func() bool { return c.controller.Snapshot().Loaded })
	for _, text := range []string{"Hooks", "notify", "安装目录", "兼容源（只读）", "legacy-cmd"} {
		if !c.tester.HasText(text) {
			t.Fatalf("Hooks 列表缺少 %q: %v", text, c.tester.Texts())
		}
	}
	if _, ok := c.tester.Find("信任 Hook PreToolUse scan"); ok {
		t.Fatal("用户级视图不应显示 workspace Hook")
	}
	c.switchScope("project")
	for _, text := range []string{"scan", "待信任", hooksUIWorkspace + "/.zcode/config.json"} {
		if !c.tester.HasText(text) {
			t.Fatalf("workspace Hook 缺少 %q: %v", text, c.tester.Texts())
		}
	}
	c.api.mu.Lock()
	loadsBefore := c.api.loads
	c.api.mu.Unlock()
	if err := c.tester.Click("信任 Hook PreToolUse scan"); err != nil {
		t.Fatal(err)
	}
	waitHooksUI(t, c.tester, func() bool {
		c.api.mu.Lock()
		defer c.api.mu.Unlock()
		return len(c.api.grants) == 1
	})
	c.api.mu.Lock()
	grant := c.api.grants[0]
	c.api.mu.Unlock()
	if grant.BundleDigest != hooksUIDigest || grant.HookDeclarationDigest != hooksUIDigest {
		t.Fatalf("信任命令 digest 错误: %+v", grant)
	}
	waitHooksUI(t, c.tester, func() bool {
		c.api.mu.Lock()
		defer c.api.mu.Unlock()
		return c.api.loads > loadsBefore
	})
	if err := c.tester.Click("查看 Hook PreToolUse scan"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	for _, text := range []string{"bundleDigest", hooksUIDigest, "hookDeclarationDigest", "信任状态：待信任"} {
		if !c.tester.HasText(text) {
			t.Fatalf("Hook 详情缺少 %q: %v", text, c.tester.Texts())
		}
	}
	if err := c.tester.Click("编辑"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	form := &c.view.state.settings.hooks.form
	form.command = "scan-2"
	form.matcher = "Bash"
	c.tester.Frame()
	if err := c.tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	waitHooksUI(t, c.tester, func() bool {
		c.api.mu.Lock()
		defer c.api.mu.Unlock()
		return len(c.api.saves) == 1
	})
	c.api.mu.Lock()
	saved := c.api.saves[0]
	c.api.mu.Unlock()
	found := false
	for _, hook := range saved {
		if hook.ID == "item-1" && hook.Command == "scan-2" && hook.Matcher == "Bash" {
			found = true
			if hook.WorkspaceHook == nil || hook.WorkspaceHook.TrustState != "pending_trust" {
				t.Fatalf("编辑不应改变 Host 信任事实: %+v", hook.WorkspaceHook)
			}
		}
	}
	if !found {
		t.Fatalf("编辑未写入完整列表: %+v", saved)
	}
}

func TestHooksSettingsCorruptTrustAndReadOnlyLegacy(t *testing.T) {
	c := newHooksUITest(t, true)
	defer c.close()
	waitHooksUI(t, c.tester, func() bool { return c.controller.Snapshot().Loaded })
	if !c.tester.HasText("Workspace 信任存储损坏") {
		t.Fatal("损坏 trust store 未提示")
	}
	if _, ok := c.tester.Find("启停 Hook Stop legacy-cmd"); ok {
		t.Fatal("legacy Hook 不应有启停入口")
	}
	c.switchScope("project")
	if !c.tester.HasText("待信任") {
		t.Fatal("workspace Hook 未显示待信任状态")
	}
	if !c.view.state.settings.hooks.form.open {
		if err := c.tester.Click("新建"); err != nil {
			t.Fatal(err)
		}
	}
	c.tester.Frame()
	form := &c.view.state.settings.hooks.form
	if !form.open || form.storageLevel != "project" {
		t.Fatalf("新建表单未按工作区作用域打开: %+v", form)
	}
	form.event = "Stop"
	form.kind = "command"
	form.command = "notify-2"
	form.shell = "bash"
	form.enabled = false
	form.custom.Set("{\"priority\":\"high\"}")
	c.tester.Frame()
	if err := c.tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	waitHooksUI(t, c.tester, func() bool {
		c.api.mu.Lock()
		defer c.api.mu.Unlock()
		return len(c.api.saves) == 1
	})
	c.api.mu.Lock()
	saved := c.api.saves[0]
	c.api.mu.Unlock()
	var created *contracts.HookView
	for index := range saved {
		if saved[index].Command == "notify-2" {
			created = &saved[index]
		}
	}
	if created == nil || created.Event != "Stop" || created.Shell != "bash" || created.Enabled ||
		created.Location == nil || created.Location.Scope != "project" || created.Custom["priority"] != "high" {
		t.Fatalf("新建 Hook 参数错误: %+v", created)
	}
}

func TestHooksSettingsToggleAndDelete(t *testing.T) {
	c := newHooksUITest(t, false)
	defer c.close()
	waitHooksUI(t, c.tester, func() bool { return c.controller.Snapshot().Loaded })
	if err := c.tester.Click("启停 Hook Stop notify"); err != nil {
		t.Fatal(err)
	}
	waitHooksUI(t, c.tester, func() bool {
		c.api.mu.Lock()
		defer c.api.mu.Unlock()
		return len(c.api.saves) == 1
	})
	if err := c.tester.Click("查看 Hook Stop notify"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if err := c.tester.Click("删除"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if !c.tester.HasText("确定删除 Hook？") {
		t.Fatal("删除确认未展示")
	}
	if err := c.tester.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	waitHooksUI(t, c.tester, func() bool {
		c.api.mu.Lock()
		defer c.api.mu.Unlock()
		return len(c.api.saves) == 2
	})
	c.api.mu.Lock()
	defer c.api.mu.Unlock()
	for _, hook := range c.api.saves[1] {
		if hook.ID == "user-1" {
			t.Fatal("删除后仍提交了目标 Hook")
		}
	}
}

func boolPtrHooks(value bool) *bool { return &value }
