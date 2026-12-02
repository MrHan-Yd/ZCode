package workbench

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

func TestGitUnavailableStillOpensLegacySidePane(t *testing.T) {
	deps := testLayoutDeps(t)
	view := New(deps)
	tester := ui.NewTester(view.Content, 1100, 760)
	tester.Frame()
	gitUIClick(t, tester, "打开Git")
	key := deps.Workspaces.Scopes()[0].Key()
	if state := deps.Layout.SidePane(key); state == nil || state.ActiveTabID != "git" {
		t.Fatal("Git should open without a provider")
	}
	if !tester.HasText("Git 服务未连接，当前为只读不可用状态。") {
		t.Fatalf("missing unavailable message: %v", tester.Texts())
	}
	if tester.HasText("提交并推送") {
		t.Fatal("unavailable Git must not expose enabled writes")
	}
}

func TestGitSourcesSearchDiffAndCopyUseActualPort(t *testing.T) {
	service := newGitUIService()
	view, tester, controller, key := setupGitUI(t, service)
	gitUIOpen(t, tester, controller, key)
	gitUIClick(t, tester, "搜索 Git 文件")
	tester.Type("README")
	tester.Frame()
	if tester.HasText("partial.go") || !tester.HasText("README.md") {
		t.Fatalf("search did not filter files: %v", tester.Texts())
	}
	gitUIClick(t, tester, "复制路径 README.md")
	tester.Frame()
	if tester.Clipboard() != "/tmp/layout-workspace/README.md" {
		t.Fatalf("copy path: %q", tester.Clipboard())
	}
	gitUIClick(t, tester, "展开差异 README.md")
	gitUIWait(t, tester, func() bool {
		return controller.Diff(key, contracts.GitSourceUnstaged, "/tmp/layout-workspace/README.md").Result.Availability != ""
	})
	if !tester.HasText("+new line") || !tester.HasText("-old line") {
		t.Fatalf("actual unified patch missing: %v", tester.Texts())
	}
	gitUIClick(t, tester, "复制差异 README.md")
	tester.Frame()
	if !strings.Contains(tester.Clipboard(), "@@ -1 +1 @@") {
		t.Fatalf("patch copy missing: %q", tester.Clipboard())
	}
	calls := service.history("diff")
	if len(calls) != 1 || calls[0].source != contracts.GitSourceUnstaged {
		t.Fatalf("diff source: %#v", calls)
	}
	gitUIClick(t, tester, "暂存 README.md")
	gitUIWait(t, tester, func() bool {
		return len(service.history("stage")) == 1 && controller.View(key).Busy == "" && !controller.View(key).Loading
	})
	if paths := service.history("stage")[0].paths; len(paths) != 1 || paths[0] != "/tmp/layout-workspace/README.md" {
		t.Fatalf("stage scope: %v", paths)
	}
	view.gitState(key).search = ""
	gitUIClick(t, tester, "Git源 staged")
	gitUIClick(t, tester, "取消暂存 partial.go")
	gitUIWait(t, tester, func() bool {
		return len(service.history("unstage")) == 1 && controller.View(key).Busy == "" && !controller.View(key).Loading
	})
	if tester.HasText("丢弃更改 partial.go") {
		t.Fatal("staged source must never expose discard")
	}
	gitUIClick(t, tester, "Git源 branch")
	if !tester.HasText("只读数据源") {
		t.Fatal("branch comparison must be read-only")
	}
	gitUIClick(t, tester, "暂存 branch.go")
	if len(service.history("stage")) != 1 {
		t.Fatal("read-only branch action reached the port")
	}
	gitUIClick(t, tester, "Git源 last-turn")
	if !tester.HasText("上一轮更改目前为空") {
		t.Fatal("last-turn must remain honestly dormant")
	}
}

func TestGitDiscardCancelAndConfirmFreezeSingleTrackedFile(t *testing.T) {
	service := newGitUIService()
	_, tester, controller, key := setupGitUI(t, service)
	gitUIOpen(t, tester, controller, key)
	gitUIClick(t, tester, "丢弃更改 new.go")
	if controller.View(key).Discard != nil {
		t.Fatal("untracked added file must not create discard intent")
	}
	gitUIClick(t, tester, "丢弃更改 README.md")
	if intent := controller.View(key).Discard; intent == nil || intent.Source != contracts.GitSourceUnstaged || intent.Path != "/tmp/layout-workspace/README.md" {
		t.Fatalf("discard intent: %+v", intent)
	}
	gitUIClick(t, tester, "取消丢弃")
	if len(service.history("discard")) != 0 || controller.View(key).Discard != nil {
		t.Fatal("cancel must send no discard")
	}
	gitUIClick(t, tester, "丢弃更改 README.md")
	gitUIClick(t, tester, "确认丢弃")
	gitUIWait(t, tester, func() bool { return len(service.history("discard")) == 1 && controller.View(key).Busy == "" })
	call := service.history("discard")[0]
	if call.includeUntracked || len(call.paths) != 1 || call.paths[0] != "/tmp/layout-workspace/README.md" {
		t.Fatalf("discard scope: %+v", call)
	}
}

func TestGitNetworkRequiresFinalConfirmation(t *testing.T) {
	service := newGitUIService()
	service.result.Summary.IsDirty = false
	service.result.StagedChanges, service.result.UnstagedChanges = nil, nil
	_, tester, controller, key := setupGitUI(t, service)
	gitUIOpen(t, tester, controller, key)
	gitUIMenu(t, tester, "推送")
	if len(service.history("push")) != 0 {
		t.Fatal("opening push confirmation already wrote")
	}
	gitUIClick(t, tester, "取消网络操作")
	if len(service.history("push")) != 0 {
		t.Fatal("cancel push wrote")
	}
	gitUIMenu(t, tester, "推送")
	gitUIClick(t, tester, "确认推送")
	gitUIWait(t, tester, func() bool {
		return len(service.history("push")) == 1 && controller.View(key).Busy == "" && !controller.View(key).Loading
	})
	gitUIMenu(t, tester, "拉取")
	if len(service.history("pull")) != 0 {
		t.Fatal("opening pull confirmation already wrote")
	}
	gitUIClick(t, tester, "确认拉取")
	gitUIWait(t, tester, func() bool { return len(service.history("pull")) == 1 && controller.View(key).Busy == "" })
}

func TestGitCommitEmptyMessageGeneratesThenCommits(t *testing.T) {
	service := newGitUIService()
	_, tester, controller, key := setupGitUI(t, service)
	gitUIOpen(t, tester, controller, key)
	gitUIMenu(t, tester, "提交")
	gitUIWait(t, tester, func() bool { return !controller.View(key).Commit.Loading && len(controller.View(key).Commit.Files) > 0 })
	// 原版空消息提交会先生成再继续提交；原生保持同一显式点击触发的顺序。
	gitUIClick(t, tester, "确认提交")
	gitUIWait(t, tester, func() bool { return len(service.history("commit")) == 1 && controller.View(key).Busy == "" })
	generated := service.history("generate")
	committed := service.history("commit")
	if len(generated) != 1 || committed[0].commit.Message != "generated message" {
		t.Fatalf("空消息应先生成再提交: generated=%d commit=%+v", len(generated), committed)
	}
}

func TestGitBranchProtectionAndIndependentWorkspaceAssist(t *testing.T) {
	service := newGitUIService()
	service.blocked = true
	_, tester, controller, key := setupGitUI(t, service)
	gitUIOpen(t, tester, controller, key)
	gitUIMenu(t, tester, "分支")
	gitUIWait(t, tester, func() bool {
		return !controller.View(key).BranchesLoading && controller.View(key).Branches.HeadRefType != ""
	})
	gitUIClick(t, tester, "切换分支 feature")
	gitUIWait(t, tester, func() bool {
		return len(controller.View(key).BranchIssues) == 1 && controller.View(key).Busy == "" && !controller.View(key).Loading
	})
	if !tester.HasText("tracked changes block switching") || !tester.HasText("README.md") {
		t.Fatalf("structured issues missing: %v", tester.Texts())
	}
	gitUIClick(t, tester, "先提交工作区再切换")
	if !controller.View(key).Commit.BranchAssist || !tester.HasText("全工作区与索引提交辅助") {
		t.Fatalf("assist must identify different scope: %v", tester.Texts())
	}
	if len(service.history("commit")) != 0 {
		t.Fatal("opening assist must not commit")
	}
	gitUIClick(t, tester, "关闭提交")
}

func TestGitGraphUsesRealRowsFiltersPagesAndMetadata(t *testing.T) {
	service := newGitUIService()
	view, tester, controller, key := setupGitUI(t, service)
	gitUIOpen(t, tester, controller, key)
	gitUIMenu(t, tester, "图谱")
	gitUIWait(t, tester, func() bool {
		return len(controller.View(key).Graph.Commits) == 2 && !controller.View(key).Graph.Loading
	})
	if !tester.HasText("merge subject") || !tester.HasText("side subject") {
		t.Fatalf("graph DTO rows missing: %v", tester.Texts())
	}
	gitUIClick(t, tester, "查看提交 merge")
	if controller.View(key).Graph.SelectedHash != "merge" || !tester.HasText("父提交：parent, side") {
		t.Fatalf("metadata detail missing: %v", tester.Texts())
	}
	gitUIClick(t, tester, "加载更多提交")
	gitUIWait(t, tester, func() bool {
		return len(controller.View(key).Graph.Commits) == 3 && !controller.View(key).Graph.Loading
	})
	if call := service.history("graph")[1]; call.query.Cursor != "next-page" || call.query.Skip != 2 {
		t.Fatalf("page cursor lost: %+v", call.query)
	}
	gitUIClick(t, tester, "搜索 Git 历史")
	tester.Type("merge")
	tester.Frame()
	gitUIClick(t, tester, "正则搜索")
	gitUIClick(t, tester, "区分大小写")
	state := view.gitState(key)
	state.graphBranch = "main"
	state.graphAuthor = "Test Author <test@example.invalid>"
	state.graphDate = "7 天"
	gitUIClick(t, tester, "应用图谱过滤")
	gitUIWait(t, tester, func() bool { return len(service.history("graph")) >= 3 && !controller.View(key).Graph.Loading })
	calls := service.history("graph")
	filters := calls[len(calls)-1].query.Filters
	if filters.Search == nil || filters.Search.Value != "merge" || filters.Search.Mode != "regex" || !filters.Search.CaseSensitive || filters.BranchRef != "refs/heads/main" || filters.Author == nil || filters.Date == nil || filters.Date.FromMs == nil {
		t.Fatalf("filters lost: %+v", filters)
	}
	if controller.View(key).Graph.SelectedHash != "" {
		t.Fatal("new query must clear old selected detail")
	}
}
