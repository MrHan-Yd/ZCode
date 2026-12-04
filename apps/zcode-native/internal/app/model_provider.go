package app

import (
	"context"
	"strings"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// ProviderSettingsController 是原生模型供应商设置投影与写入的唯一 owner。
// Provider 配置持久事实属于 Host ProviderRegistry；本控制器只做单写门禁、代际守卫与错误投影。
type ProviderSettingsController struct {
	mu             sync.Mutex
	workers        sync.WaitGroup
	gateway        ports.ModelProviderGateway
	notify         func()
	ctx            context.Context
	cancel         context.CancelFunc
	generation     uint64
	closed         bool
	snapshot       ProviderSettingsSnapshot
	catalogHook    func()
	testGeneration uint64
	testRequests   map[string]*providerTestRequest
}

type ProviderSettingsSnapshot struct {
	View           contracts.ModelProviderView
	Loaded         bool
	Loading        bool
	Saving         bool
	Error          string
	OperationError string
	// LastCreatedProviderID 只用于创建成功后的补选；不是供应商事实的副本。
	LastCreatedProviderID string
	Tests                 map[string]ProviderTestState
}

type ProviderTestState struct {
	Testing   bool
	Success   bool
	Cancelled bool
	Message   string
	Code      string
}

type providerTestRequest struct {
	generation uint64
	cancel     context.CancelFunc
}

func NewProviderSettingsController(gateway ports.ModelProviderGateway, notify func()) *ProviderSettingsController {
	ctx, cancel := context.WithCancel(context.Background())
	return &ProviderSettingsController{
		gateway: gateway, notify: notify, ctx: ctx, cancel: cancel,
		snapshot:     ProviderSettingsSnapshot{Tests: map[string]ProviderTestState{}},
		testRequests: map[string]*providerTestRequest{},
	}
}

func (c *ProviderSettingsController) Snapshot() ProviderSettingsSnapshot {
	if c == nil {
		return ProviderSettingsSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	value := c.snapshot
	value.View = c.snapshot.View.Clone()
	value.Tests = make(map[string]ProviderTestState, len(c.snapshot.Tests))
	for key, state := range c.snapshot.Tests {
		value.Tests[key] = state
	}
	return value
}

func (c *ProviderSettingsController) SetCatalogRefreshHook(hook func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.catalogHook = hook
	c.mu.Unlock()
}

// EnsureLoaded 只在没有投影时加载；手动刷新走 Refresh。
func (c *ProviderSettingsController) EnsureLoaded() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if c.closed || c.snapshot.Loaded || c.snapshot.Loading || c.snapshot.Saving {
		c.mu.Unlock()
		return false
	}
	c.mu.Unlock()
	return c.Load()
}

func (c *ProviderSettingsController) Load() bool {
	return c.startLoad("")
}

func (c *ProviderSettingsController) Refresh(reason string) bool {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "settings:manual"
	}
	return c.startLoad(reason)
}

func (c *ProviderSettingsController) startLoad(reason string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if c.closed || c.snapshot.Loading || c.snapshot.Saving {
		c.mu.Unlock()
		return false
	}
	if c.gateway == nil {
		c.snapshot.Error = "模型供应商服务不可用"
		c.mu.Unlock()
		c.fireNotify()
		return false
	}
	c.generation++
	generation := c.generation
	c.snapshot.Loading = true
	c.snapshot.Error = ""
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireNotify()
	go func() {
		defer c.workers.Done()
		var view contracts.ModelProviderView
		var err error
		if reason == "" {
			view, err = c.gateway.GetView(c.ctx)
		} else {
			view, err = c.gateway.Refresh(c.ctx, reason)
		}
		c.finishLoad(generation, view, err)
	}()
	return true
}

func (c *ProviderSettingsController) finishLoad(generation uint64, view contracts.ModelProviderView, err error) {
	c.mu.Lock()
	if c.closed || c.generation != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Loading = false
	if err != nil {
		c.snapshot.Error = err.Error()
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	c.snapshot.View = view.Clone()
	c.snapshot.Loaded = true
	c.snapshot.Error = ""
	c.snapshot.OperationError = ""
	hook := c.catalogHook
	c.mu.Unlock()
	c.fireNotify()
	if hook != nil {
		hook()
	}
}

func (c *ProviderSettingsController) CreateProvider(input contracts.ProviderCreateRequest) bool {
	if c == nil {
		return false
	}
	if err := input.Validate(); err != nil {
		c.setOperationError(err)
		return false
	}
	generation, ok := c.beginWrite()
	if !ok {
		return false
	}
	go func() {
		defer c.workers.Done()
		result, err := c.gateway.CreateProvider(c.ctx, input)
		c.finishCreate(generation, result, err)
	}()
	return true
}

func (c *ProviderSettingsController) finishCreate(generation uint64, result contracts.ProviderCreationResult, err error) {
	c.mu.Lock()
	if c.closed || c.generation != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Saving = false
	if err != nil {
		c.snapshot.OperationError = err.Error()
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	c.snapshot.View = result.View.Clone()
	c.snapshot.Loaded = true
	c.snapshot.OperationError = ""
	c.snapshot.LastCreatedProviderID = result.ProviderID
	hook := c.catalogHook
	c.mu.Unlock()
	c.fireNotify()
	if hook != nil {
		hook()
	}
}

func (c *ProviderSettingsController) SaveProvider(request contracts.ProviderSaveRequest) bool {
	secret := ""
	if request.APIKey != nil {
		secret = *request.APIKey
	}
	// Host 保存入口整体替换 personal overlay；以当前权威 personalConfig 为基线合并变更叶子。
	c.mu.Lock()
	if provider, ok := c.snapshot.View.Provider(request.ProviderID); ok && provider.PersonalConfig != nil {
		base := provider.PersonalConfig.Clone()
		request.PersonalBase = &base
	}
	c.mu.Unlock()
	return c.startWrite(secret, func(ctx context.Context) (contracts.ModelProviderView, error) {
		return c.gateway.SaveProvider(ctx, request)
	})
}

func (c *ProviderSettingsController) DeleteProvider(providerID string) bool {
	return c.startWrite("", func(ctx context.Context) (contracts.ModelProviderView, error) {
		return c.gateway.DeleteProvider(ctx, providerID)
	})
}

func (c *ProviderSettingsController) AddModel(request contracts.ProviderAddModelRequest) bool {
	return c.startWrite("", func(ctx context.Context) (contracts.ModelProviderView, error) {
		return c.gateway.AddModel(ctx, request)
	})
}

func (c *ProviderSettingsController) SaveModelDraft(request contracts.ProviderModelDraftRequest) bool {
	return c.startWrite("", func(ctx context.Context) (contracts.ModelProviderView, error) {
		return c.gateway.SaveModelDraft(ctx, request)
	})
}

func (c *ProviderSettingsController) SetModelEnabled(providerID, modelID string, enabled bool) bool {
	return c.startWrite("", func(ctx context.Context) (contracts.ModelProviderView, error) {
		return c.gateway.SetModelEnabled(ctx, providerID, modelID, enabled)
	})
}

func (c *ProviderSettingsController) DeleteModel(providerID, modelID string) bool {
	return c.startWrite("", func(ctx context.Context) (contracts.ModelProviderView, error) {
		return c.gateway.DeleteModel(ctx, providerID, modelID)
	})
}

func (c *ProviderSettingsController) startWrite(secret string, operation func(context.Context) (contracts.ModelProviderView, error)) bool {
	generation, ok := c.beginWrite()
	if !ok {
		return false
	}
	go func() {
		defer c.workers.Done()
		view, err := operation(c.ctx)
		c.finishWrite(generation, view, err, secret)
	}()
	return true
}

// beginWrite 是 provider 设置的单写门禁；与加载互斥，避免旧 revision 覆盖新结果。
func (c *ProviderSettingsController) beginWrite() (uint64, bool) {
	if c == nil {
		return 0, false
	}
	c.mu.Lock()
	if c.closed || c.snapshot.Loading || c.snapshot.Saving || !c.snapshot.Loaded || c.gateway == nil {
		if !c.closed && c.gateway != nil && !c.snapshot.Loaded && !c.snapshot.Loading {
			c.snapshot.OperationError = "模型供应商尚未加载"
		}
		c.mu.Unlock()
		return 0, false
	}
	c.generation++
	generation := c.generation
	c.snapshot.Saving = true
	c.snapshot.OperationError = ""
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireNotify()
	return generation, true
}

func (c *ProviderSettingsController) setOperationError(err error) {
	if c == nil || err == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.snapshot.OperationError = err.Error()
	c.mu.Unlock()
	c.fireNotify()
}

func (c *ProviderSettingsController) finishWrite(generation uint64, view contracts.ModelProviderView, err error, secret string) {
	c.mu.Lock()
	if c.closed || c.generation != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Saving = false
	if err != nil {
		// Host 若把提交内容回显到错误里，Key 也不能进入快照/日志。
		c.snapshot.OperationError = redactProviderSecret(err.Error(), secret)
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	c.snapshot.View = view.Clone()
	c.snapshot.Loaded = true
	c.snapshot.OperationError = ""
	hook := c.catalogHook
	c.mu.Unlock()
	c.fireNotify()
	if hook != nil {
		hook()
	}
}

func (c *ProviderSettingsController) fireNotify() {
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

func (c *ProviderSettingsController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		c.generation++
		c.testGeneration++
		c.snapshot.Loading = false
		c.snapshot.Saving = false
		for key, request := range c.testRequests {
			request.cancel()
			delete(c.testRequests, key)
		}
		c.cancel()
	}
	c.mu.Unlock()
	c.workers.Wait()
}
