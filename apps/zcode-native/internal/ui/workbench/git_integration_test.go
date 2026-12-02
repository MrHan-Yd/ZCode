//go:build integration

package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
	"zcode-native/internal/transport"
)

// 透明记录真实 RPC，而非 fake Git；禁止生成和其它服务，保证正式测试不调用外部模型。
type gitUIHostWire struct {
	ports.ChannelConn
	mu     sync.Mutex
	calls  map[string]int
	stderr bytes.Buffer
}

func (w *gitUIHostWire) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.stderr.Write(data)
}
func (w *gitUIHostWire) Channel() (ports.ChannelConn, error) { return w, nil }
func (w *gitUIHostWire) count(method string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.calls[method]
}
func (w *gitUIHostWire) Call(ctx context.Context, channel, method string, args []any) (json.RawMessage, error) {
	w.mu.Lock()
	w.calls[method]++
	w.mu.Unlock()
	if channel == transport.ChannelGit && method != "generateCommitMessage" || channel == transport.ChannelModelSelection && method == "getView" || channel == transport.ChannelSetting && method == "get" {
		return w.ChannelConn.Call(ctx, channel, method, args)
	}
	return nil, fmt.Errorf("integration forbids %s.%s", channel, method)
}

type gitUIHostFixture struct {
	ctx        context.Context
	repo       string
	env        []string
	wire       *gitUIHostWire
	client     *transport.GitClient
	controller *app.GitController
	view       *View
	tester     *ui.Tester
	key        string
	changed    chan struct{}
}

func gitUIHostOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func gitUIHostEqual(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func newGitUIHostFixture(t *testing.T) *gitUIHostFixture {
	t.Helper()
	runtimePath, bundlePath, version := os.Getenv("ZCODE_NATIVE_HOST_RUNTIME"), os.Getenv("ZCODE_NATIVE_HOST_BUNDLE"), os.Getenv("ZCODE_NATIVE_VERSION")
	if runtimePath == "" || bundlePath == "" || version == "" {
		t.Skip("set ZCODE_NATIVE_HOST_RUNTIME/BUNDLE and ZCODE_NATIVE_VERSION for both integration packages")
	}
	root := t.TempDir()
	home, repo, data := filepath.Join(root, "home"), filepath.Join(root, "repo"), filepath.Join(root, "data")
	for _, path := range []string{repo, data, filepath.Join(home, "hooks")} {
		gitUIHostOK(t, os.MkdirAll(path, 0o700))
	}
	config := filepath.Join(home, "empty.gitconfig")
	gitUIHostOK(t, os.WriteFile(config, nil, 0o600))
	overrides := map[string]string{}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if upper := strings.ToUpper(key); strings.HasPrefix(upper, "GIT_") || strings.HasPrefix(upper, "SSH_") {
			overrides[key] = ""
		}
	}
	for key, value := range map[string]string{"HOME": home, "USERPROFILE": home, "APPDATA": home, "LOCALAPPDATA": home, "XDG_CONFIG_HOME": home, "GIT_CONFIG_GLOBAL": config, "GIT_CONFIG_SYSTEM": config, "GIT_CONFIG_NOSYSTEM": "1", "GIT_ATTR_NOSYSTEM": "1", "GIT_TERMINAL_PROMPT": "0", "GCM_INTERACTIVE": "Never", "GIT_ALLOW_PROTOCOL": "file"} {
		overrides[key] = value
	}
	// 内置目录初始化只能访问 loopback fixture，不能把真实 Host 的后台请求送到互联网。
	offline := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	t.Cleanup(offline.Close)
	for _, key := range []string{"ZCODE_BASE_URL", "ZCODE_ENDPOINT_ORIGIN", "BIGMODEL_API_BASE_URL", "ZAI_OAUTH_ORIGIN", "ZAI_BUSINESS_BASE_URL"} {
		overrides[key] = offline.URL
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	f := &gitUIHostFixture{ctx: ctx, repo: repo, wire: &gitUIHostWire{calls: map[string]int{}}, changed: make(chan struct{}, 1)}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if _, replaced := overrides[key]; !replaced {
			f.env = append(f.env, entry)
		}
	}
	for key, value := range overrides {
		if value != "" {
			f.env = append(f.env, key+"="+value)
		}
	}
	f.git(t, repo, "init", "--initial-branch=main")
	for key, value := range map[string]string{"user.name": "Test Bot", "user.email": "test@example.invalid", "core.autocrlf": "false", "core.hooksPath": filepath.Join(home, "hooks"), "commit.gpgsign": "false", "credential.helper": ""} {
		f.git(t, repo, "config", "--local", key, value)
	}
	for _, name := range []string{"stage.txt", "partial.txt", "unrelated.txt"} {
		f.write(t, name, "base\n")
	}
	f.git(t, repo, "add", "--all")
	f.git(t, repo, "commit", "-m", "ND22 UI synthetic baseline")
	host, err := transport.StartHost(transport.HostConfig{RuntimePath: runtimePath, BundlePath: bundlePath, NativeVersion: version, ClientID: "nd22-headless-integration", WorkingDir: repo, DataBaseDir: data, Env: overrides, Stderr: f.wire})
	gitUIHostOK(t, err)
	t.Cleanup(func() {
		status, err := host.Close(context.Background())
		if err != nil || status.Code != 0 {
			t.Errorf("physical Host close: %+v %v", status, err)
		}
		f.wire.mu.Lock()
		defer f.wire.mu.Unlock()
		if t.Failed() {
			t.Logf("isolated Host stderr: %s", f.wire.stderr.String())
		}
		if f.wire.calls["generateCommitMessage"] != 0 {
			t.Error("headless integration attempted AI generation")
		}
	})
	_, err = host.Handshake(ctx)
	gitUIHostOK(t, err)
	f.wire.ChannelConn, err = host.Channel()
	gitUIHostOK(t, err)
	gitUIHostOK(t, f.wire.WaitInitialize(ctx))
	f.client, err = transport.NewGitClientFrom(f.wire)
	gitUIHostOK(t, err)
	return f
}

func (f *gitUIHostFixture) target() contracts.GitTarget {
	return contracts.GitTarget{WorkspacePath: f.repo, WorkspaceIdentity: "synthetic-ui-" + f.repo}
}
func (f *gitUIHostFixture) write(t *testing.T, name, value string) {
	t.Helper()
	gitUIHostOK(t, os.WriteFile(filepath.Join(f.repo, name), []byte(value), 0o600))
}
func (f *gitUIHostFixture) file(t *testing.T, name, expected string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.repo, name))
	gitUIHostOK(t, err)
	gitUIHostEqual(t, string(data), expected)
}
func (f *gitUIHostFixture) git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(f.ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir, cmd.Env = dir, f.env
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("synthetic git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}
func (f *gitUIHostFixture) mount(t *testing.T) {
	t.Helper()
	deps := testDeps()
	gitUIHostOK(t, deps.Workspaces.AddScope(contracts.WorkspaceScope{WorkspacePath: f.repo, WorkspaceIdentity: f.target().WorkspaceIdentity, WorkspacePurpose: contracts.WorkspacePurposeProject}))
	f.key = f.target().Key()
	f.controller = app.NewGitController(f.client, nil, func() {
		select {
		case f.changed <- struct{}{}:
		default:
		}
	})
	t.Cleanup(f.controller.Close)
	deps.Git = f.controller
	f.view = New(deps)
	f.tester = ui.NewTester(f.view.Content, 1400, 1200)
	f.tester.Frame()
	f.wait(t, func(v app.GitView) bool { return v.Loaded && !v.Loading })
}
func (f *gitUIHostFixture) wait(t *testing.T, ready func(app.GitView) bool) app.GitView {
	t.Helper()
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	for {
		v := f.controller.View(f.key)
		if v.Error != "" || v.OperationError != "" {
			t.Fatalf("real controller error: %s %s", v.Error, v.OperationError)
		}
		if ready(v) {
			f.tester.Frame()
			return v
		}
		select {
		case <-f.changed:
		case <-timer.C:
			t.Fatalf("real UI result timed out: %+v", v)
		case <-f.ctx.Done():
			t.Fatal(f.ctx.Err())
		}
	}
}
func (f *gitUIHostFixture) mutate(t *testing.T, label string) {
	t.Helper()
	revision := f.controller.View(f.key).Datasets[contracts.GitSourceUnstaged].Revision
	gitUIClick(t, f.tester, label)
	f.wait(t, func(v app.GitView) bool {
		return v.Busy == "" && !v.Loading && v.Datasets[contracts.GitSourceUnstaged].Revision > revision
	})
}

func TestGitHostHeadlessIndexDiscardAndSelectedCommit(t *testing.T) {
	f := newGitUIHostFixture(t)
	f.write(t, "stage.txt", "changed\n")
	for _, name := range []string{"partial.txt", "unrelated.txt"} {
		f.write(t, name, "staged portion\n")
	}
	gitUIHostOK(t, f.client.StagePaths(f.ctx, f.target(), []string{filepath.Join(f.repo, "partial.txt"), filepath.Join(f.repo, "unrelated.txt")}))
	for _, name := range []string{"partial.txt", "unrelated.txt"} {
		f.write(t, name, "staged portion\nunstaged remainder\n")
	}
	f.write(t, "new.txt", "unchecked untracked\n")
	f.mount(t)
	gitUIMenu(t, f.tester, "更改")
	f.mutate(t, "暂存 stage.txt")
	gitUIHostEqual(t, f.git(t, f.repo, "show", ":stage.txt"), "changed")
	gitUIClick(t, f.tester, "Git源 staged")
	f.mutate(t, "取消暂存 stage.txt")
	gitUIHostEqual(t, f.git(t, f.repo, "show", ":stage.txt"), "base")
	f.file(t, "stage.txt", "changed\n")
	gitUIClick(t, f.tester, "Git源 unstaged")
	gitUIClick(t, f.tester, "展开差异 stage.txt")
	f.wait(t, func(app.GitView) bool {
		return f.controller.Diff(f.key, contracts.GitSourceUnstaged, filepath.Join(f.repo, "stage.txt")).Result.Availability == "patch"
	})
	gitUIClick(t, f.tester, "复制差异 stage.txt")
	if !strings.Contains(f.tester.Clipboard(), "+changed") {
		t.Fatal("real patch did not reach headless view")
	}
	gitUIClick(t, f.tester, "收起差异 stage.txt")
	indexBefore := f.git(t, f.repo, "ls-files", "--stage")
	gitUIClick(t, f.tester, "丢弃更改 stage.txt")
	if f.controller.View(f.key).Discard == nil || f.wire.count("discardPaths") != 0 {
		t.Fatal("discard request must only open intent")
	}
	gitUIClick(t, f.tester, "取消丢弃")
	if f.controller.View(f.key).Discard != nil || f.wire.count("discardPaths") != 0 {
		t.Fatal("cancel sent discard RPC")
	}
	f.file(t, "stage.txt", "changed\n")
	gitUIHostEqual(t, f.git(t, f.repo, "ls-files", "--stage"), indexBefore)
	gitUIClick(t, f.tester, "丢弃更改 stage.txt")
	f.mutate(t, "确认丢弃")
	f.file(t, "stage.txt", "base\n")
	gitUIHostEqual(t, f.git(t, f.repo, "ls-files", "--stage"), indexBefore)
	gitUIMenu(t, f.tester, "提交")
	v := f.wait(t, func(v app.GitView) bool { return !v.Commit.Loading && len(v.Commit.Files) == 3 })
	if !f.tester.HasText("部分暂存：只提交索引内容，未暂存余量保留") || !v.Commit.Files[1].HasUnstagedRemainder {
		t.Fatalf("partial staging preview: %+v", v.Commit)
	}
	gitUIClick(t, f.tester, "选择提交文件 unrelated.txt")
	gitUIClick(t, f.tester, "选择提交文件 new.txt")
	gitUIClick(t, f.tester, "提交信息")
	f.tester.Type("ND22 handwritten UI partial commit")
	f.tester.Frame()
	stages := f.wire.count("stagePaths")
	f.mutate(t, "确认提交")
	if f.wire.count("commit") != 1 || f.wire.count("stagePaths") != stages {
		t.Fatal("selected partial commit restaged worktree")
	}
	gitUIHostEqual(t, f.git(t, f.repo, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"), "partial.txt")
	gitUIHostEqual(t, f.git(t, f.repo, "show", "HEAD:partial.txt"), "staged portion")
	gitUIHostEqual(t, f.git(t, f.repo, "show", "HEAD:unrelated.txt"), "base")
	gitUIHostEqual(t, f.git(t, f.repo, "diff", "--cached", "--name-only"), "unrelated.txt")
	gitUIHostEqual(t, f.git(t, f.repo, "show", ":unrelated.txt"), "staged portion")
	for _, name := range []string{"partial.txt", "unrelated.txt"} {
		f.file(t, name, "staged portion\nunstaged remainder\n")
	}
	f.file(t, "new.txt", "unchecked untracked\n")
}

func TestGitHostHeadlessNetworkConfirmationOnlyLocalRemote(t *testing.T) {
	f := newGitUIHostFixture(t)
	bare, clone := t.TempDir(), t.TempDir()
	f.git(t, bare, "init", "--bare", "--initial-branch=main")
	f.git(t, f.repo, "remote", "add", "origin", bare)
	_, err := f.client.Push(f.ctx, f.target())
	gitUIHostOK(t, err)
	before := f.git(t, bare, "rev-parse", "main")
	f.git(t, f.repo, "commit", "--allow-empty", "-m", "ND22 outgoing UI commit")
	outgoing := f.git(t, f.repo, "rev-parse", "HEAD")
	f.mount(t)
	gitUIMenu(t, f.tester, "更改")
	for attempt := 0; attempt < 2; attempt++ {
		gitUIMenu(t, f.tester, "推送")
		if f.wire.count("push") != 1 || f.controller.View(f.key).Busy != "" {
			t.Fatal("push dispatched before confirmation")
		}
		gitUIHostEqual(t, f.git(t, bare, "rev-parse", "main"), before)
		if attempt == 0 {
			gitUIClick(t, f.tester, "取消网络操作")
		} else {
			f.mutate(t, "确认推送")
		}
	}
	gitUIHostEqual(t, f.git(t, bare, "rev-parse", "main"), outgoing)
	f.git(t, f.repo, "clone", "--", bare, clone)
	for key, value := range map[string]string{"user.name": "Test Bot", "user.email": "test@example.invalid", "commit.gpgsign": "false", "core.autocrlf": "false"} {
		f.git(t, clone, "config", "--local", key, value)
	}
	gitUIHostOK(t, os.WriteFile(filepath.Join(clone, "stage.txt"), []byte("incoming from local clone\n"), 0o600))
	f.git(t, clone, "add", "stage.txt")
	f.git(t, clone, "commit", "-m", "ND22 incoming UI commit")
	f.git(t, clone, "push", "origin", "main")
	incoming := f.git(t, clone, "rev-parse", "HEAD")
	for attempt := 0; attempt < 2; attempt++ {
		gitUIMenu(t, f.tester, "拉取")
		if f.wire.count("pull") != 0 || f.controller.View(f.key).Busy != "" {
			t.Fatal("pull dispatched before confirmation")
		}
		gitUIHostEqual(t, f.git(t, f.repo, "rev-parse", "HEAD"), outgoing)
		if attempt == 0 {
			gitUIClick(t, f.tester, "取消网络操作")
		} else {
			f.mutate(t, "确认拉取")
		}
	}
	gitUIHostEqual(t, f.git(t, f.repo, "rev-parse", "HEAD"), incoming)
	f.file(t, "stage.txt", "incoming from local clone\n")
}

func TestGitHostHeadlessGraphFiltersAndMore(t *testing.T) {
	f := newGitUIHostFixture(t)
	for i := 0; i < 51; i++ {
		f.git(t, f.repo, "commit", "--allow-empty", "-m", fmt.Sprintf("ND22 graph %d", i))
	}
	f.mount(t)
	gitUIMenu(t, f.tester, "图谱")
	v := f.wait(t, func(v app.GitView) bool { return !v.Graph.Loading && len(v.Graph.Commits) == 50 })
	if !v.Graph.HasMore {
		t.Fatal("real first page must have continuation")
	}
	gitUIClick(t, f.tester, "查看提交 "+v.Graph.Commits[0].Hash)
	if !f.tester.HasText("提交：" + v.Graph.Commits[0].Hash) {
		t.Fatal("real graph metadata missing")
	}
	gitUIClick(t, f.tester, "加载更多提交")
	v = f.wait(t, func(v app.GitView) bool { return !v.Graph.Loading && len(v.Graph.Commits) == 52 })
	var hashes []string
	for _, commit := range v.Graph.Commits {
		hashes = append(hashes, commit.Hash)
	}
	gitUIHostEqual(t, strings.Join(hashes, "\n"), f.git(t, f.repo, "rev-list", "main"))
	gitUIClick(t, f.tester, "搜索 Git 历史")
	f.tester.Type("^ND22 graph [12]$")
	f.tester.Frame()
	gitUIClick(t, f.tester, "正则搜索")
	gitUIClick(t, f.tester, "区分大小写")
	state := f.view.gitState(f.key)
	state.graphBranch, state.graphAuthor, state.graphDate = "main", "Test Bot <test@example.invalid>", "7 天"
	gitUIClick(t, f.tester, "应用图谱过滤")
	v = f.wait(t, func(v app.GitView) bool { return !v.Graph.Loading && len(v.Graph.Commits) == 2 })
	if v.Graph.SelectedHash != "" || v.Graph.HasMore || v.Graph.Filters.BranchRef != "refs/heads/main" || v.Graph.Filters.Author == nil || v.Graph.Filters.Date == nil || f.controller.MoreGraph(f.key) {
		t.Fatalf("old graph selection/cursor survived filters: %+v", v.Graph)
	}
}
