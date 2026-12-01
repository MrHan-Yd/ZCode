package app

import (
	"context"
	"log"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// LayoutController 是窗口内 pane 布局、workbench group 与侧栏标签的唯一所有者。
//
// 布局与 group 通过 ports.LayoutStore 异步持久化；恢复文档在启动时加载一次，
// 加载前已有用户变更时丢弃恢复结果。关闭 pane/标签只影响视图，不停止 session。
type LayoutController struct {
	store  ports.LayoutStore
	notify func()
	ctx    context.Context
	cancel context.CancelFunc
	saveCh chan struct{}

	mu           sync.Mutex
	layout       contracts.PaneLayoutSnapshot
	groups       contracts.WorkbenchGroupSnapshot
	sidePanes    map[string]*contracts.SidePaneState
	recentClosed map[string][]contracts.RecentClosedSidePaneTab
	sideOrder    []string
	loaded       bool
	mutated      bool
	closed       bool
	saveErr      error
}

// NewLayoutController 构造布局控制器；store 为空时只保留内存态。
func NewLayoutController(store ports.LayoutStore, notify func()) *LayoutController {
	ctx, cancel := context.WithCancel(context.Background())
	controller := &LayoutController{
		store:        store,
		notify:       notify,
		ctx:          ctx,
		cancel:       cancel,
		saveCh:       make(chan struct{}, 1),
		layout:       contracts.InitialPaneLayout(),
		groups:       contracts.InitialWorkbenchGroupSnapshot(),
		sidePanes:    map[string]*contracts.SidePaneState{},
		recentClosed: map[string][]contracts.RecentClosedSidePaneTab{},
	}
	if store != nil {
		go controller.load()
		go controller.saveLoop()
	}
	return controller
}

// SetNotify 替换重绘回调；允许在窗口创建后接入。
func (c *LayoutController) SetNotify(notify func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.notify = notify
	c.mu.Unlock()
}

func (c *LayoutController) load() {
	raw, err := c.store.Load(c.ctx)
	if err != nil {
		if c.ctx.Err() == nil {
			log.Printf("读取布局文档失败，使用初始布局: %v", err)
		}
		c.markLoaded()
		return
	}
	if len(raw) == 0 {
		c.markLoaded()
		return
	}
	document, err := contracts.ParseLayoutDocument(raw)
	if err != nil {
		log.Printf("布局文档损坏，使用初始布局: %v", err)
		c.markLoaded()
		return
	}
	c.mu.Lock()
	if c.closed || c.mutated {
		c.loaded = true
		c.mu.Unlock()
		return
	}
	c.layout = document.PaneLayout
	c.groups = document.Groups
	c.loaded = true
	notify := c.notify
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
}

func (c *LayoutController) markLoaded() {
	c.mu.Lock()
	c.loaded = true
	c.mu.Unlock()
}

func (c *LayoutController) saveLoop() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.saveCh:
			c.persistOnce()
		}
	}
}

func (c *LayoutController) persistOnce() {
	c.mu.Lock()
	document := contracts.LayoutDocument{PaneLayout: c.layout, Groups: c.groups}
	c.mu.Unlock()

	raw, err := contracts.EncodeLayoutDocument(document)
	if err == nil {
		err = c.store.Save(c.ctx, raw)
	}
	c.mu.Lock()
	c.saveErr = err
	closed := c.closed
	c.mu.Unlock()
	if err != nil && !closed && c.ctx.Err() == nil {
		log.Printf("保存布局文档失败（保留内存态，下次变更重试）: %v", err)
	}
}

// Flush 同步保存当前文档；供退出持久化步骤调用。
func (c *LayoutController) Flush(ctx context.Context) error {
	if c == nil || c.store == nil {
		return nil
	}
	c.mu.Lock()
	document := contracts.LayoutDocument{PaneLayout: c.layout, Groups: c.groups}
	c.mu.Unlock()
	raw, err := contracts.EncodeLayoutDocument(document)
	if err != nil {
		return err
	}
	return c.store.Save(ctx, raw)
}

// PaneLayout 返回 draft 布局快照。
func (c *LayoutController) PaneLayout() contracts.PaneLayoutSnapshot {
	if c == nil {
		return contracts.InitialPaneLayout()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return copyPaneLayout(c.layout)
}

// Groups 返回 group 快照。
func (c *LayoutController) Groups() contracts.WorkbenchGroupSnapshot {
	if c == nil {
		return contracts.InitialWorkbenchGroupSnapshot()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return copyGroups(c.groups)
}

// Loaded 报告启动恢复是否已完成（成功、失败或无存储都算完成）。
func (c *LayoutController) Loaded() bool {
	if c == nil {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loaded
}

// Close 取消在途读写；Flush 应在退出持久化步骤单独调用。
func (c *LayoutController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()
	c.cancel()
}

func (c *LayoutController) mutateLayout(apply func(contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot) bool {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	next := apply(c.layout)
	if sameLayout(c.layout, next) {
		c.mu.Unlock()
		return false
	}
	c.layout = next
	c.mutated = true
	notify := c.notify
	c.mu.Unlock()
	c.signalSave()
	if notify != nil {
		notify()
	}
	return true
}

func (c *LayoutController) mutateGroups(apply func(contracts.WorkbenchGroupSnapshot) contracts.WorkbenchGroupSnapshot) bool {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	next := apply(c.groups)
	if sameGroups(c.groups, next) {
		c.mu.Unlock()
		return false
	}
	c.groups = next
	c.mutated = true
	notify := c.notify
	c.mu.Unlock()
	c.signalSave()
	if notify != nil {
		notify()
	}
	return true
}

func (c *LayoutController) signalSave() {
	if c.store == nil {
		return
	}
	select {
	case c.saveCh <- struct{}{}:
	default:
	}
}

func sameLayout(a, b contracts.PaneLayoutSnapshot) bool {
	if a.Root != b.Root || a.FocusedPaneID != b.FocusedPaneID || len(a.Panes) != len(b.Panes) {
		return false
	}
	for paneID, binding := range a.Panes {
		if b.Panes[paneID] != binding {
			return false
		}
	}
	return true
}

func sameGroups(a, b contracts.WorkbenchGroupSnapshot) bool {
	if a.ActiveGroupID != b.ActiveGroupID || len(a.Groups) != len(b.Groups) {
		return false
	}
	for id, group := range a.Groups {
		other, ok := b.Groups[id]
		if !ok || other.Root != group.Root || other.FocusedPaneID != group.FocusedPaneID ||
			other.PrimaryBinding != group.PrimaryBinding || other.UpdatedAt != group.UpdatedAt ||
			len(other.Panes) != len(group.Panes) {
			return false
		}
		for paneID, binding := range group.Panes {
			if other.Panes[paneID] != binding {
				return false
			}
		}
	}
	return true
}

func copyPaneLayout(layout contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot {
	panes := make(map[string]contracts.PaneBinding, len(layout.Panes))
	for key, value := range layout.Panes {
		panes[key] = value
	}
	return contracts.PaneLayoutSnapshot{Root: layout.Root, Panes: panes, FocusedPaneID: layout.FocusedPaneID}
}

func copyGroups(groups contracts.WorkbenchGroupSnapshot) contracts.WorkbenchGroupSnapshot {
	copied := contracts.WorkbenchGroupSnapshot{
		ActiveGroupID: groups.ActiveGroupID,
		Groups:        make(map[string]contracts.WorkbenchGroup, len(groups.Groups)),
		SessionIndex:  make(map[string]string, len(groups.SessionIndex)),
	}
	for id, group := range groups.Groups {
		panes := make(map[string]contracts.WorkbenchSessionBinding, len(group.Panes))
		for key, value := range group.Panes {
			panes[key] = value
		}
		group.Panes = panes
		copied.Groups[id] = group
	}
	for key, value := range groups.SessionIndex {
		copied.SessionIndex[key] = value
	}
	return copied
}
