package app

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// ErrWorkbenchUnavailable 表示工作台数据面未装配或已关闭。
var ErrWorkbenchUnavailable = errors.New("工作台数据面不可用")

// TaskListView 是任务列表查询的只读快照。
type TaskListView struct {
	Query     contracts.TaskListQuery
	Items     []contracts.TaskListItem
	Total     int
	HasMore   bool
	HasResult bool
	Loading   bool
	Err       error
}

// TaskWorkspaceGroup 是一个 workspace 下的任务行。
type TaskWorkspaceGroup struct {
	Key           string
	WorkspacePath string
	Items         []contracts.TaskListItem
}

// TaskListController 是任务列表查询结果的唯一所有者。
//
// 每个查询按 serial 丢弃迟到结果；失败保留上次成功结果；失效只标记 stale，
// 下一次 QueryAsync 重拉，不直接清空列表。
type TaskListController struct {
	source ports.WorkbenchSource
	notify func()
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	entries map[string]*taskQueryState
	version uint64
	closed  bool
}

type taskQueryState struct {
	query        contracts.TaskListQuery
	serial       uint64
	fetchVersion uint64
	inflight     bool
	stale        bool
	failed       bool
	hasResult    bool
	result       contracts.TaskListResult
	err          error
}

// NewTaskListController 构造控制器；notify 用于异步结果到达后请求重绘。
func NewTaskListController(source ports.WorkbenchSource, notify func()) *TaskListController {
	ctx, cancel := context.WithCancel(context.Background())
	return &TaskListController{
		source:  source,
		notify:  notify,
		ctx:     ctx,
		cancel:  cancel,
		entries: make(map[string]*taskQueryState),
	}
}

// QueryAsync 确保该查询有在途请求或最新成功结果；适合每帧调用。
func (c *TaskListController) QueryAsync(query contracts.TaskListQuery) {
	if c == nil || c.source == nil {
		return
	}
	if err := query.Validate(); err != nil {
		return
	}
	key, err := taskQueryKey(query)
	if err != nil {
		return
	}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	state := c.entries[key]
	if state == nil {
		state = &taskQueryState{query: query}
		c.entries[key] = state
	}
	if state.inflight || state.failed || (state.hasResult && !state.stale) {
		c.mu.Unlock()
		return
	}
	state.inflight = true
	state.serial++
	state.fetchVersion = c.version
	serial := state.serial
	version := state.fetchVersion
	c.mu.Unlock()

	go c.fetch(key, query, serial, version)
}

func (c *TaskListController) fetch(key string, query contracts.TaskListQuery, serial, version uint64) {
	result, err := c.source.ListTaskList(c.ctx, query)

	c.mu.Lock()
	state := c.entries[key]
	applied := state != nil && state.serial == serial && !c.closed
	if applied {
		state.inflight = false
		if err != nil {
			// 失败保留上次成功列表，只记录错误；failed 防止每帧重试。
			state.err = err
			state.failed = true
		} else {
			state.result = result
			state.hasResult = true
			// 查询在途期间收到失效：结果可能早于事件，保留但标记 stale 以触发重拉。
			state.stale = version != c.version
			state.failed = false
			state.err = nil
		}
	}
	c.mu.Unlock()
	if applied && c.notify != nil {
		c.notify()
	}
}

// Refresh 允许调用方显式重试失败查询；不改变上次成功结果。
func (c *TaskListController) Refresh(query contracts.TaskListQuery) {
	if c == nil {
		return
	}
	key, err := taskQueryKey(query)
	if err != nil {
		return
	}
	c.mu.Lock()
	if state := c.entries[key]; state != nil {
		state.stale = true
		state.failed = false
	}
	c.mu.Unlock()
	c.QueryAsync(query)
}

// Snapshot 返回查询当前快照；未知查询返回空视图。
func (c *TaskListController) Snapshot(query contracts.TaskListQuery) TaskListView {
	view := TaskListView{Query: query}
	key, err := taskQueryKey(query)
	if err != nil {
		view.Err = err
		return view
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.entries[key]
	if state == nil {
		return view
	}
	view.Items = append([]contracts.TaskListItem(nil), state.result.Items...)
	view.Total = state.result.Total
	view.HasMore = state.result.HasMore
	view.HasResult = state.hasResult
	view.Loading = state.inflight
	view.Err = state.err
	return view
}

// Invalidate 标记覆盖该 workspace 的查询为 stale，等待下一次 QueryAsync 重拉。
func (c *TaskListController) Invalidate(workspaceKey string) {
	if c == nil || workspaceKey == "" {
		return
	}
	c.mu.Lock()
	covered := make([]*taskQueryState, 0, len(c.entries))
	for _, state := range c.entries {
		if (state.hasResult || state.inflight) && queryCoversWorkspace(state.query, workspaceKey) {
			covered = append(covered, state)
		}
	}
	if len(covered) == 0 {
		c.mu.Unlock()
		return
	}
	c.version++
	for _, state := range covered {
		state.stale = true
		state.failed = false
	}
	c.mu.Unlock()
	if c.notify != nil {
		c.notify()
	}
}

// Mutate 提交任务变更；成功后才失效列表，失败不改写任何缓存。
func (c *TaskListController) Mutate(ctx context.Context, address contracts.TaskAddress, mutation contracts.TaskMutation) (contracts.TaskMeta, error) {
	if c == nil || c.source == nil {
		return contracts.TaskMeta{}, ErrWorkbenchUnavailable
	}
	meta, err := c.source.MutateTask(ctx, address, mutation)
	if err != nil {
		return contracts.TaskMeta{}, err
	}
	if mutation.Kind == contracts.TaskMutationDelete {
		c.RemoveTask(address)
	}
	c.Invalidate(address.WorkspaceKey())
	return meta, nil
}

// RemoveTask 从已加载缓存移除任务行，避免删除后短暂显示幽灵行。
func (c *TaskListController) RemoveTask(address contracts.TaskAddress) {
	key := address.WorkspaceKey()
	c.mu.Lock()
	for _, state := range c.entries {
		if !state.hasResult || !queryCoversWorkspace(state.query, key) {
			continue
		}
		filtered := make([]contracts.TaskListItem, 0, len(state.result.Items))
		removed := 0
		for _, item := range state.result.Items {
			if item.TaskID == address.TaskID && item.WorkspaceKey() == key {
				removed++
				continue
			}
			filtered = append(filtered, item)
		}
		if removed == 0 {
			continue
		}
		state.result.Items = filtered
		if state.result.Total >= removed {
			state.result.Total -= removed
		}
	}
	c.mu.Unlock()
	if c.notify != nil {
		c.notify()
	}
}

// TargetExists 判断导航目标是否仍存在。
//
// 没有覆盖该 workspace 的已加载结果时返回 true：未知不驱逐历史。
func (c *TaskListController) TargetExists(address contracts.TaskAddress) bool {
	if c == nil {
		return true
	}
	key := address.WorkspaceKey()
	c.mu.Lock()
	defer c.mu.Unlock()
	checked := false
	for _, state := range c.entries {
		if !state.hasResult || !queryCoversWorkspace(state.query, key) {
			continue
		}
		checked = true
		for _, item := range state.result.Items {
			if item.TaskID == address.TaskID && item.WorkspaceKey() == key {
				return true
			}
		}
	}
	return !checked
}

// GroupTasksByWorkspace 按 workspaceKey 分组，保持服务端排序。
func GroupTasksByWorkspace(items []contracts.TaskListItem) []TaskWorkspaceGroup {
	groups := make([]TaskWorkspaceGroup, 0)
	indexByKey := make(map[string]int)
	for _, item := range items {
		key := item.WorkspaceKey()
		index, ok := indexByKey[key]
		if !ok {
			index = len(groups)
			indexByKey[key] = index
			groups = append(groups, TaskWorkspaceGroup{Key: key, WorkspacePath: item.WorkspacePath})
		}
		groups[index].Items = append(groups[index].Items, item)
	}
	return groups
}

// Close 取消在途查询并标记关闭。
func (c *TaskListController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()
	c.cancel()
}

func taskQueryKey(query contracts.TaskListQuery) (string, error) {
	raw, err := json.Marshal(query)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func queryCoversWorkspace(query contracts.TaskListQuery, workspaceKey string) bool {
	if workspaceKey == "" {
		return false
	}
	for _, key := range query.CoveredKeys() {
		if key == workspaceKey {
			return true
		}
	}
	return false
}
