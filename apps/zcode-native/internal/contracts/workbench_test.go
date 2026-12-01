package contracts

import "testing"

func TestTaskListQueryValidate(t *testing.T) {
	valid := TaskListQuery{
		Kind:   TaskListTimeline,
		SortBy: TaskListSortUpdated,
		Scopes: []WorkspaceScope{{WorkspacePath: "/w", WorkspaceIdentity: "id-1"}},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法查询应通过: %v", err)
	}
	if keys := valid.CoveredKeys(); len(keys) != 1 || keys[0] != "id-1" {
		t.Fatalf("覆盖 key 应使用 identity: %v", keys)
	}

	cases := []TaskListQuery{
		{Kind: "bogus", SortBy: TaskListSortUpdated, Scopes: valid.Scopes},
		{Kind: TaskListTimeline, SortBy: "bogus", Scopes: valid.Scopes},
		{Kind: TaskListTimeline, SortBy: TaskListSortUpdated},
		{Kind: TaskListTimeline, SortBy: TaskListSortUpdated, Scopes: []WorkspaceScope{{WorkspaceIdentity: "id"}}},
		{Kind: TaskListTimeline, SortBy: TaskListSortUpdated, Scopes: valid.Scopes, Limit: -1},
	}
	for _, query := range cases {
		if err := query.Validate(); err == nil {
			t.Fatalf("查询应校验失败: %+v", query)
		}
	}
}

func TestWorkspaceScopeKeyIsolation(t *testing.T) {
	left := WorkspaceScope{WorkspacePath: "/same", WorkspaceIdentity: "id-a"}
	right := WorkspaceScope{WorkspacePath: "/same", WorkspaceIdentity: "id-b"}
	if left.Key() == right.Key() {
		t.Fatal("同路径不同 identity 不得共用 key")
	}
	fallback := WorkspaceScope{WorkspacePath: "  /same  "}
	if fallback.Key() != "/same" {
		t.Fatalf("identity 为空应回退 trim 后的 path: %q", fallback.Key())
	}
}

func TestTaskAddressValidate(t *testing.T) {
	if err := (TaskAddress{TaskID: "t", WorkspacePath: "/w", WorkspaceIdentity: "id"}).Validate(); err != nil {
		t.Fatalf("合法地址应通过: %v", err)
	}
	if err := (TaskAddress{TaskID: "t", WorkspacePath: "/w", RemoteSessionID: "s"}).Validate(); err == nil {
		t.Fatal("远程地址缺 identity 应失败")
	}
	if err := (TaskAddress{WorkspacePath: "/w"}).Validate(); err == nil {
		t.Fatal("缺 taskId 应失败")
	}
}

func TestTaskMutationValidate(t *testing.T) {
	for _, kind := range []TaskMutationKind{
		TaskMutationPin, TaskMutationUnread, TaskMutationArchive, TaskMutationUnarchive, TaskMutationDelete,
	} {
		if err := (TaskMutation{Kind: kind}).Validate(); err != nil {
			t.Fatalf("%s 应合法: %v", kind, err)
		}
	}
	if err := (TaskMutation{Kind: TaskMutationRename, Title: "  "}).Validate(); err == nil {
		t.Fatal("空重命名应失败")
	}
	if err := (TaskMutation{Kind: "bogus"}).Validate(); err == nil {
		t.Fatal("未知 mutation 应失败")
	}
}

func TestTaskListItemSnippet(t *testing.T) {
	item := TaskListItem{SearchSnippets: []string{"first", "second"}}
	if item.DisplaySnippet() != "first" {
		t.Fatalf("优先使用 snippets[0]: %q", item.DisplaySnippet())
	}
	item = TaskListItem{SearchSnippet: "single"}
	if item.DisplaySnippet() != "single" {
		t.Fatalf("回退单条 snippet: %q", item.DisplaySnippet())
	}
}

func TestWorkspaceSettingsWithRecentProject(t *testing.T) {
	settings := WorkspaceSettings{RecentProjects: []string{"/a", "/b"}}
	settings = settings.WithRecentProject(" /b ")
	if settings.RecentProjects[0] != "/b" || len(settings.RecentProjects) != 2 {
		t.Fatalf("应前插并去重: %v", settings.RecentProjects)
	}
	for index := 0; index < 12; index++ {
		settings = settings.WithRecentProject("/p" + string(rune('a'+index)))
	}
	if len(settings.RecentProjects) != 10 {
		t.Fatalf("最近项目应截断到 10 条: %d", len(settings.RecentProjects))
	}
}
