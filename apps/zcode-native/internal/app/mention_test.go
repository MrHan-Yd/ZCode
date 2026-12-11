package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

type fakeMentionCatalog struct {
	mu    sync.Mutex
	items map[contracts.MentionCategory][]contracts.MentionCandidate
	errs  map[contracts.MentionCategory]error
	calls int
}

func (c *fakeMentionCatalog) ListMentionCandidates(
	_ context.Context,
	_ contracts.DraftScope,
	category contracts.MentionCategory,
	_ string,
	_ int,
) ([]contracts.MentionCandidate, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	return c.items[category], false, c.errs[category]
}

func mentionTestScope(path, identity string) contracts.DraftScope {
	return contracts.NewDraftScope(contracts.PaneWorkspaceScope{
		WorkspacePath: path, WorkspaceIdentity: identity,
	}, "")
}

func waitMentionView(t *testing.T, controller *MentionController, query MentionQuery, check func(MentionView) bool) MentionView {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var view MentionView
	for time.Now().Before(deadline) {
		view = controller.Snapshot(query)
		if check(view) {
			return view
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待候选超时: %+v", view)
	return view
}

func TestMentionControllerRoutesFileAndSessionGroups(t *testing.T) {
	source := &fakeWorkbenchSource{filesFn: func(root, identity, query string) ([]contracts.FileEntry, error) {
		if root != "/tmp/demo" || identity != "remote-1" || query != "" {
			t.Fatalf("文件搜索参数不一致: %s %s %s", root, identity, query)
		}
		return []contracts.FileEntry{{Name: "a.ts", Path: "/tmp/demo/a.ts", RelativePath: "a.ts", Type: "file"}}, nil
	}}
	catalog := &fakeMentionCatalog{
		items: map[contracts.MentionCategory][]contracts.MentionCandidate{
			contracts.MentionCategorySessions: {contracts.CandidateFromTask(contracts.TaskListItem{
				TaskMeta: contracts.TaskMeta{TaskID: "sess_1", Title: "修复登录", WorkspacePath: "/tmp/demo"},
			})},
		},
	}
	controller := NewMentionController(source, catalog, nil)
	defer controller.Close()
	scope := mentionTestScope("/tmp/demo", "remote-1")

	fileQuery := MentionQuery{Scope: scope, Trigger: contracts.MentionTriggerFile, Query: ""}
	controller.QueryAsync(fileQuery)
	view := waitMentionView(t, controller, fileQuery, func(view MentionView) bool { return view.HasResult })
	if len(view.Flat) != 1 || view.Flat[0].Category != contracts.MentionCategoryFiles ||
		view.Flat[0].InsertionText() != "@a.ts" {
		t.Fatalf("@ 应返回文件候选: %+v", view.Flat)
	}
	if len(view.Groups) != 3 || view.Groups[1].Category != contracts.MentionCategoryFiles {
		t.Fatalf("分组顺序不一致: %+v", view.Groups)
	}

	sessionQuery := MentionQuery{Scope: scope, Trigger: contracts.MentionTriggerSession, Query: "修"}
	controller.QueryAsync(sessionQuery)
	view = waitMentionView(t, controller, sessionQuery, func(view MentionView) bool { return view.HasResult })
	if len(view.Flat) != 1 || view.Flat[0].InsertionText() != "#sess_1" {
		t.Fatalf("# 应返回会话候选: %+v", view.Flat)
	}
}

func TestMentionControllerKeepsPreviousOnFailure(t *testing.T) {
	call := 0
	source := &fakeWorkbenchSource{filesFn: func(root, identity, query string) ([]contracts.FileEntry, error) {
		call++
		if call >= 2 {
			return nil, errors.New("offline")
		}
		return []contracts.FileEntry{{Name: "a.ts", Path: "/w/a.ts", RelativePath: "a.ts", Type: "file"}}, nil
	}}
	controller := NewMentionController(source, nil, nil)
	defer controller.Close()
	scope := mentionTestScope("/tmp/demo", "")
	query := MentionQuery{Scope: scope, Trigger: contracts.MentionTriggerFile, Query: ""}

	controller.QueryAsync(query)
	view := waitMentionView(t, controller, query, func(view MentionView) bool { return view.HasResult })
	if len(view.Flat) != 1 {
		t.Fatalf("首次查询应返回候选: %+v", view.Flat)
	}
	controller.Invalidate(scope.WorkspaceKey())
	controller.QueryAsync(query)
	view = waitMentionView(t, controller, query, func(view MentionView) bool { return view.Err != nil })
	if len(view.Flat) != 1 || view.Flat[0].Label != "a.ts" {
		t.Fatalf("失败应保留上次成功候选: %+v", view.Flat)
	}
}

func TestMentionControllerDropsStaleSerial(t *testing.T) {
	controller := NewMentionController(nil, nil, nil)
	defer controller.Close()
	scope := mentionTestScope("/tmp/demo", "")
	query := MentionQuery{Scope: scope, Trigger: contracts.MentionTriggerFile, Query: ""}
	key := query.Key()
	controller.mu.Lock()
	controller.entries[key] = &mentionQueryState{query: query, serial: 2, inflight: true}
	controller.mu.Unlock()

	controller.fetch(key, query, 1, 0)
	controller.mu.Lock()
	state := controller.entries[key]
	applied := state.hasResult || !state.inflight
	controller.mu.Unlock()
	if applied {
		t.Fatal("迟到 serial 不应写回状态")
	}
}

func TestMentionControllerRemoteFilesRejectWithoutHostCall(t *testing.T) {
	source := &fakeWorkbenchSource{filesFn: func(string, string, string) ([]contracts.FileEntry, error) {
		t.Fatal("远端 workspace 不应调用本地文件搜索")
		return nil, nil
	}}
	controller := NewMentionController(source, nil, nil)
	defer controller.Close()
	scope := contracts.NewDraftScope(contracts.PaneWorkspaceScope{
		WorkspacePath: "/tmp/demo", WorkspaceIdentity: "remote-1", RemoteSessionID: "r1",
	}, "")
	query := MentionQuery{Scope: scope, Trigger: contracts.MentionTriggerFile, Query: ""}
	controller.QueryAsync(query)
	view := waitMentionView(t, controller, query, func(view MentionView) bool { return view.Err != nil })
	if len(view.Groups) != 3 || view.Groups[1].Error == "" {
		t.Fatalf("远端文件分组应显示延期错误: %+v", view.Groups)
	}
}

func TestMentionControllerIsolatesSamePathDifferentIdentity(t *testing.T) {
	source := &fakeWorkbenchSource{filesFn: func(root, identity, query string) ([]contracts.FileEntry, error) {
		name := identity
		if name == "" {
			name = "local"
		}
		return []contracts.FileEntry{{
			Name: name + ".ts", Path: root + "/" + name + ".ts",
			RelativePath: name + ".ts", Type: "file",
		}}, nil
	}}
	controller := NewMentionController(source, nil, nil)
	defer controller.Close()
	local := mentionTestScope("/tmp/demo", "")
	remote := mentionTestScope("/tmp/demo", "remote-1")
	localQuery := MentionQuery{Scope: local, Trigger: contracts.MentionTriggerFile, Query: ""}
	remoteQuery := MentionQuery{Scope: remote, Trigger: contracts.MentionTriggerFile, Query: ""}
	controller.QueryAsync(localQuery)
	controller.QueryAsync(remoteQuery)
	localView := waitMentionView(t, controller, localQuery, func(view MentionView) bool { return view.HasResult })
	remoteView := waitMentionView(t, controller, remoteQuery, func(view MentionView) bool { return view.HasResult })
	if len(localView.Flat) != 1 || localView.Flat[0].Label != "local.ts" {
		t.Fatalf("本地候选串线: %+v", localView.Flat)
	}
	if len(remoteView.Flat) != 1 || remoteView.Flat[0].Label != "remote-1.ts" {
		t.Fatalf("远程候选串线: %+v", remoteView.Flat)
	}
	if localQuery.Key() == remoteQuery.Key() {
		t.Fatal("同路径不同 identity 的查询 key 不应相同")
	}
}

func TestWorkbenchMentionCatalogCommandsAndSessions(t *testing.T) {
	source := &fakeWorkbenchSource{listFn: func(contracts.TaskListQuery) (contracts.TaskListResult, error) {
		return contracts.TaskListResult{Items: []contracts.TaskListItem{{
			TaskMeta: contracts.TaskMeta{TaskID: "sess_2", Title: "任务", WorkspacePath: "/tmp/demo"},
		}}}, nil
	}}
	tasks := NewTaskListController(source, nil)
	defer tasks.Close()
	workspaces := NewWorkspaceController(nil, nil, nil)
	if err := workspaces.AddScope(contracts.WorkspaceScope{
		WorkspacePath: "/tmp/demo", WorkspacePurpose: contracts.WorkspacePurposeProject,
	}); err != nil {
		t.Fatalf("登记 workspace 失败: %v", err)
	}
	catalog := NewWorkbenchMentionCatalog(tasks, workspaces, DefaultCommands())
	commands, loading, err := catalog.ListMentionCandidates(context.Background(),
		mentionTestScope("/tmp/demo", ""), contracts.MentionCategoryCommands, "", 50)
	if err != nil || loading || len(commands) != len(DefaultCommands()) {
		t.Fatalf("命令目录不一致: %v %v %d", err, loading, len(commands))
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		sessions, loading, err := catalog.ListMentionCandidates(context.Background(),
			mentionTestScope("/tmp/demo", ""), contracts.MentionCategorySessions, "", 50)
		if err == nil && !loading && len(sessions) == 1 && sessions[0].InsertionText() == "#sess_2" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("会话候选不一致: %v %v %+v", err, loading, sessions)
		}
		time.Sleep(5 * time.Millisecond)
	}

	unsupported, loading, err := catalog.ListMentionCandidates(context.Background(),
		mentionTestScope("/tmp/demo", ""), contracts.MentionCategorySkills, "", 50)
	if err != nil || loading || len(unsupported) != 0 {
		t.Fatalf("未接入目录应返回空候选: %v %v %+v", err, loading, unsupported)
	}
}

func TestMentionControllerInvalidateAllRefetches(t *testing.T) {
	catalog := &fakeMentionCatalog{items: map[contracts.MentionCategory][]contracts.MentionCandidate{
		contracts.MentionCategorySessions: {contracts.CandidateFromTask(contracts.TaskListItem{
			TaskMeta: contracts.TaskMeta{TaskID: "sess_1", Title: "修复登录", WorkspacePath: "/tmp/demo"},
		})},
	}}
	controller := NewMentionController(nil, catalog, nil)
	defer controller.Close()
	query := MentionQuery{Scope: mentionTestScope("/tmp/demo", ""), Trigger: contracts.MentionTriggerSession}
	controller.QueryAsync(query)
	waitMentionView(t, controller, query, func(view MentionView) bool { return view.HasResult })

	catalog.mu.Lock()
	before := catalog.calls
	catalog.mu.Unlock()
	controller.InvalidateAll()
	controller.QueryAsync(query)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		catalog.mu.Lock()
		calls := catalog.calls
		catalog.mu.Unlock()
		if calls > before {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("InvalidateAll 后应重新查询: before=%d", before)
}

func TestMentionControllerInvalidateAllWithoutEntries(t *testing.T) {
	var nilController *MentionController
	nilController.InvalidateAll()
	controller := NewMentionController(nil, nil, nil)
	defer controller.Close()
	controller.InvalidateAll()
	// 关闭后调用也必须安全。
	controller.Close()
	controller.InvalidateAll()
}
