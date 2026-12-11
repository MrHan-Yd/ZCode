package app

import (
	"errors"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

func waitFakeLists(t *testing.T, fake *promptLibraryFake, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if lists, _ := fake.counts(); lists >= want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	lists, _ := fake.counts()
	t.Fatalf("等待 list 调用超时: got %d want %d", lists, want)
}

func TestPromptLibraryControllerCacheForceAndLateResults(t *testing.T) {
	fake := &promptLibraryFake{listResult: promptLibraryFixtureResult()}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	controller.SetNowProvider(func() time.Time { return now })

	controller.EnsureLoaded(false)
	waitPromptIdle(t, controller)
	if lists, _ := fake.counts(); lists != 1 {
		t.Fatalf("首次加载应只调用 list 一次: %d", lists)
	}

	// 缓存窗口内重复调用不应打 Host。
	now = now.Add(29 * time.Second)
	controller.EnsureLoaded(false)
	if lists, _ := fake.counts(); lists != 1 {
		t.Fatalf("29s 内应复用缓存: %d", lists)
	}

	now = now.Add(2 * time.Second)
	controller.EnsureLoaded(false)
	waitFakeLists(t, fake, 2)
	waitPromptIdle(t, controller)

	controller.EnsureLoaded(true)
	waitFakeLists(t, fake, 3)
	waitPromptIdle(t, controller)
}

func TestPromptLibraryControllerDropsLateList(t *testing.T) {
	fake := &promptLibraryFake{listResult: contracts.PromptLibraryListResult{Items: []contracts.PromptTemplateSummary{{
		ID: "old", Title: "旧", ContentPreview: "old", Tags: []string{}, CreatedAt: 1, UpdatedAt: 1,
	}}}}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()

	firstGate := make(chan struct{})
	fake.pushListGate(firstGate)
	controller.EnsureLoaded(false)
	waitFakeLists(t, fake, 1)

	secondGate := make(chan struct{})
	fake.setListResult(contracts.PromptLibraryListResult{Items: []contracts.PromptTemplateSummary{{
		ID: "new", Title: "新", ContentPreview: "new", Tags: []string{}, CreatedAt: 1, UpdatedAt: 1,
	}}})
	fake.pushListGate(secondGate)
	controller.EnsureLoaded(true)
	waitFakeLists(t, fake, 2)

	close(secondGate)
	waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return snapshot.Loaded && len(snapshot.Items) == 1 && snapshot.Items[0].ID == "new"
	})
	close(firstGate)
	time.Sleep(30 * time.Millisecond)
	if snapshot := controller.Snapshot(); snapshot.Items[0].ID != "new" {
		t.Fatalf("迟到 list 结果不得回写: %+v", snapshot.Items)
	}
}

func TestPromptLibraryControllerSingleFlightWrite(t *testing.T) {
	fake := &promptLibraryFake{listResult: promptLibraryFixtureResult()}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	controller.EnsureLoaded(false)
	waitPromptIdle(t, controller)

	item := promptLibraryItem("pl_new", "新提示词", "正文")
	fake.mu.Lock()
	fake.createResult = contracts.PromptLibraryMutationResult{Ok: true, Item: &item}
	fake.mu.Unlock()
	gate := make(chan struct{})
	fake.pushCreateGate(gate)
	controller.Create(contracts.PromptTemplateInput{Title: "T", Content: "C"})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, creates := fake.counts(); creates == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	// busy 期间的新写操作直接忽略，不排队。
	controller.Create(contracts.PromptTemplateInput{Title: "T2", Content: "C2"})
	if _, creates := fake.counts(); creates != 1 {
		t.Fatalf("单飞期间不应发起第二个 create: %d", creates)
	}
	listsBefore, _ := fake.counts()
	close(gate)
	snapshot := waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return snapshot.LastOp.Kind == promptOpCreate && snapshot.LastOp.OK
	})
	if snapshot.Busy != "" {
		t.Fatalf("写完成后应清空 Busy: %q", snapshot.Busy)
	}
	if snapshot.Notice == "" {
		t.Fatal("写成功应写 Notice")
	}
	waitFakeLists(t, fake, listsBefore+1)
}

func TestPromptLibraryControllerReadOnlyRefusesWritesButAllowsReset(t *testing.T) {
	fake := &promptLibraryFake{listResult: contracts.PromptLibraryListResult{
		Warning:  &contracts.PromptLibraryWarning{Code: contracts.PromptWarningCorruptQuarantined, Message: "损坏"},
		ReadOnly: true,
	}}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	controller.EnsureLoaded(false)
	waitPromptIdle(t, controller)

	controller.Create(contracts.PromptTemplateInput{Title: "T", Content: "C"})
	snapshot := controller.Snapshot()
	if _, creates := fake.counts(); creates != 0 {
		t.Fatal("readOnly 时不得调用 create")
	}
	if snapshot.LastOp.Reason != contracts.PromptFailureCorrupt || snapshot.OperationError == "" {
		t.Fatalf("readOnly 拒绝应写 reason/OperationError: %+v", snapshot.LastOp)
	}
	controller.SetPinned("pl_1", true)
	fake.mu.Lock()
	pins := len(fake.pins)
	fake.mu.Unlock()
	if pins != 0 {
		t.Fatal("readOnly 时不得调用 setPinned")
	}

	controller.Upload(false)
	if fake.uploadCount() != 0 {
		t.Fatal("readOnly 时不得上传")
	}
	if controller.Snapshot().Sync.Error == "" {
		t.Fatal("readOnly 同步写应写 Sync.Error")
	}
	controller.ApplyDownload(contracts.ConfigSyncStrategyMerge)
	if fake.applyCount() != 0 {
		t.Fatal("readOnly 时不得应用下载")
	}
	controller.RestoreSyncBackup("/backup")
	if len(fake.restoreCalls()) != 0 {
		t.Fatal("readOnly 时不得还原备份")
	}

	fake.mu.Lock()
	fake.resetResult = contracts.PromptLibraryMutationResult{Ok: true}
	fake.mu.Unlock()
	controller.Reset()
	snapshot = waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return snapshot.LastOp.Kind == promptOpReset
	})
	if !snapshot.LastOp.OK || fake.resetCount() != 1 {
		t.Fatalf("reset 是 readOnly 例外: ok=%v resets=%d", snapshot.LastOp.OK, fake.resetCount())
	}
}

func TestPromptLibraryControllerConflictWritesCurrent(t *testing.T) {
	fake := &promptLibraryFake{listResult: promptLibraryFixtureResult()}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	controller.EnsureLoaded(false)
	waitPromptIdle(t, controller)

	current := promptLibraryFixtureItems()[0]
	fake.mu.Lock()
	fake.updateResult = contracts.PromptLibraryMutationResult{
		Ok: false, Reason: contracts.PromptFailureConflict, Message: "被其他窗口修改", Current: &current,
	}
	fake.mu.Unlock()

	expected := 2.0
	controller.Update("pl_1", contracts.PromptTemplateInput{Title: "T", Content: "C"}, &expected)
	snapshot := waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return snapshot.LastOp.Kind == promptOpUpdate && snapshot.LastOp.Reason != ""
	})
	if snapshot.LastOp.Reason != contracts.PromptFailureConflict || snapshot.LastOp.Current == nil {
		t.Fatalf("冲突应写 LastOp.Current: %+v", snapshot.LastOp)
	}
	if snapshot.OperationError == "" {
		t.Fatal("冲突应写 OperationError")
	}
	fake.mu.Lock()
	updates := fake.updates
	fake.mu.Unlock()
	if len(updates) != 1 || updates[0].id != "pl_1" || updates[0].expected == nil || *updates[0].expected != 2 {
		t.Fatalf("update 参数错误: %+v", updates)
	}
}

func TestPromptLibraryControllerClientValidationRejectsAliasConflict(t *testing.T) {
	fake := &promptLibraryFake{listResult: promptLibraryFixtureResult()}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	controller.EnsureLoaded(false)
	waitPromptIdle(t, controller)

	// fixture 里 pl_1 的 alias 是 review，大小写不敏感冲突应本地拒绝。
	controller.Create(contracts.PromptTemplateInput{Title: "T", Content: "C", Alias: "REVIEW"})
	snapshot := controller.Snapshot()
	if _, creates := fake.counts(); creates != 0 {
		t.Fatal("客户端校验失败不应调用 create")
	}
	if snapshot.LastOp.Reason != contracts.PromptFailureAliasConflict || snapshot.OpSeq == 0 {
		t.Fatalf("应写 alias-conflict 且递增 OpSeq: %+v", snapshot.LastOp)
	}
}

func TestPromptLibraryControllerRecordUsageLocalFirstAndBestEffort(t *testing.T) {
	fake := &promptLibraryFake{listResult: promptLibraryFixtureResult()}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	controller.EnsureLoaded(false)
	waitPromptIdle(t, controller)
	hook := &promptHookCounter{}
	controller.SetChangeHook(hook.hook)

	controller.RecordUsage("pl_2")
	// 本地排序立即生效：RPC 还是异步的，但 lastUsedAt 已写入。
	snapshot := controller.Snapshot()
	found := false
	for _, item := range snapshot.Items {
		if item.ID == "pl_2" {
			found = item.LastUsedAt != nil
		}
	}
	if !found {
		t.Fatal("RecordUsage 应先本地更新 lastUsedAt")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && hook.count() == 0 {
		time.Sleep(time.Millisecond)
	}
	if hook.count() != 1 {
		t.Fatalf("recordUsage 成功应触发 changeHook: %d", hook.count())
	}

	fake.mu.Lock()
	fake.usageErr = errors.New("offline")
	fake.mu.Unlock()
	controller.RecordUsage("pl_1")
	time.Sleep(30 * time.Millisecond)
	if hook.count() != 1 {
		t.Fatalf("recordUsage 失败应被忽略且不触发 hook: %d", hook.count())
	}
}

func TestPromptLibraryControllerFetchNotFoundReloads(t *testing.T) {
	fake := &promptLibraryFake{listResult: promptLibraryFixtureResult()}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	controller.EnsureLoaded(false)
	waitPromptIdle(t, controller)
	listsBefore, _ := fake.counts()

	fake.mu.Lock()
	fake.getResult = contracts.PromptLibraryMutationResult{Ok: false, Reason: contracts.PromptFailureNotFound}
	fake.mu.Unlock()
	controller.Fetch("pl_missing", contracts.PromptFetchDetail)
	snapshot := waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return !snapshot.Fetching && snapshot.FetchError != ""
	})
	if snapshot.Fetched != nil || snapshot.FetchedID != "pl_missing" {
		t.Fatalf("not-found 不应留下正文: %+v", snapshot)
	}
	waitFakeLists(t, fake, listsBefore+1)

	item := promptLibraryItem("pl_1", "代码审查", "正文")
	fake.mu.Lock()
	fake.getResult = contracts.PromptLibraryMutationResult{Ok: true, Item: &item}
	fake.mu.Unlock()
	controller.Fetch("pl_1", contracts.PromptFetchInsert)
	snapshot = waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return !snapshot.Fetching && snapshot.Fetched != nil
	})
	if snapshot.FetchPurpose != contracts.PromptFetchInsert || snapshot.FetchError != "" ||
		snapshot.Fetched.Content != "正文" {
		t.Fatalf("正文获取结果错误: %+v", snapshot)
	}
}

func TestPromptLibraryControllerMentionCandidates(t *testing.T) {
	fake := &promptLibraryFake{listResult: promptLibraryFixtureResult()}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	controller.EnsureLoaded(false)
	waitPromptIdle(t, controller)

	candidates, loading, err := controller.MentionCandidates("代码", 10)
	if err != nil || loading {
		t.Fatalf("候选查询失败: %v loading=%v", err, loading)
	}
	if len(candidates) != 1 || candidates[0].ID != "prompt:pl_1" ||
		candidates[0].Category != contracts.MentionCategoryPrompts || candidates[0].Markdown != "" {
		t.Fatalf("候选映射错误: %+v", candidates)
	}
	limited, _, _ := controller.MentionCandidates("", 1)
	if len(limited) != 1 {
		t.Fatalf("limit 应生效: %+v", limited)
	}
	var nilController *PromptLibraryController
	if items, loading, err := nilController.MentionCandidates("x", 1); items != nil || loading || err != nil {
		t.Fatalf("nil 控制器应返回空: %+v %v %v", items, loading, err)
	}
}

func TestPromptLibraryControllerCloseCancelsWorkers(t *testing.T) {
	fake := &promptLibraryFake{listResult: promptLibraryFixtureResult()}
	controller := NewPromptLibraryController(fake, nil)
	gate := make(chan struct{})
	fake.pushListGate(gate)
	controller.EnsureLoaded(false)
	waitFakeLists(t, fake, 1)

	done := make(chan struct{})
	go func() {
		controller.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Close 应取消并等待在途 worker")
	}
	close(gate)
	snapshot := controller.Snapshot()
	if snapshot.Loading || snapshot.Busy != "" {
		t.Fatalf("Close 后应清空临时态: %+v", snapshot)
	}
	lists, _ := fake.counts()
	controller.EnsureLoaded(false)
	time.Sleep(20 * time.Millisecond)
	if after, _ := fake.counts(); after != lists {
		t.Fatal("Close 后不得再发起 list")
	}
}

func TestPromptLibraryControllerSnapshotAppliesSortMode(t *testing.T) {
	updated1, updated2 := 9.0, 1.0
	fake := &promptLibraryFake{listResult: contracts.PromptLibraryListResult{Items: []contracts.PromptTemplateSummary{
		{ID: "b", Title: "Bravo", Tags: []string{}, CreatedAt: 1, UpdatedAt: updated1},
		{ID: "a", Title: "alpha", Tags: []string{}, CreatedAt: 1, UpdatedAt: updated2},
	}}}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	mode := "recentUpdated"
	controller.SetSortModeProvider(func() string { return mode })
	controller.EnsureLoaded(false)
	waitPromptIdle(t, controller)

	if snapshot := controller.Snapshot(); snapshot.Items[0].ID != "b" {
		t.Fatalf("recentUpdated 应按 updatedAt 降序: %+v", snapshot.Items)
	}
	mode = "name"
	if snapshot := controller.Snapshot(); snapshot.Items[0].ID != "a" {
		t.Fatalf("name 应按标题排序: %+v", snapshot.Items)
	}
}
