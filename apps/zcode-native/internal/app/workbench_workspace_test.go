package app

import (
	"encoding/json"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func projectScope(path, identity string) contracts.WorkspaceScope {
	return contracts.WorkspaceScope{WorkspacePath: path, WorkspaceIdentity: identity, WorkspacePurpose: contracts.WorkspacePurposeProject}
}

func TestWorkspaceControllerScopesAndRecent(t *testing.T) {
	source := &fakeWorkbenchSource{}
	controller := NewWorkspaceController(source, fakeDirectoryChecker{availability: contracts.WorkspaceAvailabilityAvailable}, nil)
	defer controller.Close()

	project := projectScope("/w", "id-1")
	if err := controller.AddScope(project); err != nil {
		t.Fatalf("登记项目失败: %v", err)
	}
	if err := controller.AddScope(project); err != nil {
		t.Fatalf("重复登记失败: %v", err)
	}
	chat := contracts.WorkspaceScope{WorkspacePath: "/chat", WorkspacePurpose: contracts.WorkspacePurposeConversation}
	if err := controller.AddScope(chat); err != nil {
		t.Fatalf("登记普通聊天失败: %v", err)
	}
	if scopes := controller.Scopes(); len(scopes) != 2 {
		t.Fatalf("同 key 应去重: %+v", scopes)
	}
	if recent := controller.RecentProjects(); len(recent) != 1 || recent[0] != "/w" {
		t.Fatalf("普通聊天不应写入最近项目: %v", recent)
	}
	waitFor(t, "最近项目落盘", func() bool {
		saved := source.savedRecent()
		return len(saved) > 0 && len(saved[0]) == 1 && saved[0][0] == "/w"
	})

	active, ok := controller.ActiveScope()
	if !ok || active.Key() != "id-1" {
		t.Fatalf("首个 workspace 应为 active: %+v", active)
	}
	states := controller.States()
	if len(states) != 2 || !states[0].Active || states[0].Availability != contracts.WorkspaceAvailabilityAvailable {
		t.Fatalf("workspace 行错误: %+v", states)
	}
	if !controller.SetActive(chat.Key()) {
		t.Fatal("切换 active 失败")
	}
	if states := controller.States(); !states[1].Active || states[0].Active {
		t.Fatalf("active 标记错误: %+v", states)
	}
	controller.RemoveScope(chat.Key())
	active, ok = controller.ActiveScope()
	if !ok || active.Key() != "id-1" {
		t.Fatalf("移除 active 后应回落到剩余 workspace: %+v", active)
	}
}

func TestWorkspaceAvailabilityUsesChecker(t *testing.T) {
	controller := NewWorkspaceController(nil, fakeDirectoryChecker{availability: contracts.WorkspaceAvailabilityUnreadable}, nil)
	if err := controller.AddScope(projectScope("/w", "id-1")); err != nil {
		t.Fatal(err)
	}
	states := controller.States()
	if len(states) != 1 || states[0].Availability != contracts.WorkspaceAvailabilityUnreadable {
		t.Fatalf("应使用平台检查结果: %+v", states)
	}
}

func TestWorkspaceEnsureSettingsMergesLocalFirst(t *testing.T) {
	source := &fakeWorkbenchSource{settings: contracts.WorkspaceSettings{RecentProjects: []string{"/stored", "/local"}}}
	controller := NewWorkspaceController(source, nil, nil)
	defer controller.Close()
	if err := controller.AddScope(projectScope("/local", "")); err != nil {
		t.Fatal(err)
	}
	controller.EnsureSettings()
	waitFor(t, "设置合并", func() bool {
		recent := controller.RecentProjects()
		return len(recent) == 2 && recent[0] == "/local" && recent[1] == "/stored"
	})
}

func TestWorkspaceEventHookFires(t *testing.T) {
	events := make(chan ports.Event, 1)
	received := make(chan string, 1)
	source := &fakeWorkbenchSource{events: events}
	controller := NewWorkspaceController(source, nil, nil)
	defer controller.Close()
	controller.SetEventHook(func(workspaceKey string) { received <- workspaceKey })

	if err := controller.AddScope(projectScope("/w", "id-1")); err != nil {
		t.Fatalf("登记失败: %v", err)
	}
	waitFor(t, "订阅建立", func() bool { return source.subscribeCount() == 1 })
	events <- ports.Event{
		Channel: "zcode-task",
		Event:   "onDynamicWorkspaceEvent",
		Data:    json.RawMessage(`{}`),
	}
	select {
	case key := <-received:
		if key != "id-1" {
			t.Fatalf("事件 key 应为 identity: %q", key)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("workspace 事件未转发")
	}
}

func TestNavigationVisitBackForward(t *testing.T) {
	source := &fakeWorkbenchSource{}
	source.setListFn(func(query contracts.TaskListQuery) (contracts.TaskListResult, error) {
		return listResult(
			taskItem("a", "/w1", "id-1"),
			taskItem("b", "/w1", "id-1"),
			taskItem("c", "/w1", "id-1"),
		), nil
	})
	workspaces := NewWorkspaceController(source, nil, nil)
	defer workspaces.Close()
	if err := workspaces.AddScope(projectScope("/w1", "id-1")); err != nil {
		t.Fatal(err)
	}
	tasks := NewTaskListController(source, nil)
	defer tasks.Close()
	query := listQuery("/w1", "id-1")
	tasks.QueryAsync(query)
	waitFor(t, "列表加载", func() bool { return tasks.Snapshot(query).HasResult })

	nav := NewNavigationController(workspaces, tasks, nil)
	address := func(id string) contracts.TaskAddress {
		return contracts.TaskAddress{TaskID: id, WorkspacePath: "/w1", WorkspaceIdentity: "id-1"}
	}
	if err := nav.VisitTask(address("a")); err != nil {
		t.Fatalf("访问 a 失败: %v", err)
	}
	if err := nav.VisitTask(address("b")); err != nil {
		t.Fatalf("访问 b 失败: %v", err)
	}
	if active, ok := workspaces.ActiveTask("id-1"); !ok || active.TaskID != "b" {
		t.Fatalf("当前任务应为 b: %+v", active)
	}
	entry, ok := nav.Back()
	if !ok || entry.TaskID != "a" {
		t.Fatalf("后退应到 a: %+v %v", entry, ok)
	}
	if active, _ := workspaces.ActiveTask("id-1"); active.TaskID != "a" {
		t.Fatalf("后退后任务应更新: %+v", active)
	}
	if !nav.CanGoForward() {
		t.Fatal("后退后应可前进")
	}
	entry, ok = nav.Forward()
	if !ok || entry.TaskID != "b" {
		t.Fatalf("前进应到 b: %+v %v", entry, ok)
	}
}

func TestNavigationSkipsDeletedTarget(t *testing.T) {
	source := &fakeWorkbenchSource{}
	source.setListFn(func(contracts.TaskListQuery) (contracts.TaskListResult, error) {
		return listResult(
			taskItem("a", "/w1", "id-1"),
			taskItem("b", "/w1", "id-1"),
			taskItem("c", "/w1", "id-1"),
		), nil
	})
	workspaces := NewWorkspaceController(source, nil, nil)
	defer workspaces.Close()
	_ = workspaces.AddScope(projectScope("/w1", "id-1"))
	tasks := NewTaskListController(source, nil)
	defer tasks.Close()
	query := listQuery("/w1", "id-1")
	tasks.QueryAsync(query)
	waitFor(t, "列表加载", func() bool { return tasks.Snapshot(query).HasResult })

	nav := NewNavigationController(workspaces, tasks, nil)
	for _, id := range []string{"a", "b", "c"} {
		_ = nav.VisitTask(contracts.TaskAddress{TaskID: id, WorkspacePath: "/w1", WorkspaceIdentity: "id-1"})
	}
	tasks.RemoveTask(contracts.TaskAddress{TaskID: "b", WorkspacePath: "/w1", WorkspaceIdentity: "id-1"})
	entry, ok := nav.Back()
	if !ok || entry.TaskID != "a" {
		t.Fatalf("应跳过已删除的 b 到 a: %+v %v", entry, ok)
	}
	for _, candidate := range nav.HistoryEntries() {
		if candidate.TaskID == "b" {
			t.Fatal("已删除目标应从历史移除")
		}
	}
}
