package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

type fakeDraftStore struct {
	mu       sync.Mutex
	data     []byte
	saveErr  error
	saves    int
	loadGate chan struct{}
}

func (s *fakeDraftStore) Load(context.Context) ([]byte, error) {
	if s.loadGate != nil {
		<-s.loadGate
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.data...), nil
}

func (s *fakeDraftStore) Save(_ context.Context, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveErr != nil {
		return s.saveErr
	}
	s.data = append([]byte(nil), data...)
	s.saves++
	return nil
}

func (s *fakeDraftStore) savedBytes() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.data...)
}

func waitDraftLoaded(t *testing.T, controller *DraftController) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if controller.Loaded() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("草稿加载超时")
}

func waitDraftSaved(t *testing.T, store *fakeDraftStore, scope contracts.DraftScope, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		document, err := contracts.ParseDraftDocument(store.savedBytes())
		if err == nil {
			if saved, ok := document.Draft(scope); ok && saved.Text == want {
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待草稿 %q 落盘超时", want)
}

func testDraftScopes(path, session string) contracts.DraftScope {
	return contracts.NewDraftScope(contracts.PaneWorkspaceScope{WorkspacePath: path}, session)
}

func TestDraftControllerRestoresAndKeepsLocalChanges(t *testing.T) {
	scope := testDraftScopes("/tmp/demo", "s1")
	document, _ := contracts.EmptyDraftDocument().WithDraft(scope, contracts.ComposerDraft{
		Text: "persisted", Mode: contracts.ComposerModeBuild,
	})
	raw, err := contracts.EncodeDraftDocument(document)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}

	store := &fakeDraftStore{data: raw}
	controller := NewDraftController(store, nil)
	defer controller.Close()
	waitDraftLoaded(t, controller)
	if restored, _, _ := controller.SnapshotWithRevision(scope); restored.Text != "persisted" {
		t.Fatalf("应恢复草稿: %+v", restored)
	}

	// 加载未完成时的本地输入优先于恢复文档。
	gated := &fakeDraftStore{data: raw, loadGate: make(chan struct{})}
	local := NewDraftController(gated, nil)
	defer local.Close()
	if !local.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.Text = "local"
		return draft
	}) {
		t.Fatal("加载前更新应成功")
	}
	close(gated.loadGate)
	waitDraftLoaded(t, local)
	if draft := local.Snapshot(scope); draft.Text != "local" {
		t.Fatalf("本地输入应保留: %+v", draft)
	}
}

func TestDraftControllerPersistsAndRejectsStaleRevision(t *testing.T) {
	scope := testDraftScopes("/tmp/demo", "")
	store := &fakeDraftStore{}
	controller := NewDraftController(store, nil)
	defer controller.Close()
	waitDraftLoaded(t, controller)

	_, captured, _ := controller.SnapshotWithRevision(scope)
	if !controller.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.Text = "first"
		return draft
	}) {
		t.Fatal("首次更新应成功")
	}
	stale := captured
	if controller.UpdateIfRevision(scope, stale, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.Text = "late"
		return draft
	}) {
		t.Fatal("旧 revision 的迟到结果应被拒绝")
	}
	if draft := controller.Snapshot(scope); draft.Text != "first" {
		t.Fatalf("迟到结果不应覆盖新输入: %+v", draft)
	}

	_, current, _ := controller.SnapshotWithRevision(scope)
	if !controller.UpdateIfRevision(scope, current, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.Text = "accepted"
		return draft
	}) {
		t.Fatal("匹配 revision 的结果应写入")
	}
	waitDraftSaved(t, store, scope, "accepted")
	document, err := contracts.ParseDraftDocument(store.savedBytes())
	if err != nil {
		t.Fatalf("解析落盘失败: %v", err)
	}
	if saved, ok := document.Draft(scope); !ok || saved.Text != "accepted" {
		t.Fatalf("落盘草稿不一致: %+v", saved)
	}
}

func TestDraftControllerClearPromoteSeedAndTransfer(t *testing.T) {
	store := &fakeDraftStore{}
	controller := NewDraftController(store, nil)
	defer controller.Close()
	waitDraftLoaded(t, controller)

	root := testDraftScopes("/tmp/demo", "")
	session := testDraftScopes("/tmp/demo", "s1")
	controller.Update(root, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.Text = "payload"
		draft.Mode = contracts.ComposerModeBuild
		return draft
	})
	rootRevision := controller.Revision(root)
	if !controller.Promote(root, session) {
		t.Fatal("Root 提升应成功")
	}
	if _, _, exists := controller.SnapshotWithRevision(root); exists {
		t.Fatal("提升后 Root 应清空")
	}
	if promoted := controller.Snapshot(session); promoted.Text != "payload" {
		t.Fatalf("提升后目标草稿不完整: %+v", promoted)
	}
	if controller.Revision(root) == rootRevision {
		t.Fatal("提升应递增来源 revision")
	}

	if !controller.Clear(session) {
		t.Fatal("显式清空应成功")
	}
	if _, _, exists := controller.SnapshotWithRevision(session); exists {
		t.Fatal("清空后不应存在")
	}
	if controller.Clear(session) {
		t.Fatal("重复清空应为无变化")
	}

	importSession := testDraftScopes("/tmp/demo", "s2")
	controller.Update(root, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.Mode = contracts.ComposerModeBuild
		draft.PlanEnabled = true
		return draft
	})
	if !controller.SeedImported(root, importSession, false) {
		t.Fatal("分享导入种子应成功")
	}
	seeded := controller.Snapshot(importSession)
	if seeded.Text != "" || seeded.Mode != contracts.ComposerModeBuild || !seeded.PlanEnabled {
		t.Fatalf("导入种子只应继承配置: %+v", seeded)
	}
	if controller.SeedImported(root, importSession, false) {
		t.Fatal("已有草稿不应被导入覆盖")
	}
}

func TestDraftControllerWorkspaceTransferConsumesOnce(t *testing.T) {
	store := &fakeDraftStore{}
	controller := NewDraftController(store, nil)
	defer controller.Close()
	waitDraftLoaded(t, controller)

	source := contracts.PaneWorkspaceScope{WorkspacePath: "/tmp/project"}
	target := contracts.PaneWorkspaceScope{WorkspacePath: "/tmp/conversation"}
	controller.Update(contracts.NewDraftScope(source, ""), func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.Text = "moved"
		return draft
	})
	if !controller.RequestWorkspaceTransfer(source, target) {
		t.Fatal("登记转移请求失败")
	}
	// 未匹配的 scope 不消费、不移动。
	if controller.ApplyWorkspaceTransfer(source, contracts.PaneWorkspaceScope{WorkspacePath: "/tmp/other"}) {
		t.Fatal("未匹配请求不应消费")
	}
	if !controller.ApplyWorkspaceTransfer(source, target) {
		t.Fatal("匹配请求应消费")
	}
	if moved := controller.Snapshot(contracts.NewDraftScope(target, "")); moved.Text != "moved" {
		t.Fatalf("目标草稿应保留正文: %+v", moved)
	}
	if _, _, exists := controller.SnapshotWithRevision(contracts.NewDraftScope(source, "")); exists {
		t.Fatal("来源 Root 应删除")
	}
	if controller.ApplyWorkspaceTransfer(source, target) {
		t.Fatal("请求只能消费一次")
	}
}

func TestDraftControllerSaveFailureKeepsMemory(t *testing.T) {
	store := &fakeDraftStore{saveErr: errors.New("disk full")}
	controller := NewDraftController(store, nil)
	defer controller.Close()
	waitDraftLoaded(t, controller)
	scope := testDraftScopes("/tmp/demo", "")
	if !controller.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.Text = "kept"
		return draft
	}) {
		t.Fatal("保存失败前更新应成功")
	}
	time.Sleep(20 * time.Millisecond)
	if draft := controller.Snapshot(scope); draft.Text != "kept" {
		t.Fatalf("保存失败不应回滚内存: %+v", draft)
	}
	store.saveErr = nil
	if err := controller.Flush(context.Background()); err != nil {
		t.Fatalf("恢复后 Flush 应成功: %v", err)
	}
}
