package contracts

import "testing"

func TestSidePaneVisibilityByOwner(t *testing.T) {
	scope := SidePaneVisibilityScope{WorkspaceKey: "ws", OwnerTaskID: "task-1"}
	cases := []struct {
		name string
		tab  SidePaneTab
		want bool
	}{
		{"git 全局", SidePaneTab{ID: "git", Type: SidePaneGit, WorkspaceKey: "ws"}, true},
		{"其他 workspace", SidePaneTab{ID: "git", Type: SidePaneGit, WorkspaceKey: "other"}, false},
		{"owner 标签", SidePaneTab{ID: "t", Type: SidePaneTerminal, OwnerTaskID: "task-1", WorkspaceKey: "ws"}, true},
		{"其他 owner", SidePaneTab{ID: "t", Type: SidePaneTerminal, OwnerTaskID: "task-2", WorkspaceKey: "ws"}, false},
		{"草稿标签仅草稿可见", SidePaneTab{ID: "t", Type: SidePaneTerminal, WorkspaceKey: "ws"}, false},
		{"browser-use 按 session", SidePaneTab{ID: "b", Type: SidePaneBrowserUse, SessionID: "task-1", WorkspaceKey: "ws"}, true},
		{"browser-use 其他 session", SidePaneTab{ID: "b", Type: SidePaneBrowserUse, SessionID: "task-2", WorkspaceKey: "ws"}, false},
		{"subagent 按 root", SidePaneTab{ID: "s", Type: SidePaneSubagentSession, RootSessionID: "task-1", WorkspaceKey: "ws"}, true},
		{"plan 按 parent", SidePaneTab{ID: "p", Type: SidePanePlanDetail, ParentSessionID: "task-1", WorkspaceKey: "ws"}, true},
		{"plan 其他 parent", SidePaneTab{ID: "p", Type: SidePanePlanDetail, ParentSessionID: "task-2", WorkspaceKey: "ws"}, false},
	}
	for _, testCase := range cases {
		if got := IsSidePaneTabVisible(testCase.tab, scope); got != testCase.want {
			t.Fatalf("%s: got %v want %v", testCase.name, got, testCase.want)
		}
	}
	if got := SidePaneOwnerKey(""); got != SidePaneDraftOwnerKey {
		t.Fatalf("空 owner 应归入草稿: %q", got)
	}
	if !IsSidePaneTabVisible(SidePaneTab{ID: "t", Type: SidePaneTerminal, WorkspaceKey: "ws"}, SidePaneVisibilityScope{WorkspaceKey: "ws"}) {
		t.Fatal("草稿 scope 应看到草稿标签")
	}
	if len(VisibleSidePaneTabs([]SidePaneTab{
		{ID: "git", Type: SidePaneGit, WorkspaceKey: "ws"},
		{ID: "t", Type: SidePaneTerminal, OwnerTaskID: "task-1", WorkspaceKey: "ws"},
		{ID: "x", Type: SidePaneTerminal, OwnerTaskID: "task-2", WorkspaceKey: "ws"},
	}, scope)) != 2 {
		t.Fatal("可见标签过滤不正确")
	}
}

func TestSidePaneNormalize(t *testing.T) {
	state := &SidePaneState{Tabs: []SidePaneTab{
		{ID: "tree", Type: SidePaneTreemapping, WorkspaceKey: "ws"},
		{ID: "a", Type: SidePaneSelectionSideChat, WorkspaceKey: "ws", ParentSessionID: "p"},
		{ID: "b", Type: SidePaneSelectionSideChat, WorkspaceKey: "ws", ParentSessionID: "p", Ordinal: 1},
	}, ActiveTabID: "missing"}
	normalized := NormalizeSidePaneState(state)
	if normalized == nil || len(normalized.Tabs) != 2 {
		t.Fatalf("treemapping 应被过滤: %+v", normalized)
	}
	if normalized.ActiveTabID != "b" {
		t.Fatalf("active 失效应回最后一个: %q", normalized.ActiveTabID)
	}
	if normalized.Tabs[0].Ordinal != 2 {
		t.Fatalf("缺失 ordinal 应回填空闲编号: %d", normalized.Tabs[0].Ordinal)
	}
	if NormalizeSidePaneState(&SidePaneState{Tabs: []SidePaneTab{{ID: "tree", Type: SidePaneTreemapping}}}) != nil {
		t.Fatal("只剩隐藏标签时应回 nil")
	}
	if NormalizeSidePaneState(nil) != nil {
		t.Fatal("nil 应保持 nil")
	}
}

func TestSidePaneCloseAndReorder(t *testing.T) {
	state := &SidePaneState{
		Tabs: []SidePaneTab{
			{ID: "a", Type: SidePaneTerminal},
			{ID: "b", Type: SidePaneTerminal},
			{ID: "c", Type: SidePaneTerminal},
		},
		ActiveTabID: "b",
	}
	next := CloseSidePaneTab(state, "b")
	if next.ActiveTabID != "c" {
		t.Fatalf("关闭 active 应回退到同下标: %q", next.ActiveTabID)
	}
	next = CloseSidePaneTab(next, "c")
	if next.ActiveTabID != "a" {
		t.Fatalf("末尾关闭应回退到最近下标: %q", next.ActiveTabID)
	}
	if last := CloseSidePaneTab(next, "a"); last != nil {
		t.Fatal("关闭最后一个标签应返回 nil")
	}
	reordered := ReorderSidePaneTab(state, "c", "a")
	if reordered.Tabs[0].ID != "c" || reordered.ActiveTabID != "b" {
		t.Fatalf("重排失败: %+v", reordered)
	}
	if SetActiveSidePaneTab(state, "missing") != state {
		t.Fatal("未知标签不应改变 active")
	}
}

func TestSidePaneCloseOthersAndAllRespectScope(t *testing.T) {
	scope := SidePaneVisibilityScope{WorkspaceKey: "ws", OwnerTaskID: "task-1"}
	state := &SidePaneState{Tabs: []SidePaneTab{
		{ID: "git", Type: SidePaneGit, WorkspaceKey: "ws"},
		{ID: "mine", Type: SidePaneTerminal, OwnerTaskID: "task-1", WorkspaceKey: "ws"},
		{ID: "other", Type: SidePaneTerminal, OwnerTaskID: "task-2", WorkspaceKey: "ws"},
	}, ActiveTabID: "git"}
	others := CloseOtherSidePaneTabs(state, "mine", scope)
	if others.ActiveTabID != "mine" || len(others.Tabs) != 2 {
		t.Fatalf("关闭其他只应移除同范围标签: %+v", others)
	}
	kept := map[string]bool{}
	for _, tab := range others.Tabs {
		kept[tab.ID] = true
	}
	if kept["git"] || !kept["other"] || !kept["mine"] {
		t.Fatalf("关闭其他应移除 git，保留 mine/other: %+v", kept)
	}
	all := CloseAllSidePaneTabs(state, scope)
	if len(all.Tabs) != 1 || all.Tabs[0].ID != "other" {
		t.Fatalf("关闭全部只应移除同范围标签: %+v", all)
	}
	if all.ActiveTabID != "" {
		t.Fatal("关闭全部后 active 应清空")
	}
}

func TestSidePaneRecentClosed(t *testing.T) {
	state := &SidePaneState{Tabs: []SidePaneTab{
		{ID: "a", Type: SidePaneTerminal},
		{ID: "sel", Type: SidePaneSelectionSideChat},
		{ID: "use", Type: SidePaneBrowserUse},
	}, ActiveTabID: "a"}
	recent := RememberClosedSidePaneTabs(nil, state.Tabs, 100, MaxRecentClosedSidePaneTabs)
	if len(recent) != 1 || recent[0].Tab.ID != "a" {
		t.Fatalf("只应记录可重开标签: %+v", recent)
	}
	for index := 0; index < 10; index++ {
		recent = RememberClosedSidePaneTabs(recent, []SidePaneTab{{
			ID: "t" + string(rune('a'+index)), Type: SidePaneTerminal,
		}}, int64(index), MaxRecentClosedSidePaneTabs)
	}
	if len(recent) != MaxRecentClosedSidePaneTabs {
		t.Fatalf("最近关闭应截断到 %d: %d", MaxRecentClosedSidePaneTabs, len(recent))
	}
	restored, remaining := RestoreRecentClosedSidePaneTab(nil, recent, recent[0].Tab.ID)
	if restored == nil || restored.ActiveTabID != recent[0].Tab.ID {
		t.Fatalf("恢复后应激活标签: %+v", restored)
	}
	if len(remaining) != len(recent)-1 {
		t.Fatal("恢复后应从最近关闭移除")
	}
	if kept, _ := RestoreRecentClosedSidePaneTab(nil, recent, "missing"); kept != nil {
		t.Fatal("未知 id 不应恢复")
	}
}

func TestSidePaneOverflow(t *testing.T) {
	if TabsOverflow(3, 400, 32, false) {
		t.Fatal("3 个标签在 400px 内不应溢出")
	}
	if !TabsOverflow(8, 400, 32, false) {
		t.Fatal("8 个标签应溢出")
	}
	if !TabsOverflow(1, 40, 32, false) {
		t.Fatal("极窄视口应溢出")
	}
}
