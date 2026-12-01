package contracts

import (
	"fmt"
	"strings"
)

// 本文件定义 ND09 工作台数据面的纯合同：workspace scope、任务列表查询与变更、
// 文件候选与设置投影。只依赖标准库，不包含 IO 或服务实现。

// TaskListKind 对应 Host listTaskList 的 membership 分区。
type TaskListKind string

const (
	// TaskListPinned 是置顶且未归档的任务。
	TaskListPinned TaskListKind = "pinned"
	// TaskListArchived 是已归档任务。
	TaskListArchived TaskListKind = "archived"
	// TaskListTimeline 是未置顶且未归档的任务。
	TaskListTimeline TaskListKind = "timeline"
	// TaskListActive 是全部未归档任务。
	TaskListActive TaskListKind = "active"
)

// IsValidTaskListKind 判断 kind 是否属于 Host 合同。
func IsValidTaskListKind(kind TaskListKind) bool {
	switch kind {
	case TaskListPinned, TaskListArchived, TaskListTimeline, TaskListActive:
		return true
	default:
		return false
	}
}

// TaskListSortBy 是任务列表排序方式。
type TaskListSortBy string

const (
	// TaskListSortUpdated 按最近更新排序。
	TaskListSortUpdated TaskListSortBy = "updated"
	// TaskListSortCreated 按创建时间排序。
	TaskListSortCreated TaskListSortBy = "created"
)

// IsValidTaskListSortBy 判断排序方式是否合法。
func IsValidTaskListSortBy(sortBy TaskListSortBy) bool {
	switch sortBy {
	case TaskListSortUpdated, TaskListSortCreated:
		return true
	default:
		return false
	}
}

// WorkspacePurpose 区分项目与普通聊天 workspace。
type WorkspacePurpose string

const (
	// WorkspacePurposeProject 是项目 workspace。
	WorkspacePurposeProject WorkspacePurpose = "project"
	// WorkspacePurposeConversation 是普通聊天 workspace。
	WorkspacePurposeConversation WorkspacePurpose = "conversation"
)

// WorkspaceScope 是一个打开或已知的 workspace 范围。
//
// 身份 key 统一 IdentityKey(identity, path)；同路径不同 identity 必须分开。
type WorkspaceScope struct {
	WorkspacePath     string           `json:"workspacePath"`
	WorkspaceIdentity string           `json:"workspaceIdentity,omitempty"`
	WorkspacePurpose  WorkspacePurpose `json:"workspacePurpose,omitempty"`
}

// Key 返回该 scope 的身份 key。
func (s WorkspaceScope) Key() string {
	return IdentityKey(s.WorkspaceIdentity, s.WorkspacePath)
}

// Validate 校验路径必填与 purpose 取值。
func (s WorkspaceScope) Validate() error {
	if strings.TrimSpace(s.WorkspacePath) == "" {
		return fmt.Errorf("workspace scope 缺少 workspacePath")
	}
	switch s.WorkspacePurpose {
	case "", WorkspacePurposeProject, WorkspacePurposeConversation:
		return nil
	default:
		return fmt.Errorf("未知 workspace purpose %q", s.WorkspacePurpose)
	}
}

// WorkspaceAvailability 是原生侧对目录可用性的检查结果。
type WorkspaceAvailability string

const (
	// WorkspaceAvailabilityAvailable 表示目录存在且可读。
	WorkspaceAvailabilityAvailable WorkspaceAvailability = "available"
	// WorkspaceAvailabilityMissing 表示目录不存在。
	WorkspaceAvailabilityMissing WorkspaceAvailability = "missing"
	// WorkspaceAvailabilityUnreadable 表示目录存在但不可读。
	WorkspaceAvailabilityUnreadable WorkspaceAvailability = "unreadable"
)

// WorkspaceState 是 workspace 行的 UI 投影；可用性来自平台检查，不由任务列表推断。
type WorkspaceState struct {
	Scope        WorkspaceScope
	Availability WorkspaceAvailability
	Active       bool
}

// TaskListQuery 对应 Host ZCodeTaskListQuery。
type TaskListQuery struct {
	Kind   TaskListKind     `json:"kind"`
	Scopes []WorkspaceScope `json:"workspaceScopes"`
	SortBy TaskListSortBy   `json:"sortBy"`
	Search string           `json:"search,omitempty"`
	Limit  int              `json:"limit,omitempty"`
}

// Validate 校验 kind、排序、至少一个合法 scope 与非负 limit。
func (q TaskListQuery) Validate() error {
	if !IsValidTaskListKind(q.Kind) {
		return fmt.Errorf("未知 task list kind %q", q.Kind)
	}
	if !IsValidTaskListSortBy(q.SortBy) {
		return fmt.Errorf("未知 task list sortBy %q", q.SortBy)
	}
	if len(q.Scopes) == 0 {
		return fmt.Errorf("task list 查询缺少 workspace scope")
	}
	for _, scope := range q.Scopes {
		if err := scope.Validate(); err != nil {
			return err
		}
	}
	if q.Limit < 0 {
		return fmt.Errorf("task list limit 不能为负")
	}
	return nil
}

// CoveredKeys 返回查询覆盖的 workspace 身份 key。
func (q TaskListQuery) CoveredKeys() []string {
	keys := make([]string, 0, len(q.Scopes))
	for _, scope := range q.Scopes {
		keys = append(keys, scope.Key())
	}
	return keys
}

// TaskMeta 是 Host 返回的任务事实中列表需要的字段。
type TaskMeta struct {
	TaskID            string           `json:"taskId"`
	TraceID           string           `json:"traceId,omitempty"`
	Title             string           `json:"title"`
	WorkspacePath     string           `json:"workspacePath"`
	WorkspaceIdentity string           `json:"workspaceIdentity,omitempty"`
	WorkspacePurpose  WorkspacePurpose `json:"workspacePurpose,omitempty"`
	Mode              string           `json:"mode,omitempty"`
	CreatedAt         int64            `json:"createdAt"`
	UpdatedAt         int64            `json:"updatedAt"`
	UnreadAt          *int64           `json:"unreadAt,omitempty"`
	CronAutomationID  string           `json:"cronAutomationId,omitempty"`
	OffPeakTaskID     string           `json:"offPeakTaskId,omitempty"`
}

// WorkspaceKey 返回任务所属 workspace 的身份 key。
func (m TaskMeta) WorkspaceKey() string {
	return IdentityKey(m.WorkspaceIdentity, m.WorkspacePath)
}

// Address 返回任务的可路由地址。
func (m TaskMeta) Address() TaskAddress {
	return TaskAddress{
		TaskID:            m.TaskID,
		WorkspacePath:     m.WorkspacePath,
		WorkspaceIdentity: m.WorkspaceIdentity,
	}
}

// TaskListItem 是列表行：任务事实加上搜索摘要。
type TaskListItem struct {
	TaskMeta
	SearchSnippet  string   `json:"searchSnippet,omitempty"`
	SearchSnippets []string `json:"searchSnippets,omitempty"`
}

// DisplaySnippet 返回优先的搜索摘要；没有命中时为空。
func (i TaskListItem) DisplaySnippet() string {
	if len(i.SearchSnippets) > 0 {
		return i.SearchSnippets[0]
	}
	return i.SearchSnippet
}

// TaskListResult 对应 Host ZCodeTaskListResult。
type TaskListResult struct {
	Items   []TaskListItem `json:"items"`
	Total   int            `json:"total"`
	HasMore bool           `json:"hasMore"`
}

// TaskAddress 是任务的唯一路由地址；remote 必须同时带 identity。
type TaskAddress struct {
	TaskID            string `json:"taskId"`
	WorkspacePath     string `json:"workspacePath"`
	WorkspaceIdentity string `json:"workspaceIdentity,omitempty"`
	RemoteSessionID   string `json:"remoteSessionId,omitempty"`
}

// Validate 校验地址必填字段与远端约束。
func (a TaskAddress) Validate() error {
	if strings.TrimSpace(a.TaskID) == "" {
		return fmt.Errorf("task address 缺少 taskId")
	}
	if strings.TrimSpace(a.WorkspacePath) == "" {
		return fmt.Errorf("task address 缺少 workspacePath")
	}
	if a.RemoteSessionID != "" && strings.TrimSpace(a.WorkspaceIdentity) == "" {
		return fmt.Errorf("远程 task address 需要 workspaceIdentity")
	}
	return nil
}

// WorkspaceKey 返回地址所属 workspace 的身份 key。
func (a TaskAddress) WorkspaceKey() string {
	return IdentityKey(a.WorkspaceIdentity, a.WorkspacePath)
}

// TaskMutationKind 是任务变更意图；transport 映射到 Host 的具体方法。
type TaskMutationKind string

const (
	// TaskMutationPin 设置或取消置顶。
	TaskMutationPin TaskMutationKind = "pin"
	// TaskMutationUnread 设置读/未读。
	TaskMutationUnread TaskMutationKind = "unread"
	// TaskMutationArchive 归档任务。
	TaskMutationArchive TaskMutationKind = "archive"
	// TaskMutationUnarchive 取消归档。
	TaskMutationUnarchive TaskMutationKind = "unarchive"
	// TaskMutationRename 重命名任务。
	TaskMutationRename TaskMutationKind = "rename"
	// TaskMutationDelete 软删除任务（列表不可见，会话内容保留）。
	TaskMutationDelete TaskMutationKind = "delete"
)

// TaskMutation 是一次任务变更的意图与参数。
type TaskMutation struct {
	Kind             TaskMutationKind
	Pinned           bool
	Unread           bool
	ExpectedUnreadAt *int64
	Title            string
}

// Validate 校验变更参数；未知 kind 与空重命名直接拒绝。
func (m TaskMutation) Validate() error {
	switch m.Kind {
	case TaskMutationPin, TaskMutationUnread, TaskMutationArchive, TaskMutationUnarchive, TaskMutationDelete:
		return nil
	case TaskMutationRename:
		if strings.TrimSpace(m.Title) == "" {
			return fmt.Errorf("重命名任务需要非空标题")
		}
		return nil
	default:
		return fmt.Errorf("未知 task mutation %q", m.Kind)
	}
}

// FileEntry 对应 Host WorkspaceFileEntry。
type FileEntry struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	RelativePath string `json:"relativePath"`
	Type         string `json:"type"`
}

// IsFile 判断条目是否为普通文件；目录不进入命令中心结果。
func (e FileEntry) IsFile() bool { return e.Type == "file" }

// WorkspaceSettings 是 ND09 需要的设置投影。
type WorkspaceSettings struct {
	RecentProjects []string `json:"recentProjects"`
}

// WithRecentProject 返回前插、去重并截断到 10 条的新设置。
//
// 与 packages/ui/src/hooks/useSettingService.ts 的 addProject 对齐。
func (s WorkspaceSettings) WithRecentProject(path string) WorkspaceSettings {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return s
	}
	recent := make([]string, 0, len(s.RecentProjects)+1)
	recent = append(recent, trimmed)
	for _, existing := range s.RecentProjects {
		if existing == trimmed {
			continue
		}
		recent = append(recent, existing)
	}
	if len(recent) > 10 {
		recent = recent[:10]
	}
	return WorkspaceSettings{RecentProjects: recent}
}
