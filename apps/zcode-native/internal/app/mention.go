package app

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// ErrRemoteMentionUnsupported 表示远端 workspace 的候选发现尚未接线。
var ErrRemoteMentionUnsupported = errors.New("远程 workspace 的候选发现随 ND45")

// MentionCatalog 是 composer 候选的公开目录端口；文件候选单独走 Host 有界搜索。
//
// 返回 loading 表示目录刷新在途；错误只影响该分组，不连坐其他来源。
type MentionCatalog interface {
	ListMentionCandidates(ctx context.Context, scope contracts.DraftScope, category contracts.MentionCategory, query string, limit int) (items []contracts.MentionCandidate, loading bool, err error)
}

// MentionQuery 是候选查询的身份；scope 使用 workspace identity + session 隔离。
type MentionQuery struct {
	Scope   contracts.DraftScope
	Trigger contracts.MentionTrigger
	Query   string
}

// Key 返回查询缓存 key；同路径不同 identity 不共享结果。
func (q MentionQuery) Key() string {
	raw, _ := json.Marshal([]string{q.Scope.Key(), string(q.Trigger), q.Query})
	return string(raw)
}

// Validate 校验 scope 与触发词。
func (q MentionQuery) Validate() error {
	if err := q.Scope.Validate(); err != nil {
		return err
	}
	if !contracts.IsValidMentionTrigger(q.Trigger) {
		return contracts.ErrInvalidMentionTrigger
	}
	return nil
}

// MentionView 是候选查询的只读快照。
type MentionView struct {
	Query     MentionQuery
	Groups    []contracts.MentionGroup
	Flat      []contracts.MentionCandidate
	Loading   bool
	Err       error
	HasResult bool
}

// MentionController 是窗口内候选查询的唯一所有者。
//
// 每个查询按 serial 丢弃迟到结果；失败保留上次成功候选；失效只标记 stale，
// 下一次 QueryAsync 重拉。文件候选走 Host 有界搜索，其余走公开 catalog。
type MentionController struct {
	source    ports.WorkbenchSource
	catalog   MentionCatalog
	notify    func()
	ctx       context.Context
	cancel    context.CancelFunc
	fileLimit int

	mu      sync.Mutex
	entries map[string]*mentionQueryState
	version uint64
	closed  bool
}

type mentionQueryState struct {
	query        MentionQuery
	serial       uint64
	fetchVersion uint64
	inflight     bool
	stale        bool
	failed       bool
	hasResult    bool
	items        []contracts.MentionCandidate
	categories   map[contracts.MentionCategory]mentionCategoryState
	err          error
}

type mentionCategoryState struct {
	loading bool
	err     error
}

// NewMentionController 构造候选控制器；source 为空时文件分组显示错误而不是伪造候选。
func NewMentionController(source ports.WorkbenchSource, catalog MentionCatalog, notify func()) *MentionController {
	ctx, cancel := context.WithCancel(context.Background())
	return &MentionController{
		source:    source,
		catalog:   catalog,
		notify:    notify,
		ctx:       ctx,
		cancel:    cancel,
		fileLimit: 50,
		entries:   make(map[string]*mentionQueryState),
	}
}

// QueryAsync 确保该查询有在途请求或最新成功结果；适合每帧调用。
func (c *MentionController) QueryAsync(query MentionQuery) {
	if c == nil || query.Validate() != nil {
		return
	}
	key := query.Key()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	state := c.entries[key]
	if state == nil {
		state = &mentionQueryState{query: query}
		c.entries[key] = state
	}
	if state.inflight || state.failed || (state.hasResult && !state.stale) {
		c.mu.Unlock()
		return
	}
	state.inflight = true
	state.serial++
	state.fetchVersion = c.version
	serial, version := state.serial, state.fetchVersion
	c.mu.Unlock()

	go c.fetch(key, query, serial, version)
}

func (c *MentionController) fetch(key string, query MentionQuery, serial, version uint64) {
	items := make([]contracts.MentionCandidate, 0, 16)
	categories := make(map[contracts.MentionCategory]mentionCategoryState)
	var firstErr error
	for _, category := range contracts.MentionCategoriesForTrigger(query.Trigger) {
		state := mentionCategoryState{}
		categoryItems, loading, err := c.fetchCategory(query, category)
		if err != nil {
			state.err = err
			if firstErr == nil {
				firstErr = err
			}
		} else {
			state.loading = loading
			items = append(items, categoryItems...)
		}
		categories[category] = state
	}

	c.mu.Lock()
	state := c.entries[key]
	applied := state != nil && state.serial == serial && !c.closed
	if applied {
		state.inflight = false
		state.categories = categories
		if firstErr != nil {
			state.err = firstErr
			// 失败保留上次成功候选；没有任何成功结果时 failed 防止每帧重试。
			if !state.hasResult {
				state.failed = true
			}
		} else {
			state.items = items
			state.hasResult = true
			state.err = nil
			state.failed = false
		}
		state.stale = version != c.version
	}
	c.mu.Unlock()
	if applied && c.notify != nil {
		c.notify()
	}
}

func (c *MentionController) fetchCategory(query MentionQuery, category contracts.MentionCategory) ([]contracts.MentionCandidate, bool, error) {
	switch category {
	case contracts.MentionCategoryFiles:
		return c.fetchFiles(query)
	default:
		if c.catalog == nil {
			return nil, false, nil
		}
		items, loading, err := c.catalog.ListMentionCandidates(
			c.ctx, query.Scope, category, query.Query, c.fileLimit)
		return filterValidCandidates(items), loading, err
	}
}

func (c *MentionController) fetchFiles(query MentionQuery) ([]contracts.MentionCandidate, bool, error) {
	if query.Scope.RemoteSessionID != "" {
		// 远程 workspace 的文件候选随 ND45；这里不伪造本地结果。
		return nil, false, ErrRemoteMentionUnsupported
	}
	if c.source == nil {
		return nil, false, ErrWorkbenchUnavailable
	}
	entries, err := c.source.SearchWorkspaceFiles(
		c.ctx, query.Scope.WorkspacePath, query.Scope.WorkspaceIdentity, query.Query, c.fileLimit)
	if err != nil {
		return nil, false, err
	}
	items := make([]contracts.MentionCandidate, 0, len(entries))
	for _, entry := range entries {
		items = append(items, contracts.CandidateFromFile(entry))
	}
	return filterValidCandidates(items), false, nil
}

func filterValidCandidates(items []contracts.MentionCandidate) []contracts.MentionCandidate {
	filtered := make([]contracts.MentionCandidate, 0, len(items))
	for _, item := range items {
		if item.Validate() == nil {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

// Snapshot 返回查询当前快照；未知查询返回空分组（仍可用于渲染空态）。
func (c *MentionController) Snapshot(query MentionQuery) MentionView {
	view := MentionView{Query: query}
	if query.Trigger == "" {
		view.Groups = contracts.BuildMentionGroups(query.Trigger, query.Query, nil)
		return view
	}
	c.mu.Lock()
	state := c.entries[query.Key()]
	if state == nil {
		c.mu.Unlock()
		view.Groups = contracts.BuildMentionGroups(query.Trigger, query.Query, nil)
		return view
	}
	items := append([]contracts.MentionCandidate(nil), state.items...)
	categories := make(map[contracts.MentionCategory]mentionCategoryState, len(state.categories))
	for key, status := range state.categories {
		categories[key] = status
	}
	view.Loading = state.inflight
	view.HasResult = state.hasResult
	view.Err = state.err
	c.mu.Unlock()

	groups := contracts.BuildMentionGroups(query.Trigger, query.Query, items)
	for index := range groups {
		status := categories[groups[index].Category]
		groups[index].Loading = status.loading
		if status.err != nil {
			groups[index].Error = status.err.Error()
		}
	}
	view.Groups = groups
	view.Flat = contracts.FlattenMentionGroups(groups)
	return view
}

// Refresh 允许调用方显式重试失败/失效查询；不改变上次成功候选。
func (c *MentionController) Refresh(query MentionQuery) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if state := c.entries[query.Key()]; state != nil {
		state.stale = true
		state.failed = false
	}
	c.mu.Unlock()
	c.QueryAsync(query)
}

// Invalidate 标记覆盖该 workspace 的候选查询为 stale，等待下一次 QueryAsync 重拉。
func (c *MentionController) Invalidate(workspaceKey string) {
	if c == nil || workspaceKey == "" {
		return
	}
	c.mu.Lock()
	covered := 0
	for _, state := range c.entries {
		if state.query.Scope.WorkspaceKey() == workspaceKey && (state.hasResult || state.inflight) {
			state.stale = true
			state.failed = false
			covered++
		}
	}
	if covered > 0 {
		c.version++
	}
	c.mu.Unlock()
}

// InvalidateAll 把所有已有结果（含在途）的查询标记 stale 并换代。
//
// 提示词 recordUsage 后 lastUsedAt 变化，prompts 分组需要按新顺序重新发现；
// 这里不按 workspace 过滤，下一次 QueryAsync 统一重拉。
func (c *MentionController) InvalidateAll() {
	if c == nil {
		return
	}
	c.mu.Lock()
	for _, state := range c.entries {
		if state.hasResult || state.inflight {
			state.stale = true
			state.failed = false
		}
	}
	c.version++
	c.mu.Unlock()
}

// Close 取消在途查询并标记关闭。
func (c *MentionController) Close() {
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
