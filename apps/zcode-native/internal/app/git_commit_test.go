package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

func TestGitCommitSelectedPartialStagingOnly(t *testing.T) {
	f := &fakeGitService{refresh: func(context.Context, contracts.GitTarget) (contracts.GitRefreshResult, error) {
		result := gitTestRefresh()
		result.StagedChanges = []contracts.GitFileChange{gitTestFile("a.go", "staged"), gitTestFile("skip.go", "staged")}
		result.UnstagedChanges = []contracts.GitFileChange{gitTestFile("a.go", "unstaged"), gitTestFile("new.go", "unstaged")}
		return result, nil
	}}
	c, key := openTestGit(t, f)
	c.OpenCommit(key, nil, nil, nil)
	waitGit(t, func() bool { return !c.View(key).Commit.Loading })
	if err := c.SetCommitExcluded(key, "/w/skip.go", true); err != nil {
		t.Fatal(err)
	}
	c.SetCommitMessage(key, "feat: selected")
	if err := c.SubmitCommit(key, false); err != nil {
		t.Fatal(err)
	}
	waitGit(t, func() bool { return c.View(key).Busy == "" })
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.staged) != 1 || len(f.staged[0]) != 1 || f.staged[0][0] != "/w/new.go" {
		t.Fatalf("不得 git add 部分暂存余量: %#v", f.staged)
	}
	if len(f.committed) != 1 || !f.committed[0].StagedOnly || len(f.committed[0].Paths) != 2 || strings.Join(f.committed[0].Paths, ",") != "/w/a.go,/w/new.go" {
		t.Fatalf("提交范围 = %#v", f.committed)
	}
}

func TestGitCommitRefreshFailureClearsStaleFileScope(t *testing.T) {
	var calls int
	f := &fakeGitService{refresh: func(context.Context, contracts.GitTarget) (contracts.GitRefreshResult, error) {
		calls++
		if calls > 1 {
			return contracts.GitRefreshResult{}, errors.New("index.lock unavailable")
		}
		return gitTestRefresh(), nil
	}}
	c, key := openTestGit(t, f)
	c.OpenCommit(key, nil, nil, nil)
	waitGit(t, func() bool { return !c.View(key).Commit.Loading })
	if view := c.View(key); view.Commit.Error == "" || len(view.Commit.Files) != 0 {
		t.Fatalf("刷新失败仍保留旧提交清单: %+v", view.Commit)
	}
	c.SetCommitMessage(key, "fix: stale")
	if err := c.SubmitCommit(key, false); err == nil {
		t.Fatal("空清单不能提交")
	}
}

func TestGitCommitEmptySelectionDoesNotCommitFullIndex(t *testing.T) {
	f := &fakeGitService{}
	c, key := openTestGit(t, f)
	c.OpenCommit(key, nil, nil, nil)
	waitGit(t, func() bool { return !c.View(key).Commit.Loading })
	c.SetCommitMessage(key, "fix: human")
	c.SelectAllCommitFiles(key, false)
	if err := c.SubmitCommit(key, false); err == nil {
		t.Fatal("零选择不能传空 paths 提交全部索引")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.staged)+len(f.committed) != 0 {
		t.Fatal("未选择不应产生写入")
	}
}

func TestGitGenerationSelectionChangeDropsLateResult(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	f := &fakeGitService{generate: func(contracts.GitGenerateRequest) (contracts.GitGenerateResult, error) {
		close(started)
		<-release
		return contracts.GitGenerateResult{Message: "feat: old selection", ProviderID: "p", Model: "m"}, nil
	}}
	c, key := openTestGit(t, f)
	c.OpenCommit(key, nil, &contracts.DraftModelSelection{ProviderID: "p", ModelID: "m"}, nil)
	waitGit(t, func() bool { return !c.View(key).Commit.Loading })
	if err := c.GenerateCommitMessage(key); err != nil {
		t.Fatal(err)
	}
	<-started
	c.SelectAllCommitFiles(key, false)
	close(release)
	waitGit(t, func() bool { return !c.View(key).Commit.Generating })
	if c.View(key).Commit.Message != "" {
		t.Fatal("旧勾选结果不应写入")
	}
}

func TestGitGenerationDoesNotOverwriteHumanEdits(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	f := &fakeGitService{generate: func(contracts.GitGenerateRequest) (contracts.GitGenerateResult, error) {
		close(started)
		<-release
		return contracts.GitGenerateResult{Message: "feat: robot"}, nil
	}}
	c, key := openTestGit(t, f)
	c.OpenCommit(key, nil, nil, nil)
	waitGit(t, func() bool { return !c.View(key).Commit.Loading })
	if err := c.GenerateCommitMessage(key); err != nil {
		t.Fatal(err)
	}
	<-started
	c.SetCommitMessage(key, "my manual message")
	close(release)
	waitGit(t, func() bool { return !c.View(key).Commit.Generating })
	if c.View(key).Commit.Message != "my manual message" {
		t.Fatal("生成结果覆盖人工内容")
	}
	c.SelectAllCommitFiles(key, false)
	if c.View(key).Commit.Message != "my manual message" {
		t.Fatal("勾选变化不能清人工内容")
	}
}

func TestGitGeneratedMessageInvalidatesAfterSelectionChange(t *testing.T) {
	f := &fakeGitService{}
	c, key := openTestGit(t, f)
	c.OpenCommit(key, nil, nil, nil)
	waitGit(t, func() bool { return !c.View(key).Commit.Loading })
	if err := c.GenerateCommitMessage(key); err != nil {
		t.Fatal(err)
	}
	waitGit(t, func() bool { return !c.View(key).Commit.Generating })
	if c.View(key).Commit.GeneratedBy == "" {
		t.Fatal("应记录实际模型")
	}
	c.SelectAllCommitFiles(key, false)
	if c.View(key).Commit.Message != "" {
		t.Fatal("机器消息应随文件范围变更清空")
	}
}

func TestGitGraphChangedFilterDropsLatePage(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	f := &fakeGitService{graph: func(query contracts.GitGraphQuery) (contracts.GitGraphResult, error) {
		if query.Filters.Search != nil && query.Filters.Search.Value == "old" {
			close(started)
			<-release
			return contracts.GitGraphResult{Commits: []contracts.GitGraphCommit{{Hash: "old"}}}, nil
		}
		return contracts.GitGraphResult{Commits: []contracts.GitGraphCommit{{Hash: "new"}}}, nil
	}}
	c, key := openTestGit(t, f)
	c.QueryGraph(key, contracts.GitGraphFilters{Search: &contracts.GitGraphSearch{Value: "old", Mode: "literal"}})
	<-started
	c.QueryGraph(key, contracts.GitGraphFilters{Search: &contracts.GitGraphSearch{Value: "new", Mode: "literal"}})
	waitGit(t, func() bool { return !c.View(key).Graph.Loading && len(c.View(key).Graph.Commits) > 0 })
	close(release)
	if c.View(key).Graph.Commits[0].Hash != "new" {
		t.Fatal("旧过滤响应污染新查询")
	}
}
