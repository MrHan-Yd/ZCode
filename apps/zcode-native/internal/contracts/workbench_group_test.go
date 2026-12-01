package contracts

import "testing"

func testBinding(path, session string) WorkbenchSessionBinding {
	return WorkbenchSessionBinding{WorkspaceScope: PaneWorkspaceScope{WorkspacePath: path}, SessionID: session}
}

func TestCreateGroupFromSessionsAndIndex(t *testing.T) {
	primary := testBinding("/tmp/a", "s1")
	added := testBinding("/tmp/a", "s2")
	group, err := CreateWorkbenchGroupFromSessions(primary, added, PaneSplitRight, "group-1", 10)
	if err != nil {
		t.Fatalf("建组失败: %v", err)
	}
	if len(group.LeafIDs()) != 2 || group.Panes["pane-1"].SessionID != "s2" {
		t.Fatalf("group 结构不正确: %+v", group)
	}
	state := ReplaceWorkbenchGroupInSnapshot(InitialWorkbenchGroupSnapshot(), group)
	if state.ActiveGroupID != "group-1" {
		t.Fatal("建组后应激活")
	}
	if state.SessionIndex[BuildWorkbenchSessionKey(primary.WorkspaceScope, "s1")] != "group-1" {
		t.Fatal("主绑定应进入 sessionIndex")
	}
	if _, err := CreateWorkbenchGroupFromSessions(primary, primary, PaneSplitRight, "", 0); err == nil {
		t.Fatal("相同 binding 应拒绝建组")
	}
}

func TestGroupSplitCloseAndDissolve(t *testing.T) {
	group, _ := CreateWorkbenchGroupFromSessions(testBinding("/tmp/a", "s1"), testBinding("/tmp/a", "s2"), PaneSplitRight, "g", 1)
	before := group
	group = SplitWorkbenchGroupPane(group, PrimaryPaneID, PaneSplitDown, testBinding("/tmp/a", "s1"), 2)
	if group.Root != before.Root {
		t.Fatal("重复 session 不应再拆分")
	}
	group = SplitWorkbenchGroupPane(group, "pane-1", PaneSplitDown, testBinding("/tmp/a", "s3"), 3)
	if len(group.LeafIDs()) != 3 {
		t.Fatalf("应加入第三个 pane: %v", group.LeafIDs())
	}
	next, keep := CloseWorkbenchGroupPane(group, "pane-2", 4)
	if !keep || len(next.LeafIDs()) != 2 {
		t.Fatalf("关闭第三个 pane 后仍应保留 group: keep=%v leaves=%v", keep, next.LeafIDs())
	}
	next, keep = CloseWorkbenchGroupPane(next, "pane-1", 5)
	if keep {
		t.Fatal("只剩主 pane 时应解散 group")
	}
	_ = next
	if _, keep := CloseWorkbenchGroupPane(group, PrimaryPaneID, 6); keep {
		t.Fatal("关闭主 pane 应解散 group")
	}
}

func TestPromotePaneLayoutAndDuplicateRejection(t *testing.T) {
	state := InitialWorkbenchGroupSnapshot()
	layout := InitialPaneLayout()
	layout = SplitPaneAt(layout, PrimaryPaneID, SplitRow, PaneBinding{
		WorkspaceScope: testScope("/tmp/a"), SessionID: "s2",
	})
	state = PromotePaneLayoutToGroupSnapshot(state, testBinding("/tmp/a", "s1"), layout, 1)
	if len(state.Groups) != 1 || state.Groups["group-1"].Panes["pane-1"].SessionID != "s2" {
		t.Fatalf("提升布局失败: %+v", state)
	}
	duplicate := InitialWorkbenchGroupSnapshot()
	duplicate = PromotePaneLayoutToGroupSnapshot(duplicate, testBinding("/tmp/a", "s1"), layout, 1)
	if len(duplicate.Groups) != 1 {
		t.Fatal("首次提升应成功")
	}
	duplicate = PromotePaneLayoutToGroupSnapshot(duplicate, testBinding("/tmp/a", "s1"), layout, 2)
	if len(duplicate.Groups) != 1 {
		t.Fatal("重复 session 的布局不应再次提升")
	}
}

func TestSplitSessionIntoSnapshotFocusAndCreate(t *testing.T) {
	state := InitialWorkbenchGroupSnapshot()
	fallback := testBinding("/tmp/a", "s1")
	target := testBinding("/tmp/a", "s2")
	state = SplitSessionIntoSnapshot(state, PrimaryPaneID, PaneSplitRight, target, &fallback, 1)
	if len(state.Groups) != 1 {
		t.Fatalf("应新建 group: %+v", state)
	}
	state = SplitSessionIntoSnapshot(state, "pane-1", PaneSplitDown, target, &fallback, 2)
	if len(state.Groups) != 1 {
		t.Fatal("已存在 session 不应重复建组")
	}
	state = FocusSessionInSnapshot(state, target, 3)
	group := state.Groups[state.ActiveGroupID]
	if group.FocusedPaneID != "pane-1" {
		t.Fatalf("应聚焦目标 pane: %q", group.FocusedPaneID)
	}
	state = FocusSessionInSnapshot(state, testBinding("/tmp/a", "missing"), 4)
	if state.ActiveGroupID != "" {
		t.Fatal("不在任何 group 的 session 应清空 active")
	}
}

func TestBindGroupPaneSessionRejectsCrossGroup(t *testing.T) {
	group, _ := CreateWorkbenchGroupFromSessions(testBinding("/tmp/a", "s1"), testBinding("/tmp/a", "s2"), PaneSplitRight, "g1", 1)
	state := ReplaceWorkbenchGroupInSnapshot(InitialWorkbenchGroupSnapshot(), group)
	second, _ := CreateWorkbenchGroupFromSessions(testBinding("/tmp/a", "s3"), testBinding("/tmp/a", "s4"), PaneSplitRight, "g2", 2)
	state = ReplaceWorkbenchGroupInSnapshot(state, second)
	state = BindPaneSessionInSnapshot(state, "g1", "pane-1", "s4", 3)
	if state.Groups["g1"].Panes["pane-1"].SessionID != "s2" {
		t.Fatal("其他 group 已占用的 session 不应被绑定")
	}
}

func TestPlacementResolutionBranches(t *testing.T) {
	groups := InitialWorkbenchGroupSnapshot()
	layout := InitialPaneLayout()
	shell := testBinding("/tmp/a", "s1")
	target := WorkbenchSessionTarget{WorkspaceScope: testScope("/tmp/a"), SessionID: "s2"}

	placement := ResolveWorkbenchPlacement(groups, layout, &shell, target, WorkbenchPlacementContextMenu, "", PaneSplitRight)
	if placement.Kind != PlacementCreateGroup {
		t.Fatalf("无布局时应新建 group: %q", placement.Kind)
	}
	drag := ResolveWorkbenchPlacement(groups, layout, &shell, target, WorkbenchPlacementDrag, "", PaneSplitRight)
	if !drag.Allowed(WorkbenchPlacementDrag) {
		t.Fatal("新建 group 在 drag 模式应可用")
	}

	group, _ := CreateWorkbenchGroupFromSessions(testBinding("/tmp/a", "s1"), testBinding("/tmp/a", "s2"), PaneSplitRight, "g1", 1)
	groups = ReplaceWorkbenchGroupInSnapshot(groups, group)
	blocked := ResolveWorkbenchPlacement(groups, layout, &shell, target, WorkbenchPlacementContextMenu, "", PaneSplitRight)
	if blocked.Kind != PlacementBlocked {
		t.Fatalf("焦点已在目标 session 应阻止: %q", blocked.Kind)
	}

	sameGroup := WorkbenchSessionTarget{WorkspaceScope: testScope("/tmp/a"), SessionID: "s1"}
	focusGroup := ResolveWorkbenchPlacement(groups, layout, &shell, sameGroup, WorkbenchPlacementContextMenu, "", PaneSplitRight)
	if focusGroup.Kind != PlacementFocusGroup {
		t.Fatalf("同 group 已存在应聚焦: %q", focusGroup.Kind)
	}
	if focusGroup.Allowed(WorkbenchPlacementDrag) {
		t.Fatal("drag 模式不应聚焦已存在目标")
	}

	draftLayout := InitialPaneLayout()
	draftLayout = SplitPaneAt(draftLayout, PrimaryPaneID, SplitRow, PaneBinding{WorkspaceScope: testScope("/tmp/a"), SessionID: "s1"})
	emptyGroups := InitialWorkbenchGroupSnapshot()
	splitDraft := ResolveWorkbenchPlacement(emptyGroups, draftLayout, &shell, target, WorkbenchPlacementContextMenu, "", PaneSplitRight)
	if splitDraft.Kind != PlacementSplitDraft {
		t.Fatalf("主面板已被 shell binding 占用时应拆分 draft: %q", splitDraft.Kind)
	}
}
