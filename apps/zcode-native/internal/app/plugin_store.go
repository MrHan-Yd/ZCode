package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// pluginAutoRefreshWindow 是官方市场目录自动刷新的节流窗口。
const pluginAutoRefreshWindow = 10 * time.Minute

// pluginCancelTimeout 限制关闭/取消时等待 Host 回包的时长。
const pluginCancelTimeout = 5 * time.Second

// PluginDescribeSnapshot 是单个插件的按需组件枚举状态。
type PluginDescribeSnapshot struct {
	Status string
	Result contracts.PluginDescribeResult
	Error  string
}

// PluginStoreSnapshot 是插件商店页的唯一渲染投影。
type PluginStoreSnapshot struct {
	Target                       contracts.PluginStoreTarget
	Overview                     contracts.PluginOverview
	MarketplaceAvailabilityKnown bool
	Loaded                       bool
	Loading                      bool
	Refreshing                   bool
	// Busy 是当前写操作的忙碌键；空串表示空闲。
	Busy            string
	OperationID     string
	CancelRequested bool
	Notice          string
	Error           string
	OperationError  string
	Describes       map[string]PluginDescribeSnapshot
}

// PluginStoreController 是窗口内插件商店投影的唯一 owner。
//
// Host 仍是目录、安装记录、播种抑制与操作取消的事实所有者；本控制器只拥有
// 单飞门禁、代际守卫、自动刷新节流与诊断投影。
type PluginStoreController struct {
	mu      sync.Mutex
	workers sync.WaitGroup

	gateway ports.PluginStoreGateway
	notify  func()

	ctx    context.Context
	cancel context.CancelFunc
	closed bool

	generation   uint64
	operationSeq uint64
	loadInFlight bool
	opCancel     context.CancelFunc

	autoRefreshAt time.Time
	now           func() time.Time
	changeHook    func(contracts.PluginStoreTarget)

	snapshot PluginStoreSnapshot
}

// NewPluginStoreController 构造插件商店控制器；gateway 可为 nil（UI 显示不可用）。
func NewPluginStoreController(gateway ports.PluginStoreGateway, notify func()) *PluginStoreController {
	return newPluginStoreController(gateway, notify, time.Now)
}

func newPluginStoreController(gateway ports.PluginStoreGateway, notify func(), now func() time.Time) *PluginStoreController {
	if now == nil {
		now = time.Now
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &PluginStoreController{
		gateway: gateway,
		notify:  notify,
		ctx:     ctx,
		cancel:  cancel,
		now:     now,
		snapshot: PluginStoreSnapshot{
			Describes: map[string]PluginDescribeSnapshot{},
		},
	}
}

// SetChangeHook 在插件生命周期成功后触发；用于让 ND13 mention 目录重新发现插件。
func (c *PluginStoreController) SetChangeHook(hook func(contracts.PluginStoreTarget)) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.changeHook = hook
	c.mu.Unlock()
}

// Snapshot 返回当前投影副本。
func (c *PluginStoreController) Snapshot() PluginStoreSnapshot {
	if c == nil {
		return PluginStoreSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	view := c.snapshot
	view.Overview = view.Overview.Clone()
	describes := make(map[string]PluginDescribeSnapshot, len(view.Describes))
	for key, value := range view.Describes {
		describes[key] = value
	}
	view.Describes = describes
	return view
}

// EnsureLoaded 在目标 workspace 变化或尚未加载时读取概览；同目标已加载时保持现有缓存。
func (c *PluginStoreController) EnsureLoaded(target contracts.PluginStoreTarget) {
	if c == nil {
		return
	}
	target = normalizePluginTarget(target)
	if err := target.Validate(); err != nil {
		c.setError(err.Error())
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	sameTarget := c.snapshot.Target.Key() == target.Key() && c.snapshot.Target.WorkspacePath == target.WorkspacePath
	if sameTarget && (c.snapshot.Loaded || c.loadInFlight) {
		c.mu.Unlock()
		return
	}
	c.generation++
	generation := c.generation
	c.snapshot.Target = target
	c.snapshot.Loading = !c.snapshot.Loaded || !sameTarget
	c.snapshot.Refreshing = false
	c.snapshot.Error = ""
	c.snapshot.OperationError = ""
	if !sameTarget {
		c.snapshot.Overview = contracts.PluginOverview{}
		c.snapshot.Describes = map[string]PluginDescribeSnapshot{}
		c.snapshot.Notice = ""
	}
	c.loadInFlight = true
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go c.loadOverview(generation, target)
}

// Reload 强制重新读取概览，保留旧缓存直到新结果到达。
func (c *PluginStoreController) Reload() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.loadInFlight {
		c.mu.Unlock()
		return
	}
	target := c.snapshot.Target
	if err := target.Validate(); err != nil {
		c.mu.Unlock()
		return
	}
	c.generation++
	generation := c.generation
	c.snapshot.Loading = !c.snapshot.Loaded
	c.snapshot.Refreshing = c.snapshot.Loaded
	c.snapshot.Error = ""
	c.loadInFlight = true
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go c.loadOverview(generation, target)
}

func (c *PluginStoreController) loadOverview(generation uint64, target contracts.PluginStoreTarget) {
	defer c.workers.Done()
	overview, known, err := c.readOverview(target)
	c.mu.Lock()
	if c.closed || c.generation != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Loading = false
	c.snapshot.Refreshing = false
	c.loadInFlight = false
	if err == nil {
		c.snapshot.Overview = overview
		c.snapshot.MarketplaceAvailabilityKnown = known
		c.snapshot.Loaded = true
		c.snapshot.Error = ""
	} else {
		c.snapshot.Error = pluginStoreError(err)
	}
	c.mu.Unlock()
	c.fire()
}

func (c *PluginStoreController) readOverview(target contracts.PluginStoreTarget) (contracts.PluginOverview, bool, error) {
	if c.gateway == nil {
		return contracts.PluginOverview{}, false, fmt.Errorf("插件商店 Host 尚未连接")
	}
	return c.gateway.Overview(c.ctx, target)
}

// RefreshAll 是商店顶栏手动刷新：刷新全部市场源后重新读取概览。

func (c *PluginStoreController) Close() {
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
	c.snapshot.Loading = false
	c.snapshot.Refreshing = false
	c.snapshot.Busy = ""
	c.snapshot.OperationID = ""
	if c.opCancel != nil {
		c.opCancel()
		c.opCancel = nil
	}
	c.cancel()
	c.mu.Unlock()
	c.workers.Wait()
}

// operationOutcome 是生命周期操作的统一回包。

func pluginBusyKey(prefix, suffix string) string {
	suffix = strings.TrimSpace(suffix)
	if suffix == "" {
		return prefix
	}
	return prefix + ":" + suffix
}

func normalizePluginTarget(target contracts.PluginStoreTarget) contracts.PluginStoreTarget {
	return contracts.PluginStoreTarget{
		WorkspacePath:     strings.TrimSpace(target.WorkspacePath),
		WorkspaceIdentity: strings.TrimSpace(target.WorkspaceIdentity),
	}
}

func clonePluginDescribes(source map[string]PluginDescribeSnapshot) map[string]PluginDescribeSnapshot {
	clone := make(map[string]PluginDescribeSnapshot, len(source)+1)
	for key, value := range source {
		clone[key] = value
	}
	return clone
}

func pluginStoreError(err error) string {
	if err == nil {
		return ""
	}
	return strings.TrimSpace(err.Error())
}
