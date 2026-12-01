package app

import (
	"context"
	"sort"
	"sync"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

const (
	// CommandSectionPreview 是分区默认预览条数。
	CommandSectionPreview = 3
	// CommandConversationLimit 是会话结果上限，与原版一致。
	CommandConversationLimit = 80
	// CommandFileLimit 是文件结果上限，与原版一致。
	CommandFileLimit = 80
)

// CommandCenterView 是 Command Center 的只读快照。
type CommandCenterView struct {
	RawQuery    string
	Query       string
	ActiveScope contracts.SearchScope
	HasQuery    bool

	Commands    []contracts.Command
	TaskItems   []contracts.TaskListItem
	TaskTotal   int
	TaskHasMore bool
	TaskLoading bool
	TaskErr     error

	Files       []contracts.FileEntry
	FileLoading bool
	FileErr     error
}

// CommandCenterController 是命令中心查询与搜索历史的所有者。
//
// 命令来自内存注册表；会话结果委托 TaskListController（同一份查询缓存）；
// 文件结果按 workspace + query serial 丢弃迟到响应。
type CommandCenterController struct {
	source     ports.WorkbenchSource
	tasks      *TaskListController
	workspaces *WorkspaceController
	store      ports.SearchHistoryStore
	commands   []contracts.Command
	notify     func()
	now        func() int64
	ctx        context.Context
	cancel     context.CancelFunc

	mu          sync.Mutex
	manualScope contracts.SearchScope

	fileSerial     uint64
	fileInflight   bool
	fileRequestKey string
	fileResultKey  string
	fileWorkspace  string
	files          []contracts.FileEntry
	fileErr        error

	history        []contracts.SearchHistoryEntry
	historyKey     string
	historyLoaded  bool
	historyLoading bool
	historySerial  uint64
	historyWriteMu sync.Mutex

	closed bool
}

// NewCommandCenterController 构造命令中心控制器；store 可为 nil（不持久化）。
func NewCommandCenterController(
	source ports.WorkbenchSource,
	tasks *TaskListController,
	workspaces *WorkspaceController,
	store ports.SearchHistoryStore,
	commands []contracts.Command,
	notify func(),
) *CommandCenterController {
	ctx, cancel := context.WithCancel(context.Background())
	return &CommandCenterController{
		source:      source,
		tasks:       tasks,
		workspaces:  workspaces,
		store:       store,
		commands:    append([]contracts.Command(nil), commands...),
		notify:      notify,
		now:         func() int64 { return time.Now().UnixMilli() },
		ctx:         ctx,
		cancel:      cancel,
		manualScope: contracts.SearchScopeAll,
	}
}

// SetScope 切换手工分区；显式前缀仍会覆盖。
func (c *CommandCenterController) SetScope(scope contracts.SearchScope) {
	if c == nil || !contracts.IsValidSearchScope(scope) {
		return
	}
	c.mu.Lock()
	changed := c.manualScope != scope
	c.manualScope = scope
	c.mu.Unlock()
	if changed && c.notify != nil {
		c.notify()
	}
}

// Scope 返回手工分区。
func (c *CommandCenterController) Scope() contracts.SearchScope {
	if c == nil {
		return contracts.SearchScopeAll
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.manualScope
}

// View 返回当前查询快照，并确保任务/文件搜索已经启动。
func (c *CommandCenterController) View(rawQuery string) CommandCenterView {
	view := CommandCenterView{RawQuery: rawQuery}
	if c == nil {
		return view
	}
	resolved := contracts.ResolveQueryScope(rawQuery)
	c.mu.Lock()
	manual := c.manualScope
	c.mu.Unlock()
	scope := contracts.ActiveSearchScope(manual, resolved)
	view.Query = resolved.Query
	view.ActiveScope = scope
	view.HasQuery = resolved.Query != ""

	view.Commands = c.visibleCommands(scope, resolved.Query)
	if view.HasQuery && (scope == contracts.SearchScopeAll || scope == contracts.SearchScopeConversations) {
		if query, ok := c.taskQuery(resolved.Query); ok {
			c.tasks.QueryAsync(query)
			snapshot := c.tasks.Snapshot(query)
			view.TaskItems = snapshot.Items
			view.TaskTotal = snapshot.Total
			view.TaskHasMore = snapshot.HasMore
			view.TaskLoading = snapshot.Loading
			view.TaskErr = snapshot.Err
		}
	}
	if view.HasQuery && (scope == contracts.SearchScopeAll || scope == contracts.SearchScopeFiles) {
		c.ensureFiles(resolved.Query)
	}
	c.mu.Lock()
	view.Files = append([]contracts.FileEntry(nil), c.files...)
	view.FileLoading = c.fileInflight
	view.FileErr = c.fileErr
	c.mu.Unlock()

	c.EnsureHistory()
	return view
}

// History 返回搜索历史副本。
func (c *CommandCenterController) History() []contracts.SearchHistoryEntry {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]contracts.SearchHistoryEntry(nil), c.history...)
}

// Close 取消在途搜索并标记关闭。
func (c *CommandCenterController) Close() {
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

func (c *CommandCenterController) visibleCommands(scope contracts.SearchScope, query string) []contracts.Command {
	if scope != contracts.SearchScopeAll && scope != contracts.SearchScopeCommands {
		return nil
	}
	visible := make([]contracts.Command, 0, len(c.commands))
	for _, command := range c.commands {
		if command.Matches(query) {
			visible = append(visible, command)
		}
	}
	sort.SliceStable(visible, func(left, right int) bool {
		return commandSectionRank(visible[left].Section) < commandSectionRank(visible[right].Section)
	})
	return visible
}

func (c *CommandCenterController) taskQuery(search string) (contracts.TaskListQuery, bool) {
	if c.tasks == nil || c.workspaces == nil {
		return contracts.TaskListQuery{}, false
	}
	scopes := c.workspaces.Scopes()
	if len(scopes) == 0 {
		return contracts.TaskListQuery{}, false
	}
	return contracts.TaskListQuery{
		Kind:   contracts.TaskListActive,
		Scopes: scopes,
		SortBy: contracts.TaskListSortUpdated,
		Search: search,
		Limit:  CommandConversationLimit,
	}, true
}

func (c *CommandCenterController) ensureFiles(query string) {
	if c == nil || c.source == nil || c.workspaces == nil {
		return
	}
	active, ok := c.workspaces.ActiveScope()
	if !ok {
		return
	}
	workspaceKey := active.Key()
	key := workspaceKey + "\x00" + query

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if c.fileWorkspace != workspaceKey {
		// 切换 workspace 时清掉上一份文件结果，避免跨 workspace 串线。
		c.fileWorkspace = workspaceKey
		c.files = nil
		c.fileErr = nil
		c.fileRequestKey = ""
		c.fileResultKey = ""
	}
	if c.fileInflight {
		// 在途查询完成后按 requestKey 判定是否仍需要；先把期望 key 记下来。
		c.fileRequestKey = key
		c.mu.Unlock()
		return
	}
	if c.fileResultKey == key {
		c.mu.Unlock()
		return
	}
	c.fileInflight = true
	c.fileRequestKey = key
	c.fileSerial++
	serial := c.fileSerial
	rootPath := active.WorkspacePath
	identity := active.WorkspaceIdentity
	c.mu.Unlock()

	go func() {
		entries, err := c.source.SearchWorkspaceFiles(c.ctx, rootPath, identity, query, CommandFileLimit)
		c.mu.Lock()
		if c.fileSerial != serial {
			// 已被更新的请求取代：不触碰 inflight 与结果。
			c.mu.Unlock()
			return
		}
		c.fileInflight = false
		wanted := !c.closed && c.fileRequestKey == key && c.fileWorkspace == workspaceKey
		if wanted {
			if err != nil {
				// 失败保留上次结果，并阻止同一查询立刻重试。
				c.fileErr = err
				c.fileResultKey = key
			} else {
				c.fileErr = nil
				c.files = filterFiles(entries)
				c.fileResultKey = key
			}
		} else if c.fileWorkspace != workspaceKey {
			// workspace 已切换：丢弃旧结果，等待下一帧为新 workspace 重查。
			c.files = nil
			c.fileErr = nil
			c.fileResultKey = ""
		}
		c.mu.Unlock()
		if wanted && c.notify != nil {
			c.notify()
		}
	}()
}

func filterFiles(entries []contracts.FileEntry) []contracts.FileEntry {
	files := make([]contracts.FileEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsFile() {
			files = append(files, entry)
		}
	}
	if len(files) > CommandFileLimit {
		files = files[:CommandFileLimit]
	}
	return files
}

func commandSectionRank(section contracts.CommandSection) int {
	for index, candidate := range contracts.CommandSectionOrder {
		if candidate == section {
			return index
		}
	}
	return len(contracts.CommandSectionOrder)
}
