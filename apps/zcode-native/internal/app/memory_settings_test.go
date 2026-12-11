package app

import (
	"errors"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

func TestMemorySettingsDisabledGateSkipsRPC(t *testing.T) {
	gateway := &fakeMemoryGateway{workspaces: memoryWorkspacesFixture(), roots: memoryRootsFixture()}
	controller := NewMemorySettingsController(gateway, nil, nil, nil)
	defer controller.Close()

	controller.EnsureLoaded(false)
	controller.Refresh()
	time.Sleep(20 * time.Millisecond)

	if gateway.listCallsSnapshot() != 0 || gateway.rootsCalls != 0 {
		t.Fatalf("未启用时不得请求 memory: list=%d roots=%d", gateway.listCallsSnapshot(), gateway.rootsCalls)
	}
	snapshot := controller.Snapshot()
	if snapshot.Loaded || len(snapshot.Workspaces) != 0 || snapshot.Roots != nil {
		t.Fatalf("未启用投影应为空: %+v", snapshot)
	}
}

func TestMemorySettingsListAndRootsProjection(t *testing.T) {
	gateway := &fakeMemoryGateway{workspaces: memoryWorkspacesFixture(), roots: memoryRootsFixture()}
	controller := NewMemorySettingsController(gateway, nil, nil, nil)
	defer controller.Close()

	controller.EnsureLoaded(true)
	snapshot := waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.Loaded && s.Roots != nil })
	if len(snapshot.Workspaces) != 2 || snapshot.Workspaces[0].ID != "ws-1" || len(snapshot.Workspaces[0].Files) != 2 {
		t.Fatalf("列表投影错误: %+v", snapshot.Workspaces)
	}
	if snapshot.Roots.ActiveRootPath != "/data/cli/memories/projects" || len(snapshot.Roots.InactiveRoots) != 1 {
		t.Fatalf("roots 投影错误: %+v", snapshot.Roots)
	}
	if snapshot.Error != "" || snapshot.RootsError != "" {
		t.Fatalf("成功加载不应有错误: %+v", snapshot)
	}
	if gateway.rootsCalls != 1 {
		t.Fatalf("roots 应随 list 异步读取一次: %d", gateway.rootsCalls)
	}
}

func TestMemorySettingsRootsFailureKeepsCatalog(t *testing.T) {
	gateway := &fakeMemoryGateway{workspaces: memoryWorkspacesFixture(), roots: memoryRootsFixture(), rootsErr: errors.New("roots probe failed")}
	controller := NewMemorySettingsController(gateway, nil, nil, nil)
	defer controller.Close()

	controller.EnsureLoaded(true)
	snapshot := waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool {
		return s.Loaded && s.RootsError != ""
	})
	if len(snapshot.Workspaces) != 2 || snapshot.Error != "" {
		t.Fatalf("roots 失败不得清空主列表: %+v", snapshot)
	}
	if snapshot.Roots != nil {
		t.Fatalf("roots 失败应清空 Roots 投影: %+v", snapshot.Roots)
	}
}

func TestMemorySettingsRefreshPreservesProjectionThenReplaces(t *testing.T) {
	gateway := &fakeMemoryGateway{workspaces: memoryWorkspacesFixture(), roots: memoryRootsFixture()}
	controller := NewMemorySettingsController(gateway, nil, nil, nil)
	defer controller.Close()

	controller.EnsureLoaded(true)
	waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.Loaded && s.Roots != nil })

	block := make(chan struct{})
	gateway.mu.Lock()
	gateway.blockList = block
	gateway.blockListNext = true
	gateway.mu.Unlock()
	gateway.setWorkspaces(nil)

	controller.Refresh()
	waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.Loading })
	if snapshot := controller.Snapshot(); len(snapshot.Workspaces) != 2 {
		t.Fatalf("Refresh 期间应保留旧投影: %+v", snapshot.Workspaces)
	}
	close(block)
	snapshot := waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool {
		return !s.Loading && s.Loaded && len(s.Workspaces) == 0
	})
	if snapshot.Error != "" {
		t.Fatalf("refresh 失败: %+v", snapshot)
	}
}

func TestMemorySettingsDropsLateResultAfterDisable(t *testing.T) {
	gateway := &fakeMemoryGateway{workspaces: memoryWorkspacesFixture(), roots: memoryRootsFixture()}
	controller := NewMemorySettingsController(gateway, nil, nil, nil)
	defer controller.Close()

	block := make(chan struct{})
	gateway.mu.Lock()
	gateway.blockList = block
	gateway.blockListNext = true
	gateway.mu.Unlock()

	controller.EnsureLoaded(true)
	waitMemorySettings(t, controller, func(MemorySettingsSnapshot) bool { return gateway.listCallsSnapshot() == 1 })

	controller.mu.Lock()
	before := controller.generation
	controller.mu.Unlock()
	controller.EnsureLoaded(false)
	controller.mu.Lock()
	after := controller.generation
	controller.mu.Unlock()
	if after <= before {
		t.Fatalf("关闭记忆应递增 generation: %d -> %d", before, after)
	}

	close(block)
	time.Sleep(20 * time.Millisecond)
	snapshot := controller.Snapshot()
	if snapshot.Loaded || len(snapshot.Workspaces) != 0 || snapshot.Roots != nil {
		t.Fatalf("关闭后的迟到结果被写回: %+v", snapshot)
	}
}

func TestMemorySettingsPreviewDeleteAndReload(t *testing.T) {
	gateway := &fakeMemoryGateway{
		workspaces: memoryWorkspacesFixture(),
		roots:      memoryRootsFixture(),
		content:    contracts.ProjectMemoryFileContent{Content: "# 记忆", UpdatedAt: 1700000000123},
	}
	controller := NewMemorySettingsController(gateway, nil, nil, nil)
	defer controller.Close()

	controller.EnsureLoaded(true)
	waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.Loaded && s.Roots != nil })

	controller.ReadFile("ws-1", "MEMORY.md")
	snapshot := waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.Preview != nil })
	if snapshot.Preview.WorkspaceID != "ws-1" || snapshot.Preview.FileName != "MEMORY.md" ||
		snapshot.Preview.Content != "# 记忆" || snapshot.Previewing || snapshot.PreviewError != "" {
		t.Fatalf("预览投影错误: %+v", snapshot.Preview)
	}

	reads := gateway.readCalls
	controller.ReadFile("ws-1", "../escape.md")
	waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.PreviewError != "" })
	if gateway.readCalls != reads {
		t.Fatal("非法预览参数不得发 RPC")
	}
	controller.ClearPreview()
	if snapshot := controller.Snapshot(); snapshot.Preview != nil || snapshot.PreviewError != "" {
		t.Fatalf("ClearPreview 未清理投影: %+v", snapshot)
	}

	before := gateway.listCallsSnapshot()
	controller.DeleteFile("ws-1", "MEMORY.md")
	snapshot = waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool {
		return s.DeleteBusy == "" && s.Notice != "" && !s.Loading
	})
	if gateway.deleteCallsSnapshot() != 1 || snapshot.DeleteError != "" {
		t.Fatalf("删除结果错误: %+v", snapshot)
	}
	if gateway.listCallsSnapshot() <= before {
		t.Fatalf("删除成功后应强制重读: %d -> %d", before, gateway.listCallsSnapshot())
	}
	for _, workspace := range snapshot.Workspaces {
		for _, file := range workspace.Files {
			if workspace.ID == "ws-1" && file.Name == "MEMORY.md" {
				t.Fatalf("重读后仍包含已删除文件: %+v", snapshot.Workspaces)
			}
		}
	}
}

func TestMemorySettingsDeleteFailureKeepsRows(t *testing.T) {
	gateway := &fakeMemoryGateway{
		workspaces: memoryWorkspacesFixture(),
		roots:      memoryRootsFixture(),
		deleteErr:  errors.New("delete denied"),
	}
	controller := NewMemorySettingsController(gateway, nil, nil, nil)
	defer controller.Close()

	controller.EnsureLoaded(true)
	waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.Loaded })
	controller.DeleteFile("ws-1", "MEMORY.md")
	snapshot := waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool {
		return s.DeleteBusy == "" && s.DeleteError != ""
	})
	if len(snapshot.Workspaces) != 2 || snapshot.Notice != "" {
		t.Fatalf("删除失败应保留列表且不写成功 Notice: %+v", snapshot)
	}
}

func TestMemorySettingsDeleteInvalidatesInFlightPreviewOfSameFile(t *testing.T) {
	gateway := &fakeMemoryGateway{
		workspaces: memoryWorkspacesFixture(),
		roots:      memoryRootsFixture(),
		content:    contracts.ProjectMemoryFileContent{Content: "body", UpdatedAt: 1},
	}
	controller := NewMemorySettingsController(gateway, nil, nil, nil)
	defer controller.Close()

	controller.EnsureLoaded(true)
	waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.Loaded && s.Roots != nil })

	block := make(chan struct{})
	gateway.mu.Lock()
	gateway.blockRead = block
	gateway.blockReadNext = true
	gateway.mu.Unlock()
	controller.ReadFile("ws-1", "MEMORY.md")
	waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.Previewing })

	controller.DeleteFile("ws-1", "MEMORY.md")
	waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool {
		return s.DeleteBusy == "" && s.Notice != "" && !s.Previewing
	})
	close(block)
	time.Sleep(20 * time.Millisecond)
	snapshot := controller.Snapshot()
	if snapshot.Preview != nil || snapshot.Previewing || snapshot.PreviewError != "" {
		t.Fatalf("删除后同文件在途预览不得写回: %+v", snapshot)
	}
}

func TestMemorySettingsSetEnabledOrdering(t *testing.T) {
	recorder := &memoryEventRecorder{}
	settingsGateway := &memorySettingsGateway{value: contracts.DefaultAppSettings(), recorder: recorder}
	store := &settingsTestStore{value: contracts.DefaultClientPreferences()}
	settings := NewSettingsController(settingsGateway, store, nil)
	defer settings.Close()
	settings.Load()
	settingsWait(t, settings, func(s SettingsSnapshot) bool { return s.Loaded && s.PreferencesLoaded && !s.Loading })

	gateway := &fakeMemoryGateway{workspaces: memoryWorkspacesFixture(), roots: memoryRootsFixture()}
	onboarding := &fakeOnboardingGateway{recorder: recorder}
	controller := NewMemorySettingsController(gateway, onboarding, settings, nil)
	defer controller.Close()
	controller.EnsureLoaded(false)

	controller.SetEnabled(true)
	snapshot := waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool {
		return s.Loaded && len(s.Workspaces) == 2 && len(onboarding.callsSnapshot()) == 1
	})
	if snapshot.Error != "" {
		t.Fatalf("开启后加载失败: %+v", snapshot)
	}
	if calls := onboarding.callsSnapshot(); len(calls) != 1 || !calls[0] {
		t.Fatalf("开启后应镜像 memoryEnabled=true: %v", calls)
	}
	if settingsGateway.updatesSnapshot() != 1 || !settings.Snapshot().Settings.MemoryEnabled {
		t.Fatalf("设置写入错误: updates=%d memoryEnabled=%v", settingsGateway.updatesSnapshot(), settings.Snapshot().Settings.MemoryEnabled)
	}
	if events := recorder.snapshot(); len(events) != 2 || events[0] != "settings.update" || events[1] != "onboarding.mirror" {
		t.Fatalf("双写顺序错误: %v", events)
	}

	controller.SetEnabled(false)
	snapshot = waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool {
		return len(s.Workspaces) == 0 && !s.Loaded && len(onboarding.callsSnapshot()) == 2
	})
	if calls := onboarding.callsSnapshot(); len(calls) != 2 || calls[1] {
		t.Fatalf("关闭后应镜像 memoryEnabled=false: %v", calls)
	}
	if settingsGateway.updatesSnapshot() != 2 || settings.Snapshot().Settings.MemoryEnabled {
		t.Fatalf("关闭设置写入错误: updates=%d memoryEnabled=%v", settingsGateway.updatesSnapshot(), settings.Snapshot().Settings.MemoryEnabled)
	}
	if snapshot.Error != "" || snapshot.OperationError != "" {
		t.Fatalf("关闭不应产生错误: %+v", snapshot)
	}
}

func TestMemorySettingsSetEnabledRejectedStaysClosed(t *testing.T) {
	settingsGateway := &memorySettingsGateway{value: contracts.DefaultAppSettings()}
	settings := NewSettingsController(settingsGateway, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer settings.Close()
	// 不 Load：SettingsController 尚未加载，Update 会被拒绝。

	onboarding := &fakeOnboardingGateway{}
	controller := NewMemorySettingsController(&fakeMemoryGateway{}, onboarding, settings, nil)
	defer controller.Close()
	controller.SetEnabled(true)
	snapshot := waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.OperationError != "" })
	if snapshot.Loaded || len(snapshot.Workspaces) != 0 {
		t.Fatalf("被拒绝的开关不得加载 catalog: %+v", snapshot)
	}
	if calls := onboarding.callsSnapshot(); len(calls) != 0 {
		t.Fatalf("设置被拒绝时不得写 onboarding: %v", calls)
	}
	if settingsGateway.updatesSnapshot() != 0 {
		t.Fatalf("SettingsController 拒绝后不应到达 Host: %d", settingsGateway.updatesSnapshot())
	}
}

func TestMemorySettingsSetEnabledNilSettings(t *testing.T) {
	onboarding := &fakeOnboardingGateway{}
	controller := NewMemorySettingsController(&fakeMemoryGateway{}, onboarding, nil, nil)
	defer controller.Close()
	controller.SetEnabled(true)
	snapshot := waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.OperationError != "" })
	if len(onboarding.callsSnapshot()) != 0 || snapshot.Loaded {
		t.Fatalf("nil Settings 时不得镜像或加载: %+v", snapshot)
	}
}

func TestMemorySettingsCloseWaitsAndDropsLateResults(t *testing.T) {
	gateway := &fakeMemoryGateway{
		workspaces: memoryWorkspacesFixture(),
		roots:      memoryRootsFixture(),
		content:    contracts.ProjectMemoryFileContent{Content: "body", UpdatedAt: 1},
	}
	controller := NewMemorySettingsController(gateway, nil, nil, nil)
	controller.EnsureLoaded(true)
	waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.Loaded })
	controller.ClearPreview()

	block := make(chan struct{})
	gateway.mu.Lock()
	gateway.blockRead = block
	gateway.blockReadNext = true
	gateway.mu.Unlock()
	controller.ReadFile("ws-1", "MEMORY.md")
	waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.Previewing })

	done := make(chan struct{})
	go func() {
		controller.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		close(block)
		t.Fatal("Close 未等待在途预览退出")
	}
	if snapshot := controller.Snapshot(); snapshot.Previewing || snapshot.Preview != nil || snapshot.Loading {
		t.Fatalf("Close 后仍有在途/预览状态: %+v", snapshot)
	}

	listCalls := gateway.listCallsSnapshot()
	controller.EnsureLoaded(true)
	controller.Refresh()
	time.Sleep(20 * time.Millisecond)
	if gateway.listCallsSnapshot() != listCalls {
		t.Fatal("Close 后仍发起加载")
	}
}

// TestMemorySettingsAsyncSaveFailureClearsPending 覆盖 Host 拒绝写入的异步失败：
// 未确认目标值时必须清 pending、暴露可见错误，且不镜像 onboarding、不加载 catalog。
func TestMemorySettingsAsyncSaveFailureClearsPending(t *testing.T) {
	settingsGateway := &memorySettingsGateway{
		value:     contracts.DefaultAppSettings(),
		updateErr: errors.New("host rejected update"),
	}
	settings := NewSettingsController(settingsGateway, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer settings.Close()
	settings.Load()
	settingsWait(t, settings, func(s SettingsSnapshot) bool { return s.Loaded && s.PreferencesLoaded && !s.Loading })

	gateway := &fakeMemoryGateway{workspaces: memoryWorkspacesFixture(), roots: memoryRootsFixture()}
	onboarding := &fakeOnboardingGateway{}
	controller := NewMemorySettingsController(gateway, onboarding, settings, nil)
	defer controller.Close()

	controller.SetEnabled(true)
	snapshot := waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.OperationError != "" })
	if snapshot.Loaded || len(snapshot.Workspaces) != 0 {
		t.Fatalf("写入失败不得加载 catalog: %+v", snapshot)
	}
	if calls := onboarding.callsSnapshot(); len(calls) != 0 {
		t.Fatalf("写入失败不得镜像 onboarding: %v", calls)
	}
	if !settings.Snapshot().Loaded || settings.Snapshot().Settings.MemoryEnabled {
		t.Fatalf("写入失败不得翻转权威设置: %+v", settings.Snapshot().Settings)
	}
	if gateway.listCallsSnapshot() != 0 {
		t.Fatalf("写入失败不得请求 memory list: %d", gateway.listCallsSnapshot())
	}

	// pending 必须被清掉，否则开关会永久禁用；修好网关后再次切换应到达 Host。
	settingsGateway.mu.Lock()
	settingsGateway.updateErr = nil
	settingsGateway.mu.Unlock()
	controller.SetEnabled(true)
	waitMemorySettings(t, controller, func(s MemorySettingsSnapshot) bool { return s.Loaded })
	if settingsGateway.updatesSnapshot() != 2 || !settings.Snapshot().Settings.MemoryEnabled {
		t.Fatalf("失败后应允许重试: updates=%d memoryEnabled=%v",
			settingsGateway.updatesSnapshot(), settings.Snapshot().Settings.MemoryEnabled)
	}
}
