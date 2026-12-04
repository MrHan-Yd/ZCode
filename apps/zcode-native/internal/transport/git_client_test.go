package transport

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

const gitSummaryFixture = `{"workspacePath":"/w","repoRoot":"/w","workspaceInRepoPath":".","autoRefreshWatchPaths":[{"path":"/w/.git","recursive":true}],"branchName":"main","trackingBranchName":null,"headRefType":"branch","ahead":0,"behind":0,"isDirty":true,"isGitAvailable":true,"isRepository":true}`
const gitUnstagedFixture = `{"path":"/w/a.go","repoRelativePath":"a.go","workspaceRelativePath":"a.go","x":".","y":"M","kind":"modified","section":"unstaged","added":2,"removed":1,"isStaged":false,"isUntracked":false,"isConflicted":false}`
const gitStagedFixture = `{"path":"/w/a.go","repoRelativePath":"a.go","workspaceRelativePath":"a.go","kind":"modified","section":"staged","added":1,"removed":0,"isStaged":true,"isUntracked":false,"isConflicted":false}`
const gitBranchFixture = `{"path":"/w/a.go","repoRelativePath":"a.go","workspaceRelativePath":"a.go","kind":"modified","section":"branch","added":3,"removed":1,"isStaged":false,"isUntracked":false,"isConflicted":false}`
const gitIdentityFixture = `{"userName":null,"userEmail":null,"nameSource":null,"emailSource":null,"scopeLabel":null}`
const gitComparisonFixture = `{"baseRef":null,"headRef":"main","comparisonLabel":null,"changes":[` + gitBranchFixture + `]}`
const gitBranchListFixture = `{"headRefType":"branch","currentBranchName":"main","branches":[{"name":"main","isCurrent":true,"upstreamName":null,"commitHash":null,"commitTimestampMs":null}]}`
const gitGraphFixture = `{"commits":[{"hash":"fixture-hash","parents":["fixture-parent"],"refs":[{"name":"main","kind":"branch"}],"subject":"Fixture commit","authorName":null,"authorEmail":null,"authoredAtMs":null}],"hasMore":false,"cursor":"fixture-cursor"}`
const gitFilterOptionsFixture = `{"branches":[{"ref":"refs/heads/main","name":"main","kind":"branch"}],"authors":[{"name":"Fixture Author","email":"author@example.test"}]}`
const gitModelViewFixture = `{"revision":2,"providers":[{"providerId":"fixture-provider","providerName":"Fixture Provider","templateId":null,"config":{},"models":[{"modelId":"fixture-model","config":{}}]}],"preferredSelection":{"providerId":"fixture-provider","modelId":"fixture-model","options":{"reasoningLevel":"high"}}}`

func gitResponses() map[string]json.RawMessage {
	return map[string]json.RawMessage{
		"git.getRepositorySummary":        json.RawMessage(gitSummaryFixture),
		"git.getWorkspaceRepositoryInfo":  json.RawMessage(`{"workspacePath":"/w","kind":"main-tree","isGitAvailable":true}`),
		"git.refresh":                     json.RawMessage(`{"summary":` + gitSummaryFixture + `,"identity":` + gitIdentityFixture + `,"unstagedChanges":[` + gitUnstagedFixture + `],"stagedChanges":[` + gitStagedFixture + `],"branchComparison":` + gitComparisonFixture + `}`),
		"git.getChanges":                  json.RawMessage(`[` + gitUnstagedFixture + `]`),
		"git.getDiff":                     json.RawMessage(`{"path":"/w/a.go","availability":"patch","patch":"fixture patch","beforeContent":null,"afterContent":null}`),
		"git.getBranchComparison":         json.RawMessage(gitComparisonFixture),
		"git.getIgnoredPaths":             json.RawMessage(`["/w/ignored"]`),
		"git.getIdentity":                 json.RawMessage(gitIdentityFixture),
		"git.getLocalBranches":            json.RawMessage(gitBranchListFixture),
		"git.getCommitGraph":              json.RawMessage(gitGraphFixture),
		"git.getCommitGraphFilterOptions": json.RawMessage(gitFilterOptionsFixture),
		"git.switchBranch":                json.RawMessage(`{"ok":false,"action":"switch","branchName":"topic","didChange":false,"created":false,"summary":` + gitSummaryFixture + `,"issues":[{"code":"conflicts-present","message":"Fixture conflict","paths":["a.go"],"detail":null}]}`),
		"git.createBranchAndSwitch":       json.RawMessage(`{"ok":true,"action":"create-and-switch","branchName":"topic","didChange":true,"created":true,"summary":` + gitSummaryFixture + `,"issues":[]}`),
		"git.stagePaths":                  json.RawMessage(`null`),
		"git.unstagePaths":                json.RawMessage(`null`),
		"git.discardPaths":                json.RawMessage(`null`),
		"git.commit":                      json.RawMessage(`{"commitHash":"fixture-hash","summary":` + gitSummaryFixture + `}`),
		"git.push":                        json.RawMessage(`{"branchName":"main","trackingBranchName":null,"remoteName":null,"setUpstream":false,"summary":` + gitSummaryFixture + `}`),
		"git.pull":                        json.RawMessage(`{"branchName":"main","trackingBranchName":null,"remoteName":null,"updated":false,"commitCount":null,"fileCount":0,"added":0,"removed":0,"summary":` + gitSummaryFixture + `}`),
		"git.generateCommitMessage":       json.RawMessage(`{"message":"Fixture commit","providerId":"fixture-provider","model":"fixture-model"}`),
		"model-selection.getView":         json.RawMessage(gitModelViewFixture),
		"setting.get":                     json.RawMessage(`{"gitCommitMessageModelSelection":null}`),
		"setting.update":                  json.RawMessage(`null`),
	}
}

type fakeGitConn struct {
	calls     []recordedCall
	listens   []recordedListen
	responses map[string]json.RawMessage
	err       error
}

func (f *fakeGitConn) Call(_ context.Context, channel, method string, args []any) (json.RawMessage, error) {
	f.calls = append(f.calls, recordedCall{channel: channel, method: method, args: args})
	if f.err != nil {
		return nil, f.err
	}
	if raw, ok := f.responses[channel+"."+method]; ok {
		return raw, nil
	}
	return json.RawMessage(`null`), nil
}

func (f *fakeGitConn) Listen(_ context.Context, channel, event string, arg any) (ports.EventStream, error) {
	f.listens = append(f.listens, recordedListen{channel: channel, event: event, arg: arg})
	return nil, nil
}
func (f *fakeGitConn) Close() error                         { return nil }
func (f *fakeGitConn) WaitInitialize(context.Context) error { return nil }

func gitClientForTest(t *testing.T, conn ports.ChannelConn) *GitClient {
	t.Helper()
	client, err := NewGitClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func gitAssertCall(t *testing.T, call recordedCall, channel, method, args string) {
	t.Helper()
	if call.channel != channel || call.method != method {
		t.Fatalf("RPC = %s.%s, want %s.%s", call.channel, call.method, channel, method)
	}
	var got, want any
	if err := json.Unmarshal([]byte(marshalArgs(t, call.args)), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(args), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RPC args = %s, want %s", marshalArgs(t, call.args), args)
	}
}

type gitOperationFixture struct {
	method string
	args   string
	run    func(*GitClient, contracts.GitTarget) error
}

func gitOperations() []gitOperationFixture {
	ctx := context.Background()
	base := `[{"workspacePath":"/w"}]`
	return []gitOperationFixture{
		{"getRepositorySummary", base, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.GetRepositorySummary(ctx, target)
			return err
		}},
		{"getWorkspaceRepositoryInfo", base, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.GetWorkspaceRepositoryInfo(ctx, target)
			return err
		}},
		{"refresh", `[{"workspacePath":"/w","includeIdentity":true,"includeBranchComparison":true}]`, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.Refresh(ctx, target)
			return err
		}},
		{"getChanges", `[{"workspacePath":"/w","sourceId":"unstaged"}]`, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.GetChanges(ctx, target, contracts.GitSourceUnstaged)
			return err
		}},
		{"getDiff", `[{"workspacePath":"/w","path":"/w/a.go","sourceId":"unstaged"}]`, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.GetDiff(ctx, target, contracts.GitSourceUnstaged, "/w/a.go")
			return err
		}},
		{"getBranchComparison", base, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.GetBranchComparison(ctx, target)
			return err
		}},
		{"getIgnoredPaths", `[{"workspacePath":"/w","paths":["/w/ignored"]}]`, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.GetIgnoredPaths(ctx, target, []string{"/w/ignored"})
			return err
		}},
		{"getIdentity", base, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.GetIdentity(ctx, target)
			return err
		}},
		{"getLocalBranches", base, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.GetLocalBranches(ctx, target)
			return err
		}},
		{"getCommitGraph", `[{"workspacePath":"/w","workspaceIdentity":"local-id","maxCount":25,"skip":5,"cursor":"fixture-cursor","filters":{"search":{"value":"fix","mode":"literal","caseSensitive":true},"branchRef":"refs/heads/main","author":{"name":"Fixture Author","email":"author@example.test"},"date":{"fromMs":0,"toMs":10}}}]`, func(c *GitClient, target contracts.GitTarget) error {
			from, to := int64(0), int64(10)
			_, err := c.GetCommitGraph(ctx, target, contracts.GitGraphQuery{MaxCount: 25, Skip: 5, Cursor: "fixture-cursor", Filters: contracts.GitGraphFilters{
				Search: &contracts.GitGraphSearch{Value: "fix", Mode: "literal", CaseSensitive: true}, BranchRef: "refs/heads/main",
				Author: &contracts.GitGraphAuthor{Name: "Fixture Author", Email: "author@example.test"}, Date: &contracts.GitGraphDate{FromMs: &from, ToMs: &to},
			}})
			return err
		}},
		{"getCommitGraphFilterOptions", `[{"workspacePath":"/w","workspaceIdentity":"local-id"}]`, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.GetCommitGraphFilterOptions(ctx, target)
			return err
		}},
		{"switchBranch", `[{"workspacePath":"/w","targetBranchName":"topic"}]`, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.SwitchBranch(ctx, target, "topic")
			return err
		}},
		{"createBranchAndSwitch", `[{"workspacePath":"/w","branchName":"topic","startPoint":"main"}]`, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.CreateBranchAndSwitch(ctx, target, "topic", "main")
			return err
		}},
		{"stagePaths", `[{"workspacePath":"/w","paths":["/w/a.go"]}]`, func(c *GitClient, target contracts.GitTarget) error {
			return c.StagePaths(ctx, target, []string{"/w/a.go"})
		}},
		{"unstagePaths", `[{"workspacePath":"/w","paths":["/w/a.go"]}]`, func(c *GitClient, target contracts.GitTarget) error {
			return c.UnstagePaths(ctx, target, []string{"/w/a.go"})
		}},
		{"discardPaths", `[{"workspacePath":"/w","paths":["/w/a.go"],"staged":true}]`, func(c *GitClient, target contracts.GitTarget) error {
			return c.DiscardPaths(ctx, target, []string{"/w/a.go"}, true)
		}},
		{"commit", `[{"workspacePath":"/w","message":"Fixture commit","paths":["/w/a.go"],"stagedOnly":true}]`, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.Commit(ctx, target, contracts.GitCommitRequest{Message: "Fixture commit", Paths: []string{"/w/a.go"}, StagedOnly: true})
			return err
		}},
		{"push", base, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.Push(ctx, target)
			return err
		}},
		{"pull", base, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.Pull(ctx, target)
			return err
		}},
		{"generateCommitMessage", `[{"workspacePath":"/w","workspaceIdentity":"local-id","locale":"zh-CN","includeUnstaged":false,"currentSessionFilePaths":["a.go"],"excludePaths":["b.go"],"stagedPaths":["a.go"],"conversationContext":{"sessionId":"fixture-session","omittedMessageCount":2,"messages":[{"role":"user","content":"Fixture request"},{"role":"assistant","content":"Fixture response"}]},"selection":{"providerId":"fixture-provider","modelId":"fixture-model","options":{"reasoningLevel":"high"}}}]`, func(c *GitClient, target contracts.GitTarget) error {
			_, err := c.GenerateCommitMessage(ctx, target, contracts.GitGenerateRequest{
				Locale: "zh-CN", IncludeUnstaged: false, CurrentSessionFilePaths: []string{"a.go"}, ExcludePaths: []string{"b.go"}, StagedPaths: []string{"a.go"},
				ConversationContext: &contracts.GitConversationContext{SessionID: "fixture-session", OmittedMessageCount: 2, Messages: []contracts.GitConversationMessage{{Role: "user", Content: "Fixture request"}, {Role: "assistant", Content: "Fixture response"}}},
				Selection:           &contracts.DraftModelSelection{ProviderID: "fixture-provider", ModelID: "fixture-model", ReasoningLevel: "high"},
			})
			return err
		}},
	}
}

func TestGitClientExactRPCMapping(t *testing.T) {
	if len(gitOperations()) != 20 {
		t.Fatal("fixture 必须覆盖当前全部 20 个 IGitService 方法")
	}
	for _, operation := range gitOperations() {
		t.Run(operation.method, func(t *testing.T) {
			conn := &fakeGitConn{responses: gitResponses()}
			client := gitClientForTest(t, conn)
			if err := operation.run(client, contracts.GitTarget{WorkspacePath: "/w", WorkspaceIdentity: " local-id "}); err != nil {
				t.Fatal(err)
			}
			if len(conn.calls) != 1 || len(conn.listens) != 0 {
				t.Fatalf("Git 只执行一次 Promise RPC，不订阅事件: calls=%v listens=%v", conn.calls, conn.listens)
			}
			gitAssertCall(t, conn.calls[0], "git", operation.method, operation.args)
		})
	}
}

func TestGitClientDefaultAllowlist(t *testing.T) {
	if ChannelGit != "git" || ChannelModelSelection != "model-selection" || ChannelProviderSettings != "provider-settings" {
		t.Fatal("公开 channel 名必须与 ServiceChannels 一致")
	}
	allowlist := DefaultAllowlist()
	for _, channel := range []string{ChannelGit, ChannelModelSelection, ChannelSetting, ChannelProviderSettings} {
		if !allowlist.Allows(channel) {
			t.Fatalf("默认 allowlist 缺少 %s", channel)
		}
	}
	for _, denied := range []string{"git-repo", "eval"} {
		if allowlist.Allows(denied) {
			t.Fatalf("不应扩大公开边界: %s", denied)
		}
	}
	var _ ports.GitService = (*GitClient)(nil)
}
