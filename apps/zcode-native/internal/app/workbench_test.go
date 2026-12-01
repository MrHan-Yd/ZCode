package app

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakeWorkbenchSource struct {
	mu             sync.Mutex
	listFn         func(contracts.TaskListQuery) (contracts.TaskListResult, error)
	listCalls      int
	mutateFn       func(contracts.TaskAddress, contracts.TaskMutation) (contracts.TaskMeta, error)
	mutateCalls    int
	filesFn        func(root, identity, query string) ([]contracts.FileEntry, error)
	filesCalls     int
	events         chan ports.Event
	subscribeCalls int
	settings       contracts.WorkspaceSettings
	saved          [][]string
}

func (f *fakeWorkbenchSource) ListTaskList(_ context.Context, query contracts.TaskListQuery) (contracts.TaskListResult, error) {
	f.mu.Lock()
	fn := f.listFn
	f.listCalls++
	f.mu.Unlock()
	if fn == nil {
		return contracts.TaskListResult{}, nil
	}
	return fn(query)
}

func (f *fakeWorkbenchSource) MutateTask(_ context.Context, address contracts.TaskAddress, mutation contracts.TaskMutation) (contracts.TaskMeta, error) {
	f.mu.Lock()
	fn := f.mutateFn
	f.mutateCalls++
	f.mu.Unlock()
	if fn == nil {
		return contracts.TaskMeta{TaskID: address.TaskID}, nil
	}
	return fn(address, mutation)
}

func (f *fakeWorkbenchSource) SearchWorkspaceFiles(_ context.Context, rootPath, identity, query string, _ int) ([]contracts.FileEntry, error) {
	f.mu.Lock()
	fn := f.filesFn
	f.filesCalls++
	f.mu.Unlock()
	if fn == nil {
		return nil, nil
	}
	return fn(rootPath, identity, query)
}

func (f *fakeWorkbenchSource) LoadWorkspaceSettings(context.Context) (contracts.WorkspaceSettings, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.settings, nil
}

func (f *fakeWorkbenchSource) SaveRecentProjects(_ context.Context, recent []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved = append(f.saved, append([]string(nil), recent...))
	return nil
}

func (f *fakeWorkbenchSource) SubscribeWorkspaceEvents(context.Context, contracts.WorkspaceScope) (ports.EventStream, error) {
	f.mu.Lock()
	f.subscribeCalls++
	events := f.events
	f.mu.Unlock()
	if events == nil {
		events = make(chan ports.Event)
	}
	return &fakeEventStream{events: events}, nil
}

func (f *fakeWorkbenchSource) subscribeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.subscribeCalls
}

func (f *fakeWorkbenchSource) setListFn(fn func(contracts.TaskListQuery) (contracts.TaskListResult, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listFn = fn
}

func (f *fakeWorkbenchSource) setFilesFn(fn func(root, identity, query string) ([]contracts.FileEntry, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.filesFn = fn
}

func (f *fakeWorkbenchSource) setMutateFn(fn func(contracts.TaskAddress, contracts.TaskMutation) (contracts.TaskMeta, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mutateFn = fn
}

func (f *fakeWorkbenchSource) listCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listCalls
}

func (f *fakeWorkbenchSource) filesCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.filesCalls
}

func (f *fakeWorkbenchSource) savedRecent() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]string(nil), f.saved...)
}

type fakeEventStream struct {
	events chan ports.Event
}

func (s *fakeEventStream) Events() <-chan ports.Event { return s.events }
func (s *fakeEventStream) Err() error                 { return nil }
func (s *fakeEventStream) Close() error               { return nil }

type fakeDirectoryChecker struct {
	availability contracts.WorkspaceAvailability
}

func (c fakeDirectoryChecker) Check(string) contracts.WorkspaceAvailability { return c.availability }

type fakeHistoryStore struct {
	mu      sync.Mutex
	entries map[string][]contracts.SearchHistoryEntry
	saves   int
}

func newFakeHistoryStore() *fakeHistoryStore {
	return &fakeHistoryStore{entries: map[string][]contracts.SearchHistoryEntry{}}
}

func (s *fakeHistoryStore) Load(key string) ([]contracts.SearchHistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]contracts.SearchHistoryEntry(nil), s.entries[key]...), nil
}

func (s *fakeHistoryStore) Save(key string, entries []contracts.SearchHistoryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[key] = append([]contracts.SearchHistoryEntry(nil), entries...)
	s.saves++
	return nil
}

func (s *fakeHistoryStore) snapshot(key string) []contracts.SearchHistoryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]contracts.SearchHistoryEntry(nil), s.entries[key]...)
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待超时: %s", what)
}

func listQuery(path, identity string) contracts.TaskListQuery {
	return contracts.TaskListQuery{
		Kind:   contracts.TaskListActive,
		SortBy: contracts.TaskListSortUpdated,
		Scopes: []contracts.WorkspaceScope{{WorkspacePath: path, WorkspaceIdentity: identity}},
	}
}

func taskItem(id, path, identity string) contracts.TaskListItem {
	return contracts.TaskListItem{TaskMeta: contracts.TaskMeta{
		TaskID: id, Title: id, WorkspacePath: path, WorkspaceIdentity: identity,
	}}
}

func listResult(items ...contracts.TaskListItem) contracts.TaskListResult {
	return contracts.TaskListResult{Items: items, Total: len(items)}
}

func TestTaskListKeepsLastGoodOnFailure(t *testing.T) {
	source := &fakeWorkbenchSource{}
	source.setListFn(func(contracts.TaskListQuery) (contracts.TaskListResult, error) {
		return listResult(taskItem("a", "/w", "id-1")), nil
	})
	controller := NewTaskListController(source, nil)
	query := listQuery("/w", "id-1")
	controller.QueryAsync(query)
	waitFor(t, "首次成功", func() bool { return controller.Snapshot(query).HasResult })

	source.setListFn(func(contracts.TaskListQuery) (contracts.TaskListResult, error) {
		return contracts.TaskListResult{}, errors.New("boom")
	})
	controller.Invalidate("id-1")
	controller.QueryAsync(query)
	waitFor(t, "失败记录", func() bool { return controller.Snapshot(query).Err != nil })

	view := controller.Snapshot(query)
	if len(view.Items) != 1 || view.Items[0].TaskID != "a" {
		t.Fatalf("失败应保留上次结果: %+v", view.Items)
	}
	before := source.listCallCount()
	controller.QueryAsync(query)
	time.Sleep(30 * time.Millisecond)
	if source.listCallCount() != before {
		t.Fatal("失败后不应每帧重试")
	}
}

func TestTaskListRefetchesAfterInvalidationDuringFlight(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls int32
	source := &fakeWorkbenchSource{}
	source.setListFn(func(contracts.TaskListQuery) (contracts.TaskListResult, error) {
		if atomic.AddInt32(&calls, 1) == 1 {
			close(started)
			<-release
			return listResult(taskItem("a", "/w", "id-1")), nil
		}
		return listResult(taskItem("b", "/w", "id-1")), nil
	})
	controller := NewTaskListController(source, nil)
	query := listQuery("/w", "id-1")
	controller.QueryAsync(query)
	<-started
	controller.Invalidate("id-1")
	close(release)
	waitFor(t, "首个结果", func() bool { return controller.Snapshot(query).HasResult })

	controller.QueryAsync(query)
	waitFor(t, "在途失效后重拉", func() bool {
		view := controller.Snapshot(query)
		return len(view.Items) == 1 && view.Items[0].TaskID == "b"
	})
}

func TestTaskListInvalidateScoped(t *testing.T) {
	source := &fakeWorkbenchSource{}
	var mu sync.Mutex
	calls := map[string]int{}
	source.setListFn(func(query contracts.TaskListQuery) (contracts.TaskListResult, error) {
		key := query.Scopes[0].Key()
		mu.Lock()
		calls[key]++
		mu.Unlock()
		return listResult(taskItem("t-"+key, "/w", query.Scopes[0].WorkspaceIdentity)), nil
	})
	controller := NewTaskListController(source, nil)
	q1 := listQuery("/w", "id-1")
	q2 := listQuery("/w", "id-2")
	controller.QueryAsync(q1)
	controller.QueryAsync(q2)
	waitFor(t, "两个查询完成", func() bool {
		return controller.Snapshot(q1).HasResult && controller.Snapshot(q2).HasResult
	})

	controller.Invalidate("id-2")
	controller.QueryAsync(q1)
	controller.QueryAsync(q2)
	waitFor(t, "只重拉 id-2", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return calls["id-2"] == 2
	})
	mu.Lock()
	firstCalls := calls["id-1"]
	mu.Unlock()
	if firstCalls != 1 {
		t.Fatalf("未覆盖的 workspace 不应重拉: %d", firstCalls)
	}
}

func TestTaskListIdentityIsolation(t *testing.T) {
	source := &fakeWorkbenchSource{}
	source.setListFn(func(query contracts.TaskListQuery) (contracts.TaskListResult, error) {
		scope := query.Scopes[0]
		return listResult(taskItem("t-"+scope.Key(), scope.WorkspacePath, scope.WorkspaceIdentity)), nil
	})
	controller := NewTaskListController(source, nil)
	q1 := listQuery("/same", "id-a")
	q2 := listQuery("/same", "id-b")
	controller.QueryAsync(q1)
	controller.QueryAsync(q2)
	waitFor(t, "两个 identity 完成", func() bool {
		return controller.Snapshot(q1).HasResult && controller.Snapshot(q2).HasResult
	})
	if controller.Snapshot(q1).Items[0].TaskID == controller.Snapshot(q2).Items[0].TaskID {
		t.Fatal("同路径不同 identity 不应共用结果")
	}
}

func TestTaskListMutateAndRemove(t *testing.T) {
	source := &fakeWorkbenchSource{}
	var mu sync.Mutex
	items := []contracts.TaskListItem{taskItem("a", "/w", "id-1"), taskItem("b", "/w", "id-1")}
	source.setListFn(func(contracts.TaskListQuery) (contracts.TaskListResult, error) {
		mu.Lock()
		defer mu.Unlock()
		return listResult(items...), nil
	})
	controller := NewTaskListController(source, nil)
	query := listQuery("/w", "id-1")
	controller.QueryAsync(query)
	waitFor(t, "初始列表", func() bool { return controller.Snapshot(query).HasResult })

	if controller.TargetExists(contracts.TaskAddress{TaskID: "b", WorkspacePath: "/w", WorkspaceIdentity: "id-1"}) != true {
		t.Fatal("已加载任务应存在")
	}
	controller.RemoveTask(contracts.TaskAddress{TaskID: "b", WorkspacePath: "/w", WorkspaceIdentity: "id-1"})
	if controller.TargetExists(contracts.TaskAddress{TaskID: "b", WorkspacePath: "/w", WorkspaceIdentity: "id-1"}) {
		t.Fatal("移除后不应存在")
	}
	if controller.TargetExists(contracts.TaskAddress{TaskID: "x", WorkspacePath: "/other", WorkspaceIdentity: "id-z"}) != true {
		t.Fatal("未知 workspace 不应驱逐历史目标")
	}

	address := contracts.TaskAddress{TaskID: "a", WorkspacePath: "/w", WorkspaceIdentity: "id-1"}
	before := source.listCallCount()
	if _, err := controller.Mutate(context.Background(), address, contracts.TaskMutation{Kind: contracts.TaskMutationPin, Pinned: true}); err != nil {
		t.Fatalf("变更失败: %v", err)
	}
	controller.QueryAsync(query)
	waitFor(t, "变更后重拉", func() bool { return source.listCallCount() > before })

	source.setMutateFn(func(contracts.TaskAddress, contracts.TaskMutation) (contracts.TaskMeta, error) {
		return contracts.TaskMeta{}, errors.New("denied")
	})
	before = source.listCallCount()
	if _, err := controller.Mutate(context.Background(), address, contracts.TaskMutation{Kind: contracts.TaskMutationArchive}); err == nil {
		t.Fatal("失败变更应返回错误")
	}
	controller.QueryAsync(query)
	time.Sleep(30 * time.Millisecond)
	if source.listCallCount() != before {
		t.Fatal("失败变更不应失效列表")
	}
}

func TestGroupTasksByWorkspace(t *testing.T) {
	groups := GroupTasksByWorkspace([]contracts.TaskListItem{
		taskItem("a", "/w1", "id-1"),
		taskItem("b", "/w2", "id-2"),
		taskItem("c", "/w1", "id-1"),
	})
	if len(groups) != 2 || len(groups[0].Items) != 2 || groups[0].Key != "id-1" {
		t.Fatalf("分组错误: %+v", groups)
	}
}
