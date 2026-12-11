package app

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

const hooksAppDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

type hooksFake struct {
	mu      sync.Mutex
	result  contracts.HookListResult
	loadErr error
	saveErr error

	loads    int
	saves    [][]contracts.HookView
	grants   []contracts.HooksTrustRequest
	grant    contracts.HooksTrustResult
	grantErr error

	block     chan struct{}
	blockNext bool

	saveBlock     chan struct{}
	blockSaveNext bool
}

func (f *hooksFake) Load(context.Context, contracts.CapabilityTarget) (contracts.HookListResult, error) {
	f.mu.Lock()
	block, blocked := f.block, f.blockNext
	f.blockNext = false
	f.loads++
	err := f.loadErr
	f.mu.Unlock()
	if blocked && block != nil {
		<-block
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.result, err
}

func (f *hooksFake) Save(_ context.Context, _ contracts.CapabilityTarget, hooks []contracts.HookView) error {
	f.mu.Lock()
	block, blocked := f.saveBlock, f.blockSaveNext
	f.blockSaveNext = false
	f.mu.Unlock()
	if blocked && block != nil {
		<-block
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveErr != nil {
		return f.saveErr
	}
	f.saves = append(f.saves, contracts.CloneHooks(hooks))
	f.result.Hooks = contracts.CloneHooks(hooks)
	return nil
}

func (f *hooksFake) GrantTrust(_ context.Context, _ contracts.CapabilityTarget, request contracts.HooksTrustRequest) (contracts.HooksTrustResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.grants = append(f.grants, request)
	return f.grant, f.grantErr
}

func (f *hooksFake) setTrustState(state string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for index := range f.result.Hooks {
		if f.result.Hooks[index].WorkspaceHook != nil {
			f.result.Hooks[index].WorkspaceHook.TrustState = state
		}
	}
}

func waitHooks(t *testing.T, c *HooksSettingsController, condition func(HooksSettingsSnapshot) bool) HooksSettingsSnapshot {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snapshot := c.Snapshot()
		if condition(snapshot) {
			return snapshot
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待 Hooks 投影超时: %+v", c.Snapshot())
	return HooksSettingsSnapshot{}
}

func hooksWorkspaceHook() contracts.HookView {
	return contracts.HookView{
		ID: "item-1", Event: "PreToolUse", Type: "process", Command: "scan", Enabled: true,
		Location: &contracts.HookLocation{Source: "zcode", Scope: "project", DirectoryPath: "/ws/.zcode"},
		WorkspaceHook: &contracts.WorkspaceHookState{
			HookConfiguredState:   contracts.HookConfiguredState{ConfiguredEnabled: true, SourcePath: "/ws/.zcode/config.json"},
			ReviewItemID:          "item-1",
			WorkspaceIdentity:     "/ws",
			BundleDigest:          hooksAppDigest,
			HookDeclarationDigest: hooksAppDigest,
			TrustState:            "pending_trust",
		},
	}
}

func hooksFakeFixture() *hooksFake {
	return &hooksFake{result: contracts.HookListResult{
		Hooks: []contracts.HookView{
			{ID: "user-1", Event: "Stop", Type: "command", Command: "notify", Enabled: true,
				Location: &contracts.HookLocation{Source: "zcode", Scope: "user"}},
			hooksWorkspaceHook(),
		},
		HooksEnabled: true,
		WorkspaceHookSnapshot: &contracts.WorkspaceHookSnapshotRef{
			SchemaVersion: 1, WorkspaceIdentity: "/ws", BundleDigest: hooksAppDigest,
		},
	}}
}

func TestHooksSettingsLoadTrustAndMutation(t *testing.T) {
	gateway := hooksFakeFixture()
	gateway.grant = contracts.HooksTrustResult{Accepted: true}
	controller := NewHooksSettingsController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.CapabilityTarget{WorkspacePath: "/ws", WorkspaceIdentity: "/ws"})
	snapshot := waitHooks(t, controller, func(s HooksSettingsSnapshot) bool { return s.Loaded })
	if len(snapshot.Hooks) != 2 || snapshot.Hooks[0].ID != "item-1" || HooksRequiringTrust(snapshot.Hooks) != 1 {
		t.Fatalf("Hooks 加载/排序错误: %+v", snapshot.Hooks)
	}
	if !snapshot.TrustStoreCorrupt && snapshot.WorkspaceSnapshot == nil {
		t.Fatal("缺少 workspace snapshot")
	}

	controller.Trust("item-1")
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.grants) == 1 && gateway.loads >= 2
	})
	gateway.mu.Lock()
	grant := gateway.grants[0]
	gateway.mu.Unlock()
	if grant.BundleDigest != hooksAppDigest || grant.HookDeclarationDigest != hooksAppDigest {
		t.Fatalf("信任 digest 错误: %+v", grant)
	}

	controller.SetEnabled("user-1", false)
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.saves) == 1
	})
	gateway.mu.Lock()
	saved := gateway.saves[0]
	gateway.mu.Unlock()
	for _, hook := range saved {
		if hook.ID == "user-1" && hook.Enabled {
			t.Fatalf("启停未写入完整列表: %+v", saved)
		}
	}

	timeout := 45.0
	controller.Create(contracts.HookConfig{
		Event: "PostToolUse", Type: "command", Command: "audit", Timeout: &timeout,
		Enabled: true, StorageLevel: "user",
	})
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.saves) == 2
	})
	gateway.mu.Lock()
	var created contracts.HookView
	for _, hook := range gateway.result.Hooks {
		if hook.Command == "audit" {
			created = hook
		}
	}
	gateway.mu.Unlock()
	if created.ID == "" || created.Location == nil || created.Location.Scope != "user" {
		t.Fatalf("新建 Hook 错误: %+v", created)
	}

	controller.Update(created.ID, contracts.HookConfig{
		Event: "Stop", Type: "process", Command: "audit", Args: []string{"--final"},
		Enabled: true, StorageLevel: "user",
	})
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.saves) == 3
	})
	gateway.mu.Lock()
	var updated contracts.HookView
	for _, hook := range gateway.result.Hooks {
		if hook.ID == created.ID {
			updated = hook
		}
	}
	gateway.mu.Unlock()
	if updated.Type != "process" || len(updated.Args) != 1 || updated.Event != "Stop" {
		t.Fatalf("更新 Hook 错误: %+v", updated)
	}

	controller.Delete(created.ID)
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.saves) == 4
	})
}

func TestHooksSettingsTrustRejectedAndRequiresTrust(t *testing.T) {
	gateway := hooksFakeFixture()
	gateway.grant = contracts.HooksTrustResult{Accepted: false, ReasonCode: "workspace_hooks_bundle_changed"}
	controller := NewHooksSettingsController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.CapabilityTarget{WorkspacePath: "/ws", WorkspaceIdentity: "/ws"})
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool { return s.Loaded })

	controller.SetEnabled("item-1", true)
	snapshot := waitHooks(t, controller, func(s HooksSettingsSnapshot) bool { return s.OperationError != "" })
	if snapshot.OperationError == "" {
		t.Fatal("未信任 Hook 不应允许启用")
	}
	gateway.mu.Lock()
	saves := len(gateway.saves)
	gateway.mu.Unlock()
	if saves != 0 {
		t.Fatal("被拒绝的启用不应写盘")
	}

	controller.Trust("item-1")
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool { return s.Busy == "" && s.TrustError != "" })
	if !containsHooksText(controller.Snapshot().TrustError, "声明已变更") {
		t.Fatalf("reasonCode 未转换为解释: %q", controller.Snapshot().TrustError)
	}
	if controller.Snapshot().Hooks[0].TrustState() == "trusted_persistent" {
		t.Fatal("拒绝后不得本地补信任")
	}
}

func TestHooksSettingsRejectsNonEditableAndMismatchedIdentity(t *testing.T) {
	gateway := hooksFakeFixture()
	legacy := contracts.HookView{ID: "legacy", Event: "Stop", Type: "command", Command: "x",
		Editable: boolPtr(false), Location: &contracts.HookLocation{Source: "agents", Scope: "user"}}
	gateway.result.Hooks = append(gateway.result.Hooks, legacy)
	controller := NewHooksSettingsController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.CapabilityTarget{WorkspacePath: "/other", WorkspaceIdentity: "/other"})
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool { return s.Loaded })

	controller.Delete("legacy")
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool { return s.OperationError != "" })
	gateway.mu.Lock()
	if len(gateway.saves) != 0 {
		gateway.mu.Unlock()
		t.Fatal("只读 Hook 不应写盘")
	}
	gateway.mu.Unlock()

	controller.Trust("item-1")
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool { return containsHooksText(s.OperationError, "不一致") })
}

func TestHooksSettingsDropsStaleGeneration(t *testing.T) {
	gateway := hooksFakeFixture()
	gateway.block = make(chan struct{})
	gateway.blockNext = true
	controller := NewHooksSettingsController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.CapabilityTarget{WorkspacePath: "/first"})
	controller.EnsureLoaded(contracts.CapabilityTarget{WorkspacePath: "/second"})
	close(gateway.block)
	snapshot := waitHooks(t, controller, func(s HooksSettingsSnapshot) bool {
		return s.Loaded && s.Target.WorkspacePath == "/second"
	})
	if snapshot.Target.WorkspacePath != "/second" {
		t.Fatalf("迟到结果覆盖了新目标: %+v", snapshot.Target)
	}
}

func TestHooksSettingsSingleFlightAndClose(t *testing.T) {
	gateway := hooksFakeFixture()
	gateway.block = make(chan struct{})
	gateway.blockNext = false
	controller := NewHooksSettingsController(gateway, nil)
	controller.EnsureLoaded(contracts.CapabilityTarget{WorkspacePath: "/ws"})
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool { return s.Loaded })
	gateway.mu.Lock()
	gateway.blockSaveNext = true
	gateway.saveBlock = make(chan struct{})
	block := gateway.saveBlock
	gateway.mu.Unlock()
	controller.SetEnabled("user-1", false)
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool { return s.Busy != "" })
	controller.SetEnabled("user-1", true)
	close(block)
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return s.Busy == "" && len(gateway.saves) == 1
	})
	controller.Close()
	if controller.Snapshot().Busy != "" {
		t.Fatal("Close 后仍有 busy")
	}
	gateway.mu.Lock()
	loads := gateway.loads
	gateway.mu.Unlock()
	controller.EnsureLoaded(contracts.CapabilityTarget{WorkspacePath: "/ws"})
	gateway.mu.Lock()
	loadsAfter := gateway.loads
	gateway.mu.Unlock()
	if loadsAfter != loads {
		t.Fatalf("Close 后仍发起加载: %d -> %d", loads, loadsAfter)
	}
}

func TestHooksSettingsRefreshWorkspaceOnlyMatchingTarget(t *testing.T) {
	gateway := hooksFakeFixture()
	controller := NewHooksSettingsController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.CapabilityTarget{WorkspacePath: "/ws"})
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool { return s.Loaded })
	gateway.mu.Lock()
	loads := gateway.loads
	gateway.mu.Unlock()
	controller.RefreshWorkspace("/other")
	time.Sleep(10 * time.Millisecond)
	gateway.mu.Lock()
	if gateway.loads != loads {
		gateway.mu.Unlock()
		t.Fatal("其他 workspace 的插件变化不应触发重读")
	}
	gateway.mu.Unlock()
	controller.RefreshWorkspace("/ws")
	waitHooks(t, controller, func(s HooksSettingsSnapshot) bool {
		gateway.mu.Lock()
		defer gateway.mu.Unlock()
		return gateway.loads > loads
	})
}

func containsHooksText(value, fragment string) bool { return strings.Contains(value, fragment) }

func boolPtr(value bool) *bool { return &value }
