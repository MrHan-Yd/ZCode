package contracts

import (
	"math"
	"testing"
)

func testScope(path string) PaneWorkspaceScope {
	return PaneWorkspaceScope{WorkspacePath: path}
}

func TestPaneSplitAtSideKeepsDirectionAndFocus(t *testing.T) {
	layout := InitialPaneLayout()
	scope := testScope("/tmp/a")
	layout = SplitPaneAtSide(layout, PrimaryPaneID, PaneSplitLeft, PaneBinding{WorkspaceScope: scope, SessionID: "s1"})
	ids := LeafPaneIDs(layout.Root)
	if len(ids) != 2 || ids[0] != "pane-1" || ids[1] != PrimaryPaneID {
		t.Fatalf("left 拆分应把新 pane 放在主面板前: %v", ids)
	}
	if layout.Root.Direction != SplitRow {
		t.Fatalf("left/right 应为 row: %q", layout.Root.Direction)
	}
	if layout.FocusedPaneID != "pane-1" {
		t.Fatalf("新 pane 应接管焦点: %q", layout.FocusedPaneID)
	}

	layout = InitialPaneLayout()
	layout = SplitPaneAtSide(layout, PrimaryPaneID, PaneSplitDown, PaneBinding{WorkspaceScope: scope, SessionID: "s2"})
	if layout.Root.Direction != SplitColumn {
		t.Fatalf("up/down 应为 column: %q", layout.Root.Direction)
	}
	if ids := LeafPaneIDs(layout.Root); ids[0] != PrimaryPaneID || ids[1] != "pane-1" {
		t.Fatalf("down 拆分应把新 pane 放在主面板后: %v", ids)
	}
}

func TestPaneSplitHonorsLimitAndAnchor(t *testing.T) {
	layout := InitialPaneLayout()
	scope := testScope("/tmp/a")
	for index := 0; index < 3; index++ {
		layout = SplitPaneAt(layout, PrimaryPaneID, SplitRow, PaneBinding{WorkspaceScope: scope})
	}
	if CountPanes(layout) != MaxWorkbenchPanes {
		t.Fatalf("应达到 4 pane 上限: %d", CountPanes(layout))
	}
	before := layout
	layout = SplitPaneAt(layout, PrimaryPaneID, SplitColumn, PaneBinding{WorkspaceScope: scope})
	if layout.Root != before.Root {
		t.Fatal("超过上限时不应改变布局")
	}
	before = layout
	layout = SplitPaneAt(layout, "pane-unknown", SplitColumn, PaneBinding{WorkspaceScope: scope})
	if layout.Root != before.Root {
		t.Fatal("未知 anchor 不应改变布局")
	}
}

func TestPaneCloseCollapsesAndFallsBack(t *testing.T) {
	scope := testScope("/tmp/a")
	layout := InitialPaneLayout()
	layout = SplitPaneAtSide(layout, PrimaryPaneID, PaneSplitRight, PaneBinding{WorkspaceScope: scope, SessionID: "s1"})
	layout = SplitPaneAtSide(layout, "pane-1", PaneSplitDown, PaneBinding{WorkspaceScope: scope, SessionID: "s2"})
	if CountPanes(layout) != 3 {
		t.Fatalf("应有 3 个 pane: %d", CountPanes(layout))
	}
	layout = ClosePane(layout, "pane-2")
	if CountPanes(layout) != 2 || layout.FocusedPaneID != PrimaryPaneID {
		t.Fatalf("关闭焦点 pane 后应塌缩并回主面板: count=%d focus=%q", CountPanes(layout), layout.FocusedPaneID)
	}
	if _, ok := layout.Panes["pane-2"]; ok {
		t.Fatal("关闭后应移除绑定")
	}
	before := layout
	layout = ClosePane(layout, PrimaryPaneID)
	if layout.Root != before.Root {
		t.Fatal("主面板不可关闭")
	}
}

func TestPaneRatioClampAndFocus(t *testing.T) {
	scope := testScope("/tmp/a")
	layout := InitialPaneLayout()
	layout = SplitPaneAt(layout, PrimaryPaneID, SplitRow, PaneBinding{WorkspaceScope: scope})
	splitID := layout.Root.SplitID
	layout = SetSplitNodeRatio(layout, splitID, 0.1)
	if layout.Root.Ratio != SplitRatioMin {
		t.Fatalf("低于下限应 clamp: %v", layout.Root.Ratio)
	}
	layout = SetSplitNodeRatio(layout, splitID, 0.9)
	if layout.Root.Ratio != SplitRatioMax {
		t.Fatalf("高于上限应 clamp: %v", layout.Root.Ratio)
	}
	if got := ClampSplitRatio(math.NaN()); got != DefaultSplitRatio {
		t.Fatalf("NaN 应回默认占比: %v", got)
	}
	layout = FocusPane(layout, PrimaryPaneID)
	if layout.FocusedPaneID != PrimaryPaneID {
		t.Fatal("应聚焦主面板")
	}
	layout = FocusPane(layout, "pane-unknown")
	if layout.FocusedPaneID != PrimaryPaneID {
		t.Fatal("未知 pane 不应改变焦点")
	}
}

func TestPaneSessionIdentityIsolation(t *testing.T) {
	path := "/tmp/shared"
	local := PaneWorkspaceScope{WorkspacePath: path}
	remote := PaneWorkspaceScope{WorkspacePath: path, WorkspaceIdentity: "ssh://host", RemoteSessionID: "r1"}
	layout := InitialPaneLayout()
	layout = SplitPaneAt(layout, PrimaryPaneID, SplitRow, PaneBinding{WorkspaceScope: local, SessionID: "s1"})
	if paneID := FindPaneIDForSession(layout, remote, "s1"); paneID != "" {
		t.Fatalf("同路径不同 identity 不应命中: %q", paneID)
	}
	if paneID := FindPaneIDForSession(layout, local, "s1"); paneID != "pane-1" {
		t.Fatalf("本地 identity 应命中: %q", paneID)
	}
	layout = OpenSessionInNewPane(layout, local, "s1")
	if layout.FocusedPaneID != "pane-1" || CountPanes(layout) != 2 {
		t.Fatalf("已存在 session 应聚焦而不是再拆分: focus=%q count=%d", layout.FocusedPaneID, CountPanes(layout))
	}
}

func TestPaneRestoredValidationMarker(t *testing.T) {
	layout := InitialPaneLayout()
	layout = SplitPaneAt(layout, PrimaryPaneID, SplitRow, PaneBinding{
		WorkspaceScope: testScope("/tmp/a"), SessionID: "s1", RestoredUnvalidated: true,
	})
	layout = ConfirmRestoredPaneSession(layout, "pane-1")
	if layout.Panes["pane-1"].RestoredUnvalidated {
		t.Fatal("确认后应清除恢复标记")
	}
	before := layout
	layout = ConfirmRestoredPaneSession(layout, "pane-1")
	if layout.Panes["pane-1"] != before.Panes["pane-1"] {
		t.Fatal("无标记时应 no-op")
	}
}

func TestBindDraftLeafSession(t *testing.T) {
	layout := InitialPaneLayout()
	binding := PaneBinding{WorkspaceScope: testScope("/tmp/a"), SessionID: "s1"}
	layout = BindDraftLeafSession(layout, PrimaryPaneID, binding)
	if layout.Panes[PrimaryPaneID].SessionID != "s1" {
		t.Fatalf("初始 primary 应可绑定首发 session: %+v", layout.Panes)
	}
	other := PaneBinding{WorkspaceScope: testScope("/tmp/a"), SessionID: "s2"}
	if again := BindDraftLeafSession(layout, PrimaryPaneID, other); again.Panes[PrimaryPaneID].SessionID != "s1" {
		t.Fatal("已有其他 session 的 pane 不应被覆盖")
	}
	if untouched := BindDraftLeafSession(layout, "missing", binding); untouched.Panes[PrimaryPaneID].SessionID != "s1" {
		t.Fatal("非叶子 pane 应 no-op")
	}
}
