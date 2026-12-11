package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

// memoryEventRecorder 串行记录跨 fake 的调用顺序，用于断言设置写入先于镜像。
type memoryEventRecorder struct {
	mu     sync.Mutex
	events []string
}

func (r *memoryEventRecorder) add(event string) {
	r.mu.Lock()
	r.events = append(r.events, event)
	r.mu.Unlock()
}

func (r *memoryEventRecorder) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.events...)
}

type memoryCall struct {
	workspaceID string
	fileName    string
}

type fakeMemoryGateway struct {
	mu sync.Mutex

	workspaces []contracts.ProjectMemoryWorkspaceSummary
	listErr    error
	listCalls  int

	roots      contracts.ProjectMemoryRootsDescription
	rootsErr   error
	rootsCalls int

	content   contracts.ProjectMemoryFileContent
	readErr   error
	readCalls int
	reads     []memoryCall

	deleteErr   error
	deleteCalls int
	deletes     []memoryCall

	blockList     chan struct{}
	blockListNext bool
	blockRead     chan struct{}
	blockReadNext bool
	blockDelete   chan struct{}
	blockDelNext  bool
}

func waitMemoryChannel(ctx context.Context, block chan struct{}, blocked bool) error {
	if !blocked || block == nil {
		return nil
	}
	select {
	case <-block:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f *fakeMemoryGateway) ListProjectMemories(ctx context.Context) ([]contracts.ProjectMemoryWorkspaceSummary, error) {
	f.mu.Lock()
	block, blocked := f.blockList, f.blockListNext
	f.blockListNext = false
	f.listCalls++
	f.mu.Unlock()
	if err := waitMemoryChannel(ctx, block, blocked); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return cloneProjectMemoryWorkspacesForTest(f.workspaces), f.listErr
}

func (f *fakeMemoryGateway) DescribeProjectMemoryRoots(ctx context.Context) (contracts.ProjectMemoryRootsDescription, error) {
	f.mu.Lock()
	f.rootsCalls++
	roots, err := f.roots, f.rootsErr
	f.mu.Unlock()
	if err != nil {
		return contracts.ProjectMemoryRootsDescription{}, err
	}
	roots.InactiveRoots = append([]contracts.ProjectMemoryInactiveRootSummary(nil), roots.InactiveRoots...)
	return roots, nil
}

func (f *fakeMemoryGateway) ReadProjectMemoryFile(ctx context.Context, workspaceID, fileName string) (contracts.ProjectMemoryFileContent, error) {
	f.mu.Lock()
	f.readCalls++
	f.reads = append(f.reads, memoryCall{workspaceID: workspaceID, fileName: fileName})
	block, blocked := f.blockRead, f.blockReadNext
	f.blockReadNext = false
	content, err := f.content, f.readErr
	f.mu.Unlock()
	if err := waitMemoryChannel(ctx, block, blocked); err != nil {
		return contracts.ProjectMemoryFileContent{}, err
	}
	return content, err
}

func (f *fakeMemoryGateway) DeleteProjectMemoryFile(ctx context.Context, workspaceID, fileName string) error {
	f.mu.Lock()
	f.deleteCalls++
	f.deletes = append(f.deletes, memoryCall{workspaceID: workspaceID, fileName: fileName})
	block, blocked := f.blockDelete, f.blockDelNext
	f.blockDelNext = false
	f.mu.Unlock()
	if err := waitMemoryChannel(ctx, block, blocked); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deleteErr != nil {
		return f.deleteErr
	}
	for wi := range f.workspaces {
		if f.workspaces[wi].ID != workspaceID {
			continue
		}
		files := f.workspaces[wi].Files[:0]
		for _, file := range f.workspaces[wi].Files {
			if file.Name != fileName {
				files = append(files, file)
			}
		}
		f.workspaces[wi].Files = files
	}
	return nil
}

func (f *fakeMemoryGateway) listCallsSnapshot() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listCalls
}

func (f *fakeMemoryGateway) deleteCallsSnapshot() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.deleteCalls
}

func (f *fakeMemoryGateway) setWorkspaces(workspaces []contracts.ProjectMemoryWorkspaceSummary) {
	f.mu.Lock()
	f.workspaces = cloneProjectMemoryWorkspacesForTest(workspaces)
	f.mu.Unlock()
}

type fakeOnboardingGateway struct {
	mu       sync.Mutex
	calls    []bool
	err      error
	recorder *memoryEventRecorder
}

func (f *fakeOnboardingGateway) UpdateRecordPreferences(_ context.Context, enabled bool) error {
	f.mu.Lock()
	f.calls = append(f.calls, enabled)
	recorder, err := f.recorder, f.err
	f.mu.Unlock()
	if recorder != nil {
		recorder.add("onboarding.mirror")
	}
	return err
}

func (f *fakeOnboardingGateway) callsSnapshot() []bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]bool(nil), f.calls...)
}

// memorySettingsGateway 记录设置写入顺序；真实 SettingsController 仍负责保存与重读。
type memorySettingsGateway struct {
	mu        sync.Mutex
	value     contracts.AppSettings
	updateErr error
	updates   int
	recorder  *memoryEventRecorder
}

func (g *memorySettingsGateway) Get(context.Context) (contracts.AppSettings, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.value.Clone(), nil
}

func (g *memorySettingsGateway) Update(_ context.Context, patch contracts.SettingsPatch) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.recorder != nil {
		g.recorder.add("settings.update")
	}
	g.updates++
	if g.updateErr != nil {
		return g.updateErr
	}
	if value, ok := patch["memoryEnabled"].(bool); ok {
		g.value.MemoryEnabled = value
	}
	return nil
}

func (g *memorySettingsGateway) UpdateDataBaseDir(context.Context, string) error { return nil }

func (g *memorySettingsGateway) updatesSnapshot() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.updates
}

func waitMemorySettings(t *testing.T, controller *MemorySettingsController, condition func(MemorySettingsSnapshot) bool) MemorySettingsSnapshot {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		snapshot := controller.Snapshot()
		if condition(snapshot) {
			return snapshot
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待 Memory 投影超时: %+v", controller.Snapshot())
	return MemorySettingsSnapshot{}
}

func memoryWorkspacesFixture() []contracts.ProjectMemoryWorkspaceSummary {
	return []contracts.ProjectMemoryWorkspaceSummary{
		{
			ID: "ws-1", Label: "ws one", UpdatedAt: 200,
			Files: []contracts.ProjectMemoryFileSummary{
				{Name: "MEMORY.md", Path: "/root/ws-1/memory/MEMORY.md", Kind: contracts.ProjectMemoryKindIndex, Size: 10, UpdatedAt: 200},
				{Name: "note.md", Path: "/root/ws-1/memory/note.md", Kind: contracts.ProjectMemoryKindItem, Size: 0, UpdatedAt: 100},
			},
		},
		{
			ID: "ws-2", Label: "ws two", UpdatedAt: 100,
			Files: []contracts.ProjectMemoryFileSummary{
				{Name: "MEMORY.md", Path: "/root/ws-2/memory/MEMORY.md", Kind: contracts.ProjectMemoryKindIndex, Size: 5, UpdatedAt: 100},
			},
		},
	}
}

func memoryRootsFixture() contracts.ProjectMemoryRootsDescription {
	return contracts.ProjectMemoryRootsDescription{
		ActiveRootPath: "/data/cli/memories/projects",
		InactiveRoots: []contracts.ProjectMemoryInactiveRootSummary{
			{RootID: contracts.ProjectMemoryRootHome, Path: "/home/u/.zcode/cli/memories/projects", WorkspaceCount: 1, FileCount: 1},
		},
	}
}

func cloneProjectMemoryWorkspacesForTest(source []contracts.ProjectMemoryWorkspaceSummary) []contracts.ProjectMemoryWorkspaceSummary {
	if source == nil {
		return nil
	}
	cloned := make([]contracts.ProjectMemoryWorkspaceSummary, len(source))
	for index := range source {
		cloned[index] = source[index]
		cloned[index].Files = append([]contracts.ProjectMemoryFileSummary(nil), source[index].Files...)
	}
	return cloned
}
