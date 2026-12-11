package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

type promptUpdateCall struct {
	id       string
	input    contracts.PromptTemplateInput
	expected *float64
}

type promptPinCall struct {
	id     string
	pinned bool
}

type promptApplyCall struct {
	strategy string
	revision int
	confirm  bool
}

// promptLibraryFake 是可编排的 PromptLibraryGateway 测试替身。
//
// 每个方法都可注入结果/错误与阻塞 gate；gate 为空表示立即返回。
type promptLibraryFake struct {
	mu sync.Mutex

	listGates  []chan struct{}
	listResult contracts.PromptLibraryListResult
	listErr    error
	lists      int

	getGates  []chan struct{}
	getResult contracts.PromptLibraryMutationResult
	getErr    error
	gets      []string

	createGates  []chan struct{}
	createResult contracts.PromptLibraryMutationResult
	createErr    error
	creates      []contracts.PromptTemplateInput

	updateResult contracts.PromptLibraryMutationResult
	updateErr    error
	updates      []promptUpdateCall

	removeResult contracts.PromptLibraryMutationResult
	removeErr    error
	removes      []string

	pinResult contracts.PromptLibraryMutationResult
	pinErr    error
	pins      []promptPinCall

	usageErr error
	usages   []string

	resetResult contracts.PromptLibraryMutationResult
	resetErr    error
	resets      int

	status    contracts.ConfigSyncStatus
	statusErr error
	statuses  int

	uploadResult contracts.ConfigSyncUploadResult
	uploadErr    error
	uploads      []bool

	previewResult contracts.ConfigSyncDownloadPlan
	previewErr    error
	previews      int

	applyResult contracts.ConfigSyncDownloadResult
	applyErr    error
	applies     []promptApplyCall

	backupsResult contracts.ConfigSyncBackupList
	backupsErr    error
	backups       int

	restoreResult contracts.ConfigSyncRestoreResult
	restoreErr    error
	restores      []string
}

func (f *promptLibraryFake) pushListGate(gate chan struct{}) {
	f.mu.Lock()
	f.listGates = append(f.listGates, gate)
	f.mu.Unlock()
}

func (f *promptLibraryFake) pushGetGate(gate chan struct{}) {
	f.mu.Lock()
	f.getGates = append(f.getGates, gate)
	f.mu.Unlock()
}

func (f *promptLibraryFake) pushCreateGate(gate chan struct{}) {
	f.mu.Lock()
	f.createGates = append(f.createGates, gate)
	f.mu.Unlock()
}

func popPromptGate(gates []chan struct{}) (chan struct{}, []chan struct{}) {
	if len(gates) == 0 {
		return nil, gates
	}
	return gates[0], gates[1:]
}

func waitPromptGate(ctx context.Context, gate chan struct{}) error {
	if gate == nil {
		return nil
	}
	select {
	case <-gate:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f *promptLibraryFake) List(ctx context.Context) (contracts.PromptLibraryListResult, error) {
	f.mu.Lock()
	result, err := f.listResult, f.listErr
	gate, gates := popPromptGate(f.listGates)
	f.listGates = gates
	f.lists++
	f.mu.Unlock()
	if waitErr := waitPromptGate(ctx, gate); waitErr != nil {
		return contracts.PromptLibraryListResult{}, waitErr
	}
	return result, err
}

func (f *promptLibraryFake) Get(ctx context.Context, id string) (contracts.PromptLibraryMutationResult, error) {
	f.mu.Lock()
	result, err := f.getResult, f.getErr
	gate, gates := popPromptGate(f.getGates)
	f.getGates = gates
	f.gets = append(f.gets, id)
	f.mu.Unlock()
	if waitErr := waitPromptGate(ctx, gate); waitErr != nil {
		return contracts.PromptLibraryMutationResult{}, waitErr
	}
	return result, err
}

func (f *promptLibraryFake) Create(ctx context.Context, input contracts.PromptTemplateInput) (contracts.PromptLibraryMutationResult, error) {
	f.mu.Lock()
	result, err := f.createResult, f.createErr
	gate, gates := popPromptGate(f.createGates)
	f.createGates = gates
	f.creates = append(f.creates, input)
	f.mu.Unlock()
	if waitErr := waitPromptGate(ctx, gate); waitErr != nil {
		return contracts.PromptLibraryMutationResult{}, waitErr
	}
	return result, err
}

func (f *promptLibraryFake) Update(_ context.Context, id string, input contracts.PromptTemplateInput, expectedUpdatedAt *float64) (contracts.PromptLibraryMutationResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, promptUpdateCall{id: id, input: input, expected: expectedUpdatedAt})
	return f.updateResult, f.updateErr
}

func (f *promptLibraryFake) Remove(_ context.Context, id string) (contracts.PromptLibraryMutationResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removes = append(f.removes, id)
	return f.removeResult, f.removeErr
}

func (f *promptLibraryFake) SetPinned(_ context.Context, id string, pinned bool) (contracts.PromptLibraryMutationResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pins = append(f.pins, promptPinCall{id: id, pinned: pinned})
	return f.pinResult, f.pinErr
}

func (f *promptLibraryFake) RecordUsage(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.usages = append(f.usages, id)
	return f.usageErr
}

func (f *promptLibraryFake) Reset(_ context.Context) (contracts.PromptLibraryMutationResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resets++
	return f.resetResult, f.resetErr
}

func (f *promptLibraryFake) SyncStatus(_ context.Context) (contracts.ConfigSyncStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statuses++
	return f.status, f.statusErr
}

func (f *promptLibraryFake) Upload(_ context.Context, confirmSecretUpload bool) (contracts.ConfigSyncUploadResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uploads = append(f.uploads, confirmSecretUpload)
	return f.uploadResult, f.uploadErr
}

func (f *promptLibraryFake) PreviewDownload(_ context.Context) (contracts.ConfigSyncDownloadPlan, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.previews++
	return f.previewResult, f.previewErr
}

func (f *promptLibraryFake) ApplyDownload(_ context.Context, strategy string, expectedRemoteRevision int, confirmReplace bool) (contracts.ConfigSyncDownloadResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applies = append(f.applies, promptApplyCall{strategy: strategy, revision: expectedRemoteRevision, confirm: confirmReplace})
	return f.applyResult, f.applyErr
}

func (f *promptLibraryFake) ListSyncBackups(_ context.Context) (contracts.ConfigSyncBackupList, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.backups++
	return f.backupsResult, f.backupsErr
}

func (f *promptLibraryFake) RestoreSyncBackup(_ context.Context, backupDir string) (contracts.ConfigSyncRestoreResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.restores = append(f.restores, backupDir)
	return f.restoreResult, f.restoreErr
}

func (f *promptLibraryFake) counts() (lists, creates int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lists, len(f.creates)
}

func (f *promptLibraryFake) uploadCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.uploads)
}

func (f *promptLibraryFake) lastUpload() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.uploads) == 0 {
		return false
	}
	return f.uploads[len(f.uploads)-1]
}

func (f *promptLibraryFake) applyCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.applies)
}

func (f *promptLibraryFake) lastApply() promptApplyCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.applies) == 0 {
		return promptApplyCall{}
	}
	return f.applies[len(f.applies)-1]
}

func (f *promptLibraryFake) restoreCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.restores...)
}

func (f *promptLibraryFake) setListResult(result contracts.PromptLibraryListResult) {
	f.mu.Lock()
	f.listResult = result
	f.mu.Unlock()
}

// promptLibraryFixtureItems 返回两条可用摘要（一条 pinned）。
func promptLibraryFixtureItems() []contracts.PromptTemplateSummary {
	lastUsed := 100.0
	alias := "review"
	return []contracts.PromptTemplateSummary{
		{
			ID: "pl_1", Title: "代码审查", ContentPreview: "请审查这段代码", Tags: []string{"review"},
			Alias: &alias, Pinned: true, LastUsedAt: &lastUsed, CreatedAt: 1, UpdatedAt: 2,
		},
		{
			ID: "pl_2", Title: "写测试", ContentPreview: "为函数补充测试", Tags: []string{"test"},
			CreatedAt: 3, UpdatedAt: 4,
		},
	}
}

func promptLibraryFixtureResult() contracts.PromptLibraryListResult {
	return contracts.PromptLibraryListResult{Items: promptLibraryFixtureItems()}
}

func promptLibraryItem(id, title, content string) contracts.PromptTemplate {
	return contracts.PromptTemplate{
		ID: id, Title: title, Content: content, Tags: []string{}, CreatedAt: 1, UpdatedAt: 2,
	}
}

func waitPromptSnapshot(t *testing.T, controller *PromptLibraryController, condition func(PromptLibrarySnapshot) bool) PromptLibrarySnapshot {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snapshot := controller.Snapshot()
		if condition(snapshot) {
			return snapshot
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待提示词投影超时: %+v", controller.Snapshot())
	return PromptLibrarySnapshot{}
}

// waitPromptIdle 等待控制器进入真正空闲态。
//
// load() 首次 list 成功后会在返回前异步触发 CheckSync，由 beginSync 占用
// snapshot.Busy（"sync:status"）。规格要求 busy 期间写/同步操作静默忽略
// 且不排队，所以如果只等 Loaded && !Loading && Busy==""，可能在 CheckSync
// 置忙之前提前返回，导致紧随其后的 RestoreSyncBackup/Upload/Create 等被
// 丢弃（例如 RestoreOnlyKnownBackup 偶发失败）。这里额外要求
// Sync.Available == true：探测成功分支会先清空 Busy 再置 Available=true，
// 因此该条件成立即表示首次同步能力探测已经结束。本文件中的 fake 均未
// 设置 statusErr，探测一定成功。
func waitPromptIdle(t *testing.T, controller *PromptLibraryController) PromptLibrarySnapshot {
	t.Helper()
	return waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return snapshot.Loaded && !snapshot.Loading && snapshot.Busy == "" && snapshot.Sync.Available
	})
}

type promptHookCounter struct {
	mu    sync.Mutex
	calls int
}

func (h *promptHookCounter) hook() {
	h.mu.Lock()
	h.calls++
	h.mu.Unlock()
}

func (h *promptHookCounter) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.calls
}

func (f *promptLibraryFake) resetCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.resets
}

func (f *promptLibraryFake) pinCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.pins)
}

func (f *promptLibraryFake) usageCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.usages...)
}
