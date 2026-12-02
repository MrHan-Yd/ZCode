package transport

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakeGitSource struct {
	conn        ports.ChannelConn
	err         error
	resolutions int
}

func (s *fakeGitSource) Channel() (ports.ChannelConn, error) {
	s.resolutions++
	return s.conn, s.err
}

type gitSequenceSource struct {
	connections []*fakeGitConn
	next        int
}

func (s *gitSequenceSource) Channel() (ports.ChannelConn, error) {
	if s.next >= len(s.connections) {
		return nil, errors.New("fixture source exhausted")
	}
	conn := s.connections[s.next]
	s.next++
	return conn, nil
}

func TestGitClientRejectsRemoteWithoutLocalFallback(t *testing.T) {
	for _, remote := range []string{"fixture-remote", " "} {
		for _, operation := range gitOperations() {
			t.Run(remote+"/"+operation.method, func(t *testing.T) {
				conn := &fakeGitConn{responses: gitResponses()}
				source := &fakeGitSource{conn: conn}
				client, err := NewGitClientFrom(source)
				if err != nil {
					t.Fatal(err)
				}
				err = operation.run(client, contracts.GitTarget{WorkspacePath: "/w", WorkspaceIdentity: "local-id", RemoteSessionID: remote})
				if !errors.Is(err, contracts.ErrDenied) {
					t.Fatalf("未建立远端路由必须 fail-closed: %v", err)
				}
				if len(conn.calls) != 0 || source.resolutions != 0 {
					t.Fatalf("不能丢弃 remote 再访问本地: calls=%v resolutions=%d", conn.calls, source.resolutions)
				}
			})
		}
	}
	conn := &fakeGitConn{responses: gitResponses()}
	client := gitClientForTest(t, conn)
	for _, source := range []contracts.GitSourceID{contracts.GitSourceBranch, contracts.GitSourceLastTurn} {
		if _, err := client.GetChanges(context.Background(), contracts.GitTarget{WorkspacePath: "/w", WorkspaceIdentity: "local-id", RemoteSessionID: "remote"}, source); !errors.Is(err, contracts.ErrDenied) {
			t.Fatalf("只读 source 也必须拒绝远端: %v", err)
		}
	}
	if len(conn.calls) != 0 {
		t.Fatal("只读 source 不能绕过远端 guard")
	}
}

func TestGitClientSourceIsolation(t *testing.T) {
	ctx := context.Background()
	target := contracts.GitTarget{WorkspacePath: "/w"}
	conn := &fakeGitConn{responses: gitResponses()}
	client := gitClientForTest(t, conn)
	conn.responses["git.getChanges"] = json.RawMessage(`[` + gitStagedFixture + `]`)
	staged, err := client.GetChanges(ctx, target, contracts.GitSourceStaged)
	if err != nil || len(staged) != 1 || !staged[0].IsStaged {
		t.Fatalf("staged = %+v, err=%v", staged, err)
	}
	gitAssertCall(t, conn.calls[0], "git", "getChanges", `[{"workspacePath":"/w","sourceId":"staged"}]`)
	if _, err := client.GetChanges(ctx, target, contracts.GitSourceUnstaged); err == nil {
		t.Fatal("staged DTO 不得写入 unstaged source")
	}
	branch, err := client.GetChanges(ctx, target, contracts.GitSourceBranch)
	if err != nil || len(branch) != 1 || branch[0].Section != "branch" {
		t.Fatalf("branch = %+v, err=%v", branch, err)
	}
	gitAssertCall(t, conn.calls[len(conn.calls)-1], "git", "getBranchComparison", `[{"workspacePath":"/w"}]`)
	before := len(conn.calls)
	lastTurn, err := client.GetChanges(ctx, target, contracts.GitSourceLastTurn)
	if err != nil || lastTurn == nil || len(lastTurn) != 0 || len(conn.calls) != before {
		t.Fatalf("last-turn 当前没有事实来源，应为空且不借用 worktree: %+v err=%v calls=%v", lastTurn, err, conn.calls)
	}
	for _, source := range []contracts.GitSourceID{contracts.GitSourceUnstaged, contracts.GitSourceStaged, contracts.GitSourceBranch} {
		if _, err := client.GetDiff(ctx, target, source, "/w/a.go"); err != nil {
			t.Fatal(err)
		}
		gitAssertCall(t, conn.calls[len(conn.calls)-1], "git", "getDiff", `[{"workspacePath":"/w","path":"/w/a.go","sourceId":"`+string(source)+`"}]`)
	}
	before = len(conn.calls)
	if _, err := client.GetDiff(ctx, target, contracts.GitSourceLastTurn, "/w/a.go"); err == nil || len(conn.calls) != before {
		t.Fatal("last-turn diff 不能落入 Node 的 unstaged fallback")
	}
}

func TestGitClientLocalPathFallbackAndOptionalIdentity(t *testing.T) {
	ctx := context.Background()
	conn := &fakeGitConn{responses: gitResponses()}
	client := gitClientForTest(t, conn)
	for _, identity := range []string{"", "  "} {
		target := contracts.GitTarget{WorkspacePath: "/w", WorkspaceIdentity: identity}
		if _, err := client.GetCommitGraph(ctx, target, contracts.GitGraphQuery{}); err != nil {
			t.Fatal(err)
		}
		gitAssertCall(t, conn.calls[len(conn.calls)-1], "git", "getCommitGraph", `[{"workspacePath":"/w","filters":{}}]`)
		if _, err := client.GetCommitGraphFilterOptions(ctx, target); err != nil {
			t.Fatal(err)
		}
		gitAssertCall(t, conn.calls[len(conn.calls)-1], "git", "getCommitGraphFilterOptions", `[{"workspacePath":"/w"}]`)
		if _, err := client.GenerateCommitMessage(ctx, target, contracts.GitGenerateRequest{IncludeUnstaged: true}); err != nil {
			t.Fatal(err)
		}
		gitAssertCall(t, conn.calls[len(conn.calls)-1], "git", "generateCommitMessage", `[{"workspacePath":"/w","includeUnstaged":true}]`)
	}
	if _, err := client.CreateBranchAndSwitch(ctx, contracts.GitTarget{WorkspacePath: "/w"}, "topic", ""); err != nil {
		t.Fatal(err)
	}
	gitAssertCall(t, conn.calls[len(conn.calls)-1], "git", "createBranchAndSwitch", `[{"workspacePath":"/w","branchName":"topic"}]`)
	if _, err := client.Commit(ctx, contracts.GitTarget{WorkspacePath: "/w"}, contracts.GitCommitRequest{Message: "Fixture commit"}); err != nil {
		t.Fatal(err)
	}
	gitAssertCall(t, conn.calls[len(conn.calls)-1], "git", "commit", `[{"workspacePath":"/w","message":"Fixture commit"}]`)
	if _, err := client.GetIgnoredPaths(ctx, contracts.GitTarget{WorkspacePath: "/w"}, nil); err != nil {
		t.Fatal(err)
	}
	gitAssertCall(t, conn.calls[len(conn.calls)-1], "git", "getIgnoredPaths", `[{"workspacePath":"/w","paths":[]}]`)
}

func TestGitClientRejectsInvalidInputsBeforeRPC(t *testing.T) {
	ctx := context.Background()
	target := contracts.GitTarget{WorkspacePath: "/w"}
	cases := []struct {
		name string
		run  func(*GitClient) error
	}{
		{"empty target", func(c *GitClient) error { _, err := c.GetRepositorySummary(ctx, contracts.GitTarget{}); return err }},
		{"NUL target", func(c *GitClient) error {
			_, err := c.Pull(ctx, contracts.GitTarget{WorkspacePath: "/w\x00"})
			return err
		}},
		{"NUL identity", func(c *GitClient) error {
			_, err := c.GetCommitGraphFilterOptions(ctx, contracts.GitTarget{WorkspacePath: "/w", WorkspaceIdentity: "id\x00"})
			return err
		}},
		{"unknown source", func(c *GitClient) error { _, err := c.GetChanges(ctx, target, "unknown"); return err }},
		{"unknown diff source", func(c *GitClient) error { _, err := c.GetDiff(ctx, target, "unknown", "a.go"); return err }},
		{"empty diff path", func(c *GitClient) error { _, err := c.GetDiff(ctx, target, contracts.GitSourceStaged, " "); return err }},
		{"empty stage paths", func(c *GitClient) error { return c.StagePaths(ctx, target, nil) }},
		{"empty unstage path", func(c *GitClient) error { return c.UnstagePaths(ctx, target, []string{""}) }},
		{"NUL discard path", func(c *GitClient) error { return c.DiscardPaths(ctx, target, []string{"a\x00"}, false) }},
		{"empty branch", func(c *GitClient) error { _, err := c.SwitchBranch(ctx, target, " "); return err }},
		{"NUL start point", func(c *GitClient) error {
			_, err := c.CreateBranchAndSwitch(ctx, target, "topic", "main\x00")
			return err
		}},
		{"empty message", func(c *GitClient) error {
			_, err := c.Commit(ctx, target, contracts.GitCommitRequest{Message: " "})
			return err
		}},
		{"empty selected commit paths", func(c *GitClient) error {
			_, err := c.Commit(ctx, target, contracts.GitCommitRequest{Message: "Fixture", Paths: []string{}})
			return err
		}},
		{"negative graph count", func(c *GitClient) error {
			_, err := c.GetCommitGraph(ctx, target, contracts.GitGraphQuery{MaxCount: -1})
			return err
		}},
		{"negative graph skip", func(c *GitClient) error {
			_, err := c.GetCommitGraph(ctx, target, contracts.GitGraphQuery{Skip: -1})
			return err
		}},
		{"unknown graph search", func(c *GitClient) error {
			_, err := c.GetCommitGraph(ctx, target, contracts.GitGraphQuery{Filters: contracts.GitGraphFilters{Search: &contracts.GitGraphSearch{Mode: "unknown"}}})
			return err
		}},
		{"empty branch ref suffix", func(c *GitClient) error {
			_, err := c.GetCommitGraph(ctx, target, contracts.GitGraphQuery{Filters: contracts.GitGraphFilters{BranchRef: "refs/heads/"}})
			return err
		}},
		{"oversized graph cursor", func(c *GitClient) error {
			_, err := c.GetCommitGraph(ctx, target, contracts.GitGraphQuery{Cursor: strings.Repeat("c", 65537)})
			return err
		}},
		{"unknown locale", func(c *GitClient) error {
			_, err := c.GenerateCommitMessage(ctx, target, contracts.GitGenerateRequest{Locale: "unknown"})
			return err
		}},
		{"invalid selection", func(c *GitClient) error {
			_, err := c.GenerateCommitMessage(ctx, target, contracts.GitGenerateRequest{Selection: &contracts.DraftModelSelection{ModelID: "m"}})
			return err
		}},
		{"empty reasoning option", func(c *GitClient) error {
			return c.SetCommitMessageSelection(ctx, &contracts.DraftModelSelection{ProviderID: "p", ModelID: "m", ReasoningLevel: " "})
		}},
		{"negative omitted messages", func(c *GitClient) error {
			_, err := c.GenerateCommitMessage(ctx, target, contracts.GitGenerateRequest{ConversationContext: &contracts.GitConversationContext{OmittedMessageCount: -1}})
			return err
		}},
		{"invalid context role", func(c *GitClient) error {
			_, err := c.GenerateCommitMessage(ctx, target, contracts.GitGenerateRequest{ConversationContext: &contracts.GitConversationContext{Messages: []contracts.GitConversationMessage{{Role: "system"}}}})
			return err
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			conn := &fakeGitConn{responses: gitResponses()}
			source := &fakeGitSource{conn: conn}
			client, _ := NewGitClientFrom(source)
			if err := test.run(client); err == nil {
				t.Fatal("无效参数必须被拒绝")
			}
			if len(conn.calls) != 0 || source.resolutions != 0 {
				t.Fatal("参数校验应在 Host 解析和 RPC 之前")
			}
		})
	}
}

func TestGitClientResolvesReconnectedSourcePerCall(t *testing.T) {
	first := &fakeGitConn{responses: gitResponses()}
	second := &fakeGitConn{responses: gitResponses()}
	source := &fakeGitSource{conn: first}
	client, err := NewGitClientFrom(source)
	if err != nil || source.resolutions != 0 {
		t.Fatalf("构造不应固定/读取当前连接: err=%v resolutions=%d", err, source.resolutions)
	}
	ctx := context.Background()
	target := contracts.GitTarget{WorkspacePath: "/w"}
	if _, err := client.GetRepositorySummary(ctx, target); err != nil {
		t.Fatal(err)
	}
	source.conn = second
	if err := client.StagePaths(ctx, target, []string{"a.go"}); err != nil {
		t.Fatal(err)
	}
	if len(first.calls) != 1 || len(second.calls) != 1 || source.resolutions != 2 {
		t.Fatalf("重连必须使用新连接且不重试: first=%v second=%v resolutions=%d", first.calls, second.calls, source.resolutions)
	}
	source.err = contracts.NewClosedError(17, errors.New("fixture closed"))
	if _, err := client.Pull(ctx, target); !errors.Is(err, contracts.ErrClosed) {
		t.Fatalf("连接来源错误须保留: %v", err)
	}
	if len(first.calls) != 1 || len(second.calls) != 1 {
		t.Fatal("来源失败不能 fallback 到缓存连接")
	}
	source.err, source.conn = nil, nil
	if _, err := client.Push(ctx, target); err == nil {
		t.Fatal("来源返回 nil 连接应报错而非 panic")
	}
	if _, err := NewGitClient(nil); err == nil {
		t.Fatal("nil conn 应拒绝")
	}
	if _, err := NewGitClientFrom(nil); err == nil {
		t.Fatal("nil source 应拒绝")
	}
}

func TestGitClientPreservesBridgeErrorWithoutRetry(t *testing.T) {
	for _, operation := range gitOperations() {
		t.Run(operation.method, func(t *testing.T) {
			serviceErr := contracts.NewServiceError(-32602, "Fixture rejection", json.RawMessage(`{"code":"network-error","detail":"fixture"}`))
			conn := &fakeGitConn{err: serviceErr}
			err := operation.run(gitClientForTest(t, conn), contracts.GitTarget{WorkspacePath: "/w", WorkspaceIdentity: "local-id"})
			var got *contracts.BridgeError
			if !errors.As(err, &got) || got != serviceErr || !errors.Is(err, contracts.ErrService) {
				t.Fatalf("BridgeError/code/data 不得被替换: %v", err)
			}
			if got.Code != -32602 || string(got.Data) != `{"code":"network-error","detail":"fixture"}` || len(conn.calls) != 1 {
				t.Fatalf("code 或调用次数不保真: %+v calls=%v", got, conn.calls)
			}
		})
	}
}
