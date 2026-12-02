package transport

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf16"

	"zcode-native/internal/contracts"
)

var gitBranchesWire = gitWireObject(map[string]gitWireRule{
	"headRefType": gitWireEnum("branch", "detached"), "currentBranchName": gitWireNullString,
	"branches": gitWireArray(gitWireObject(map[string]gitWireRule{
		"name": gitWireName, "isCurrent": gitWireBool, "upstreamName": gitWireNullString,
		"commitHash": gitWireNullString, "commitTimestampMs": gitWireTime,
	})),
})

var gitGraphWire = gitWireObject(map[string]gitWireRule{
	"commits": gitWireArray(gitWireObject(map[string]gitWireRule{
		"hash": gitWireName, "parents": gitWireArray(gitWireName),
		"refs":    gitWireArray(gitWireObject(map[string]gitWireRule{"name": gitWireName, "kind": gitWireEnum("branch", "remote", "tag", "head")})),
		"subject": gitWireString, "authorName": gitWireNullString,
		"authorEmail": gitWireOptional(gitWireNullString), "authoredAtMs": gitWireTime,
	})),
	"hasMore": gitWireBool, "cursor": gitWireOptional(gitWireName),
})

var gitAuthorWire = gitWireObject(map[string]gitWireRule{"name": gitWireString, "email": gitWireString})
var gitFilterOptionsWire = gitWireObject(map[string]gitWireRule{
	"branches": gitWireArray(gitWireObject(map[string]gitWireRule{
		"ref": gitWireName, "name": gitWireName, "kind": gitWireEnum("branch", "remote"),
	})),
	"authors": gitWireArray(gitAuthorWire),
})

func (c *GitClient) GetLocalBranches(ctx context.Context, target contracts.GitTarget) (contracts.GitLocalBranchList, error) {
	return gitQuery[contracts.GitLocalBranchList](c, ctx, target, "getLocalBranches", false, nil, gitBranchesWire)
}

func (c *GitClient) GetCommitGraph(ctx context.Context, target contracts.GitTarget, query contracts.GitGraphQuery) (contracts.GitGraphResult, error) {
	if _, err := gitTargetParams(target, true); err != nil {
		return contracts.GitGraphResult{}, err
	}
	if err := gitValidateGraphQuery(query); err != nil {
		return contracts.GitGraphResult{}, err
	}
	fields := map[string]any{"filters": query.Filters}
	if query.MaxCount != 0 {
		fields["maxCount"] = query.MaxCount
	}
	if query.Skip != 0 {
		fields["skip"] = query.Skip
	}
	if query.Cursor != "" {
		fields["cursor"] = query.Cursor
	}
	result, err := gitQuery[contracts.GitGraphResult](c, ctx, target, "getCommitGraph", true, fields, gitGraphWire)
	if err == nil {
		for _, commit := range result.Commits {
			if err = commit.Validate(); err != nil {
				break
			}
		}
	}
	if err == nil && result.Cursor != "" {
		err = gitBoundedText(result.Cursor, 65536)
	}
	if err != nil {
		return contracts.GitGraphResult{}, err
	}
	return result, nil
}

func (c *GitClient) GetCommitGraphFilterOptions(ctx context.Context, target contracts.GitTarget) (contracts.GitGraphFilterOptions, error) {
	result, err := gitQuery[contracts.GitGraphFilterOptions](c, ctx, target, "getCommitGraphFilterOptions", true, nil, gitFilterOptionsWire)
	if err == nil {
		for _, branch := range result.Branches {
			prefix := "refs/heads/"
			if branch.Kind == "remote" {
				prefix = "refs/remotes/"
			}
			if err = gitValidateBranchRef(branch.Ref, prefix); err != nil {
				break
			}
		}
	}
	if err == nil {
		for _, author := range result.Authors {
			if err = gitBoundedText(author.Name, 1024); err != nil {
				break
			}
			if err = gitBoundedText(author.Email, 1024); err != nil {
				break
			}
		}
	}
	if err != nil {
		return contracts.GitGraphFilterOptions{}, err
	}
	return result, nil
}

func gitBoundedText(value string, limit int) error {
	// Zod 的 string.max 按 JavaScript UTF-16 长度校验，不能按 Go 字节或 rune 放宽。
	if strings.ContainsRune(value, 0) || len(utf16.Encode([]rune(value))) > limit {
		return fmt.Errorf("Git 图谱文本超出边界")
	}
	return nil
}

func gitValidateBranchRef(ref, prefix string) error {
	if err := gitBoundedText(ref, 1024); err != nil {
		return err
	}
	if !strings.HasPrefix(ref, prefix) || len(ref) == len(prefix) {
		return fmt.Errorf("Git 图谱分支 ref 无效")
	}
	return nil
}

func gitValidateGraphQuery(query contracts.GitGraphQuery) error {
	if err := query.Validate(); err != nil {
		return err
	}
	filters := query.Filters
	if filters.Search != nil {
		if err := gitBoundedText(filters.Search.Value, 512); err != nil {
			return err
		}
	}
	if filters.BranchRef != "" {
		prefix := "refs/heads/"
		if strings.HasPrefix(filters.BranchRef, "refs/remotes/") {
			prefix = "refs/remotes/"
		}
		if err := gitValidateBranchRef(filters.BranchRef, prefix); err != nil {
			return err
		}
	}
	if filters.Author != nil {
		if err := gitBoundedText(filters.Author.Name, 1024); err != nil {
			return err
		}
		if err := gitBoundedText(filters.Author.Email, 1024); err != nil {
			return err
		}
	}
	if filters.Date != nil {
		for _, timestamp := range []*int64{filters.Date.FromMs, filters.Date.ToMs} {
			if timestamp != nil && (*timestamp > 9007199254740991 || *timestamp < -9007199254740991) {
				return fmt.Errorf("Git 图谱日期超出安全整数范围")
			}
		}
	}
	return gitBoundedText(query.Cursor, 65536)
}
