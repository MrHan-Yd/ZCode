package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// WorkbenchClient 把 ND09 的数据面映射到 Host 的 zcode-task / file / setting channel。
//
// 只做编码与错误包装；查询缓存、serial 丢弃与失效属于 app 层。
type WorkbenchClient struct {
	conn ports.ChannelConn
}

// NewWorkbenchClient 用已握手连接构造客户端。
func NewWorkbenchClient(conn ports.ChannelConn) (*WorkbenchClient, error) {
	if conn == nil {
		return nil, fmt.Errorf("workbench client 需要已握手的 channel")
	}
	return &WorkbenchClient{conn: conn}, nil
}

// ListTaskList 调用 zcode-task.listTaskList。
func (c *WorkbenchClient) ListTaskList(ctx context.Context, query contracts.TaskListQuery) (contracts.TaskListResult, error) {
	if err := query.Validate(); err != nil {
		return contracts.TaskListResult{}, err
	}
	raw, err := c.conn.Call(ctx, ChannelTask, "listTaskList", []any{query})
	if err != nil {
		return contracts.TaskListResult{}, fmt.Errorf("查询任务列表失败: %w", err)
	}
	var result contracts.TaskListResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.TaskListResult{}, fmt.Errorf("解析任务列表失败: %w", err)
	}
	return result, nil
}

// MutateTask 按意图映射到 Host 的具体任务变更方法。
func (c *WorkbenchClient) MutateTask(ctx context.Context, address contracts.TaskAddress, mutation contracts.TaskMutation) (contracts.TaskMeta, error) {
	if err := address.Validate(); err != nil {
		return contracts.TaskMeta{}, err
	}
	if err := mutation.Validate(); err != nil {
		return contracts.TaskMeta{}, err
	}
	args := taskAddressArgs(address)
	method := ""
	switch mutation.Kind {
	case contracts.TaskMutationPin:
		method = "setTaskPinned"
		args["pinned"] = mutation.Pinned
	case contracts.TaskMutationUnread:
		method = "setTaskUnread"
		args["unread"] = mutation.Unread
		if mutation.ExpectedUnreadAt != nil {
			args["expectedUnreadAt"] = *mutation.ExpectedUnreadAt
		}
	case contracts.TaskMutationArchive:
		method = "archiveTask"
	case contracts.TaskMutationUnarchive:
		method = "unarchiveTask"
	case contracts.TaskMutationRename:
		method = "renameTask"
		args["title"] = strings.TrimSpace(mutation.Title)
	case contracts.TaskMutationDelete:
		method = "deleteTask"
	}
	raw, err := c.conn.Call(ctx, ChannelTask, method, []any{args})
	if err != nil {
		return contracts.TaskMeta{}, fmt.Errorf("任务变更 %s 失败: %w", mutation.Kind, err)
	}
	if mutation.Kind == contracts.TaskMutationDelete {
		// deleteTask 返回 void；删除结果以列表刷新为准。
		return contracts.TaskMeta{TaskID: address.TaskID, WorkspacePath: address.WorkspacePath, WorkspaceIdentity: address.WorkspaceIdentity}, nil
	}
	var meta contracts.TaskMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return contracts.TaskMeta{}, fmt.Errorf("解析任务变更结果失败: %w", err)
	}
	return meta, nil
}

// SearchWorkspaceFiles 调用 file.searchWorkspaceFiles。
func (c *WorkbenchClient) SearchWorkspaceFiles(ctx context.Context, rootPath, workspaceIdentity, query string, limit int) ([]contracts.FileEntry, error) {
	params := map[string]any{"rootPath": rootPath, "query": query, "limit": limit}
	if identity := strings.TrimSpace(workspaceIdentity); identity != "" {
		params["workspaceIdentity"] = identity
	}
	raw, err := c.conn.Call(ctx, ChannelWorkspaceFile, "searchWorkspaceFiles", []any{params})
	if err != nil {
		return nil, fmt.Errorf("搜索 workspace 文件失败: %w", err)
	}
	var entries []contracts.FileEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("解析 workspace 文件结果失败: %w", err)
	}
	return entries, nil
}

// LoadWorkspaceSettings 读取 setting.get 中的 recentProjects。
func (c *WorkbenchClient) LoadWorkspaceSettings(ctx context.Context) (contracts.WorkspaceSettings, error) {
	raw, err := c.conn.Call(ctx, ChannelSetting, "get", nil)
	if err != nil {
		return contracts.WorkspaceSettings{}, fmt.Errorf("读取设置失败: %w", err)
	}
	var settings contracts.WorkspaceSettings
	if err := json.Unmarshal(raw, &settings); err != nil {
		return contracts.WorkspaceSettings{}, fmt.Errorf("解析设置失败: %w", err)
	}
	return settings, nil
}

// SaveRecentProjects 通过 setting.update 写回最近项目。
func (c *WorkbenchClient) SaveRecentProjects(ctx context.Context, recent []string) error {
	patch := map[string]any{"recentProjects": append([]string(nil), recent...)}
	if _, err := c.conn.Call(ctx, ChannelSetting, "update", []any{patch}); err != nil {
		return fmt.Errorf("保存最近项目失败: %w", err)
	}
	return nil
}

// SubscribeWorkspaceEvents 订阅 workspace 级变更通知。
func (c *WorkbenchClient) SubscribeWorkspaceEvents(ctx context.Context, scope contracts.WorkspaceScope) (ports.EventStream, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	params := map[string]any{"workspacePath": scope.WorkspacePath}
	if identity := strings.TrimSpace(scope.WorkspaceIdentity); identity != "" {
		params["workspaceIdentity"] = identity
	}
	stream, err := c.conn.Listen(ctx, ChannelTask, "onDynamicWorkspaceEvent", params)
	if err != nil {
		return nil, fmt.Errorf("订阅 workspace 事件失败: %w", err)
	}
	return stream, nil
}

func taskAddressArgs(address contracts.TaskAddress) map[string]any {
	args := map[string]any{
		"taskId":        address.TaskID,
		"workspacePath": address.WorkspacePath,
	}
	if identity := strings.TrimSpace(address.WorkspaceIdentity); identity != "" {
		args["workspaceIdentity"] = identity
	}
	return args
}

var _ ports.WorkbenchSource = (*WorkbenchClient)(nil)
