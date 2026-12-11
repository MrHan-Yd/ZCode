package app

import (
	"context"
	"sync"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// 原生侧 GitHub 授权 phase 是 ND33 UI 状态机的一部分。
//
// contracts 只声明 idle/authorizing/connected 三个稳定 phase；其余失败态
// 由原生投影，不反向扩展 Host 协议。
const (
	githubAuthPhaseIdle               = contracts.GithubAuthPhaseIdle
	githubAuthPhaseAuthorizing        = contracts.GithubAuthPhaseAuthorizing
	githubAuthPhaseConnected          = contracts.GithubAuthPhaseConnected
	githubAuthPhaseReauthRequired     = "reauth_required"
	githubAuthPhaseDenied             = "denied"
	githubAuthPhaseExpired            = "expired"
	githubAuthPhaseNotConfigured      = "not_configured"
	githubAuthPhaseDeviceFlowDisabled = "device_flow_disabled"
	githubAuthPhaseError              = "error"
)

// defaultGithubAuthIntervalSeconds 只在 Host 给出非法 interval 时兜底；
// 正常路径始终原样回传 Host 的 interval，保证 slow_down 能递进。
const defaultGithubAuthIntervalSeconds = 5

// syncConfigOptions 只用于同包测试注入时钟与等待；生产构造不暴露。
type syncConfigOptions struct {
	now   func() time.Time
	sleep func(context.Context, time.Duration) bool
}

// SyncConfigController 是窗口内同步配置投影的唯一 owner。
//
// 它同时拥有 GitHub 账号/设备码、模型智能配置与 Provider 配置同步三类状态。
// Host 仍是所有持久事实（token、配置文件、gist 元数据）的唯一所有者；
// 本控制器只做单飞门禁、代际守卫、错误投影与 hook 触发。
type SyncConfigController struct {
	mu      sync.Mutex
	workers sync.WaitGroup

	github   ports.GithubAuthGateway
	smart    ports.ModelSmartConfigGateway
	provider ports.ProviderConfigSyncGateway
	notify   func()

	now   func() time.Time
	sleep func(context.Context, time.Duration) bool

	ctx    context.Context
	cancel context.CancelFunc
	closed bool

	// 每个操作域独立代际：一类操作的迟到结果不能覆盖另一类操作的更新。
	accountGeneration  uint64
	smartGeneration    uint64
	providerGeneration uint64
	statusGeneration   uint64
	authGeneration     uint64
	signOutGeneration  uint64

	// deviceCode 只存在于控制器私有内存与本次轮询参数中，绝不进入快照、日志或持久化。
	deviceCode      string
	authCancel      context.CancelFunc
	beginInFlight   bool
	signOutInFlight bool

	providerRefreshHook func()

	snapshot SyncConfigSnapshot
}

// SyncConfigSnapshot 是 UI 渲染所需的全部同步配置投影。
type SyncConfigSnapshot struct {
	Github   GithubAuthSnapshot
	Smart    ModelSmartConfigSnapshot
	Provider ProviderConfigSyncSnapshot
}

// GithubAuthSnapshot 是账号卡投影；deviceCode 不在其中。
type GithubAuthSnapshot struct {
	Loaded      bool
	Loading     bool
	Authorizing bool
	Connected   bool
	// Phase 取值 idle|authorizing|connected|reauth_required|denied|expired|
	// not_configured|device_flow_disabled|error。
	Phase           string
	UserCode        string
	VerificationURI string
	Interval        int
	ExpiresAt       int64
	Account         *contracts.GithubAuthAccount
	Error           string
}

// ModelSmartConfigSnapshot 是模型智能配置卡投影。
type ModelSmartConfigSnapshot struct {
	View    contracts.ModelSmartConfigView
	Loaded  bool
	Loading bool
	Syncing bool
	Error   string
}

// ProviderConfigSyncSnapshot 是 Provider 配置同步卡投影。
type ProviderConfigSyncSnapshot struct {
	Status       contracts.ConfigSyncStatus
	StatusLoaded bool
	Loading      bool
	// Busy 取值 ""|upload|preview|apply|restore|backups。
	Busy           string
	Error          string
	ConfigError    *contracts.ConfigSyncError
	DownloadPlan   *contracts.ConfigSyncPreviewOutcome
	SecretWarnings []contracts.ConfigSyncSecretWarning
	Backups        *contracts.ConfigSyncBackupList
	Notice         string
}

// NewSyncConfigController 构造同步配置控制器。
func NewSyncConfigController(github ports.GithubAuthGateway, smart ports.ModelSmartConfigGateway, provider ports.ProviderConfigSyncGateway, notify func()) *SyncConfigController {
	return newSyncConfigController(github, smart, provider, notify, syncConfigOptions{})
}

// newSyncConfigController 允许测试注入时钟与等待函数；所有默认实现在构造时落定，
// 不使用全局可变状态。
func newSyncConfigController(github ports.GithubAuthGateway, smart ports.ModelSmartConfigGateway, provider ports.ProviderConfigSyncGateway, notify func(), options syncConfigOptions) *SyncConfigController {
	ctx, cancel := context.WithCancel(context.Background())
	now := options.now
	if now == nil {
		now = time.Now
	}
	sleep := options.sleep
	if sleep == nil {
		sleep = sleepContext
	}
	return &SyncConfigController{
		github:   github,
		smart:    smart,
		provider: provider,
		notify:   notify,
		now:      now,
		sleep:    sleep,
		ctx:      ctx,
		cancel:   cancel,
		snapshot: SyncConfigSnapshot{
			Github: GithubAuthSnapshot{Phase: githubAuthPhaseIdle},
		},
	}
}

// Snapshot 返回深拷贝投影；调用方可以安全读写切片与 Account。
func (c *SyncConfigController) Snapshot() SyncConfigSnapshot {
	if c == nil {
		return SyncConfigSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	value := c.snapshot
	value.Github = c.snapshot.Github
	value.Github.Account = cloneGithubAuthAccount(c.snapshot.Github.Account)
	value.Smart = c.snapshot.Smart
	value.Smart.View = cloneModelSmartConfigView(c.snapshot.Smart.View)
	value.Provider = cloneProviderConfigSyncSnapshot(c.snapshot.Provider)
	return value
}

// SetProviderRefreshHook 注册 Provider View 刷新回调；同步成功后调用。
func (c *SyncConfigController) SetProviderRefreshHook(hook func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.providerRefreshHook = hook
	c.mu.Unlock()
}

// EnsureLoaded 只补齐尚未加载的投影；已加载或正在加载的域不重复发起 RPC。
//
// 三个域各自独立代际、并发读取：任一域失败不阻断另外两个域。
func (c *SyncConfigController) EnsureLoaded() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	var accountGeneration, smartGeneration, statusGeneration uint64
	startAccount, startSmart, startStatus := false, false, false
	pending := 0
	if c.github != nil && !c.snapshot.Github.Loaded && !c.snapshot.Github.Loading {
		c.accountGeneration++
		accountGeneration = c.accountGeneration
		c.snapshot.Github.Loading = true
		c.snapshot.Github.Error = ""
		startAccount = true
		pending++
	}
	if c.smart != nil && !c.snapshot.Smart.Loaded && !c.snapshot.Smart.Loading && !c.snapshot.Smart.Syncing {
		c.smartGeneration++
		smartGeneration = c.smartGeneration
		c.snapshot.Smart.Loading = true
		c.snapshot.Smart.Error = ""
		startSmart = true
		pending++
	}
	if c.provider != nil && !c.snapshot.Provider.StatusLoaded && !c.snapshot.Provider.Loading {
		c.statusGeneration++
		statusGeneration = c.statusGeneration
		c.snapshot.Provider.Loading = true
		c.snapshot.Provider.Error = ""
		c.snapshot.Provider.ConfigError = nil
		startStatus = true
		pending++
	}
	if pending == 0 {
		c.mu.Unlock()
		return false
	}
	c.workers.Add(pending)
	c.mu.Unlock()
	c.fireNotify()
	if startAccount {
		go func() {
			defer c.workers.Done()
			c.loadAccount(accountGeneration)
		}()
	}
	if startSmart {
		go func() {
			defer c.workers.Done()
			c.loadSmartConfig(smartGeneration, smartLoadInitial)
		}()
	}
	if startStatus {
		go func() {
			defer c.workers.Done()
			c.loadProviderStatus(statusGeneration)
		}()
	}
	return true
}

type smartLoadKind int

const (
	smartLoadInitial smartLoadKind = iota
	smartLoadReload
	smartLoadSync
)

// ReloadSmartConfig 重新读取本地文件；与 SyncSmartConfig 共用单写门禁。
func (c *SyncConfigController) ReloadSmartConfig() bool {
	return c.startSmartLoad(smartLoadReload)
}

// SyncSmartConfig 从远端同步并原子覆盖本地文件；成功后才替换 View。
func (c *SyncConfigController) SyncSmartConfig() bool {
	return c.startSmartLoad(smartLoadSync)
}

func (c *SyncConfigController) startSmartLoad(kind smartLoadKind) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if c.closed || c.smart == nil || c.snapshot.Smart.Loading || c.snapshot.Smart.Syncing {
		c.mu.Unlock()
		return false
	}
	c.smartGeneration++
	generation := c.smartGeneration
	if kind == smartLoadSync {
		c.snapshot.Smart.Syncing = true
	} else {
		c.snapshot.Smart.Loading = true
	}
	c.snapshot.Smart.Error = ""
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireNotify()
	go func() {
		defer c.workers.Done()
		c.loadSmartConfig(generation, kind)
	}()
	return true
}

func (c *SyncConfigController) loadSmartConfig(generation uint64, kind smartLoadKind) {
	var (
		view contracts.ModelSmartConfigView
		err  error
	)
	if kind == smartLoadSync {
		view, err = c.smart.SyncFromRemote(c.ctx)
	} else {
		view, err = c.smart.Read(c.ctx)
	}
	c.finishSmartLoad(generation, kind, view, err)
}

func (c *SyncConfigController) finishSmartLoad(generation uint64, kind smartLoadKind, view contracts.ModelSmartConfigView, err error) {
	c.mu.Lock()
	if c.closed || c.smartGeneration != generation {
		c.mu.Unlock()
		return
	}
	if kind == smartLoadSync {
		c.snapshot.Smart.Syncing = false
	} else {
		c.snapshot.Smart.Loading = false
	}
	if err != nil {
		// 失败保留旧 View；不提供乐观规则列表冒充已生效。
		c.snapshot.Smart.Error = err.Error()
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	c.snapshot.Smart.View = cloneModelSmartConfigView(view)
	c.snapshot.Smart.Loaded = true
	c.snapshot.Smart.Error = ""
	hook := c.providerRefreshHook
	c.mu.Unlock()
	c.fireNotify()
	if kind != smartLoadInitial && hook != nil {
		hook()
	}
}

func (c *SyncConfigController) fireNotify() {
	if c == nil {
		return
	}
	c.mu.Lock()
	notify, closed := c.notify, c.closed
	c.mu.Unlock()
	if !closed && notify != nil {
		notify()
	}
}

// Close 递增所有代际、取消在途 RPC 等待并等待 worker 退出；迟到结果一律丢弃。
func (c *SyncConfigController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		c.accountGeneration++
		c.smartGeneration++
		c.providerGeneration++
		c.statusGeneration++
		c.authGeneration++
		c.signOutGeneration++
		c.beginInFlight = false
		c.signOutInFlight = false
		c.deviceCode = ""
		if c.authCancel != nil {
			c.authCancel()
			c.authCancel = nil
		}
		c.snapshot.Github.Loading = false
		c.snapshot.Github.Authorizing = false
		c.snapshot.Smart.Loading = false
		c.snapshot.Smart.Syncing = false
		c.snapshot.Provider.Loading = false
		c.snapshot.Provider.Busy = ""
		c.cancel()
	}
	c.mu.Unlock()
	c.workers.Wait()
}

// sleepContext 是生产环境的可取消等待实现。
func sleepContext(ctx context.Context, duration time.Duration) bool {
	if duration <= 0 {
		duration = 0
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
