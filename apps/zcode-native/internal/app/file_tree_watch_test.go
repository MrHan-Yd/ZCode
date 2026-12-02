package app

import (
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

func TestFileTreeWatcherInvalidatesDirectory(t *testing.T) {
	source := &fakeFileBrowser{readDirFn: func(string) ([]contracts.FileNode, error) {
		return []contracts.FileNode{{Name: "a.txt", Path: "/w/a.txt", Type: "file"}}, nil
	}}
	watcher := newFakeTreeWatcher()
	controller := NewFileTreeController(source, watcher, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	key := scope.Key()
	controller.Open(scope)
	select {
	case <-watcher.subscribed:
	case <-time.After(2 * time.Second):
		t.Fatal("根目录 watcher 未订阅")
	}
	watcher.emit(t, "/w")
	waitFileTree(t, func() bool { return source.readDirCount() >= 2 }, "watcher 触发重读")
	_ = key
}

func TestFileTreeRevealExpandsAncestors(t *testing.T) {
	source := &fakeFileBrowser{readDirFn: func(path string) ([]contracts.FileNode, error) {
		switch path {
		case "/w":
			return []contracts.FileNode{{Name: "a", Path: "/w/a", Type: "directory"}}, nil
		case "/w/a":
			return []contracts.FileNode{{Name: "b", Path: "/w/a/b", Type: "directory"}}, nil
		case "/w/a/b":
			return []contracts.FileNode{{Name: "c.txt", Path: "/w/a/b/c.txt", Type: "file"}}, nil
		}
		return nil, nil
	}}
	controller := NewFileTreeController(source, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	key := scope.Key()
	controller.Open(scope)
	controller.Reveal(key, "/w/a/b/c.txt", false)
	waitFileTree(t, func() bool {
		for _, row := range controller.View(key).Rows {
			if row.Name == "c.txt" {
				return true
			}
		}
		return false
	}, "reveal 后出现目标文件")
	if controller.Selected(key) != "/w/a/b/c.txt" {
		t.Fatalf("selected = %q", controller.Selected(key))
	}
}

func TestFileTreeCollapseStopsWatcher(t *testing.T) {
	source := &fakeFileBrowser{readDirFn: func(path string) ([]contracts.FileNode, error) {
		if path == "/w" {
			return []contracts.FileNode{{Name: "src", Path: "/w/src", Type: "directory"}}, nil
		}
		return []contracts.FileNode{{Name: "b.go", Path: "/w/src/b.go", Type: "file"}}, nil
	}}
	watcher := newFakeTreeWatcher()
	controller := NewFileTreeController(source, watcher, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	key := scope.Key()
	controller.Open(scope)
	waitFileTree(t, func() bool { return watcher.watchedCount() == 1 }, "打开后监听根目录")
	controller.Expand(key, "/w/src")
	waitFileTree(t, func() bool { return watcher.watchedCount() == 2 }, "展开后监听子目录")
	controller.Collapse(key, "/w/src")
	waitFileTree(t, func() bool { return watcher.watchedCount() == 1 }, "折叠后停止子目录监听")
}

func TestFileTreeNormalizesWindowsPaths(t *testing.T) {
	source := &fakeFileBrowser{readDirFn: func(path string) ([]contracts.FileNode, error) {
		switch path {
		case "C:/w":
			return []contracts.FileNode{
				{Name: "src", Path: `C:\w\src`, Type: "directory"},
				{Name: "a.txt", Path: `C:\w\a.txt`, Type: "file"},
			}, nil
		case "C:/w/src":
			return []contracts.FileNode{{Name: "b.go", Path: `C:\w\src\b.go`, Type: "file"}}, nil
		}
		return nil, nil
	}}
	controller := NewFileTreeController(source, nil, nil)
	defer controller.Close()
	scope := contracts.WorkspaceScope{WorkspacePath: `C:\w`}
	key := scope.Key()
	controller.Open(scope)
	waitFileTree(t, func() bool { return len(controller.View(key).Rows) == 2 }, "Windows 根目录加载")
	// 外部传入的反斜杠路径应与内部归一化路径一致。
	controller.Expand(key, `C:\w\src`)
	waitFileTree(t, func() bool { return len(controller.View(key).Rows) == 3 }, "Windows 展开")
	rows := controller.View(key).Rows
	if rows[0].Path != "C:/w/src" || rows[1].Path != "C:/w/src/b.go" {
		t.Fatalf("路径键未归一化: %#v", rows)
	}
	controller.Reveal(key, `C:\w\src\b.go`, false)
	if controller.Selected(key) != "C:/w/src/b.go" {
		t.Fatalf("selected = %q", controller.Selected(key))
	}
}

func TestFileTreeCloseWorkspaceDropsLateResults(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	source := &fakeFileBrowser{readDirFn: func(string) ([]contracts.FileNode, error) {
		close(started)
		<-release
		return []contracts.FileNode{{Name: "late", Path: "/w/late", Type: "file"}}, nil
	}}
	controller := NewFileTreeController(source, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	key := scope.Key()
	controller.Open(scope)
	<-started
	controller.CloseWorkspace(key)
	close(release)
	time.Sleep(50 * time.Millisecond)
	if rows := controller.View(key).Rows; len(rows) != 0 {
		t.Fatalf("关闭 workspace 后不应保留结果: %#v", rows)
	}
}
