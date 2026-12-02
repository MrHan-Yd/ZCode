package transport

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

func gitMutateField(t *testing.T, raw json.RawMessage, path string, remove bool) json.RawMessage {
	t.Helper()
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(path, ".")
	current := root
	for _, part := range parts[:len(parts)-1] {
		switch value := current.(type) {
		case map[string]any:
			current = value[part]
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index >= len(value) {
				t.Fatalf("fixture 路径无效: %s", path)
			}
			current = value[index]
		default:
			t.Fatalf("fixture 路径无效: %s", path)
		}
	}
	object, ok := current.(map[string]any)
	if !ok {
		t.Fatalf("fixture 不是对象: %s", path)
	}
	field := parts[len(parts)-1]
	if _, ok := object[field]; !ok {
		t.Fatalf("fixture 缺少字段: %s", path)
	}
	if remove {
		delete(object, field)
	} else {
		object[field] = nil
	}
	result, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestGitClientRequiredFieldsAndNullSemantics(t *testing.T) {
	// ? 表示字段必须存在，但共享 DTO 允许显式 null。
	fields := map[string][]string{
		"getRepositorySummary":        {"workspacePath", "repoRoot", "workspaceInRepoPath", "autoRefreshWatchPaths", "autoRefreshWatchPaths.0.path", "autoRefreshWatchPaths.0.recursive", "branchName?", "trackingBranchName?", "headRefType", "ahead", "behind", "isDirty", "isGitAvailable", "isRepository"},
		"getWorkspaceRepositoryInfo":  {"workspacePath", "kind", "isGitAvailable"},
		"getIdentity":                 {"userName?", "userEmail?", "nameSource?", "emailSource?"},
		"getChanges":                  {"0.path", "0.repoRelativePath", "0.workspaceRelativePath", "0.kind", "0.section", "0.added", "0.removed", "0.isStaged", "0.isUntracked", "0.isConflicted"},
		"getDiff":                     {"path", "availability", "patch?", "beforeContent?", "afterContent?"},
		"getBranchComparison":         {"baseRef?", "headRef?", "comparisonLabel?", "changes", "changes.0.isConflicted"},
		"refresh":                     {"summary", "identity?", "unstagedChanges", "stagedChanges", "branchComparison?", "summary.ahead", "identity.userName?", "branchComparison.baseRef?", "stagedChanges.0.added"},
		"getLocalBranches":            {"headRefType", "currentBranchName?", "branches", "branches.0.name", "branches.0.isCurrent", "branches.0.upstreamName?", "branches.0.commitHash?", "branches.0.commitTimestampMs?"},
		"getCommitGraph":              {"commits", "hasMore", "commits.0.hash", "commits.0.parents", "commits.0.refs", "commits.0.refs.0.name", "commits.0.refs.0.kind", "commits.0.subject", "commits.0.authorName?", "commits.0.authoredAtMs?"},
		"getCommitGraphFilterOptions": {"branches", "authors", "branches.0.ref", "branches.0.name", "branches.0.kind", "authors.0.name", "authors.0.email"},
		"switchBranch":                {"ok", "action", "branchName?", "didChange", "created", "summary", "issues", "issues.0.code", "issues.0.message"},
		"createBranchAndSwitch":       {"ok", "action", "branchName?", "didChange", "created", "summary", "issues"},
		"commit":                      {"commitHash", "summary"},
		"push":                        {"branchName?", "trackingBranchName?", "remoteName?", "setUpstream", "summary"},
		"pull":                        {"branchName?", "trackingBranchName?", "remoteName?", "updated", "commitCount?", "fileCount?", "added?", "removed?", "summary"},
		"generateCommitMessage":       {"message", "providerId", "model"},
	}
	for _, operation := range gitOperations() {
		for _, marked := range fields[operation.method] {
			path := strings.TrimSuffix(marked, "?")
			for _, mode := range []string{"missing", "null"} {
				if mode == "null" && strings.HasSuffix(marked, "?") {
					continue
				}
				t.Run(operation.method+"/"+path+"/"+mode, func(t *testing.T) {
					conn := &fakeGitConn{responses: gitResponses()}
					key := "git." + operation.method
					conn.responses[key] = gitMutateField(t, conn.responses[key], path, mode == "missing")
					if err := operation.run(gitClientForTest(t, conn), contracts.GitTarget{WorkspacePath: "/w", WorkspaceIdentity: "local-id"}); err == nil {
						t.Fatalf("必填字段 %s 不能 %s", path, mode)
					}
				})
			}
		}
	}
}

func TestGitClientRejectsInvalidRuntimeDTOs(t *testing.T) {
	cases := []struct {
		name, method, raw string
	}{
		{"summary enum", "getRepositorySummary", strings.Replace(gitSummaryFixture, `"headRefType":"branch"`, `"headRefType":"unknown"`, 1)},
		{"negative ahead", "getRepositorySummary", strings.Replace(gitSummaryFixture, `"ahead":0`, `"ahead":-1`, 1)},
		{"fractional behind", "getRepositorySummary", strings.Replace(gitSummaryFixture, `"behind":0`, `"behind":0.5`, 1)},
		{"nonfinite count", "getRepositorySummary", strings.Replace(gitSummaryFixture, `"ahead":0`, `"ahead":1e999`, 1)},
		{"wrong bool", "getRepositorySummary", strings.Replace(gitSummaryFixture, `"isDirty":true`, `"isDirty":"true"`, 1)},
		{"unknown field", "getRepositorySummary", strings.Replace(gitSummaryFixture, `"ahead":0`, `"ahead":0,"unexpected":true`, 1)},
		{"repository kind", "getWorkspaceRepositoryInfo", `{"workspacePath":"/w","kind":"bare","isGitAvailable":true}`},
		{"unknown change kind", "getChanges", `[` + strings.Replace(gitUnstagedFixture, `"kind":"modified"`, `"kind":"copied"`, 1) + `]`},
		{"unknown change section", "getChanges", `[` + strings.Replace(gitUnstagedFixture, `"section":"unstaged"`, `"section":"unknown"`, 1) + `]`},
		{"negative change count", "getChanges", `[` + strings.Replace(gitUnstagedFixture, `"added":2`, `"added":-1`, 1) + `]`},
		{"conflicted flag mismatch", "getChanges", `[` + strings.Replace(gitUnstagedFixture, `"isConflicted":false`, `"isConflicted":true`, 1) + `]`},
		{"null change element", "getChanges", `[null]`},
		{"missing patch", "getDiff", `{"path":"/w/a.go","availability":"patch","patch":null,"beforeContent":null,"afterContent":null}`},
		{"unknown diff availability", "getDiff", `{"path":"/w/a.go","availability":"empty","patch":null,"beforeContent":null,"afterContent":null}`},
		{"branch source mismatch", "getBranchComparison", `{"baseRef":null,"headRef":null,"comparisonLabel":null,"changes":[` + gitUnstagedFixture + `]}`},
		{"refresh source mismatch", "refresh", `{"summary":` + gitSummaryFixture + `,"identity":null,"unstagedChanges":[` + gitStagedFixture + `],"stagedChanges":[],"branchComparison":null}`},
		{"branch head enum", "getLocalBranches", strings.Replace(gitBranchListFixture, `"headRefType":"branch"`, `"headRefType":"unknown"`, 1)},
		{"empty branch name", "getLocalBranches", strings.Replace(gitBranchListFixture, `"name":"main"`, `"name":""`, 1)},
		{"nonfinite branch date", "getLocalBranches", strings.Replace(gitBranchListFixture, `"commitTimestampMs":null`, `"commitTimestampMs":1e999`, 1)},
		{"invalid graph ref", "getCommitGraph", strings.Replace(gitGraphFixture, `"kind":"branch"`, `"kind":"stash"`, 1)},
		{"empty graph hash", "getCommitGraph", strings.Replace(gitGraphFixture, `"hash":"fixture-hash"`, `"hash":""`, 1)},
		{"empty graph parent", "getCommitGraph", strings.Replace(gitGraphFixture, `"fixture-parent"`, `""`, 1)},
		{"fractional graph date", "getCommitGraph", strings.Replace(gitGraphFixture, `"authoredAtMs":null`, `"authoredAtMs":0.5`, 1)},
		{"filter branch enum", "getCommitGraphFilterOptions", strings.Replace(gitFilterOptionsFixture, `"kind":"branch"`, `"kind":"tag"`, 1)},
		{"invalid filter ref", "getCommitGraphFilterOptions", strings.Replace(gitFilterOptionsFixture, `"refs/heads/main"`, `"main"`, 1)},
		{"unknown branch issue", "switchBranch", `{"ok":false,"action":"switch","branchName":null,"didChange":false,"created":false,"summary":` + gitSummaryFixture + `,"issues":[{"code":"unknown-new-code","message":"Fixture"}]}`},
		{"wrong branch action", "switchBranch", `{"ok":true,"action":"create-and-switch","branchName":"topic","didChange":true,"created":true,"summary":` + gitSummaryFixture + `,"issues":[]}`},
		{"empty commit hash", "commit", `{"commitHash":"","summary":` + gitSummaryFixture + `}`},
		{"negative pull count", "pull", `{"branchName":null,"trackingBranchName":null,"remoteName":null,"updated":false,"commitCount":-1,"fileCount":null,"added":null,"removed":null,"summary":` + gitSummaryFixture + `}`},
		{"empty generated message", "generateCommitMessage", `{"message":" ","providerId":"p","model":"m"}`},
		{"missing generation model", "generateCommitMessage", `{"message":"Fixture","providerId":"p"}`},
		{"invalid ignored path", "getIgnoredPaths", `[false]`},
		{"null ignored path", "getIgnoredPaths", `[null]`},
		{"unexpected stage result", "stagePaths", `true`},
		{"unexpected unstage result", "unstagePaths", `{}`},
		{"unexpected discard result", "discardPaths", `[]`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			conn := &fakeGitConn{responses: gitResponses()}
			conn.responses["git."+test.method] = json.RawMessage(test.raw)
			for _, operation := range gitOperations() {
				if operation.method == test.method {
					if err := operation.run(gitClientForTest(t, conn), contracts.GitTarget{WorkspacePath: "/w", WorkspaceIdentity: "local-id"}); err == nil {
						t.Fatal("无效运行时 DTO 必须被拒绝")
					}
					return
				}
			}
			t.Fatalf("没有覆盖方法 %s", test.method)
		})
	}
}

func TestGitClientRejectsNullOrMalformedTopLevel(t *testing.T) {
	for _, operation := range gitOperations() {
		if operation.method == "stagePaths" || operation.method == "unstagePaths" || operation.method == "discardPaths" {
			continue
		}
		for _, raw := range []string{`null`, `{`, `false`} {
			t.Run(operation.method+"/"+raw, func(t *testing.T) {
				conn := &fakeGitConn{responses: gitResponses()}
				conn.responses["git."+operation.method] = json.RawMessage(raw)
				if err := operation.run(gitClientForTest(t, conn), contracts.GitTarget{WorkspacePath: "/w", WorkspaceIdentity: "local-id"}); err == nil {
					t.Fatal("null/损坏/错误类型结果不能伪造为空事实")
				}
			})
		}
	}
}

func TestGitClientDoesNotLeakMalformedModelConfigValues(t *testing.T) {
	conn := &fakeGitConn{responses: gitResponses()}
	conn.responses["model-selection.getView"] = json.RawMessage(`{"revision":1,"providers":[{"providerId":"p","config":"synthetic-sensitive-config","models":[]}]}`)
	_, err := gitClientForTest(t, conn).GetModelCatalog(context.Background())
	if err == nil || strings.Contains(err.Error(), "synthetic-sensitive-config") {
		t.Fatalf("解码错误不能包含原始 config: %v", err)
	}
}

func TestGitClientPreservesUnavailableAndNullableResults(t *testing.T) {
	conn := &fakeGitConn{responses: gitResponses()}
	client := gitClientForTest(t, conn)
	ctx := context.Background()
	target := contracts.GitTarget{WorkspacePath: "/w"}
	conn.responses["git.getRepositorySummary"] = json.RawMessage(`{"workspacePath":"/w","repoRoot":"","workspaceInRepoPath":"","autoRefreshWatchPaths":[],"branchName":null,"trackingBranchName":null,"headRefType":"detached","ahead":0,"behind":0,"isDirty":false,"isGitAvailable":false,"isRepository":false}`)
	summary, err := client.GetRepositorySummary(ctx, target)
	if err != nil || summary.Available() || summary.BranchName != nil {
		t.Fatalf("不能把 Git 不可用伪造为可用仓库: %+v err=%v", summary, err)
	}
	for _, availability := range []string{"binary", "truncated", "unavailable"} {
		conn.responses["git.getDiff"] = json.RawMessage(`{"path":"/w/a.go","availability":"` + availability + `","patch":null,"beforeContent":null,"afterContent":null,"summary":null}`)
		diff, err := client.GetDiff(ctx, target, contracts.GitSourceUnstaged, "/w/a.go")
		if err != nil || diff.Availability != availability || diff.Patch != nil {
			t.Fatalf("diff 状态应保真: %+v err=%v", diff, err)
		}
	}
	result, err := client.SwitchBranch(ctx, target, "topic")
	if err != nil || result.OK || len(result.Issues) != 1 || result.Issues[0].Code != "conflicts-present" {
		t.Fatalf("结构化分支保护结果应保真: %+v err=%v", result, err)
	}
}
