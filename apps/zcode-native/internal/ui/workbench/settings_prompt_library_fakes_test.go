package workbench

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

type wbPromptFake struct {
	mu sync.Mutex

	items    []contracts.PromptTemplateSummary
	contents map[string]contracts.PromptTemplate
	warning  *contracts.PromptLibraryWarning
	readOnly bool
	listErr  error

	getErr   map[string]contracts.PromptLibraryMutationResult
	getBlock chan struct{}

	created    []contracts.PromptTemplateInput
	updated    []contracts.PromptTemplateInput
	updatedIDs []string
	removed    []string
	pinned     []bool
	pinnedIDs  []string
	usages     []string
	resets     int

	syncSupported     bool
	status            contracts.ConfigSyncStatus
	uploadSecretFirst bool
	uploads           []bool
	plan              contracts.ConfigSyncDownloadPlan
	applied           []string
	backups           contracts.ConfigSyncBackupList
	restored          []string
}

func promptTemplateSummary(item contracts.PromptTemplate) contracts.PromptTemplateSummary {
	preview := item.Content
	if len([]rune(preview)) > 40 {
		preview = string([]rune(preview)[:40])
	}
	return contracts.PromptTemplateSummary{
		ID: item.ID, Title: item.Title, ContentPreview: preview,
		Tags: append([]string(nil), item.Tags...), Alias: item.Alias,
		Pinned: item.Pinned, LastUsedAt: item.LastUsedAt,
		CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
	}
}

func promptFakeFixture() *wbPromptFake {
	alias := "review"
	used := func(value float64) *float64 { return &value }
	first := contracts.PromptTemplate{
		ID: "p1", Title: "Alpha", Content: "alpha body", Tags: []string{"review"},
		Alias: &alias, LastUsedAt: used(1700000001000), CreatedAt: 1700000000000, UpdatedAt: 1700000000000,
	}
	second := contracts.PromptTemplate{
		ID: "p2", Title: "Beta", Content: "beta body", Tags: []string{"docs"},
		LastUsedAt: used(1700000002000), CreatedAt: 1700000000000, UpdatedAt: 1700000002000,
	}
	third := contracts.PromptTemplate{
		ID: "p3", Title: "Gamma", Content: "gamma body", CreatedAt: 1700000000000, UpdatedAt: 1700000003000,
	}
	return &wbPromptFake{
		items: []contracts.PromptTemplateSummary{
			promptTemplateSummary(first), promptTemplateSummary(second), promptTemplateSummary(third),
		},
		contents: map[string]contracts.PromptTemplate{
			first.ID: first, second.ID: second, third.ID: third,
		},
		getErr:        map[string]contracts.PromptLibraryMutationResult{},
		syncSupported: false,
	}
}

func (f *wbPromptFake) List(context.Context) (contracts.PromptLibraryListResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listErr != nil {
		return contracts.PromptLibraryListResult{}, f.listErr
	}
	out := contracts.PromptLibraryListResult{Items: append([]contracts.PromptTemplateSummary(nil), f.items...), ReadOnly: f.readOnly}
	if f.warning != nil {
		warning := *f.warning
		out.Warning = &warning
	}
	return out, nil
}

func (f *wbPromptFake) Get(ctx context.Context, id string) (contracts.PromptLibraryMutationResult, error) {
	f.mu.Lock()
	block := f.getBlock
	override, hasOverride := f.getErr[id]
	item, ok := f.contents[id]
	f.mu.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return contracts.PromptLibraryMutationResult{}, ctx.Err()
		}
	}
	if hasOverride {
		return override, nil
	}
	if !ok {
		return contracts.PromptLibraryMutationResult{Ok: false, Reason: contracts.PromptFailureNotFound}, nil
	}
	return contracts.PromptLibraryMutationResult{Ok: true, Item: &item}, nil
}

func (f *wbPromptFake) Create(_ context.Context, input contracts.PromptTemplateInput) (contracts.PromptLibraryMutationResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.created = append(f.created, input)
	now := float64(time.Now().UnixMilli())
	item := contracts.PromptTemplate{
		ID: fmt.Sprintf("pl_%d", len(f.contents)+1), Title: input.Title, Content: input.Content,
		Tags: append([]string(nil), input.Tags...), CreatedAt: now, UpdatedAt: now,
	}
	if input.Alias != "" {
		alias := input.Alias
		item.Alias = &alias
	}
	f.items = append(f.items, promptTemplateSummary(item))
	f.contents[item.ID] = item
	return contracts.PromptLibraryMutationResult{Ok: true, Item: &item}, nil
}

func (f *wbPromptFake) Update(_ context.Context, id string, input contracts.PromptTemplateInput, _ *float64) (contracts.PromptLibraryMutationResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updated = append(f.updated, input)
	f.updatedIDs = append(f.updatedIDs, id)
	item, ok := f.contents[id]
	if !ok {
		return contracts.PromptLibraryMutationResult{Ok: false, Reason: contracts.PromptFailureNotFound}, nil
	}
	item.Title = input.Title
	item.Content = input.Content
	item.Tags = append([]string(nil), input.Tags...)
	item.Alias = nil
	if input.Alias != "" {
		alias := input.Alias
		item.Alias = &alias
	}
	item.UpdatedAt = float64(time.Now().UnixMilli())
	f.contents[id] = item
	for index := range f.items {
		if f.items[index].ID == id {
			f.items[index] = promptTemplateSummary(item)
		}
	}
	return contracts.PromptLibraryMutationResult{Ok: true, Item: &item}, nil
}

func (f *wbPromptFake) Remove(_ context.Context, id string) (contracts.PromptLibraryMutationResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, id)
	delete(f.contents, id)
	filtered := f.items[:0]
	for _, item := range f.items {
		if item.ID != id {
			filtered = append(filtered, item)
		}
	}
	f.items = filtered
	return contracts.PromptLibraryMutationResult{Ok: true}, nil
}

func (f *wbPromptFake) SetPinned(_ context.Context, id string, pinned bool) (contracts.PromptLibraryMutationResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pinned = append(f.pinned, pinned)
	f.pinnedIDs = append(f.pinnedIDs, id)
	item, ok := f.contents[id]
	if !ok {
		return contracts.PromptLibraryMutationResult{Ok: false, Reason: contracts.PromptFailureNotFound}, nil
	}
	item.Pinned = pinned
	f.contents[id] = item
	for index := range f.items {
		if f.items[index].ID == id {
			f.items[index].Pinned = pinned
		}
	}
	return contracts.PromptLibraryMutationResult{Ok: true, Item: &item}, nil
}

func (f *wbPromptFake) RecordUsage(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.usages = append(f.usages, id)
	return nil
}

func (f *wbPromptFake) Reset(context.Context) (contracts.PromptLibraryMutationResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resets++
	f.warning = nil
	f.readOnly = false
	f.items = nil
	f.contents = map[string]contracts.PromptTemplate{}
	return contracts.PromptLibraryMutationResult{Ok: true}, nil
}

func (f *wbPromptFake) SyncStatus(context.Context) (contracts.ConfigSyncStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.syncSupported {
		return contracts.ConfigSyncStatus{}, errors.New("Method not found: getSyncStatus")
	}
	return f.status, nil
}

func (f *wbPromptFake) Upload(_ context.Context, confirmSecretUpload bool) (contracts.ConfigSyncUploadResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uploads = append(f.uploads, confirmSecretUpload)
	if f.uploadSecretFirst && !confirmSecretUpload {
		return contracts.ConfigSyncUploadResult{
			Status: contracts.ConfigSyncOutcomeError,
			Error: &contracts.ConfigSyncError{
				Code:    contracts.ConfigSyncErrorSecretWarning,
				Message: "疑似密钥",
				SecretWarnings: []contracts.ConfigSyncSecretWarning{
					{FileName: "prompt-library.json", Line: 3, Pattern: "api-key"},
				},
			},
		}, nil
	}
	return contracts.ConfigSyncUploadResult{
		Status: contracts.ConfigSyncOutcomeOK, GistIDShort: "abcd",
		GistURL: "https://gist.github.com/u/abcd", RemoteRevision: 8, ItemCount: 2,
	}, nil
}

func (f *wbPromptFake) PreviewDownload(context.Context) (contracts.ConfigSyncDownloadPlan, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.plan, nil
}

func (f *wbPromptFake) ApplyDownload(_ context.Context, strategy string, _ int, _ bool) (contracts.ConfigSyncDownloadResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applied = append(f.applied, strategy)
	backup := "/backups/auto"
	return contracts.ConfigSyncDownloadResult{
		Status: contracts.ConfigSyncOutcomeOK, Applied: contracts.ConfigSyncApplied{Added: 1},
		RemoteRevision: 7, BackupDir: &backup,
	}, nil
}

func (f *wbPromptFake) ListSyncBackups(context.Context) (contracts.ConfigSyncBackupList, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.backups, nil
}

func (f *wbPromptFake) RestoreSyncBackup(_ context.Context, backupDir string) (contracts.ConfigSyncRestoreResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.restored = append(f.restored, backupDir)
	count := 2
	return contracts.ConfigSyncRestoreResult{
		Status: contracts.ConfigSyncOutcomeOK, BackupDir: backupDir,
		SafetyBackupDir: "/backups/auto", ItemCount: &count,
	}, nil
}

func (f *wbPromptFake) uploadCalls() []bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]bool(nil), f.uploads...)
}

func (f *wbPromptFake) appliedStrategies() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.applied...)
}

func (f *wbPromptFake) restoredDirs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.restored...)
}

func (f *wbPromptFake) createdInputs() []contracts.PromptTemplateInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]contracts.PromptTemplateInput(nil), f.created...)
}

func (f *wbPromptFake) updatedInputs() []contracts.PromptTemplateInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]contracts.PromptTemplateInput(nil), f.updated...)
}

func (f *wbPromptFake) removedIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.removed...)
}

func (f *wbPromptFake) resetCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.resets
}

type promptUITest struct {
	view     *View
	tester   *ui.Tester
	settings *app.SettingsController
	store    *wbPrefStore
	prompts  *app.PromptLibraryController
	api      *wbPromptFake
}

func newPromptUITest(t *testing.T, api *wbPromptFake) *promptUITest {
	t.Helper()
	settings, _, store := newSettingsController(t)
	prompts := app.NewPromptLibraryController(api, nil)
	prompts.SetSortModeProvider(func() string {
		return settings.Snapshot().Preferences.PromptLibrarySortMode
	})
	deps := testDeps()
	deps.Settings = settings
	deps.Prompts = prompts
	view := New(deps)
	view.openSettings("promptLibrary")
	tester := ui.NewTester(view.Content, 1280, 2200)
	tester.Frame()
	return &promptUITest{view: view, tester: tester, settings: settings, store: store, prompts: prompts, api: api}
}

func (c *promptUITest) close() {
	c.prompts.Close()
	c.settings.Close()
}

func promptSyncStatusFixture() contracts.ConfigSyncStatus {
	short := "abcd"
	url := "https://gist.github.com/u/abcd"
	revision := 7
	at := int64(1700000000000)
	return contracts.ConfigSyncStatus{
		Connected: true, GistIDShort: &short, GistURL: &url,
		LastRemoteRevision: &revision, LastSyncedAt: &at, LocalItemCount: 2, BackupCount: 1,
	}
}
