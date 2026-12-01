package app

import (
	"context"
	"log"
	"sync"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// DraftController 是窗口内 composer 草稿的唯一所有者。
//
// 草稿按 workspace 身份 key + scope id 隔离，通过 ports.DraftStore 异步持久化。
// 恢复文档在启动时加载一次；加载前已有本地变更时丢弃恢复结果。迟到异步结果必须用
// 捕获的 revision 调用 UpdateIfRevision，不能用完成时的当前 UI scope。
type DraftController struct {
	store  ports.DraftStore
	notify func()
	ctx    context.Context
	cancel context.CancelFunc
	saveCh chan struct{}

	mu              sync.Mutex
	document        contracts.DraftDocument
	revisions       map[string]uint64
	pendingTransfer *contracts.DraftWorkspaceTransfer
	loaded          bool
	mutated         bool
	closed          bool
	now             func() int64
}

// NewDraftController 构造草稿控制器；store 为空时只保留内存态。
func NewDraftController(store ports.DraftStore, notify func()) *DraftController {
	ctx, cancel := context.WithCancel(context.Background())
	controller := &DraftController{
		store:     store,
		notify:    notify,
		ctx:       ctx,
		cancel:    cancel,
		saveCh:    make(chan struct{}, 1),
		document:  contracts.EmptyDraftDocument(),
		revisions: map[string]uint64{},
		now:       func() int64 { return time.Now().UnixMilli() },
	}
	if store != nil {
		go controller.load()
		go controller.saveLoop()
	} else {
		controller.loaded = true
	}
	return controller
}

// SetNotify 替换重绘回调；允许在窗口创建后接入。
func (c *DraftController) SetNotify(notify func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.notify = notify
	c.mu.Unlock()
}

func (c *DraftController) load() {
	raw, err := c.store.Load(c.ctx)
	if err != nil {
		if c.ctx.Err() == nil {
			log.Printf("读取草稿文档失败，使用空草稿: %v", err)
		}
		c.markLoaded()
		return
	}
	if len(raw) == 0 {
		c.markLoaded()
		return
	}
	document, err := contracts.ParseDraftDocument(raw)
	if err != nil {
		log.Printf("草稿文档损坏，使用空草稿: %v", err)
		c.markLoaded()
		return
	}
	c.markLoadedWith(document)
}

func (c *DraftController) markLoaded() {
	c.mu.Lock()
	if !c.closed && !c.mutated {
		c.loaded = true
	}
	c.mu.Unlock()
}

func (c *DraftController) markLoadedWith(document contracts.DraftDocument) {
	c.mu.Lock()
	if c.closed || c.mutated {
		c.loaded = true
		c.mu.Unlock()
		return
	}
	c.document = document
	c.loaded = true
	c.mu.Unlock()
	c.fireNotify()
}

// Loaded 报告启动恢复是否已完成（成功、失败或无存储都算完成）。
func (c *DraftController) Loaded() bool {
	if c == nil {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loaded
}

// Snapshot 返回 scope 的草稿副本；不存在时返回零值。
func (c *DraftController) Snapshot(scope contracts.DraftScope) contracts.ComposerDraft {
	draft, _, _ := c.SnapshotWithRevision(scope)
	return draft
}

// SnapshotWithRevision 同时返回草稿、revision 与存在性，供迟到结果守卫捕获。
func (c *DraftController) SnapshotWithRevision(scope contracts.DraftScope) (contracts.ComposerDraft, uint64, bool) {
	if c == nil || scope.Validate() != nil {
		return contracts.ComposerDraft{}, 0, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	draft, exists := c.document.Draft(scope)
	return draft, c.revisions[scope.Key()], exists
}

// Revision 返回 scope 的当前 revision。
func (c *DraftController) Revision(scope contracts.DraftScope) uint64 {
	if c == nil || scope.Validate() != nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.revisions[scope.Key()]
}

// Update 立即写入 scope 草稿；空草稿按原版规则删除。
func (c *DraftController) Update(scope contracts.DraftScope, apply func(contracts.ComposerDraft) contracts.ComposerDraft) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	changed := c.updateLocked(scope, apply)
	c.mu.Unlock()
	if changed {
		c.signalSave()
	}
	return changed
}

// UpdateIfRevision 是迟到异步结果的入口：revision 不匹配时拒绝写入。
func (c *DraftController) UpdateIfRevision(scope contracts.DraftScope, expected uint64, apply func(contracts.ComposerDraft) contracts.ComposerDraft) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if c.closed || scope.Validate() != nil || c.revisions[scope.Key()] != expected {
		c.mu.Unlock()
		return false
	}
	changed := c.updateLocked(scope, apply)
	c.mu.Unlock()
	if changed {
		c.signalSave()
	}
	return changed
}

func (c *DraftController) updateLocked(scope contracts.DraftScope, apply func(contracts.ComposerDraft) contracts.ComposerDraft) bool {
	if c.closed || scope.Validate() != nil {
		return false
	}
	current, exists := c.document.Draft(scope)
	if !exists {
		current = contracts.ComposerDraft{}
	}
	next, ok := contracts.NormalizeComposerDraft(apply(current.Clone()))
	if !ok || next.Equal(current) {
		return false
	}
	next.UpdatedAt = c.now()
	document, ok := c.document.WithDraft(scope, next)
	if !ok {
		return false
	}
	c.document = document
	c.revisions[scope.Key()]++
	c.mutated = true
	return true
}

// Clear 显式清空一个 scope；视图切换与关闭会话不应调用。
func (c *DraftController) Clear(scope contracts.DraftScope) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if c.closed || scope.Validate() != nil {
		c.mu.Unlock()
		return false
	}
	document, removed := c.document.WithoutScope(scope)
	if removed {
		c.document = document
		c.revisions[scope.Key()]++
		c.mutated = true
	}
	c.mu.Unlock()
	if removed {
		c.signalSave()
		c.fireNotify()
	}
	return removed
}

// Promote 在首发被接纳后把 Root 草稿原子地转移到真实 session scope。
func (c *DraftController) Promote(from, to contracts.DraftScope) bool {
	if c == nil || from.Validate() != nil || to.Validate() != nil {
		return false
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	document, ok := c.document.PromoteScope(from, to)
	if ok {
		c.document = document
		c.revisions[from.Key()]++
		c.revisions[to.Key()]++
		c.mutated = true
	}
	c.mu.Unlock()
	if ok {
		c.signalSave()
		c.fireNotify()
	}
	return ok
}

// SeedImported 为分享导入创建的 session 准备草稿；复用会话或已有草稿不覆盖。
func (c *DraftController) SeedImported(root, session contracts.DraftScope, reused bool) bool {
	if c == nil || root.Validate() != nil || session.Validate() != nil {
		return false
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	document, ok := c.document.SeedImportedScope(root, session, reused)
	if ok {
		c.document = document
		c.revisions[session.Key()]++
		c.mutated = true
	}
	c.mu.Unlock()
	if ok {
		c.signalSave()
		c.fireNotify()
	}
	return ok
}

// RequestWorkspaceTransfer 记录一次 Root 草稿转移请求；新请求覆盖旧请求。
func (c *DraftController) RequestWorkspaceTransfer(source, target contracts.PaneWorkspaceScope) bool {
	if c == nil {
		return false
	}
	transfer := contracts.DraftWorkspaceTransfer{Source: source, Target: target}
	if transfer.Validate() != nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false
	}
	c.pendingTransfer = &transfer
	return true
}

// ApplyWorkspaceTransfer 匹配并消费一次转移请求，随后移动 Root 草稿。
//
// 返回 true 表示请求已匹配并消费；来源没有草稿时只消费请求、不移动数据。
func (c *DraftController) ApplyWorkspaceTransfer(source, target contracts.PaneWorkspaceScope) bool {
	if c == nil {
		return false
	}
	transfer := contracts.DraftWorkspaceTransfer{Source: source, Target: target}
	if transfer.Validate() != nil {
		return false
	}
	c.mu.Lock()
	if c.closed || c.pendingTransfer == nil || !c.pendingTransfer.Matches(transfer) {
		c.mu.Unlock()
		return false
	}
	c.pendingTransfer = nil
	document, moved := c.document.TransferRootScope(source, target)
	if moved {
		c.document = document
		c.revisions[contracts.NewDraftScope(source, "").Key()]++
		c.revisions[contracts.NewDraftScope(target, "").Key()]++
		c.mutated = true
	}
	c.mu.Unlock()
	if moved {
		c.signalSave()
		c.fireNotify()
	}
	return true
}

func (c *DraftController) fireNotify() {
	c.mu.Lock()
	notify := c.notify
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
}

func (c *DraftController) saveLoop() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.saveCh:
			c.persistOnce()
		}
	}
}

func (c *DraftController) persistOnce() {
	c.mu.Lock()
	document := c.document
	closed := c.closed
	c.mu.Unlock()
	raw, err := contracts.EncodeDraftDocument(document)
	if err == nil {
		err = c.store.Save(c.ctx, raw)
	}
	if err != nil && !closed && c.ctx.Err() == nil {
		log.Printf("保存草稿文档失败（保留内存态，下次变更重试）: %v", err)
	}
}

// Flush 同步保存当前文档；供退出持久化步骤调用。
func (c *DraftController) Flush(ctx context.Context) error {
	if c == nil || c.store == nil {
		return nil
	}
	c.mu.Lock()
	document := c.document
	c.mu.Unlock()
	raw, err := contracts.EncodeDraftDocument(document)
	if err != nil {
		return err
	}
	return c.store.Save(ctx, raw)
}

// Close 取消在途读写；Flush 应在退出持久化步骤单独调用。
func (c *DraftController) Close() {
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

func (c *DraftController) signalSave() {
	if c.store == nil {
		return
	}
	select {
	case c.saveCh <- struct{}{}:
	default:
	}
}
