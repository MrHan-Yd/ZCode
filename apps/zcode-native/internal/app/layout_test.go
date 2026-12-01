package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

type fakeLayoutStore struct {
	mu      sync.Mutex
	data    []byte
	saveErr error
	saves   int
}

func (s *fakeLayoutStore) Load(context.Context) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.data...), nil
}

func (s *fakeLayoutStore) Save(_ context.Context, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveErr != nil {
		return s.saveErr
	}
	s.data = append([]byte(nil), data...)
	s.saves++
	return nil
}

func (s *fakeLayoutStore) snapshot() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.data...)
}

func waitLoaded(t *testing.T, controller *LayoutController) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if controller.Loaded() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("布局恢复未完成")
}

func testPaneScope() contracts.PaneWorkspaceScope {
	return contracts.PaneWorkspaceScope{WorkspacePath: "/tmp/ws"}
}

func TestLayoutControllerPersistsPaneChanges(t *testing.T) {
	store := &fakeLayoutStore{}
	controller := NewLayoutController(store, nil)
	defer controller.Close()
	waitLoaded(t, controller)

	if !controller.SplitPane(contracts.PrimaryPaneID, contracts.SplitRow, testPaneScope(), "") {
		t.Fatal("拆分应成功")
	}
	if err := controller.Flush(context.Background()); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	document, err := contracts.ParseLayoutDocument(store.snapshot())
	if err != nil {
		t.Fatalf("保存内容不可解析: %v", err)
	}
	if contracts.CountPanes(document.PaneLayout) != 2 {
		t.Fatalf("持久化应包含拆分布局: %d", contracts.CountPanes(document.PaneLayout))
	}
	if !controller.ClosePane("pane-1") {
		t.Fatal("关闭 pane 应成功")
	}
	if controller.ClosePane(contracts.PrimaryPaneID) {
		t.Fatal("主面板不可关闭")
	}
}

func TestLayoutControllerRestoresDocument(t *testing.T) {
	layout := contracts.InitialPaneLayout()
	layout = contracts.SplitPaneAtSide(layout, contracts.PrimaryPaneID, contracts.PaneSplitRight, contracts.PaneBinding{
		WorkspaceScope: testPaneScope(), SessionID: "s1",
	})
	raw, err := contracts.EncodeLayoutDocument(contracts.LayoutDocument{
		PaneLayout: layout,
		Groups:     contracts.InitialWorkbenchGroupSnapshot(),
	})
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	controller := NewLayoutController(&fakeLayoutStore{data: raw}, nil)
	defer controller.Close()
	waitLoaded(t, controller)
	restored := controller.PaneLayout()
	if contracts.CountPanes(restored) != 2 {
		t.Fatalf("应恢复两个 pane: %d", contracts.CountPanes(restored))
	}
	if !restored.Panes["pane-1"].RestoredUnvalidated {
		t.Fatal("恢复绑定应进入待验证态")
	}
	if !controller.ConfirmRestoredPane("pane-1") {
		t.Fatal("确认恢复应更新状态")
	}
	if controller.PaneLayout().Panes["pane-1"].RestoredUnvalidated {
		t.Fatal("确认后应清除标记")
	}
}

type blockingLayoutStore struct {
	release chan struct{}
	data    []byte
}

func (s *blockingLayoutStore) Load(context.Context) ([]byte, error) {
	<-s.release
	return s.data, nil
}

func (s *blockingLayoutStore) Save(context.Context, []byte) error { return nil }

func TestLayoutControllerKeepsLocalChangesBeforeRestore(t *testing.T) {
	layout := contracts.InitialPaneLayout()
	layout = contracts.SplitPaneAt(layout, contracts.PrimaryPaneID, contracts.SplitRow, contracts.PaneBinding{
		WorkspaceScope: testPaneScope(), SessionID: "restored",
	})
	raw, _ := contracts.EncodeLayoutDocument(contracts.LayoutDocument{
		PaneLayout: layout,
		Groups:     contracts.InitialWorkbenchGroupSnapshot(),
	})
	store := &blockingLayoutStore{release: make(chan struct{}), data: raw}
	controller := NewLayoutController(store, nil)
	defer controller.Close()
	if !controller.SplitPane(contracts.PrimaryPaneID, contracts.SplitRow, testPaneScope(), "") {
		t.Fatal("拆分应成功")
	}
	close(store.release)
	waitLoaded(t, controller)
	panes := controller.PaneLayout().Panes
	if panes["pane-1"].SessionID != "" {
		t.Fatalf("恢复文档不应覆盖加载前的本地变更: %+v", panes)
	}
}

func TestLayoutControllerGroupLifecycle(t *testing.T) {
	controller := NewLayoutController(nil, nil)
	defer controller.Close()
	scope := testPaneScope()
	primary := contracts.WorkbenchSessionBinding{WorkspaceScope: scope, SessionID: "s1"}
	binding := contracts.WorkbenchSessionBinding{WorkspaceScope: scope, SessionID: "s2"}
	if !controller.SplitSessionIntoGroup(contracts.PrimaryPaneID, contracts.PaneSplitRight, binding, &primary) {
		t.Fatal("应创建 group")
	}
	groups := controller.Groups()
	if len(groups.Groups) != 1 || groups.ActiveGroupID != "group-1" {
		t.Fatalf("group 未创建: %+v", groups)
	}
	if controller.SplitSessionIntoGroup("pane-1", contracts.PaneSplitDown, binding, &primary) {
		t.Fatal("重复 session 不应再拆分")
	}
	if !controller.CloseGroupPane("group-1", "pane-1") {
		t.Fatal("关闭 group pane 应成功")
	}
	if len(controller.Groups().Groups) != 0 {
		t.Fatal("只剩主 pane 时应解散 group")
	}
}

func TestLayoutControllerPlaceSession(t *testing.T) {
	controller := NewLayoutController(nil, nil)
	defer controller.Close()
	scope := testPaneScope()
	primary := contracts.WorkbenchSessionBinding{WorkspaceScope: scope, SessionID: "s1"}
	target := contracts.WorkbenchSessionTarget{WorkspaceScope: scope, SessionID: "s2"}
	if !controller.PlaceSession(&primary, target, contracts.WorkbenchPlacementContextMenu, contracts.PrimaryPaneID, contracts.PaneSplitRight) {
		t.Fatal("应创建 group 放置 session")
	}
	groups := controller.Groups()
	if groups.ActiveGroupID == "" || len(groups.Groups) != 1 {
		t.Fatalf("放置后应有 active group: %+v", groups)
	}
	// 已在本 group 但非焦点的主 session：context-menu 聚焦；drag 拒绝。
	if !controller.PlaceSession(&primary, contracts.WorkbenchSessionTarget{WorkspaceScope: scope, SessionID: "s1"}, contracts.WorkbenchPlacementContextMenu, "", contracts.PaneSplitRight) {
		t.Fatal("已存在目标应聚焦")
	}
	if controller.PlaceSession(&primary, contracts.WorkbenchSessionTarget{WorkspaceScope: scope, SessionID: "s1"}, contracts.WorkbenchPlacementDrag, "", contracts.PaneSplitRight) {
		t.Fatal("drag 模式不应聚焦已存在目标")
	}
	other := contracts.WorkbenchSessionTarget{WorkspaceScope: scope, SessionID: "s3"}
	if !controller.PlaceSession(&primary, other, contracts.WorkbenchPlacementDrag, "pane-1", contracts.PaneSplitDown) {
		t.Fatal("drag 新 session 应拆进 active group")
	}
	if groups := controller.Groups(); len(groups.Groups) != 1 || len(groups.Groups["group-1"].Panes) != 2 {
		t.Fatalf("drag 后 group 应增加 pane: %+v", groups.Groups)
	}
}

func TestLayoutControllerSidePaneWorkspaceIsolation(t *testing.T) {
	controller := NewLayoutController(nil, nil)
	defer controller.Close()
	if !controller.OpenSidePaneTab("ws-a", contracts.SidePaneTab{ID: "git", Type: contracts.SidePaneGit, WorkspaceKey: "ws-a"}) {
		t.Fatal("应打开 ws-a 标签")
	}
	if !controller.OpenSidePaneTab("ws-b", contracts.SidePaneTab{ID: "term", Type: contracts.SidePaneTerminal, OwnerTaskID: "s1", WorkspaceKey: "ws-b"}) {
		t.Fatal("应打开 ws-b 标签")
	}
	if state := controller.SidePane("ws-a"); state == nil || len(state.Tabs) != 1 {
		t.Fatalf("ws-a 标签不正确: %+v", state)
	}
	if state := controller.SidePane("ws-b"); state == nil || len(state.Tabs) != 1 {
		t.Fatalf("ws-b 标签不正确: %+v", state)
	}
	if state := controller.SidePane("ws-c"); state != nil {
		t.Fatal("未访问 workspace 不应有标签")
	}
	if controller.OpenSidePaneTab("ws-a", contracts.SidePaneTab{ID: "tree", Type: contracts.SidePaneTreemapping}) {
		t.Fatal("treemapping 当前隐藏，应拒绝打开")
	}
	if !controller.CloseSidePaneTab("ws-b", "term", true) {
		t.Fatal("关闭标签应成功")
	}
	if state := controller.SidePane("ws-b"); state != nil {
		t.Fatalf("关闭最后一个标签应清空: %+v", state)
	}
	if recent := controller.RecentClosedSidePaneTabs("ws-b"); len(recent) != 1 || recent[0].Tab.ID != "term" {
		t.Fatalf("应记录最近关闭: %+v", recent)
	}
	if !controller.RestoreRecentClosedSidePaneTab("ws-b", "term") {
		t.Fatal("应恢复最近关闭标签")
	}
	if state := controller.SidePane("ws-b"); state == nil || state.ActiveTabID != "term" {
		t.Fatalf("恢复后应激活: %+v", state)
	}
	if controller.ActivateSidePaneTab("ws-a", "missing") {
		t.Fatal("未知标签不应切换")
	}
}
