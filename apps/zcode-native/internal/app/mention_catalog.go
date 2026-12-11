package app

import (
	"context"
	"strings"

	"zcode-native/internal/contracts"
)

// WorkbenchMentionCatalog 组合当前可用的公开目录：内置命令、任务列表会话与提示词库。
//
// plugins/skills/subagents/whiteboards/mcp 尚无本地数据源，返回空候选，
// 由各自功能任务（ND29–ND34/ND43）接入；这里不伪造条目。
type WorkbenchMentionCatalog struct {
	tasks         *TaskListController
	workspaces    *WorkspaceController
	commands      []contracts.Command
	promptLibrary *PromptLibraryController
	limit         int
}

// NewWorkbenchMentionCatalog 构造公开目录适配器。
func NewWorkbenchMentionCatalog(tasks *TaskListController, workspaces *WorkspaceController, commands []contracts.Command) *WorkbenchMentionCatalog {
	return &WorkbenchMentionCatalog{tasks: tasks, workspaces: workspaces, commands: commands, limit: 50}
}

// SetPromptLibrary 注入提示词库控制器；未注入时 prompts 分组返回空候选。
func (c *WorkbenchMentionCatalog) SetPromptLibrary(promptLibrary *PromptLibraryController) {
	if c == nil {
		return
	}
	c.promptLibrary = promptLibrary
}

// ListMentionCandidates 返回一个分组的当前候选；会话分组会触发 ND09 任务查询。
func (c *WorkbenchMentionCatalog) ListMentionCandidates(
	ctx context.Context,
	scope contracts.DraftScope,
	category contracts.MentionCategory,
	query string,
	limit int,
) ([]contracts.MentionCandidate, bool, error) {
	if limit <= 0 || limit > c.limit {
		limit = c.limit
	}
	switch category {
	case contracts.MentionCategoryCommands:
		return c.commandCandidates(), false, nil
	case contracts.MentionCategorySessions:
		return c.sessionCandidates(scope, query, limit)
	case contracts.MentionCategoryPrompts:
		if c.promptLibrary == nil {
			return nil, false, nil
		}
		return c.promptLibrary.MentionCandidates(query, limit)
	default:
		return nil, false, nil
	}
}

func (c *WorkbenchMentionCatalog) commandCandidates() []contracts.MentionCandidate {
	candidates := make([]contracts.MentionCandidate, 0, len(c.commands))
	for _, command := range c.commands {
		candidate := contracts.CandidateFromCommand(command)
		if candidate.Validate() == nil {
			candidates = append(candidates, candidate)
		}
	}
	return candidates
}

func (c *WorkbenchMentionCatalog) sessionCandidates(
	scope contracts.DraftScope,
	query string,
	limit int,
) ([]contracts.MentionCandidate, bool, error) {
	if c.tasks == nil || c.workspaces == nil {
		return nil, false, nil
	}
	scopes := c.workspaces.Scopes()
	if len(scopes) == 0 {
		return nil, false, nil
	}
	// 会话候选与草稿同一个 workspace identity；远端会话的读取随 ND45，不在这里跨 authority。
	search := strings.TrimSpace(query)
	taskQuery := contracts.TaskListQuery{
		Kind:   contracts.TaskListTimeline,
		Scopes: scopes,
		SortBy: contracts.TaskListSortUpdated,
		Search: search,
		Limit:  limit,
	}
	c.tasks.QueryAsync(taskQuery)
	view := c.tasks.Snapshot(taskQuery)
	candidates := make([]contracts.MentionCandidate, 0, len(view.Items))
	for _, item := range view.Items {
		if len(candidates) == limit {
			break
		}
		candidate := contracts.CandidateFromTask(item)
		if candidate.Validate() == nil {
			candidates = append(candidates, candidate)
		}
	}
	return candidates, view.Loading, view.Err
}
