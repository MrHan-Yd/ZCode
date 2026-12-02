package app

import (
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakeFileTreeChanges struct {
	mu        sync.Mutex
	snapshots map[string]contracts.GitFileChangesSnapshot
	calls     []contracts.WorkspaceScope
	fn        func(contracts.WorkspaceScope) contracts.GitFileChangesSnapshot
}

var _ ports.FileTreeChangeSource = (*fakeFileTreeChanges)(nil)

func (s *fakeFileTreeChanges) FileChangesSnapshot(scope contracts.WorkspaceScope) contracts.GitFileChangesSnapshot {
	s.mu.Lock()
	s.calls = append(s.calls, scope)
	fn, snapshot := s.fn, s.snapshots[scope.Key()]
	s.mu.Unlock()
	if fn != nil {
		return fn(scope)
	}
	return snapshot
}

func (s *fakeFileTreeChanges) set(key string, snapshot contracts.GitFileChangesSnapshot) {
	s.mu.Lock()
	if s.snapshots == nil {
		s.snapshots = map[string]contracts.GitFileChangesSnapshot{}
	}
	s.snapshots[key] = snapshot
	s.mu.Unlock()
}

func fileTreeGitChange(path, kind string) contracts.GitFileChange {
	return contracts.GitFileChange{Path: path, Kind: kind, Section: "unstaged"}
}

func openFileTreeGitFixture(t *testing.T, scope contracts.WorkspaceScope, changes ports.FileTreeChangeSource) (*FileTreeController, *fakeFileBrowser) {
	t.Helper()
	browser := &fakeFileBrowser{readDirFn: func(path string) ([]contracts.FileNode, error) {
		return []contracts.FileNode{
			{Name: "a.go", Path: contracts.NormalizePathKey(path) + "/a.go", Type: "file"},
			{Name: "clean.go", Path: contracts.NormalizePathKey(path) + "/clean.go", Type: "file"},
		}, nil
	}}
	controller := NewFileTreeController(browser, nil, nil)
	t.Cleanup(controller.Close)
	controller.SetChangeSource(changes)
	if !controller.Open(scope) {
		t.Fatal("Open 失败")
	}
	waitFileTree(t, func() bool { return !controller.View(scope.Key()).RootLoading }, "根目录加载")
	return controller, browser
}

func appGitTreeRow(t *testing.T, rows []contracts.FileTreeRow, path string) contracts.FileTreeRow {
	t.Helper()
	for _, row := range rows {
		if row.Path == path {
			return row
		}
	}
	t.Fatalf("没有路径 %s 的行: %#v", path, rows)
	return contracts.FileTreeRow{}
}

func TestFileTreeGitReadsCurrentOwnerSnapshotWithoutCaching(t *testing.T) {
	scope := fileTreeTestScope()
	source := &fakeFileTreeChanges{}
	source.set(scope.Key(), contracts.GitFileChangesSnapshot{Available: true, Revision: 1, Changes: []contracts.GitFileChange{
		fileTreeGitChange("/w/a.go", "modified"), fileTreeGitChange("/w/gone.go", "deleted"),
	}})
	controller, browser := openFileTreeGitFixture(t, scope, source)
	view := controller.View(scope.Key())
	if !view.GitAvailable || view.GitLoading || view.GitError != "" || view.GitRevision != 1 || len(view.Rows) != 3 {
		t.Fatalf("Git snapshot fields/rows = %+v", view)
	}
	if row := appGitTreeRow(t, view.Rows, "/w/gone.go"); !row.Deleted || row.GitStatus != "D" {
		t.Fatalf("缺失已删除行 = %+v", row)
	}
	source.set(scope.Key(), contracts.GitFileChangesSnapshot{Available: true, Revision: 2})
	view = controller.View(scope.Key())
	if view.GitRevision != 2 || len(view.Rows) != 2 || appGitTreeRow(t, view.Rows, "/w/a.go").GitStatus != "" {
		t.Fatalf("不刷新目录也必须读到 Git owner 的新事实: %+v", view)
	}
	browser.mu.Lock()
	defer browser.mu.Unlock()
	if len(browser.readDirCalls) != 1 || len(browser.readTextCall) != 0 {
		t.Fatalf("Git 派生不得读取已删除文件或重读目录: dirs=%v text=%v", browser.readDirCalls, browser.readTextCall)
	}
}

func TestFileTreeGitOnlyChangedIsPerIdentityAndUnavailableIsNotEmpty(t *testing.T) {
	scope := contracts.WorkspaceScope{WorkspacePath: "/w", WorkspaceIdentity: " local-a "}
	other := contracts.WorkspaceScope{WorkspacePath: "/w", WorkspaceIdentity: "local-b"}
	source := &fakeFileTreeChanges{}
	source.set(scope.Key(), contracts.GitFileChangesSnapshot{Available: true, Changes: []contracts.GitFileChange{fileTreeGitChange("/w/a.go", "modified")}})
	source.set(other.Key(), contracts.GitFileChangesSnapshot{Error: "远端 Git 不可用"})
	controller, _ := openFileTreeGitFixture(t, scope, source)
	controller.Open(other)
	waitFileTree(t, func() bool { return !controller.View(other.Key()).RootLoading }, "同路径另一 identity 加载")
	if !controller.SetOnlyChanged(scope.Key(), true) || controller.SetOnlyChanged("missing", true) {
		t.Fatal("过滤入口应只接受已打开的 workspace")
	}
	first, second := controller.View(scope.Key()), controller.View(other.Key())
	if !first.OnlyChanged || len(first.Rows) != 1 || first.Rows[0].GitStatus != "M" {
		t.Fatalf("第一个 identity 的过滤 = %+v", first)
	}
	if second.OnlyChanged || second.GitAvailable || second.GitError != "远端 Git 不可用" || len(second.Rows) != 2 {
		t.Fatalf("同路径不同 identity 不得共享过滤或 Git 状态: %+v", second)
	}
	controller.SetOnlyChanged(other.Key(), true)
	if view := controller.View(other.Key()); len(view.Rows) != 2 || view.GitAvailable {
		t.Fatalf("Git 不可用必须保留正常行，不能伪造空状态: %+v", view)
	}
	controller.SetChangeSource(nil)
	if view := controller.View(scope.Key()); view.GitAvailable || view.GitLoading || view.GitError != "" || len(view.Rows) != 2 {
		t.Fatalf("移除 provider 后应隐藏 Git 能力且不保留旧事实: %+v", view)
	}
	source.mu.Lock()
	defer source.mu.Unlock()
	seen := map[string]bool{}
	for _, call := range source.calls {
		seen[call.Key()] = true
		if call.WorkspacePath != "/w" || call.WorkspaceIdentity == "" {
			t.Fatalf("provider 必须接收真实 scope 身份: %+v", call)
		}
	}
	if !seen[scope.Key()] || !seen[other.Key()] {
		t.Fatalf("未分别读取两个身份: %+v", source.calls)
	}
}

func TestFileTreeGitProviderLoadingAndErrorAreVisible(t *testing.T) {
	scope := fileTreeTestScope()
	source := &fakeFileTreeChanges{}
	controller, _ := openFileTreeGitFixture(t, scope, source)
	controller.SetOnlyChanged(scope.Key(), true)
	for _, snapshot := range []contracts.GitFileChangesSnapshot{
		{Loading: true, Revision: 5}, {Available: true, Loading: true, Revision: 6},
		{Available: true, Error: "index.lock 拒绝写入", Revision: 7},
	} {
		source.set(scope.Key(), snapshot)
		view := controller.View(scope.Key())
		if view.GitAvailable != snapshot.Available || view.GitLoading != snapshot.Loading || view.GitError != snapshot.Error || view.GitRevision != snapshot.Revision || len(view.Rows) != 2 {
			t.Fatalf("必须保真加载/错误而非 0 个变更: snapshot=%+v view=%+v", snapshot, view)
		}
	}
	source.set(scope.Key(), contracts.GitFileChangesSnapshot{Available: true, Revision: 8})
	if view := controller.View(scope.Key()); len(view.Rows) != 0 || view.GitRevision != 8 {
		t.Fatalf("完成的真实空快照才是零变更: %+v", view)
	}
}

func TestFileTreeGitProviderCanCallControllerWithoutReverseLock(t *testing.T) {
	scope := fileTreeTestScope()
	controller, _ := openFileTreeGitFixture(t, scope, nil)
	source := &fakeFileTreeChanges{fn: func(scope contracts.WorkspaceScope) contracts.GitFileChangesSnapshot {
		if !controller.Select(scope.Key(), "/w/a.go") {
			t.Error("provider callback 不能读取当前 tree")
		}
		_ = controller.Selected(scope.Key())
		return contracts.GitFileChangesSnapshot{Available: true, Revision: 9}
	}}
	controller.SetChangeSource(source)
	done := make(chan contracts.FileTreeView, 1)
	go func() { done <- controller.View(scope.Key()) }()
	select {
	case view := <-done:
		if view.GitRevision != 9 {
			t.Fatalf("provider snapshot = %+v", view)
		}
	case <-time.After(time.Second):
		t.Fatal("provider 被 FileTreeController mutex 反向锁阻塞")
	}
}

func TestFileTreeGitDropsSnapshotAfterSameIdentityPathChanges(t *testing.T) {
	scope := contracts.WorkspaceScope{WorkspacePath: "/w", WorkspaceIdentity: "stable"}
	controller, _ := openFileTreeGitFixture(t, scope, nil)
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	source := &fakeFileTreeChanges{fn: func(scope contracts.WorkspaceScope) contracts.GitFileChangesSnapshot {
		if scope.WorkspacePath == "/w" {
			once.Do(func() { close(started) })
			<-release
			return contracts.GitFileChangesSnapshot{Available: true, Revision: 1, Changes: []contracts.GitFileChange{fileTreeGitChange("/w/gone.go", "deleted")}}
		}
		return contracts.GitFileChangesSnapshot{Available: true, Revision: 2}
	}}
	controller.SetChangeSource(source)
	done := make(chan contracts.FileTreeView, 1)
	go func() { done <- controller.View(scope.Key()) }()
	<-started
	controller.SetOnlyChanged(scope.Key(), true)
	controller.Open(contracts.WorkspaceScope{WorkspacePath: "/other", WorkspaceIdentity: "stable"})
	close(release)
	view := <-done
	if view.GitRevision == 1 || view.RootPath != "/other" {
		t.Fatalf("同身份换路径后旧 Git 快照不能进入新 view: %+v", view)
	}
	view = controller.View(scope.Key())
	if !view.OnlyChanged || view.GitRevision != 2 {
		t.Fatalf("过滤按 identity 保留，Git 按新 scope 派生: %+v", view)
	}
}

func TestFileTreeGitDropsDetachedProviderSnapshot(t *testing.T) {
	scope := fileTreeTestScope()
	controller, _ := openFileTreeGitFixture(t, scope, nil)
	started, release := make(chan struct{}), make(chan struct{})
	controller.SetChangeSource(&fakeFileTreeChanges{fn: func(contracts.WorkspaceScope) contracts.GitFileChangesSnapshot {
		close(started)
		<-release
		return contracts.GitFileChangesSnapshot{Available: true, Revision: 99, Changes: []contracts.GitFileChange{fileTreeGitChange("/w/gone.go", "deleted")}}
	}})
	done := make(chan contracts.FileTreeView, 1)
	go func() { done <- controller.View(scope.Key()) }()
	<-started
	controller.SetChangeSource(nil)
	close(release)
	view := <-done
	if view.GitAvailable || view.GitRevision != 0 || len(view.Rows) != 2 {
		t.Fatalf("移除 provider 后迟到快照不能恢复旧 Git 事实: %+v", view)
	}
}

func TestFileTreeGitSearchDeletedMatchesFollowCurrentQuery(t *testing.T) {
	scope := fileTreeTestScope()
	source := &fakeFileTreeChanges{}
	source.set(scope.Key(), contracts.GitFileChangesSnapshot{Available: true, Changes: []contracts.GitFileChange{
		fileTreeGitChange("/w/old-gone.go", "deleted"), fileTreeGitChange("/w/new-gone.go", "deleted"),
		fileTreeGitChange("/w/new-modified.go", "modified"),
	}})
	controller, browser := openFileTreeGitFixture(t, scope, source)
	browser.mu.Lock()
	browser.searchFn = func(_, _, query string, _ int) ([]contracts.FileEntry, error) {
		return []contracts.FileEntry{
			{Name: query + "-modified.go", Path: "/w/" + query + "-modified.go", RelativePath: query + "-modified.go", Type: "file"},
			{Name: query + "-clean.go", Path: "/w/" + query + "-clean.go", RelativePath: query + "-clean.go", Type: "file"},
		}, nil
	}
	browser.mu.Unlock()
	controller.SetOnlyChanged(scope.Key(), true)
	controller.Search(scope.Key(), "old")
	waitFileTree(t, func() bool { return !controller.View(scope.Key()).Searching }, "old 搜索")
	if rows := controller.View(scope.Key()).SearchRows; len(rows) != 1 || rows[0].Path != "/w/old-gone.go" || !rows[0].Deleted {
		t.Fatalf("删除匹配 = %#v", rows)
	}
	controller.Search(scope.Key(), "new")
	waitFileTree(t, func() bool { return !controller.View(scope.Key()).Searching }, "new 搜索")
	view := controller.View(scope.Key())
	if len(view.Rows) != 0 || len(view.SearchRows) != 2 || !appGitTreeRow(t, view.SearchRows, "/w/new-gone.go").Deleted || appGitTreeRow(t, view.SearchRows, "/w/new-modified.go").GitStatus != "M" {
		t.Fatalf("树/搜索互斥且装饰依据当前查询: %+v", view)
	}
	controller.Search(scope.Key(), "")
	if view := controller.View(scope.Key()); len(view.SearchRows) != 0 || view.SearchQuery != "" {
		t.Fatalf("清空搜索不能保留派生删除行: %+v", view)
	}
}
