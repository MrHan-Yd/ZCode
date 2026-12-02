package workbench

import (
	"testing"

	"zcode-native/internal/contracts"
)

type fileTreeGitUIProvider struct {
	snapshot contracts.GitFileChangesSnapshot
}

func (p *fileTreeGitUIProvider) FileChangesSnapshot(contracts.WorkspaceScope) contracts.GitFileChangesSnapshot {
	return p.snapshot
}

func TestFileTreeGitDecorationsDeletedAndChangedToggle(t *testing.T) {
	view, tester, scope, _, files, preview := setupFileView(t)
	defer files.Close()
	defer preview.Close()
	provider := &fileTreeGitUIProvider{snapshot: contracts.GitFileChangesSnapshot{Available: true, Revision: 1, Changes: []contracts.GitFileChange{
		{Path: scope.WorkspacePath + "/a.txt", Kind: "modified"},
		{Path: scope.WorkspacePath + "/deleted.txt", Kind: "deleted"},
	}}}
	files.SetChangeSource(provider)
	gitUIClick(t, tester, "文件")
	waitFileViewRows(t, files, scope.Key(), 3)
	tester.Frame()
	if !tester.HasText("已删除") {
		t.Fatalf("删除状态缺失: %v", tester.Texts())
	}
	gitUIClick(t, tester, "deleted.txt")
	if pane := view.deps.Layout.SidePane(scope.Key()); pane != nil && len(pane.Tabs) > 0 {
		t.Fatal("不能读取已删除文件作代码预览")
	}
	gitUIClick(t, tester, "仅看变更")
	if !files.View(scope.Key()).OnlyChanged || len(files.View(scope.Key()).Rows) != 2 {
		t.Fatal("仅看变更未接唯一 owner 投影")
	}
	if tester.HasText("src") {
		t.Fatal("未变更目录应隐藏")
	}
}

func TestFileTreeGitFailureKeepsOrdinaryRows(t *testing.T) {
	_, tester, scope, _, files, preview := setupFileView(t)
	defer files.Close()
	defer preview.Close()
	provider := &fileTreeGitUIProvider{snapshot: contracts.GitFileChangesSnapshot{Available: true, Error: "Git unavailable"}}
	files.SetChangeSource(provider)
	gitUIClick(t, tester, "文件")
	waitFileViewRows(t, files, scope.Key(), 2)
	tester.Frame()
	if !tester.HasText("Git 变更读取失败：Git unavailable") {
		t.Fatalf("真实 Git 错误缺失: %v", tester.Texts())
	}
	if !tester.HasText("a.txt") || !tester.HasText("src") {
		t.Fatal("Git 失败不能伪造成无文件")
	}
}
