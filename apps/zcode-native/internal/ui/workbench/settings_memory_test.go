package workbench

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

func TestSettingsNavigationMarksMemoryAndPromptLibraryImplemented(t *testing.T) {
	want := map[string]string{
		"memory":        "agentCapabilities",
		"promptLibrary": "agentCapabilities",
	}
	for _, section := range contracts.SettingsSections() {
		group, ok := want[section.ID]
		if !ok {
			continue
		}
		if !section.Implemented {
			t.Fatalf("%s 分区应标记为 Implemented", section.ID)
		}
		if section.GroupID != group {
			t.Fatalf("%s 分区分组变化: %s", section.ID, section.GroupID)
		}
		delete(want, section.ID)
	}
	if len(want) != 0 {
		t.Fatalf("缺少导航分区: %v", want)
	}
	for _, section := range contracts.SettingsSections() {
		if section.ID == "usage" && section.Implemented {
			t.Fatal("未交付分区不应被标记为 Implemented")
		}
	}
}

// ---- 共用 fake ----

type wbOnboardingFake struct {
	mu    sync.Mutex
	calls []bool
}

func (f *wbOnboardingFake) UpdateRecordPreferences(_ context.Context, memoryEnabled bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, memoryEnabled)
	return nil
}

func (f *wbOnboardingFake) snapshot() []bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]bool(nil), f.calls...)
}

type wbMemoryFake struct {
	mu sync.Mutex

	workspaces []contracts.ProjectMemoryWorkspaceSummary
	roots      contracts.ProjectMemoryRootsDescription
	content    contracts.ProjectMemoryFileContent

	listCalls   int
	rootsCalls  int
	readCalls   int
	deleteCalls int
	reads       []string
	deletes     []string
}

func (f *wbMemoryFake) ListProjectMemories(context.Context) ([]contracts.ProjectMemoryWorkspaceSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls++
	out := make([]contracts.ProjectMemoryWorkspaceSummary, len(f.workspaces))
	copy(out, f.workspaces)
	for index := range out {
		out[index].Files = append([]contracts.ProjectMemoryFileSummary(nil), f.workspaces[index].Files...)
	}
	return out, nil
}

func (f *wbMemoryFake) DescribeProjectMemoryRoots(context.Context) (contracts.ProjectMemoryRootsDescription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rootsCalls++
	return f.roots, nil
}

func (f *wbMemoryFake) ReadProjectMemoryFile(_ context.Context, workspaceID, fileName string) (contracts.ProjectMemoryFileContent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readCalls++
	f.reads = append(f.reads, workspaceID+"/"+fileName)
	return f.content, nil
}

func (f *wbMemoryFake) DeleteProjectMemoryFile(_ context.Context, workspaceID, fileName string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleteCalls++
	f.deletes = append(f.deletes, workspaceID+"/"+fileName)
	for index := range f.workspaces {
		if f.workspaces[index].ID != workspaceID {
			continue
		}
		files := f.workspaces[index].Files[:0]
		for _, file := range f.workspaces[index].Files {
			if file.Name != fileName {
				files = append(files, file)
			}
		}
		f.workspaces[index].Files = files
	}
	return nil
}

func (f *wbMemoryFake) counts() (list, roots, read, del int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listCalls, f.rootsCalls, f.readCalls, f.deleteCalls
}

func memoryFakeFixture() *wbMemoryFake {
	return &wbMemoryFake{
		workspaces: []contracts.ProjectMemoryWorkspaceSummary{
			{
				ID: "ws-1", Label: "alpha", UpdatedAt: 1700000000000,
				Files: []contracts.ProjectMemoryFileSummary{
					{Name: "MEMORY.md", Path: "/mem/ws-1/MEMORY.md", Kind: contracts.ProjectMemoryKindIndex, Size: 12, UpdatedAt: 1700000000000},
					{Name: "notes.md", Path: "/mem/ws-1/notes.md", Kind: contracts.ProjectMemoryKindItem, Size: 34, UpdatedAt: 1700000001000},
				},
			},
			{ID: "ws-2", Label: "beta", UpdatedAt: 1700000002000, Files: nil},
		},
		roots: contracts.ProjectMemoryRootsDescription{
			ActiveRootPath: "/data/memories/projects",
			InactiveRoots: []contracts.ProjectMemoryInactiveRootSummary{
				{RootID: contracts.ProjectMemoryRootHome, Path: "/home/u/.zcode/memories/projects", WorkspaceCount: 2, FileCount: 3},
			},
		},
		content: contracts.ProjectMemoryFileContent{Content: "# memory body", UpdatedAt: 1700000003000},
	}
}

type memoryUITest struct {
	view     *View
	tester   *ui.Tester
	settings *app.SettingsController
	gateway  *wbSettingsGateway
	memory   *app.MemorySettingsController
	api      *wbMemoryFake
	onboard  *wbOnboardingFake
}

func newMemoryUITest(t *testing.T, enabled bool) *memoryUITest {
	t.Helper()
	settings, gateway, _ := newSettingsController(t)
	gateway.mu.Lock()
	gateway.value.MemoryEnabled = enabled
	gateway.mu.Unlock()
	settings.Load()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if settings.Snapshot().Loaded && settings.Snapshot().Settings.MemoryEnabled == enabled {
			break
		}
		time.Sleep(time.Millisecond)
	}
	api := memoryFakeFixture()
	onboard := &wbOnboardingFake{}
	deps := testDeps()
	deps.Settings = settings
	deps.Memory = app.NewMemorySettingsController(api, onboard, settings, nil)
	view := New(deps)
	view.openSettings("memory")
	tester := ui.NewTester(view.Content, 1280, 2000)
	tester.Frame()
	return &memoryUITest{view: view, tester: tester, settings: settings, gateway: gateway, memory: deps.Memory, api: api, onboard: onboard}
}

func (c *memoryUITest) close() {
	c.memory.Close()
	c.settings.Close()
}

func TestMemorySettingsDisabledDoesNotLoadCatalog(t *testing.T) {
	c := newMemoryUITest(t, false)
	defer c.close()
	waitWorkbenchCondition(t, c.tester, func() bool { return !c.settings.Snapshot().Saving })
	if !c.tester.HasText("记忆未启用，项目记忆不会参与上下文注入。") {
		t.Fatalf("关闭态说明缺失: %v", c.tester.Texts())
	}
	if c.tester.HasText("记忆已启用") {
		t.Fatal("关闭态不得宣称已参与注入")
	}
	if list, _, _, _ := c.api.counts(); list != 0 {
		t.Fatalf("关闭时不得加载 catalog，实际 %d 次", list)
	}
	if err := c.tester.Click("切换记忆开关"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool {
		list, _, _, _ := c.api.counts()
		return c.settings.Snapshot().Settings.MemoryEnabled && list > 0 && c.memory.Snapshot().Loaded
	})
	for _, text := range []string{"alpha", "MEMORY.md", "记忆已启用"} {
		if !c.tester.HasText(text) {
			t.Fatalf("开启后缺少 %q: %v", text, c.tester.Texts())
		}
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return len(c.onboard.snapshot()) == 1 })
}

func TestMemorySettingsToggleDisabledBeforeSettingsLoad(t *testing.T) {
	api := memoryFakeFixture()
	deps := testDeps()
	settings := app.NewSettingsController(&wbSettingsGateway{value: contracts.DefaultAppSettings()}, &wbPrefStore{value: contracts.DefaultClientPreferences()}, nil)
	deps.Settings = settings
	deps.Memory = app.NewMemorySettingsController(api, &wbOnboardingFake{}, settings, nil)
	view := New(deps)
	view.state.settings.open = true
	view.state.settings.section = "memory"
	tester := ui.NewTester(view.Content, 1280, 900)
	tester.Frame()
	info, ok := tester.Access("切换记忆开关")
	if !ok || !info.Disabled {
		t.Fatalf("设置未加载时开关应禁用: %+v", info)
	}
	if list, _, _, _ := api.counts(); list != 0 {
		t.Fatal("设置未加载时不得加载 catalog")
	}
	settings.Close()
}

func TestMemorySettingsCatalogPreviewDeleteAndInactiveRoots(t *testing.T) {
	c := newMemoryUITest(t, true)
	defer c.close()
	waitWorkbenchCondition(t, c.tester, func() bool { return c.memory.Snapshot().Loaded })
	for _, text := range []string{
		"alpha", "beta", "MEMORY.md", "notes.md", "索引", "12 B",
		"/data/memories/projects", "/home/u/.zcode/memories/projects",
		"2 个 workspace", "3 个文件", "不会自动复制",
	} {
		if !c.tester.HasText(text) {
			t.Fatalf("记忆列表缺少 %q: %v", text, c.tester.Texts())
		}
	}
	if err := c.tester.Click("查看记忆文件 MEMORY.md"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return c.tester.HasText("# memory body") })
	if !c.tester.HasText("只读正文") {
		t.Fatal("预览应标明只读正文")
	}
	if err := c.tester.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	// 删除取消不得发 RPC。
	if err := c.tester.Click("删除记忆文件 notes.md"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	for _, text := range []string{"确定删除 notes.md？", "不可恢复"} {
		if !c.tester.HasText(text) {
			t.Fatalf("删除确认缺少 %q", text)
		}
	}
	if err := c.tester.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, del := c.api.counts(); del != 0 {
		t.Fatalf("取消后不得删除，实际 %d", del)
	}
	// 确认后重读 catalog。
	if err := c.tester.Click("删除记忆文件 notes.md"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if err := c.tester.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool {
		_, _, _, del := c.api.counts()
		return del == 1
	})
	waitWorkbenchCondition(t, c.tester, func() bool { return !c.tester.HasText("notes.md") })
}

// ---- Prompt library ----
