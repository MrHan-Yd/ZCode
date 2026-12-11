package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
	"zcode-native/internal/promptsearch"
)

// PromptLibraryCacheTTL 是摘要列表的复用窗口；窗口内重复打开面板/输入 query 不再打 Host。
const PromptLibraryCacheTTL = 30 * time.Second

var errPromptLibraryUnavailable = errors.New("提示词库服务不可用")

// PromptLibraryLastOp 是最近一次写操作的结果，供 UI 展示 reason/冲突当前值。
type PromptLibraryLastOp struct {
	Kind    string
	ID      string
	OK      bool
	Reason  string
	Message string
	Current *contracts.PromptTemplateSummary
}

// PromptLibrarySyncState 是可选 GitHub 同步的子投影。
//
// Phase 只取 idle/uploading/previewing/applying/restoring；
// SecretWarnings 由 secret_warning 错误带出，绝不包含命中值。
type PromptLibrarySyncState struct {
	Available      bool
	Status         contracts.ConfigSyncStatus
	StatusError    string
	Phase          string
	Plan           *contracts.ConfigSyncDownloadPlan
	SecretWarnings []contracts.SecretWarning
	RestoreBackups *contracts.ConfigSyncBackupList
	Error          string
}

// PromptLibrarySnapshot 是 ND37 提示词库分区的唯一渲染投影。
type PromptLibrarySnapshot struct {
	Items          []contracts.PromptTemplateSummary
	Warning        *contracts.PromptLibraryWarning
	ReadOnly       bool
	Loaded         bool
	Loading        bool
	Error          string
	Busy           string
	OperationError string
	Notice         string
	OpSeq          uint64
	LastOp         PromptLibraryLastOp
	Fetched        *contracts.PromptTemplate
	FetchedID      string
	FetchPurpose   string
	Fetching       bool
	FetchError     string
	Sync           PromptLibrarySyncState
}

// PromptLibraryController 是窗口内提示词列表、写操作、异步取正文与同步状态的唯一投影 owner。
//
// 服务端 JSON、alias 唯一性、上限与损坏隔离归 Host；本控制器只保留 30s 缓存、
// 单飞 busy、requestSeq/OpSeq 代际、本地搜索与 recordUsage 的即时排序。
type PromptLibraryController struct {
	mu      sync.Mutex
	workers sync.WaitGroup

	gateway  ports.PromptLibraryGateway
	notify   func()
	changeFn func()
	now      func() time.Time
	sortMode func() string

	ctx    context.Context
	cancel context.CancelFunc
	closed bool

	requestSeq uint64
	fetchSeq   uint64
	opSeq      uint64
	loadedAt   time.Time
	syncProbed bool

	snapshot PromptLibrarySnapshot
}

// NewPromptLibraryController 构造控制器；gateway 可为 nil（测试/无 Host 时显示不可用）。
func NewPromptLibraryController(gateway ports.PromptLibraryGateway, notify func()) *PromptLibraryController {
	ctx, cancel := context.WithCancel(context.Background())
	return &PromptLibraryController{
		gateway: gateway,
		notify:  notify,
		ctx:     ctx,
		cancel:  cancel,
		now:     time.Now,
		snapshot: PromptLibrarySnapshot{
			Sync: PromptLibrarySyncState{Phase: "idle"},
		},
	}
}

// SetNowProvider 注入测试时钟；须在首次 Load 前调用。
func (c *PromptLibraryController) SetNowProvider(now func() time.Time) {
	if c == nil || now == nil {
		return
	}
	c.mu.Lock()
	c.now = now
	c.mu.Unlock()
}

// SetSortModeProvider 注入排序偏好读取；Snapshot 时按当前模式排序。
func (c *PromptLibraryController) SetSortModeProvider(provider func() string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.sortMode = provider
	c.mu.Unlock()
}

// SetChangeHook 注册成功写操作/使用记录后的失效通知（composer 候选缓存）。
func (c *PromptLibraryController) SetChangeHook(hook func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.changeFn = hook
	c.mu.Unlock()
}

func (c *PromptLibraryController) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// Snapshot 返回投影副本；列表按偏好排序，不修改内部 canonical 顺序。
func (c *PromptLibraryController) Snapshot() PromptLibrarySnapshot {
	if c == nil {
		return PromptLibrarySnapshot{}
	}
	c.mu.Lock()
	view := c.snapshot
	view.Items = clonePromptSummaries(c.snapshot.Items)
	view.Warning = clonePromptWarning(c.snapshot.Warning)
	view.Fetched = clonePromptTemplate(c.snapshot.Fetched)
	view.LastOp.Current = clonePromptSummaryPointer(c.snapshot.LastOp.Current)
	view.Sync.SecretWarnings = append([]contracts.SecretWarning(nil), c.snapshot.Sync.SecretWarnings...)
	view.Sync.Plan = clonePromptPlan(c.snapshot.Sync.Plan)
	view.Sync.RestoreBackups = clonePromptBackupList(c.snapshot.Sync.RestoreBackups)
	provider := c.sortMode
	c.mu.Unlock()

	mode := "recentUsed"
	if provider != nil {
		mode = contracts.ResolvePromptLibrarySortMode(provider())
	}
	view.Items = promptsearch.SortPromptTemplates(view.Items, mode)
	return view
}

// EnsureLoaded 在缓存过期或 force 时读取摘要列表；失败保留上次成功列表。
func (c *PromptLibraryController) EnsureLoaded(force bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	now := c.clock()
	if !force && c.snapshot.Loaded && !c.loadedAt.IsZero() && now.Sub(c.loadedAt) < PromptLibraryCacheTTL {
		c.mu.Unlock()
		return
	}
	c.requestSeq++
	seq := c.requestSeq
	c.snapshot.Loading = true
	c.snapshot.Error = ""
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go c.load(seq)
}

func (c *PromptLibraryController) load(seq uint64) {
	defer c.workers.Done()
	var (
		result contracts.PromptLibraryListResult
		err    error
	)
	if c.gateway == nil {
		err = errPromptLibraryUnavailable
	} else {
		result, err = c.gateway.List(c.ctx)
	}
	c.mu.Lock()
	if c.closed || c.requestSeq != seq {
		c.mu.Unlock()
		return
	}
	c.snapshot.Loading = false
	if err == nil {
		if validation := result.Validate(); validation != nil {
			err = validation
		}
	}
	if err == nil {
		c.snapshot.Items = clonePromptSummaries(result.Items)
		c.snapshot.Warning = clonePromptWarning(result.Warning)
		c.snapshot.ReadOnly = result.ReadOnly
		c.snapshot.Loaded = true
		c.snapshot.Error = ""
		c.loadedAt = c.clock()
	} else {
		c.snapshot.Error = err.Error()
	}
	probe := err == nil && !c.syncProbed
	if probe {
		c.syncProbed = true
	}
	c.mu.Unlock()
	c.fire()
	if probe {
		c.CheckSync()
	}
}

// MentionCandidates 从当前摘要缓存生成 prompts 分组候选。
//
// 调用方（WorkbenchMentionCatalog）负责 EnsureLoaded；正文由 composer 选择后 Fetch 补全，
// 因此 Markdown 留空。列表失败时返回组内错误，不伪造候选。
func (c *PromptLibraryController) MentionCandidates(query string, limit int) ([]contracts.MentionCandidate, bool, error) {
	if c == nil {
		return nil, false, nil
	}
	if limit <= 0 || limit > contracts.MaxMentionCandidates {
		limit = 50
	}
	c.EnsureLoaded(false)
	snapshot := c.Snapshot()
	filtered := promptsearch.FilterPromptTemplates(snapshot.Items, query)
	candidates := make([]contracts.MentionCandidate, 0, limit)
	for _, item := range filtered {
		if len(candidates) >= limit {
			break
		}
		candidate := contracts.CandidateFromPrompt(item)
		if candidate.Validate() == nil {
			candidates = append(candidates, candidate)
		}
	}
	var err error
	if strings.TrimSpace(snapshot.Error) != "" {
		err = errors.New(snapshot.Error)
	}
	return candidates, snapshot.Loading, err
}

func (c *PromptLibraryController) fire() {
	if c.notify != nil {
		c.notify()
	}
}

func (c *PromptLibraryController) fireChange() {
	c.mu.Lock()
	hook := c.changeFn
	c.mu.Unlock()
	if hook != nil {
		hook()
	}
}

// Close 取消在途 RPC 并等待 worker 退出；关闭后的迟到结果全部丢弃。
func (c *PromptLibraryController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.requestSeq++
	c.fetchSeq++
	c.opSeq++
	c.snapshot.Loading = false
	c.snapshot.Busy = ""
	c.snapshot.Fetching = false
	c.snapshot.Sync.Phase = "idle"
	c.cancel()
	c.mu.Unlock()
	c.workers.Wait()
}
