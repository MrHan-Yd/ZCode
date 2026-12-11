package app

import (
	"context"
	"errors"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// MemoryFilePreview 是只读预览投影；正文只来自 Host，不在本地缓存目录事实。
type MemoryFilePreview struct {
	WorkspaceID string
	FileName    string
	Content     string
	UpdatedAt   float64
}

// MemorySettingsSnapshot 是 ND37 Memory 分区的唯一渲染投影。
type MemorySettingsSnapshot struct {
	Workspaces []contracts.ProjectMemoryWorkspaceSummary
	Roots      *contracts.ProjectMemoryRootsDescription
	Loaded     bool
	Loading    bool
	Error      string
	// RootsError 只记录根探测失败，不得影响 Workspaces/Error。
	RootsError string

	Preview      *MemoryFilePreview
	Previewing   bool
	PreviewError string

	// DeleteBusy 是当前删除键 `delete:<workspaceId>/<fileName>`；空串表示空闲。
	DeleteBusy  string
	DeleteError string

	OperationError string
	Notice         string
}

// MemorySettingsController 是窗口内 Memory catalog、roots、预览与删除的唯一投影 owner。
//
// 文件事实全部在 Host memory 服务；本控制器只做 enabled gate、generation 守卫、
// 单飞 busy 与写后重读，不自行拼接路径或维护第二份文件列表。
type MemorySettingsController struct {
	mu      sync.Mutex
	workers sync.WaitGroup

	gateway    ports.MemoryGateway
	onboarding ports.OnboardingRecordGateway
	settings   *SettingsController
	notify     func()

	ctx    context.Context
	cancel context.CancelFunc
	closed bool

	// generation 守卫 list/roots 与删除写回；EnsureLoaded(false)/Close 递增。
	generation uint64
	// previewSeq 只守卫预览正文写回；ClearPreview 与新的预览都会递增。
	previewSeq uint64
	// previewWorkspaceID/previewFileName 标识在途预览目标，供删除时精确失效。
	previewWorkspaceID string
	previewFileName    string

	enabled        bool
	pendingEnabled *bool
	// mirrorUnavailable 在 Host 缺少 updateRecordPreferences 后停止后续镜像。
	mirrorUnavailable bool

	snapshot MemorySettingsSnapshot
}

// NewMemorySettingsController 构造 Memory 控制器；settings 可为 nil（测试注入）。
//
// 注册 AddSettingsAppliedListener 后，控件只消费设置成功重读的权威快照，
// onboarding 镜像也在该回调内发起，UI 不得再写 record。
func NewMemorySettingsController(gateway ports.MemoryGateway, onboarding ports.OnboardingRecordGateway, settings *SettingsController, notify func()) *MemorySettingsController {
	ctx, cancel := context.WithCancel(context.Background())
	controller := &MemorySettingsController{
		gateway:    gateway,
		onboarding: onboarding,
		settings:   settings,
		notify:     notify,
		ctx:        ctx,
		cancel:     cancel,
	}
	if settings != nil {
		settings.AddSettingsAppliedListener(controller.settingsApplied)
		settings.AddSettingsWriteListener(controller.settingsWriteSettled)
	}
	return controller
}

// Snapshot 返回深拷贝，避免调用方修改 Files/Roots/Preview 影响投影。
func (c *MemorySettingsController) Snapshot() MemorySettingsSnapshot {
	if c == nil {
		return MemorySettingsSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	view := c.snapshot
	view.Workspaces = cloneProjectMemoryWorkspaces(view.Workspaces)
	if view.Roots != nil {
		roots := *view.Roots
		roots.InactiveRoots = append([]contracts.ProjectMemoryInactiveRootSummary(nil), view.Roots.InactiveRoots...)
		view.Roots = &roots
	}
	if view.Preview != nil {
		preview := *view.Preview
		view.Preview = &preview
	}
	return view
}

// EnsureLoaded 是 enabled gate 的唯一入口；关闭时立即清空投影且不发 RPC。
func (c *MemorySettingsController) EnsureLoaded(enabled bool) {
	if c == nil {
		return
	}
	if !enabled {
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return
		}
		c.disableLocked()
		c.mu.Unlock()
		c.fire()
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.enabled = true
	loaded, loading := c.snapshot.Loaded, c.snapshot.Loading
	c.mu.Unlock()
	if loaded || loading {
		return
	}
	c.startLoad(false)
}

// Refresh 强制重读 catalog 与 roots，保留旧投影直到新结果到达。
func (c *MemorySettingsController) Refresh() {
	if c == nil {
		return
	}
	c.startLoad(true)
}

// disableLocked 清空 catalog/roots/预览并丢弃在途结果；调用方持有 c.mu。
func (c *MemorySettingsController) disableLocked() {
	c.enabled = false
	c.generation++
	c.previewSeq++
	c.snapshot.Workspaces = nil
	c.snapshot.Roots = nil
	c.snapshot.Loaded = false
	c.snapshot.Loading = false
	c.snapshot.Error = ""
	c.snapshot.RootsError = ""
	c.snapshot.Preview = nil
	c.snapshot.Previewing = false
	c.snapshot.PreviewError = ""
	c.previewWorkspaceID = ""
	c.previewFileName = ""
	c.snapshot.DeleteBusy = ""
	c.snapshot.DeleteError = ""
}

func (c *MemorySettingsController) startLoad(force bool) {
	c.mu.Lock()
	if c.closed || !c.enabled {
		c.mu.Unlock()
		return
	}
	if !force && (c.snapshot.Loaded || c.snapshot.Loading) {
		c.mu.Unlock()
		return
	}
	c.generation++
	generation := c.generation
	c.snapshot.Loading = true
	c.snapshot.Error = ""
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go c.load(generation)
}

func (c *MemorySettingsController) load(generation uint64) {
	defer c.workers.Done()

	var (
		workspaces []contracts.ProjectMemoryWorkspaceSummary
		listErr    error
	)
	if c.gateway == nil {
		listErr = memoryUnavailableError()
	} else {
		workspaces, listErr = c.gateway.ListProjectMemories(c.ctx)
	}

	c.mu.Lock()
	if c.closed || c.generation != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Loading = false
	if listErr != nil {
		// 保留上次成功列表，只写 catalog 错误。
		c.snapshot.Error = capabilityErrorText(listErr)
	} else {
		c.snapshot.Workspaces = cloneProjectMemoryWorkspaces(workspaces)
		c.snapshot.Loaded = true
		c.snapshot.Error = ""
	}
	c.mu.Unlock()
	c.fire()

	// list 结果先落地，再独立探测根分布；roots 失败不能清空主列表。
	if c.ctx.Err() != nil {
		return
	}
	var (
		roots    contracts.ProjectMemoryRootsDescription
		rootsErr error
	)
	if c.gateway == nil {
		rootsErr = memoryUnavailableError()
	} else {
		roots, rootsErr = c.gateway.DescribeProjectMemoryRoots(c.ctx)
	}

	c.mu.Lock()
	if c.closed || c.generation != generation {
		c.mu.Unlock()
		return
	}
	if rootsErr != nil {
		c.snapshot.Roots = nil
		c.snapshot.RootsError = capabilityErrorText(rootsErr)
	} else {
		cloned := roots
		cloned.InactiveRoots = append([]contracts.ProjectMemoryInactiveRootSummary(nil), roots.InactiveRoots...)
		c.snapshot.Roots = &cloned
		c.snapshot.RootsError = ""
	}
	c.mu.Unlock()
	c.fire()
}

// Close 取消在途 RPC、递增 generation 并等待 worker 退出。
func (c *MemorySettingsController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.generation++
	c.previewSeq++
	c.snapshot.Loading = false
	c.snapshot.Previewing = false
	c.previewWorkspaceID = ""
	c.previewFileName = ""
	c.snapshot.DeleteBusy = ""
	c.cancel()
	c.mu.Unlock()
	c.workers.Wait()
}

func (c *MemorySettingsController) fire() {
	if c.notify != nil {
		c.notify()
	}
}

func memoryUnavailableError() error {
	return errors.New("记忆服务不可用。")
}

func cloneProjectMemoryWorkspaces(source []contracts.ProjectMemoryWorkspaceSummary) []contracts.ProjectMemoryWorkspaceSummary {
	if source == nil {
		return nil
	}
	cloned := make([]contracts.ProjectMemoryWorkspaceSummary, len(source))
	for index := range source {
		cloned[index] = source[index]
		if source[index].Files != nil {
			cloned[index].Files = append([]contracts.ProjectMemoryFileSummary(nil), source[index].Files...)
		}
	}
	return cloned
}
