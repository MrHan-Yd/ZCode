package workbench

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

type fileBrowserTestSource struct {
	dirs     map[string][]contracts.FileNode
	texts    map[string]string
	images   map[string]contracts.FileMediaPreview
	pdfs     map[string][]byte
	searched []contracts.FileEntry
}

func (s *fileBrowserTestSource) ReadDir(_ context.Context, path string, _ bool) ([]contracts.FileNode, error) {
	return s.dirs[path], nil
}

func (s *fileBrowserTestSource) StatFile(_ context.Context, path string) (contracts.FileStat, error) {
	if data, ok := s.pdfs[path]; ok {
		return contracts.FileStat{Path: path, Type: "file", Size: int64(len(data))}, nil
	}
	return contracts.FileStat{Path: path, Type: "file"}, nil
}

func (s *fileBrowserTestSource) ReadFileRange(_ context.Context, path string, offset int64, length int) ([]byte, error) {
	data := s.pdfs[path]
	if offset < 0 || offset >= int64(len(data)) {
		return nil, nil
	}
	end := offset + int64(length)
	if end > int64(len(data)) {
		end = int64(len(data))
	}
	return append([]byte(nil), data[offset:end]...), nil
}

func (s *fileBrowserTestSource) ReadTextFile(_ context.Context, path string, _, _ int) (contracts.FileTextSlice, error) {
	content, ok := s.texts[path]
	if !ok {
		return contracts.FileTextSlice{Path: path, Content: ""}, nil
	}
	return contracts.FileTextSlice{
		Path: path, Content: content, BytesRead: len(content), TotalBytes: int64(len(content)),
	}, nil
}

func (s *fileBrowserTestSource) ReadMediaPreview(_ context.Context, path string, _ int) (contracts.FileMediaPreview, error) {
	preview, ok := s.images[path]
	if !ok {
		return contracts.FileMediaPreview{}, fmt.Errorf("no such file: %s", path)
	}
	return preview, nil
}

func (s *fileBrowserTestSource) SearchWorkspaceFiles(context.Context, string, string, string, int) ([]contracts.FileEntry, error) {
	return s.searched, nil
}

func setupFileView(t *testing.T) (*View, *ui.Tester, contracts.WorkspaceScope, *fileBrowserTestSource, *app.FileTreeController, *app.FilePreviewController) {
	t.Helper()
	source := &fileBrowserTestSource{
		dirs: map[string][]contracts.FileNode{
			draftTestWorkspace: {
				{Name: "src", Path: draftTestWorkspace + "/src", Type: "directory"},
				{Name: "a.txt", Path: draftTestWorkspace + "/a.txt", Type: "file"},
			},
			draftTestWorkspace + "/src": {
				{Name: "b.go", Path: draftTestWorkspace + "/src/b.go", Type: "file"},
			},
		},
		texts: map[string]string{
			draftTestWorkspace + "/src/b.go": "package main\n\nfunc main() {}\n",
		},
		searched: []contracts.FileEntry{
			{Name: "b.go", Path: draftTestWorkspace + "/src/b.go", RelativePath: "src/b.go", Type: "file"},
		},
	}
	deps := testDeps()
	scope := contracts.WorkspaceScope{
		WorkspacePath:    draftTestWorkspace,
		WorkspacePurpose: contracts.WorkspacePurposeProject,
	}
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatalf("登记 workspace 失败: %v", err)
	}
	files := app.NewFileTreeController(source, nil, nil)
	preview := app.NewFilePreviewController(source, nil, nil, nil, nil)
	deps.Files = files
	deps.Preview = preview
	view := New(deps)
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	return view, tester, scope, source, files, preview
}

func waitFileViewRows(t *testing.T, files *app.FileTreeController, key string, count int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(files.View(key).Rows) == count {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("文件树行数未达到 %d: %#v", count, files.View(key).Rows)
}

func TestFileTreeSidebarRendersAndExpands(t *testing.T) {
	_, tester, scope, _, files, preview := setupFileView(t)
	defer files.Close()
	defer preview.Close()
	if err := tester.Click("文件"); err != nil {
		t.Fatalf("切换到文件视图失败: %v", err)
	}
	tester.Frame()
	key := scope.Key()
	waitFileViewRows(t, files, key, 2)
	waitWorkbenchText(t, tester, "src")
	for _, label := range []string{"任务", "刷新", "资源管理器", "搜索文件"} {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("文件视图缺少 %q", label)
		}
	}
	if err := tester.Click("src"); err != nil {
		t.Fatalf("点击目录失败: %v", err)
	}
	tester.Frame()
	waitFileViewRows(t, files, key, 3)
	waitWorkbenchText(t, tester, "b.go")
}

func TestFileTreeSidebarOpensPreviewTab(t *testing.T) {
	view, tester, scope, _, files, preview := setupFileView(t)
	defer files.Close()
	defer preview.Close()
	if err := tester.Click("文件"); err != nil {
		t.Fatalf("切换文件视图失败: %v", err)
	}
	tester.Frame()
	waitFileViewRows(t, files, scope.Key(), 2)
	waitWorkbenchText(t, tester, "a.txt")
	if err := tester.Click("a.txt"); err != nil {
		t.Fatalf("点击文件失败: %v", err)
	}
	tester.Frame()
	waitWorkbenchText(t, tester, "文件为空。")
	state := view.deps.Layout.SidePane(scope.Key())
	if state == nil || len(state.Tabs) != 1 || state.Tabs[0].Type != contracts.SidePaneCodeViewer {
		t.Fatalf("应打开 code-viewer 标签: %#v", state)
	}
	if state.Tabs[0].SourcePath != scope.WorkspacePath+"/a.txt" {
		t.Fatalf("标签来源 = %q", state.Tabs[0].SourcePath)
	}
	// 同一路径重复打开应复用标签。
	view.openFilePreview(scope, scope.WorkspacePath+"/a.txt", 0)
	tester.Frame()
	if state := view.deps.Layout.SidePane(scope.Key()); state == nil || len(state.Tabs) != 1 {
		t.Fatalf("同一路径不应创建第二个标签: %#v", state)
	}
}

func TestFilePreviewCommentJoinsDraftReference(t *testing.T) {
	view, tester, scope, _, files, preview := setupFileView(t)
	defer files.Close()
	defer preview.Close()
	path := scope.WorkspacePath + "/src/b.go"
	view.openFilePreview(scope, path, 2)
	tester.Frame()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if preview.View(scope.Key(), path).Loaded {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !preview.View(scope.Key(), path).Loaded {
		t.Fatal("预览未加载")
	}
	waitWorkbenchText(t, tester, "func main() {}")
	tab := contracts.SidePaneTab{
		ID: "code-viewer:" + scope.Key() + ":" + path, Type: contracts.SidePaneCodeViewer,
		WorkspaceKey: scope.Key(), SourcePath: path,
	}
	view.selectCodeLine(tab, contracts.PreviewSourceFile, 3, false)
	tester.Frame()
	waitWorkbenchText(t, tester, "已选择第 3-3 行")
	view.addPreviewComment(tab, scope, contracts.PreviewSourceFile, "这里需要确认")
	tester.Frame()
	draftScope := contracts.NewDraftScope(contracts.PaneWorkspaceScope{
		WorkspacePath: scope.WorkspacePath,
	}, "")
	draft := view.deps.Drafts.Snapshot(draftScope)
	if len(draft.References) != 1 {
		t.Fatalf("草稿引用 = %#v", draft.References)
	}
	reference := draft.References[0]
	if reference.Kind != contracts.ReferenceKindCodeComment || reference.Context == nil {
		t.Fatalf("引用类型 = %+v", reference)
	}
	if reference.Context.StartLine != 3 || reference.Context.Comment != "这里需要确认" ||
		reference.Context.SelectedText != "func main() {}" {
		t.Fatalf("引用内容 = %+v", reference.Context)
	}
	// 发送尾块沿用 ND13 的四类上下文格式。
	prompt := contracts.BuildPromptWithContextReferences("请修复", draft.References)
	for _, part := range []string{"# Code comments:", "Lines: 3", "Comment:\n这里需要确认"} {
		if !strings.Contains(prompt, part) {
			t.Fatalf("提示词尾块缺少 %q: %q", part, prompt)
		}
	}
}

func TestFileTreeSearchUsesHostResults(t *testing.T) {
	view, tester, scope, _, files, preview := setupFileView(t)
	defer files.Close()
	defer preview.Close()
	if err := tester.Click("文件"); err != nil {
		t.Fatalf("切换文件视图失败: %v", err)
	}
	tester.Frame()
	waitFileViewRows(t, files, scope.Key(), 2)
	view.state.files.search = "main"
	tester.Frame()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(files.View(scope.Key()).SearchRows) == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	tester.Frame()
	waitWorkbenchText(t, tester, "src/b.go")
	waitWorkbenchText(t, tester, "1 个匹配")
}
