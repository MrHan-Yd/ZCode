//go:build integration

package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

type gitHostFixture struct {
	client *GitClient
	ctx    context.Context
	repo   string
	env    map[string]string
}

func newGitHostFixture(t *testing.T) *gitHostFixture {
	t.Helper()
	runtimePath, bundlePath, version := requireHostEnv(t)
	root := t.TempDir()
	home, data, repo := filepath.Join(root, "home"), filepath.Join(root, "data"), filepath.Join(root, "repo")
	for _, path := range []string{home, data, repo, filepath.Join(home, "hooks")} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(home, "empty.gitconfig")
	if err := os.WriteFile(config, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// 合成仓库不能继承用户的索引、配置、凭据或 hooks；网络仅允许本地 file 协议。
	env := map[string]string{}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if upper := strings.ToUpper(key); strings.HasPrefix(upper, "GIT_") || strings.HasPrefix(upper, "SSH_") {
			env[key] = ""
		}
	}
	for key, value := range map[string]string{
		"HOME": home, "USERPROFILE": home, "XDG_CONFIG_HOME": home, "APPDATA": home, "LOCALAPPDATA": home,
		"GIT_CONFIG_GLOBAL": config, "GIT_CONFIG_SYSTEM": config, "GIT_CONFIG_NOSYSTEM": "1", "GIT_ATTR_NOSYSTEM": "1",
		"GIT_TERMINAL_PROMPT": "0", "GCM_INTERACTIVE": "Never", "GIT_ALLOW_PROTOCOL": "file",
	} {
		env[key] = value
	}
	// Host 初始化会拉取内置目录；既有 endpoint override 将它限制在测试 loopback，不能访问 CDN。
	offline := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	t.Cleanup(offline.Close)
	for _, key := range []string{"ZCODE_BASE_URL", "ZCODE_ENDPOINT_ORIGIN", "BIGMODEL_API_BASE_URL", "ZAI_OAUTH_ORIGIN", "ZAI_BUSINESS_BASE_URL"} {
		env[key] = offline.URL
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	f := &gitHostFixture{ctx: ctx, repo: repo, env: env}
	f.git(t, repo, "init", "--initial-branch=main")
	for key, value := range map[string]string{"user.name": "Test Bot", "user.email": "test@example.invalid", "core.autocrlf": "false", "core.hooksPath": filepath.Join(home, "hooks"), "commit.gpgsign": "false", "credential.helper": ""} {
		f.git(t, repo, "config", "--local", key, value)
	}
	stderr := &lockedBuffer{}
	host, err := StartHost(HostConfig{RuntimePath: runtimePath, BundlePath: bundlePath, NativeVersion: version, ClientID: "nd22-git-integration", WorkingDir: repo, DataBaseDir: data, Env: env, Stderr: stderr})
	if err != nil {
		t.Fatalf("start isolated Git Host: %v", err)
	}
	t.Cleanup(func() {
		status, err := host.Close(context.Background())
		if err != nil || status.Code != 0 {
			t.Errorf("close physical Git Host: status=%+v error=%v", status, err)
		}
		if t.Failed() && stderr.String() != "" {
			t.Logf("isolated Host stderr: %s", stderr.String())
		}
	})
	if _, err := host.Handshake(ctx); err != nil {
		t.Fatalf("Git Host handshake: %v", err)
	}
	channel, err := host.Channel()
	if err != nil {
		t.Fatal(err)
	}
	if err := channel.WaitInitialize(ctx); err != nil {
		t.Fatalf("Git Host initialize: %v", err)
	}
	f.client, err = NewGitClient(channel)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *gitHostFixture) target() contracts.GitTarget {
	return contracts.GitTarget{WorkspacePath: f.repo, WorkspaceIdentity: "synthetic-nd22-" + f.repo}
}

func (f *gitHostFixture) git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(f.ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir, cmd.Env = dir, buildEnv(HostConfig{Env: f.env})
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("synthetic git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

func (f *gitHostFixture) write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.repo, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func gitHostOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func gitHostEqual(t *testing.T, actual, expected string) {
	t.Helper()
	if actual != expected {
		t.Fatalf("actual %q, expected %q", actual, expected)
	}
}

func TestGitHostIndexDiffAndPartialCommit(t *testing.T) {
	f := newGitHostFixture(t)
	for name, content := range map[string]string{"stage me.txt": "base\n", "partial.txt": "base\n", "unrelated.txt": "unrelated base\n", "deleted.txt": "delete me\n", "binary.bin": "\x00old\x01", ".gitignore": "ignored.txt\n"} {
		f.write(t, name, content)
	}
	f.git(t, f.repo, "add", "--all")
	f.git(t, f.repo, "commit", "-m", "ND22 synthetic baseline")
	f.write(t, "stage me.txt", "changed\n")
	f.write(t, "partial.txt", "staged portion\n")
	f.write(t, "unrelated.txt", "unrelated staged\n")
	path := func(name string) string { return filepath.Join(f.repo, name) }
	gitHostOK(t, f.client.StagePaths(f.ctx, f.target(), []string{path("partial.txt"), path("unrelated.txt")}))
	f.write(t, "partial.txt", "staged portion\nunstaged remainder\n")
	f.write(t, "unrelated.txt", "unrelated staged\nunrelated remainder\n")
	f.write(t, "binary.bin", "\x00new\x02")
	f.write(t, "new.txt", "new synthetic text\n")
	f.write(t, "ignored.txt", "ignored synthetic text\n")
	gitHostOK(t, os.Remove(path("deleted.txt")))
	refresh, err := f.client.Refresh(f.ctx, f.target())
	gitHostOK(t, err)
	if !refresh.Summary.Available() || !refresh.Summary.IsDirty || refresh.Identity == nil {
		t.Fatalf("refresh: %+v", refresh)
	}
	gitHostEqual(t, contracts.GitString(refresh.Identity.UserName), "Test Bot")
	gitHostEqual(t, contracts.GitString(refresh.Identity.UserEmail), "test@example.invalid")
	changes := map[string]contracts.GitFileChange{}
	for _, file := range refresh.UnstagedChanges {
		changes[file.WorkspaceRelativePath] = file
	}
	if !changes["new.txt"].IsUntracked || changes["deleted.txt"].Kind != "deleted" || changes["binary.bin"].Kind != "modified" {
		t.Fatalf("real changes: %+v", changes)
	}
	for _, test := range []struct{ name, availability, patch string }{{"binary.bin", "binary", ""}, {"new.txt", "patch", "+new synthetic text"}, {"deleted.txt", "patch", "-delete me"}, {"partial.txt", "patch", "+unstaged remainder"}} {
		diff, err := f.client.GetDiff(f.ctx, f.target(), contracts.GitSourceUnstaged, path(test.name))
		gitHostOK(t, err)
		gitHostEqual(t, diff.Availability, test.availability)
		if test.patch != "" && !strings.Contains(contracts.GitString(diff.Patch), test.patch) {
			t.Fatalf("%s real patch: %+v", test.name, diff)
		}
	}
	stagedDiff, err := f.client.GetDiff(f.ctx, f.target(), contracts.GitSourceStaged, path("partial.txt"))
	gitHostOK(t, err)
	if !strings.Contains(contracts.GitString(stagedDiff.Patch), "+staged portion") || strings.Contains(contracts.GitString(stagedDiff.Patch), "unstaged remainder") {
		t.Fatalf("staged diff mixed with worktree: %+v", stagedDiff)
	}
	ignored, err := f.client.GetIgnoredPaths(f.ctx, f.target(), []string{path("ignored.txt"), path("new.txt")})
	gitHostOK(t, err)
	if len(ignored) != 1 || filepath.Base(ignored[0]) != "ignored.txt" {
		t.Fatalf("ignored: %v", ignored)
	}
	gitHostOK(t, f.client.StagePaths(f.ctx, f.target(), []string{path("stage me.txt")}))
	gitHostEqual(t, f.git(t, f.repo, "show", ":stage me.txt"), "changed")
	gitHostOK(t, f.client.UnstagePaths(f.ctx, f.target(), []string{path("stage me.txt")}))
	gitHostEqual(t, f.git(t, f.repo, "show", ":stage me.txt"), "base")
	gitHostEqual(t, f.git(t, f.repo, "diff", "--cached", "--name-only"), "partial.txt\nunrelated.txt")
	gitHostOK(t, f.client.DiscardPaths(f.ctx, f.target(), []string{path("stage me.txt")}, false))
	content, err := os.ReadFile(path("stage me.txt"))
	gitHostOK(t, err)
	gitHostEqual(t, string(content), "base\n")
	result, err := f.client.Commit(f.ctx, f.target(), contracts.GitCommitRequest{Message: "ND22 handwritten selected commit", Paths: []string{path("partial.txt")}, StagedOnly: true})
	gitHostOK(t, err)
	gitHostEqual(t, result.CommitHash, f.git(t, f.repo, "rev-parse", "HEAD"))
	gitHostEqual(t, f.git(t, f.repo, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"), "partial.txt")
	for ref, expected := range map[string]string{"HEAD:partial.txt": "staged portion", ":partial.txt": "staged portion", "HEAD:unrelated.txt": "unrelated base", ":unrelated.txt": "unrelated staged"} {
		gitHostEqual(t, f.git(t, f.repo, "show", ref), expected)
	}
	gitHostEqual(t, f.git(t, f.repo, "diff", "--cached", "--name-only"), "unrelated.txt")
	for name, expected := range map[string]string{"partial.txt": "staged portion\nunstaged remainder\n", "unrelated.txt": "unrelated staged\nunrelated remainder\n"} {
		content, err := os.ReadFile(path(name))
		gitHostOK(t, err)
		gitHostEqual(t, string(content), expected)
	}
}

func TestGitHostEmptyAndNonRepository(t *testing.T) {
	f := newGitHostFixture(t)
	for _, repo := range []bool{true, false} {
		target := f.target()
		if !repo {
			target.WorkspacePath, target.WorkspaceIdentity = t.TempDir(), "synthetic-nonrepo"
		}
		refresh, err := f.client.Refresh(f.ctx, target)
		gitHostOK(t, err)
		if refresh.Summary.IsRepository != repo || !refresh.Summary.IsGitAvailable || refresh.Summary.IsDirty || len(refresh.StagedChanges)+len(refresh.UnstagedChanges) != 0 {
			t.Fatalf("empty/nonrepo refresh: %+v", refresh)
		}
		info, err := f.client.GetWorkspaceRepositoryInfo(f.ctx, target)
		gitHostOK(t, err)
		expected := "not-repository"
		if repo {
			expected = "main-tree"
		}
		gitHostEqual(t, info.Kind, expected)
		graph, err := f.client.GetCommitGraph(f.ctx, target, contracts.GitGraphQuery{MaxCount: 2})
		gitHostOK(t, err)
		if len(graph.Commits) != 0 || graph.HasMore {
			t.Fatalf("empty/nonrepo graph: %+v", graph)
		}
	}
}

func TestGitHostBranchSwitchProtection(t *testing.T) {
	f := newGitHostFixture(t)
	f.write(t, "branch.txt", "baseline\n")
	f.git(t, f.repo, "add", "branch.txt")
	f.git(t, f.repo, "commit", "-m", "ND22 branch baseline")
	created, err := f.client.CreateBranchAndSwitch(f.ctx, f.target(), "feature", "main")
	gitHostOK(t, err)
	if !created.OK || !created.Created || !created.DidChange {
		t.Fatalf("create branch: %+v", created)
	}
	gitHostEqual(t, f.git(t, f.repo, "branch", "--show-current"), "feature")
	f.write(t, "branch.txt", "feature version\n")
	gitHostOK(t, f.client.StagePaths(f.ctx, f.target(), []string{filepath.Join(f.repo, "branch.txt")}))
	_, err = f.client.Commit(f.ctx, f.target(), contracts.GitCommitRequest{Message: "ND22 feature change", StagedOnly: true})
	gitHostOK(t, err)
	switched, err := f.client.SwitchBranch(f.ctx, f.target(), "main")
	gitHostOK(t, err)
	if !switched.OK || !switched.DidChange {
		t.Fatalf("switch: %+v", switched)
	}
	f.write(t, "branch.txt", "local dirty version\n")
	blocked, err := f.client.SwitchBranch(f.ctx, f.target(), "feature")
	gitHostOK(t, err)
	if blocked.OK || blocked.DidChange || len(blocked.Issues) == 0 || blocked.Issues[0].Code != "tracked-changes-would-be-overwritten" {
		t.Fatalf("structured blocked switch: %+v", blocked)
	}
	gitHostEqual(t, f.git(t, f.repo, "branch", "--show-current"), "main")
	gitHostEqual(t, f.git(t, f.repo, "show", ":branch.txt"), "baseline")
	content, err := os.ReadFile(filepath.Join(f.repo, "branch.txt"))
	gitHostOK(t, err)
	gitHostEqual(t, string(content), "local dirty version\n")
	branches, err := f.client.GetLocalBranches(f.ctx, f.target())
	gitHostOK(t, err)
	if len(branches.Branches) != 2 || contracts.GitString(branches.CurrentBranchName) != "main" {
		t.Fatalf("branches: %+v", branches)
	}
}

func TestGitHostGraphFiltersPinnedPaginationAndInvalidCursor(t *testing.T) {
	f := newGitHostFixture(t)
	for i := 0; i < 6; i++ {
		f.git(t, f.repo, "commit", "--allow-empty", "-m", fmt.Sprintf("ND22 history %d", i), fmt.Sprintf("--date=2026-12-01T00:00:%02dZ", i))
	}
	f.git(t, f.repo, "branch", "older", "HEAD~2")
	original := strings.Split(f.git(t, f.repo, "rev-list", "main"), "\n")
	from, to := int64(1796083200000), int64(1796256000000)
	filters := contracts.GitGraphFilters{Search: &contracts.GitGraphSearch{Value: "history", Mode: "literal"}, BranchRef: "refs/heads/main", Author: &contracts.GitGraphAuthor{Name: "Test Bot", Email: "test@example.invalid"}, Date: &contracts.GitGraphDate{FromMs: &from, ToMs: &to}}
	first, err := f.client.GetCommitGraph(f.ctx, f.target(), contracts.GitGraphQuery{MaxCount: 2, Filters: filters})
	gitHostOK(t, err)
	if len(first.Commits) != 2 || !first.HasMore || first.Cursor == "" {
		t.Fatalf("first real page: %+v", first)
	}
	gitHostEqual(t, first.Commits[0].Hash, original[0])
	f.git(t, f.repo, "commit", "--allow-empty", "-m", "ND22 history 6", "--date=2026-12-01T00:00:06Z")
	all, page := append([]contracts.GitGraphCommit(nil), first.Commits...), first
	for page.HasMore {
		page, err = f.client.GetCommitGraph(f.ctx, f.target(), contracts.GitGraphQuery{MaxCount: 2, Skip: len(all), Cursor: page.Cursor, Filters: filters})
		gitHostOK(t, err)
		if len(page.Commits) == 0 || len(all) > len(original) {
			t.Fatalf("pagination failed to advance: %+v", page)
		}
		all = append(all, page.Commits...)
	}
	if len(all) != len(original) {
		t.Fatalf("pinned history count %d, expected %d", len(all), len(original))
	}
	for i, commit := range all {
		gitHostEqual(t, commit.Hash, original[i])
	}
	for _, test := range []struct {
		filters contracts.GitGraphFilters
		count   int
	}{
		{contracts.GitGraphFilters{Search: &contracts.GitGraphSearch{Value: "^ND22 history [13]$", Mode: "regex", CaseSensitive: true}}, 2},
		{contracts.GitGraphFilters{Search: &contracts.GitGraphSearch{Value: "HISTORY", Mode: "literal", CaseSensitive: true}}, 0},
		{contracts.GitGraphFilters{BranchRef: "refs/heads/older"}, 4},
		{contracts.GitGraphFilters{Author: &contracts.GitGraphAuthor{Name: "Other Bot", Email: "other@example.invalid"}}, 0},
	} {
		result, err := f.client.GetCommitGraph(f.ctx, f.target(), contracts.GitGraphQuery{MaxCount: 20, Filters: test.filters})
		gitHostOK(t, err)
		if len(result.Commits) != test.count || result.HasMore {
			t.Fatalf("filtered graph: %+v, expected %d", result, test.count)
		}
	}
	options, err := f.client.GetCommitGraphFilterOptions(f.ctx, f.target())
	gitHostOK(t, err)
	if len(options.Branches) != 2 || len(options.Authors) != 1 || options.Authors[0].Email != "test@example.invalid" {
		t.Fatalf("synthetic options: %+v", options)
	}
	for _, changeScope := range []bool{false, true} {
		target, changed := f.target(), filters
		if changeScope {
			target.WorkspaceIdentity += "-other"
		} else {
			changed.Search = &contracts.GitGraphSearch{Value: "different", Mode: "literal"}
		}
		_, err := f.client.GetCommitGraph(f.ctx, target, contracts.GitGraphQuery{MaxCount: 2, Cursor: first.Cursor, Filters: changed})
		var bridge *contracts.BridgeError
		var data struct {
			Code string `json:"code"`
		}
		if !errors.As(err, &bridge) || json.Unmarshal(bridge.Data, &data) != nil || data.Code != "invalid-cursor" {
			t.Fatalf("stale scope/filter cursor error: %v", err)
		}
	}
}

func TestGitHostPushPullOnlyLocalBareRemote(t *testing.T) {
	f := newGitHostFixture(t)
	f.write(t, "network.txt", "local baseline\n")
	f.git(t, f.repo, "add", "network.txt")
	f.git(t, f.repo, "commit", "-m", "ND22 local remote baseline")
	bare, clone := t.TempDir(), t.TempDir()
	f.git(t, bare, "init", "--bare", "--initial-branch=main")
	f.git(t, f.repo, "remote", "add", "origin", bare)
	gitHostEqual(t, f.git(t, f.repo, "config", "--local", "remote.origin.url"), bare)
	push, err := f.client.Push(f.ctx, f.target())
	gitHostOK(t, err)
	if !push.SetUpstream || contracts.GitString(push.RemoteName) != "origin" {
		t.Fatalf("local push: %+v", push)
	}
	gitHostEqual(t, f.git(t, bare, "rev-parse", "main"), f.git(t, f.repo, "rev-parse", "HEAD"))
	f.git(t, f.repo, "clone", "--", bare, clone)
	for key, value := range map[string]string{"user.name": "Test Bot", "user.email": "test@example.invalid", "commit.gpgsign": "false", "core.autocrlf": "false", "core.hooksPath": filepath.Join(f.env["HOME"], "hooks")} {
		f.git(t, clone, "config", "--local", key, value)
	}
	gitHostOK(t, os.WriteFile(filepath.Join(clone, "network.txt"), []byte("incoming local clone\n"), 0o600))
	f.git(t, clone, "add", "network.txt")
	f.git(t, clone, "commit", "-m", "ND22 handwritten incoming commit")
	f.git(t, clone, "push", "origin", "main")
	incoming := f.git(t, clone, "rev-parse", "HEAD")
	pull, err := f.client.Pull(f.ctx, f.target())
	gitHostOK(t, err)
	if !pull.Updated || contracts.GitString(pull.RemoteName) != "origin" {
		t.Fatalf("local pull: %+v", pull)
	}
	gitHostEqual(t, f.git(t, f.repo, "rev-parse", "HEAD"), incoming)
	content, err := os.ReadFile(filepath.Join(f.repo, "network.txt"))
	gitHostOK(t, err)
	gitHostEqual(t, string(content), "incoming local clone\n")
}
