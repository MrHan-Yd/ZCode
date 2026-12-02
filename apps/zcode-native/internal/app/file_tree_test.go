package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakeFileBrowser struct {
	mu           sync.Mutex
	readDirFn    func(path string) ([]contracts.FileNode, error)
	readTextFn   func(path string, offset, length int) (contracts.FileTextSlice, error)
	readMediaFn  func(path string, maxBytes int) (contracts.FileMediaPreview, error)
	searchFn     func(root, identity, query string, limit int) ([]contracts.FileEntry, error)
	readDirCalls []string
	readTextCall []string
	searchCalls  []string
}

func (f *fakeFileBrowser) ReadDir(_ context.Context, path string, _ bool) ([]contracts.FileNode, error) {
	f.mu.Lock()
	f.readDirCalls = append(f.readDirCalls, path)
	fn := f.readDirFn
	f.mu.Unlock()
	if fn == nil {
		return nil, nil
	}
	return fn(path)
}

func (f *fakeFileBrowser) StatFile(_ context.Context, path string) (contracts.FileStat, error) {
	return contracts.FileStat{Path: path, Type: "file"}, nil
}

func (f *fakeFileBrowser) ReadTextFile(_ context.Context, path string, offset, length int) (contracts.FileTextSlice, error) {
	f.mu.Lock()
	f.readTextCall = append(f.readTextCall, path)
	fn := f.readTextFn
	f.mu.Unlock()
	if fn == nil {
		return contracts.FileTextSlice{Path: path}, nil
	}
	return fn(path, offset, length)
}

func (f *fakeFileBrowser) ReadMediaPreview(_ context.Context, path string, maxBytes int) (contracts.FileMediaPreview, error) {
	f.mu.Lock()
	fn := f.readMediaFn
	f.mu.Unlock()
	if fn == nil {
		return contracts.FileMediaPreview{}, fmt.Errorf("no such file: %s", path)
	}
	return fn(path, maxBytes)
}

func (f *fakeFileBrowser) SearchWorkspaceFiles(_ context.Context, root, identity, query string, limit int) ([]contracts.FileEntry, error) {
	f.mu.Lock()
	f.searchCalls = append(f.searchCalls, query)
	fn := f.searchFn
	f.mu.Unlock()
	if fn == nil {
		return nil, nil
	}
	return fn(root, identity, query, limit)
}

func (f *fakeFileBrowser) readDirCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.readDirCalls)
}

type fakeWatchStream struct {
	events chan ports.Event
	closed chan struct{}
	once   sync.Once
}

func newFakeWatchStream() *fakeWatchStream {
	return &fakeWatchStream{events: make(chan ports.Event, 4), closed: make(chan struct{})}
}

func (s *fakeWatchStream) Events() <-chan ports.Event { return s.events }
func (s *fakeWatchStream) Err() error                 { return nil }
func (s *fakeWatchStream) Close() error {
	s.once.Do(func() { close(s.closed) })
	return nil
}

type fakeTreeWatcher struct {
	mu         sync.Mutex
	streams    map[string]*fakeWatchStream
	watched    []string
	unwatched  []string
	subscribed chan string
}

func newFakeTreeWatcher() *fakeTreeWatcher {
	return &fakeTreeWatcher{
		streams:    map[string]*fakeWatchStream{},
		subscribed: make(chan string, 16),
	}
}

func (w *fakeTreeWatcher) Watch(_ context.Context, path string, _ bool) (string, error) {
	id := "watch:" + path
	w.mu.Lock()
	w.streams[id] = newFakeWatchStream()
	w.watched = append(w.watched, path)
	w.mu.Unlock()
	return id, nil
}

func (w *fakeTreeWatcher) Unwatch(_ context.Context, id string) error {
	w.mu.Lock()
	w.unwatched = append(w.unwatched, id)
	stream := w.streams[id]
	delete(w.streams, id)
	w.mu.Unlock()
	if stream != nil {
		_ = stream.Close()
	}
	return nil
}

func (w *fakeTreeWatcher) WatchEvents(_ context.Context, id string) (ports.EventStream, error) {
	w.mu.Lock()
	stream := w.streams[id]
	w.mu.Unlock()
	if stream == nil {
		return nil, errors.New("watcher 不存在")
	}
	select {
	case w.subscribed <- id:
	default:
	}
	return stream, nil
}

func (w *fakeTreeWatcher) emit(t *testing.T, path string) {
	t.Helper()
	id := "watch:" + path
	w.mu.Lock()
	stream := w.streams[id]
	w.mu.Unlock()
	if stream == nil {
		t.Fatalf("没有监听 %s", path)
	}
	select {
	case stream.events <- ports.Event{Channel: "file-watcher", Event: "onDynamicChange"}:
	case <-time.After(time.Second):
		t.Fatalf("写入 watcher 事件超时")
	}
}

func (w *fakeTreeWatcher) watchedCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.streams)
}

func waitFileTree(t *testing.T, condition func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待超时: %s", message)
}

func fileTreeTestScope() contracts.WorkspaceScope {
	return contracts.WorkspaceScope{WorkspacePath: "/w", WorkspacePurpose: contracts.WorkspacePurposeProject}
}

func TestFileTreeLazyLoadAndExpand(t *testing.T) {
	source := &fakeFileBrowser{readDirFn: func(path string) ([]contracts.FileNode, error) {
		switch path {
		case "/w":
			return []contracts.FileNode{
				{Name: "src", Path: "/w/src", Type: "directory"},
				{Name: "a.txt", Path: "/w/a.txt", Type: "file"},
			}, nil
		case "/w/src":
			return []contracts.FileNode{{Name: "b.go", Path: "/w/src/b.go", Type: "file"}}, nil
		default:
			return nil, nil
		}
	}}
	controller := NewFileTreeController(source, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	key := scope.Key()
	if !controller.Open(scope) {
		t.Fatal("Open 失败")
	}
	waitFileTree(t, func() bool { return len(controller.View(key).Rows) == 2 }, "根目录加载")
	if source.readDirCount() != 1 {
		t.Fatalf("不应预读未展开目录: %v", source.readDirCalls)
	}
	controller.Expand(key, "/w/src")
	waitFileTree(t, func() bool { return len(controller.View(key).Rows) == 3 }, "展开目录")
	if source.readDirCount() != 2 {
		t.Fatalf("展开后读取次数 = %d", source.readDirCount())
	}
	rows := controller.View(key).Rows
	if rows[1].Name != "b.go" || rows[1].Depth != 2 {
		t.Fatalf("展开行 = %+v", rows[1])
	}
}

func TestFileTreeAutoLoadsSingleDirectoryChain(t *testing.T) {
	source := &fakeFileBrowser{readDirFn: func(path string) ([]contracts.FileNode, error) {
		switch path {
		case "/w":
			return []contracts.FileNode{{Name: "only", Path: "/w/only", Type: "directory"}}, nil
		case "/w/only":
			return []contracts.FileNode{{Name: "inner", Path: "/w/only/inner", Type: "directory"}}, nil
		case "/w/only/inner":
			return []contracts.FileNode{{Name: "x.txt", Path: "/w/only/inner/x.txt", Type: "file"}}, nil
		}
		return nil, nil
	}}
	controller := NewFileTreeController(source, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	key := scope.Key()
	controller.Open(scope)
	waitFileTree(t, func() bool {
		rows := controller.View(key).Rows
		return len(rows) == 1 && rows[0].Name == "only/inner"
	}, "单级目录链自动合并")
	if len(controller.View(key).Rows[0].CompactedPaths) != 2 {
		t.Fatalf("合并路径 = %#v", controller.View(key).Rows[0].CompactedPaths)
	}
}

func TestFileTreeDropsStaleDirectorySnapshot(t *testing.T) {
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var mu sync.Mutex
	calls := 0
	source := &fakeFileBrowser{readDirFn: func(path string) ([]contracts.FileNode, error) {
		mu.Lock()
		calls++
		call := calls
		mu.Unlock()
		if call == 1 {
			close(firstStarted)
			<-releaseFirst
			return []contracts.FileNode{{Name: "old", Path: "/w/old", Type: "file"}}, nil
		}
		return []contracts.FileNode{{Name: "fresh", Path: "/w/fresh", Type: "file"}}, nil
	}}
	controller := NewFileTreeController(source, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	key := scope.Key()
	controller.Open(scope)
	<-firstStarted
	controller.Refresh(key)
	waitFileTree(t, func() bool {
		rows := controller.View(key).Rows
		return len(rows) == 1 && rows[0].Name == "fresh"
	}, "刷新后的新快照")
	close(releaseFirst)
	time.Sleep(50 * time.Millisecond)
	rows := controller.View(key).Rows
	if len(rows) != 1 || rows[0].Name != "fresh" {
		t.Fatalf("迟到旧快照不得覆盖新结果: %#v", rows)
	}
}

func TestFileTreeSearchKeepsLatestQuery(t *testing.T) {
	releaseFirst := make(chan struct{})
	firstStarted := make(chan struct{})
	source := &fakeFileBrowser{searchFn: func(_, _, query string, _ int) ([]contracts.FileEntry, error) {
		if query == "old" {
			close(firstStarted)
			<-releaseFirst
			return []contracts.FileEntry{{Name: "old", Path: "/w/old", RelativePath: "old", Type: "file"}}, nil
		}
		return []contracts.FileEntry{{Name: "new", Path: "/w/new", RelativePath: "new", Type: "file"}}, nil
	}}
	controller := NewFileTreeController(source, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	key := scope.Key()
	controller.Open(scope)
	controller.Search(key, "old")
	<-firstStarted
	controller.Search(key, "new")
	waitFileTree(t, func() bool {
		view := controller.View(key)
		return len(view.SearchRows) == 1 && view.SearchRows[0].Name == "new"
	}, "最新查询结果")
	close(releaseFirst)
	time.Sleep(50 * time.Millisecond)
	view := controller.View(key)
	if len(view.SearchRows) != 1 || view.SearchRows[0].Name != "new" {
		t.Fatalf("迟到查询不得覆盖最新结果: %#v", view.SearchRows)
	}
	if view.Searching {
		t.Fatal("最新查询完成后不应仍在搜索")
	}
}
