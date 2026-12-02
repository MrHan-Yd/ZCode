package contracts

import (
	"fmt"
	"strings"
)

type GitLocalBranch struct {
	Name              string  `json:"name"`
	IsCurrent         bool    `json:"isCurrent"`
	UpstreamName      *string `json:"upstreamName"`
	CommitHash        *string `json:"commitHash"`
	CommitTimestampMs *int64  `json:"commitTimestampMs"`
}

type GitLocalBranchList struct {
	HeadRefType       string           `json:"headRefType"`
	CurrentBranchName *string          `json:"currentBranchName"`
	Branches          []GitLocalBranch `json:"branches"`
}

type GitBranchIssue struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Paths   []string `json:"paths,omitempty"`
	Detail  *string  `json:"detail,omitempty"`
}

type GitBranchMutationResult struct {
	OK         bool                 `json:"ok"`
	Action     string               `json:"action"`
	BranchName *string              `json:"branchName"`
	DidChange  bool                 `json:"didChange"`
	Created    bool                 `json:"created"`
	Summary    GitRepositorySummary `json:"summary"`
	Issues     []GitBranchIssue     `json:"issues"`
}

func (r GitBranchMutationResult) Validate() error {
	if r.Action != "switch" && r.Action != "create-and-switch" {
		return fmt.Errorf("未知 Git 分支动作")
	}
	if err := r.Summary.Validate(); err != nil {
		return err
	}
	for _, issue := range r.Issues {
		if issue.Message == "" {
			return fmt.Errorf("Git 分支问题缺少说明")
		}
		switch issue.Code {
		case "invalid-branch-name", "branch-already-exists", "target-branch-not-found", "tracked-changes-would-be-overwritten", "untracked-changes-would-be-overwritten", "conflicts-present", "operation-in-progress", "branch-in-other-worktree", "unknown":
		default:
			return fmt.Errorf("未知 Git 分支问题 %q", issue.Code)
		}
	}
	return nil
}

type GitGraphRef struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type GitGraphCommit struct {
	Hash         string        `json:"hash"`
	Parents      []string      `json:"parents"`
	Refs         []GitGraphRef `json:"refs"`
	Subject      string        `json:"subject"`
	AuthorName   *string       `json:"authorName"`
	AuthorEmail  *string       `json:"authorEmail,omitempty"`
	AuthoredAtMs *int64        `json:"authoredAtMs"`
}

func (c GitGraphCommit) Validate() error {
	if c.Hash == "" {
		return fmt.Errorf("Git 图谱提交缺少 hash")
	}
	for _, parent := range c.Parents {
		if parent == "" {
			return fmt.Errorf("Git 图谱父提交无效")
		}
	}
	for _, ref := range c.Refs {
		if ref.Name == "" {
			return fmt.Errorf("Git 图谱 ref 缺少名称")
		}
		switch ref.Kind {
		case "branch", "remote", "tag", "head":
		default:
			return fmt.Errorf("未知 Git 图谱 ref 类型")
		}
	}
	return nil
}

type GitGraphSearch struct {
	Value         string `json:"value"`
	Mode          string `json:"mode"`
	CaseSensitive bool   `json:"caseSensitive,omitempty"`
}

type GitGraphAuthor struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type GitGraphDate struct {
	FromMs *int64 `json:"fromMs,omitempty"`
	ToMs   *int64 `json:"toMs,omitempty"`
}

type GitGraphFilters struct {
	Search    *GitGraphSearch `json:"search,omitempty"`
	BranchRef string          `json:"branchRef,omitempty"`
	Author    *GitGraphAuthor `json:"author,omitempty"`
	Date      *GitGraphDate   `json:"date,omitempty"`
}

func (f GitGraphFilters) Validate() error {
	if f.Search != nil {
		if gitUTF16Length(f.Search.Value) > 512 || strings.ContainsRune(f.Search.Value, 0) || (f.Search.Mode != "literal" && f.Search.Mode != "regex") {
			return fmt.Errorf("Git 图谱搜索无效")
		}
	}
	if f.BranchRef != "" {
		validRef := strings.HasPrefix(f.BranchRef, "refs/heads/") && len(f.BranchRef) > len("refs/heads/") || strings.HasPrefix(f.BranchRef, "refs/remotes/") && len(f.BranchRef) > len("refs/remotes/")
		if !validRef || gitUTF16Length(f.BranchRef) > 1024 || strings.ContainsRune(f.BranchRef, 0) {
			return fmt.Errorf("Git 图谱分支过滤无效")
		}
	}
	if f.Author != nil && (gitUTF16Length(f.Author.Name) > 1024 || gitUTF16Length(f.Author.Email) > 1024 || strings.ContainsRune(f.Author.Name+f.Author.Email, 0)) {
		return fmt.Errorf("Git 图谱作者过滤无效")
	}
	if f.Date != nil && f.Date.FromMs != nil && f.Date.ToMs != nil && *f.Date.FromMs >= *f.Date.ToMs {
		return fmt.Errorf("Git 图谱日期范围无效")
	}
	return nil
}

func gitUTF16Length(value string) int {
	// Host 的 Zod 长度使用 JS UTF-16 code unit；补充字符不能按 Go rune 少算一半。
	length := 0
	for _, r := range value {
		length++
		if r > 0xffff {
			length++
		}
	}
	return length
}

type GitGraphQuery struct {
	MaxCount int             `json:"maxCount,omitempty"`
	Skip     int             `json:"skip,omitempty"`
	Filters  GitGraphFilters `json:"filters"`
	Cursor   string          `json:"cursor,omitempty"`
}

func (q GitGraphQuery) Validate() error {
	if err := q.Filters.Validate(); err != nil {
		return err
	}
	if q.MaxCount < 0 || q.Skip < 0 || len(q.Cursor) > 65536 || strings.ContainsRune(q.Cursor, 0) {
		return fmt.Errorf("Git 图谱分页参数无效")
	}
	return nil
}

type GitGraphResult struct {
	Commits []GitGraphCommit `json:"commits"`
	HasMore bool             `json:"hasMore"`
	Cursor  string           `json:"cursor,omitempty"`
}

type GitGraphFilterBranch struct {
	Ref  string `json:"ref"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type GitGraphFilterOptions struct {
	Branches []GitGraphFilterBranch `json:"branches"`
	Authors  []GitGraphAuthor       `json:"authors"`
}

// GitGraphEdge 使用相邻两行的 lane 坐标；分页未加载的父节点仍保留延伸线。
type GitGraphEdge struct{ From, To int }
type GitGraphRow struct {
	Commit    GitGraphCommit
	Lane      int
	Edges     []GitGraphEdge
	LaneCount int
}

func BuildGitGraphRows(commits []GitGraphCommit) []GitGraphRow {
	lanes := []string{}
	rows := make([]GitGraphRow, 0, len(commits))
	for _, commit := range commits {
		lane := -1
		for i, hash := range lanes {
			if hash == commit.Hash {
				lane = i
				break
			}
		}
		if lane < 0 {
			lane = len(lanes)
			lanes = append(lanes, commit.Hash)
		}
		before := append([]string(nil), lanes...)
		next := append([]string(nil), lanes...)
		next = append(next[:lane], next[lane+1:]...)
		for i, parent := range commit.Parents {
			found := false
			for _, hash := range next {
				if hash == parent {
					found = true
					break
				}
			}
			if !found {
				at := lane + i
				if at > len(next) {
					at = len(next)
				}
				next = append(next, "")
				copy(next[at+1:], next[at:])
				next[at] = parent
			}
		}
		row := GitGraphRow{Commit: commit, Lane: lane, LaneCount: len(before)}
		if len(next) > row.LaneCount {
			row.LaneCount = len(next)
		}
		for from, hash := range before {
			if from == lane {
				continue
			}
			for to, target := range next {
				if target == hash {
					row.Edges = append(row.Edges, GitGraphEdge{from, to})
					break
				}
			}
		}
		for _, parent := range commit.Parents {
			for to, hash := range next {
				if hash == parent {
					row.Edges = append(row.Edges, GitGraphEdge{lane, to})
					break
				}
			}
		}
		rows = append(rows, row)
		lanes = next
	}
	return rows
}
