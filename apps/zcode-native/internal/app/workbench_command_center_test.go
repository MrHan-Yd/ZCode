package app

import (
	"sync/atomic"
	"testing"

	"zcode-native/internal/contracts"
)

func TestCommandCenterScopePrefixAndCommands(t *testing.T) {
	source := &fakeWorkbenchSource{}
	workspaces := NewWorkspaceController(source, nil, nil)
	defer workspaces.Close()
	center := NewCommandCenterController(source, nil, workspaces, nil, DefaultCommands(), nil)
	defer center.Close()

	view := center.View(">open")
	if view.ActiveScope != contracts.SearchScopeCommands {
		t.Fatalf("显式前缀应切到命令范围: %q", view.ActiveScope)
	}
	if len(view.Commands) == 0 || view.Commands[0].ID != "open-workspace" {
		t.Fatalf("命令过滤错误: %+v", view.Commands)
	}
	if len(view.TaskItems) != 0 || len(view.Files) != 0 {
		t.Fatal("命令范围不应查会话或文件")
	}

	center.SetScope(contracts.SearchScopeFiles)
	view = center.View("main")
	if view.ActiveScope != contracts.SearchScopeFiles || len(view.Commands) != 0 {
		t.Fatalf("手工分区应生效且不显示命令: %+v", view)
	}

	view = center.View(">open")
	if view.ActiveScope != contracts.SearchScopeCommands {
		t.Fatal("显式前缀应覆盖手工分区")
	}
}

func TestCommandCenterSearchesConversationsAcrossWorkspaces(t *testing.T) {
	source := &fakeWorkbenchSource{}
	source.setListFn(func(contracts.TaskListQuery) (contracts.TaskListResult, error) {
		return listResult(
			taskItem("a", "/w1", "id-1"),
			taskItem("b", "/w2", "id-2"),
		), nil
	})
	workspaces := NewWorkspaceController(source, nil, nil)
	defer workspaces.Close()
	_ = workspaces.AddScope(projectScope("/w1", "id-1"))
	_ = workspaces.AddScope(projectScope("/w2", "id-2"))
	tasks := NewTaskListController(source, nil)
	defer tasks.Close()
	center := NewCommandCenterController(source, tasks, workspaces, nil, DefaultCommands(), nil)
	defer center.Close()

	view := center.View("#修复")
	if view.ActiveScope != contracts.SearchScopeConversations || len(view.Commands) != 0 {
		t.Fatalf("会话范围错误: %+v", view)
	}
	waitFor(t, "跨 workspace 会话结果", func() bool {
		return len(center.View("#修复").TaskItems) == 2
	})
}

func TestCommandCenterFilesFollowActiveWorkspace(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls int32
	source := &fakeWorkbenchSource{}
	source.setFilesFn(func(_, _, _ string) ([]contracts.FileEntry, error) {
		if atomic.AddInt32(&calls, 1) == 1 {
			close(started)
			<-release
			return []contracts.FileEntry{{Name: "a", Path: "/a", RelativePath: "a", Type: "file"}}, nil
		}
		return []contracts.FileEntry{{Name: "b", Path: "/b", RelativePath: "b", Type: "file"}}, nil
	})
	workspaces := NewWorkspaceController(source, nil, nil)
	defer workspaces.Close()
	_ = workspaces.AddScope(projectScope("/w1", "id-1"))
	_ = workspaces.AddScope(projectScope("/w2", "id-2"))
	center := NewCommandCenterController(source, nil, workspaces, nil, DefaultCommands(), nil)
	defer center.Close()

	center.View("@a")
	<-started
	if !workspaces.SetActive("id-2") {
		t.Fatal("切换 workspace 失败")
	}
	center.View("@a")
	close(release)
	waitFor(t, "切换后重查且不串线", func() bool {
		files := center.View("@a").Files
		return len(files) == 1 && files[0].Name == "b"
	})
}

func TestCommandCenterHistoryPersists(t *testing.T) {
	store := newFakeHistoryStore()
	workspaces := NewWorkspaceController(nil, nil, nil)
	center := NewCommandCenterController(nil, nil, workspaces, store, DefaultCommands(), nil)
	defer center.Close()

	center.RememberSearch(" 修复 ")
	waitFor(t, "历史落盘", func() bool { return len(store.snapshot("default")) == 1 })
	entries := center.History()
	if len(entries) != 1 || entries[0].Query != "修复" || entries[0].Scope != contracts.SearchScopeAll {
		t.Fatalf("历史条目错误: %+v", entries)
	}

	center.ClearHistory()
	waitFor(t, "清空落盘", func() bool { return len(store.snapshot("default")) == 0 })

	store2 := newFakeHistoryStore()
	_ = store2.Save("default", entries)
	reloaded := NewCommandCenterController(nil, nil, workspaces, store2, DefaultCommands(), nil)
	defer reloaded.Close()
	reloaded.View("")
	waitFor(t, "历史加载", func() bool { return len(reloaded.History()) == 1 })
	if reloaded.History()[0].Query != "修复" {
		t.Fatalf("重新加载内容错误: %+v", reloaded.History())
	}
}
