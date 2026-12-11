package app

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// SettingsController 只拥有读投影、在途状态和错误；写入唯一经过 gateway/store。
// admission → goroutine 持久化 → 重读 → 投影/hook → 平台同步；Close 取消并拒绝迟到结果。
type SettingsController struct {
	mu                 sync.Mutex
	effects            sync.Mutex
	workers            sync.WaitGroup
	gateway            ports.SettingsGateway
	store              ports.ClientPreferenceStore
	notify             func()
	ctx                context.Context
	cancel             context.CancelFunc
	generation         uint64
	closed             bool
	snapshot           SettingsSnapshot
	settingsHook       func(contracts.AppSettings)
	appliedListeners   []func(contracts.AppSettings)        // 成功重读快照的多消费者；effects 保护，回调在 c.mu 之外
	writeListeners     []func(contracts.AppSettings, error) // 每次写入落定（成功或失败）的观察者，回调在 c.mu 之外
	syncHook           func(context.Context, contracts.AppSettings) error
	modelCatalogSource ports.SettingsModelCatalogSource
	shellCatalogSource ports.SettingsShellCatalogSource
	catalogGeneration  uint64
}

type SettingsSnapshot struct {
	Settings                                           contracts.AppSettings
	Preferences                                        contracts.ClientPreferences
	Loaded, PreferencesLoaded, Loading, Saving         bool
	Error, PreferencesError, OperationError, SyncError string
	Persisted, RestartRequired                         bool
	ShellOptions                                       []contracts.SettingsTerminalShell
	ModelCatalog                                       contracts.GitModelCatalog
	CatalogError                                       string
	CatalogLoading                                     bool
}

func NewSettingsController(gateway ports.SettingsGateway, store ports.ClientPreferenceStore, notify func()) *SettingsController {
	ctx, cancel := context.WithCancel(context.Background())
	return &SettingsController{gateway: gateway, store: store, notify: notify, ctx: ctx, cancel: cancel, snapshot: SettingsSnapshot{Settings: contracts.DefaultAppSettings(), Preferences: contracts.DefaultClientPreferences()}}
}
func (c *SettingsController) Snapshot() SettingsSnapshot {
	if c == nil {
		return SettingsSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.snapshot
	v.Settings = v.Settings.Clone()
	v.ShellOptions = append([]contracts.SettingsTerminalShell{}, v.ShellOptions...)
	v.ModelCatalog = cloneSettingsCatalog(v.ModelCatalog)
	return v
}

// SetSettingsHook 消费成功读取的服务快照；可直接调用现有 ShortcutController.SetOverrides。
func (c *SettingsController) SetSettingsHook(hook func(contracts.AppSettings)) {
	c.effects.Lock()
	defer c.effects.Unlock()
	c.mu.Lock()
	c.settingsHook = hook
	loaded, closed, value := c.snapshot.Loaded, c.closed, c.snapshot.Settings.Clone()
	c.mu.Unlock()
	if loaded && !closed && hook != nil {
		hook(value)
	}
}

// AddSettingsAppliedListener 注册成功重读快照的只读消费者，与 SetSettingsHook 并存。
//
// 触发点与 SetSettingsHook 一致：Load 成功与写入后重读成功。settingsHook 先执行，
// listeners 按注册顺序随后执行；回调都在 c.mu 之外，由 effects 串行化。
// Close 之后不再触发；若注册时已加载成功则立即补发当前快照。
func (c *SettingsController) AddSettingsAppliedListener(listener func(contracts.AppSettings)) {
	if c == nil || listener == nil {
		return
	}
	c.effects.Lock()
	defer c.effects.Unlock()
	c.mu.Lock()
	c.appliedListeners = append(c.appliedListeners, listener)
	loaded, closed, value := c.snapshot.Loaded, c.closed, c.snapshot.Settings.Clone()
	c.mu.Unlock()
	if loaded && !closed {
		listener(value)
	}
}
func (c *SettingsController) SetSyncHook(hook func(context.Context, contracts.AppSettings) error) {
	c.mu.Lock()
	c.syncHook = hook
	c.mu.Unlock()
}
func (c *SettingsController) Load() bool { return c.Refresh() }
func (c *SettingsController) Refresh() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if c.closed || c.snapshot.Saving {
		c.mu.Unlock()
		return false
	}
	c.generation++
	generation := c.generation
	c.snapshot.Loading = true
	c.snapshot.Error = ""
	c.snapshot.PreferencesError = ""
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireSettingsNotify()
	go c.loadSettings(generation)
	return true
}
func (c *SettingsController) loadSettings(generation uint64) {
	defer c.workers.Done()
	var value contracts.AppSettings
	var preferences contracts.ClientPreferences
	var err, prefErr error
	if c.gateway == nil {
		err = fmt.Errorf("原生设置 Host 尚未连接")
	} else {
		value, err = c.gateway.Get(c.ctx)
		if err == nil {
			err = value.Validate()
		}
	}
	if c.ctx.Err() != nil {
		return
	}
	if c.store == nil {
		prefErr = fmt.Errorf("原生客户端偏好存储不可用")
	} else {
		preferences, prefErr = c.store.Load(c.ctx)
		if prefErr == nil {
			prefErr = preferences.Validate()
		}
	}
	c.effects.Lock()
	c.mu.Lock()
	if !c.currentSettingsLocked(generation) {
		c.mu.Unlock()
		c.effects.Unlock()
		return
	}
	c.snapshot.Loading = false
	c.snapshot.Error = settingsError(err)
	c.snapshot.PreferencesError = settingsError(prefErr)
	if err == nil {
		c.snapshot.Settings = value.Clone()
		c.snapshot.Loaded = true
	}
	if prefErr == nil {
		c.snapshot.Preferences = preferences
		c.snapshot.PreferencesLoaded = true
	}
	hook := c.settingsHook
	listeners := append([]func(contracts.AppSettings){}, c.appliedListeners...)
	c.mu.Unlock()
	if err == nil {
		if hook != nil {
			hook(value.Clone())
		}
		for _, listener := range listeners {
			if listener != nil {
				listener(value.Clone())
			}
		}
	}
	c.effects.Unlock()
	c.fireSettingsNotify()
}

// beginSettingsWrite 的单写门禁阻止全值偏好排队覆盖其它字段；UI 保存期间保留草稿。
func (c *SettingsController) beginSettingsWrite(requirePreferences bool) (uint64, bool) {
	if c == nil {
		return 0, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.snapshot.Saving || c.snapshot.Loading {
		return 0, false
	}
	if requirePreferences {
		if !c.snapshot.PreferencesLoaded || c.store == nil {
			return 0, false
		}
	} else if !c.snapshot.Loaded || c.gateway == nil {
		return 0, false
	}
	c.generation++
	c.snapshot.Saving = true
	c.snapshot.OperationError = ""
	c.snapshot.SyncError = ""
	c.snapshot.Persisted = false
	c.workers.Add(1)
	return c.generation, true
}
func (c *SettingsController) Update(patch contracts.SettingsPatch) bool {
	cloned, err := patch.Clone()
	if err != nil {
		c.rejectSettingsWrite(err)
		return false
	}
	generation, ok := c.beginSettingsWrite(false)
	if !ok {
		return false
	}
	c.fireSettingsNotify()
	restart := false
	for _, field := range []string{"httpProxy", "httpProxyNoProxy", "httpProxyCaCertPath", "desktopChromiumHardwareAccelerationEnabled"} {
		if _, ok := cloned[field]; ok {
			restart = true
		}
	}
	go c.saveSettings(generation, func(ctx context.Context) error { return c.gateway.Update(ctx, cloned) }, restart)
	return true
}
func (c *SettingsController) UpdateDataBaseDir(path string) bool {
	if err := contracts.ValidateSettingsDataBaseDir(path); err != nil {
		c.rejectSettingsWrite(err)
		return false
	}
	generation, ok := c.beginSettingsWrite(false)
	if !ok {
		return false
	}
	c.fireSettingsNotify()
	go c.saveSettings(generation, func(ctx context.Context) error { return c.gateway.UpdateDataBaseDir(ctx, path) }, true)
	return true
}
func (c *SettingsController) UpdatePreferences(preferences contracts.ClientPreferences) bool {
	if err := preferences.Validate(); err != nil {
		c.rejectSettingsWrite(err)
		return false
	}
	generation, ok := c.beginSettingsWrite(true)
	if !ok {
		return false
	}
	c.fireSettingsNotify()
	go func() {
		defer c.workers.Done()
		err := c.store.Save(c.ctx, preferences)
		c.mu.Lock()
		if !c.currentSettingsLocked(generation) {
			c.mu.Unlock()
			return
		}
		c.snapshot.Saving = false
		c.snapshot.OperationError = settingsError(err)
		c.snapshot.Persisted = err == nil
		if err == nil {
			c.snapshot.Preferences = preferences
		}
		c.mu.Unlock()
		c.fireSettingsNotify()
	}()
	return true
}
func (c *SettingsController) rejectSettingsWrite(err error) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.snapshot.Saving {
		c.mu.Unlock()
		return
	}
	c.snapshot.OperationError = settingsError(err)
	c.mu.Unlock()
	c.fireSettingsNotify()
}
func (c *SettingsController) saveSettings(generation uint64, write func(context.Context) error, restart bool) {
	defer c.workers.Done()
	err := write(c.ctx)
	// Host 明确报告已落盘时不能当作整体失败；重读对账后恢复已保存投影。
	persistedSync := err != nil && strings.Contains(err.Error(), contracts.NativeSettingsSyncFailedPrefix)
	if err != nil && !persistedSync {
		c.finishSettingsWrite(generation, false, err, nil, false)
		return
	}
	if c.ctx.Err() != nil {
		return
	}
	value, readErr := c.gateway.Get(c.ctx)
	if readErr == nil {
		readErr = value.Validate()
	}
	c.effects.Lock()
	c.mu.Lock()
	if !c.currentSettingsLocked(generation) {
		c.mu.Unlock()
		c.effects.Unlock()
		return
	}
	c.snapshot.Persisted = true
	c.snapshot.Error = settingsError(readErr)
	c.snapshot.RestartRequired = c.snapshot.RestartRequired || restart
	if readErr == nil {
		c.snapshot.Settings = value.Clone()
		c.snapshot.Loaded = true
	}
	hook, syncHook := c.settingsHook, c.syncHook
	listeners := append([]func(contracts.AppSettings){}, c.appliedListeners...)
	c.mu.Unlock()
	if readErr == nil {
		if hook != nil {
			hook(value.Clone())
		}
		for _, listener := range listeners {
			if listener != nil {
				listener(value.Clone())
			}
		}
	}
	c.effects.Unlock()
	var syncErr error
	if persistedSync {
		syncErr = fmt.Errorf("已保存、同步失败")
	} else if readErr == nil && syncHook != nil {
		syncErr = syncHook(c.ctx, value.Clone())
	}
	c.finishSettingsWrite(generation, true, nil, syncErr, restart)
}
func (c *SettingsController) finishSettingsWrite(generation uint64, persisted bool, operationErr, syncErr error, restart bool) {
	c.mu.Lock()
	if !c.currentSettingsLocked(generation) {
		c.mu.Unlock()
		return
	}
	c.snapshot.Saving = false
	c.snapshot.Persisted = persisted
	c.snapshot.OperationError = settingsError(operationErr)
	c.snapshot.SyncError = settingsError(syncErr)
	c.snapshot.RestartRequired = c.snapshot.RestartRequired || (persisted && restart)
	listeners := append([]func(contracts.AppSettings, error){}, c.writeListeners...)
	value := c.snapshot.Settings.Clone()
	c.mu.Unlock()
	for _, listener := range listeners {
		if listener != nil {
			listener(value, operationErr)
		}
	}
	c.fireSettingsNotify()
}
func (c *SettingsController) currentSettingsLocked(generation uint64) bool {
	return !c.closed && c.generation == generation
}
func (c *SettingsController) fireSettingsNotify() {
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
func (c *SettingsController) Close() {
	if c == nil {
		return
	}
	c.effects.Lock()
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		c.generation++
		c.snapshot.Loading = false
		c.snapshot.Saving = false
		c.snapshot.CatalogLoading = false
		c.cancel()
	}
	c.mu.Unlock()
	c.effects.Unlock()
	// 取消后等待端口 IO 退出及原子文件写清理；不能持有 effects 锁等待成功消费路径。
	c.workers.Wait()
}
func settingsError(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
