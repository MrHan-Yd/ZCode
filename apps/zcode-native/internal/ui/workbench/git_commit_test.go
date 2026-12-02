package workbench

import (
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

func TestGitCommitAlwaysListsOneFileAndPreservesHumanDraft(t *testing.T) {
	service := newGitUIService()
	service.result.StagedChanges = nil
	service.result.UnstagedChanges = []contracts.GitFileChange{gitUIFile("README.md", "unstaged")}
	_, tester, controller, key := setupGitUI(t, service)
	gitUIOpen(t, tester, controller, key)
	gitUIMenu(t, tester, "提交")
	gitUIWait(t, tester, func() bool {
		return !controller.View(key).Commit.Loading && len(controller.View(key).Commit.Files) == 1
	})
	if !tester.HasText("本次提交文件") || !tester.HasText("README.md") {
		t.Fatalf("one file still needs a visible checklist: %v", tester.Texts())
	}
	gitUIClick(t, tester, "提交信息")
	tester.Type("human message")
	tester.Frame()
	gitUIClick(t, tester, "关闭提交")
	gitUIMenu(t, tester, "提交")
	gitUIWait(t, tester, func() bool { return !controller.View(key).Commit.Loading })
	if controller.View(key).Commit.Message != "human message" {
		t.Fatalf("closing lost human draft: %q", controller.View(key).Commit.Message)
	}
}

func TestGitCommitExcludePartialStagingAndExplicitCommitPush(t *testing.T) {
	service := newGitUIService()
	view, tester, controller, key := setupGitUI(t, service)
	draftScope, _ := view.draftScopeFor(contracts.PrimaryPaneID, "")
	view.deps.Drafts.Update(draftScope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.ModelSelection = &contracts.DraftModelSelection{ProviderID: "composer", ModelID: "composer-model"}
		return draft
	})
	gitUIOpen(t, tester, controller, key)
	gitUIMenu(t, tester, "提交")
	gitUIWait(t, tester, func() bool {
		return !controller.View(key).Commit.Loading && len(controller.View(key).Commit.Files) == 3
	})
	if !tester.HasText("部分暂存：只提交索引内容，未暂存余量保留") {
		t.Fatal("missing partial staging warning")
	}
	if controller.View(key).Commit.Selection == nil || controller.View(key).Commit.Selection.ModelID != "composer-model" {
		t.Fatal("commit model must initially capture focused composer")
	}
	gitUIClick(t, tester, "选择提交文件 README.md")
	gitUIClick(t, tester, "选择提交文件 new.go")
	gitUIClick(t, tester, "提交信息")
	tester.Type("keep unstaged remainder")
	tester.Frame()
	gitUIClick(t, tester, "提交并推送")
	gitUIWait(t, tester, func() bool {
		return len(service.history("commit")) == 1 && len(service.history("push")) == 1 && controller.View(key).Busy == ""
	})
	call := service.history("commit")[0]
	if !call.commit.StagedOnly || len(call.commit.Paths) != 1 || !strings.HasSuffix(call.commit.Paths[0], "/partial.go") {
		t.Fatalf("excluded or worktree remainder committed: %+v", call.commit)
	}
	if len(service.history("stage")) != 0 {
		t.Fatal("partially staged path must not stage its worktree remainder")
	}
	draft, _, _ := view.deps.Drafts.SnapshotWithRevision(draftScope)
	if draft.ModelSelection.ModelID != "composer-model" {
		t.Fatal("commit changed composer model")
	}
}

func TestGitAIModelSelectionIsIndependentAndCancelRejectsLateMessage(t *testing.T) {
	service := newGitUIService()
	service.generateGate = make(chan struct{})
	_, tester, controller, key := setupGitUI(t, service)
	gitUIOpen(t, tester, controller, key)
	gitUIMenu(t, tester, "提交")
	gitUIWait(t, tester, func() bool { return !controller.View(key).Commit.Loading && len(controller.View(key).Commit.Files) > 0 })
	gitUIClick(t, tester, "Git 提交模型")
	gitUIClick(t, tester, "Fake / commit-model")
	gitUIClick(t, tester, "选择提交文件 README.md")
	gitUIClick(t, tester, "生成提交信息")
	gitUIWait(t, tester, func() bool { return len(service.history("generate")) == 1 })
	call := service.history("generate")[0]
	if len(call.generate.CurrentSessionFilePaths) != 0 {
		t.Fatal("dormant original summary must not derive session scope from visible rows")
	}
	if call.generate.Selection == nil || call.generate.Selection.ModelID != "commit-model" || len(call.generate.ExcludePaths) != 1 || len(call.generate.StagedPaths) != 1 {
		t.Fatalf("generation scope/model differ from checklist: %+v", call.generate)
	}
	gitUIClick(t, tester, "取消生成")
	gitUIClick(t, tester, "提交信息")
	tester.Type("human after cancel")
	tester.Frame()
	close(service.generateGate)
	gitUIWait(t, tester, func() bool { return !controller.View(key).Commit.Generating })
	if controller.View(key).Commit.Message != "human after cancel" {
		t.Fatalf("late generation overwrote human input: %q", controller.View(key).Commit.Message)
	}
}

func TestGitCommitAllNoneDisablesSubmitAndGeneration(t *testing.T) {
	service := newGitUIService()
	_, tester, controller, key := setupGitUI(t, service)
	gitUIOpen(t, tester, controller, key)
	gitUIMenu(t, tester, "提交")
	gitUIWait(t, tester, func() bool { return !controller.View(key).Commit.Loading })
	gitUIClick(t, tester, "全不选提交文件")
	gitUIClick(t, tester, "生成提交信息")
	gitUIClick(t, tester, "确认提交")
	if len(service.history("generate")) != 0 || len(service.history("commit")) != 0 {
		t.Fatal("empty checklist reached write/generation ports")
	}
	gitUIClick(t, tester, "全选提交文件")
	if count := len(contracts.ResolveGitCommitMode(controller.View(key).Commit.Files, controller.View(key).Commit.Excluded).Paths); count != 3 {
		t.Fatalf("all selected: %d", count)
	}
}
