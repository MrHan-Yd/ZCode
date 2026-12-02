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

// ShareController 是 ND19 分享能力/预检/发布/导入的唯一 owner。
//
// 发布与导入各自在途去重；失败保留 requestId/reasonCode 供 UI 原样展示。
// UI 只读 State 快照，不直接调用服务。
type ShareController struct {
	gateway ports.ShareGateway
	notify  func()
	now     func() time.Time
	newID   func() string

	mu             sync.Mutex
	state          shareState
	publishing     map[string]struct{}
	importing      map[string]struct{}
	imported       map[string]*contracts.ImportedShareConversation
	importedLoads  map[string]*importedConversationLoad
	capabilitiesOK bool
	closed         bool
}

type importedConversationLoad struct {
	done chan struct{}
	conv *contracts.ImportedShareConversation
	err  error
}

type shareState struct {
	capabilities    *contracts.ShareCapabilities
	capabilitiesErr string
	preflight       *contracts.SharePreflight
	preflightBusy   bool
	publishBusy     bool
	publishProgress *contracts.SharePublishProgress
	record          *contracts.ShareRecord
	failure         *contracts.ShareFailure
	importBusy      bool
	importProgress  *contracts.ShareImportProgress
	importResult    *contracts.ShareImportResult
	importFailure   *contracts.ShareFailure
	preview         *contracts.SharePreview
	previewBusy     bool
	previewErr      string
}

// ShareState 是控制器快照。
type ShareState struct {
	Capabilities    *contracts.ShareCapabilities
	CapabilitiesErr string
	Preflight       *contracts.SharePreflight
	PreflightBusy   bool
	PublishBusy     bool
	PublishProgress *contracts.SharePublishProgress
	Record          *contracts.ShareRecord
	Failure         *contracts.ShareFailure
	ImportBusy      bool
	ImportProgress  *contracts.ShareImportProgress
	ImportResult    *contracts.ShareImportResult
	ImportFailure   *contracts.ShareFailure
	Preview         *contracts.SharePreview
	PreviewBusy     bool
	PreviewErr      string
}

// NewShareController 构造分享控制器；gateway 可为 nil（降级）。
func NewShareController(gateway ports.ShareGateway, notify func()) *ShareController {
	return &ShareController{
		gateway:       gateway,
		notify:        notify,
		now:           time.Now,
		newID:         func() string { return newUUIDv7(time.Now()) },
		publishing:    map[string]struct{}{},
		importing:     map[string]struct{}{},
		imported:      map[string]*contracts.ImportedShareConversation{},
		importedLoads: map[string]*importedConversationLoad{},
	}
}

// SetNotify 替换重绘回调。
func (c *ShareController) SetNotify(notify func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.notify = notify
	c.mu.Unlock()
}

// State 返回当前快照；指针字段为副本。
func (c *ShareController) State() ShareState {
	if c == nil {
		return ShareState{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state := ShareState{
		CapabilitiesErr: c.state.capabilitiesErr,
		PreflightBusy:   c.state.preflightBusy,
		PublishBusy:     c.state.publishBusy,
		ImportBusy:      c.state.importBusy,
		PreviewBusy:     c.state.previewBusy,
		PreviewErr:      c.state.previewErr,
	}
	if c.state.capabilities != nil {
		copied := *c.state.capabilities
		state.Capabilities = &copied
	}
	if c.state.preflight != nil {
		copied := *c.state.preflight
		state.Preflight = &copied
	}
	if c.state.publishProgress != nil {
		copied := *c.state.publishProgress
		state.PublishProgress = &copied
	}
	if c.state.record != nil {
		copied := *c.state.record
		state.Record = &copied
	}
	if c.state.failure != nil {
		copied := *c.state.failure
		state.Failure = &copied
	}
	if c.state.importProgress != nil {
		copied := *c.state.importProgress
		state.ImportProgress = &copied
	}
	if c.state.importResult != nil {
		copied := *c.state.importResult
		state.ImportResult = &copied
	}
	if c.state.importFailure != nil {
		copied := *c.state.importFailure
		state.ImportFailure = &copied
	}
	if c.state.preview != nil {
		copied := *c.state.preview
		state.Preview = &copied
	}
	return state
}

// Capabilities 读取并缓存服务端能力发现。
func (c *ShareController) Capabilities(ctx context.Context) (contracts.ShareCapabilities, error) {
	if c == nil || c.gateway == nil {
		return contracts.ShareCapabilities{}, fmt.Errorf("分享服务未接线")
	}
	c.mu.Lock()
	if c.state.capabilities != nil {
		cached := *c.state.capabilities
		c.mu.Unlock()
		return cached, nil
	}
	c.mu.Unlock()
	capabilities, err := c.gateway.GetCapabilities(ctx)
	c.mu.Lock()
	if err != nil {
		c.state.capabilitiesErr = err.Error()
	} else {
		c.state.capabilitiesErr = ""
		c.state.capabilities = &capabilities
	}
	c.mu.Unlock()
	c.fireNotify()
	if err != nil {
		return contracts.ShareCapabilities{}, err
	}
	return capabilities, nil
}

// InvalidateCapabilities 在服务端能力变化或 Host 重启后清空缓存。
func (c *ShareController) InvalidateCapabilities() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.state.capabilities = nil
	c.state.capabilitiesErr = ""
	c.mu.Unlock()
}

// Preflight 运行发布前检查；结果写入 State。
func (c *ShareController) Preflight(ctx context.Context, params contracts.PreflightParams) (contracts.SharePreflight, error) {
	if c == nil || c.gateway == nil {
		return contracts.SharePreflight{}, fmt.Errorf("分享服务未接线")
	}
	c.mu.Lock()
	c.state.preflightBusy = true
	c.state.preflight = nil
	c.mu.Unlock()
	c.fireNotify()
	preflight, err := c.gateway.Preflight(ctx, params)
	c.mu.Lock()
	c.state.preflightBusy = false
	if err != nil {
		failure := contracts.ParseShareFailure(err)
		c.state.failure = &failure
	} else {
		c.state.preflight = &preflight
	}
	c.mu.Unlock()
	c.fireNotify()
	if err != nil {
		return contracts.SharePreflight{}, err
	}
	return preflight, nil
}

// Publish 发布已确认的分享；同一 clientRequestId 在途不重复提交。
func (c *ShareController) Publish(ctx context.Context, params contracts.PublishParams) (contracts.ShareRecord, error) {
	if c == nil || c.gateway == nil {
		return contracts.ShareRecord{}, fmt.Errorf("分享服务未接线")
	}
	if err := params.Validate(); err != nil {
		return contracts.ShareRecord{}, err
	}
	requestID := strings.TrimSpace(params.ClientRequestID)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return contracts.ShareRecord{}, fmt.Errorf("分享控制器已关闭")
	}
	if _, busy := c.publishing[requestID]; busy {
		c.mu.Unlock()
		return contracts.ShareRecord{}, fmt.Errorf("同一分享请求正在发布")
	}
	c.publishing[requestID] = struct{}{}
	c.state.publishBusy = true
	c.state.record = nil
	c.state.failure = nil
	c.state.publishProgress = nil
	c.mu.Unlock()
	c.fireNotify()

	operationID := c.newID()
	stopProgress := c.watchPublishProgress(ctx, operationID)
	record, err := c.gateway.Publish(ctx, params, operationID)
	stopProgress()

	c.mu.Lock()
	delete(c.publishing, requestID)
	c.state.publishBusy = false
	if err != nil {
		failure := contracts.ParseShareFailure(err)
		c.state.failure = &failure
		c.state.publishProgress = nil
	} else {
		c.state.record = &record
	}
	c.mu.Unlock()
	c.fireNotify()
	if err != nil {
		return contracts.ShareRecord{}, err
	}
	return record, nil
}

// Import 导入分享；同一 shareCode 在途不重复提交。
func (c *ShareController) Import(ctx context.Context, params contracts.ImportParams) (contracts.ShareImportResult, error) {
	if c == nil || c.gateway == nil {
		return contracts.ShareImportResult{}, fmt.Errorf("分享服务未接线")
	}
	if err := params.Validate(); err != nil {
		return contracts.ShareImportResult{}, err
	}
	code := strings.TrimSpace(params.ShareCode)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return contracts.ShareImportResult{}, fmt.Errorf("分享控制器已关闭")
	}
	if _, busy := c.importing[code]; busy {
		c.mu.Unlock()
		return contracts.ShareImportResult{}, fmt.Errorf("同一分享正在导入")
	}
	c.importing[code] = struct{}{}
	c.state.importBusy = true
	c.state.importResult = nil
	c.state.importFailure = nil
	c.state.importProgress = nil
	c.mu.Unlock()
	c.fireNotify()

	operationID := c.newID()
	stopProgress := c.watchImportProgress(ctx, operationID)
	result, err := c.gateway.ImportShare(ctx, params, operationID)
	stopProgress()

	c.mu.Lock()
	delete(c.importing, code)
	c.state.importBusy = false
	if err != nil {
		failure := contracts.ParseShareFailure(err)
		c.state.importFailure = &failure
		c.state.importProgress = nil
	} else {
		c.state.importResult = &result
	}
	c.mu.Unlock()
	c.fireNotify()
	if err != nil {
		return contracts.ShareImportResult{}, err
	}
	return result, nil
}

// Preview 读取分享只读投影。
func (c *ShareController) Preview(ctx context.Context, shareCode string) (contracts.SharePreview, error) {
	if c == nil || c.gateway == nil {
		return contracts.SharePreview{}, fmt.Errorf("分享服务未接线")
	}
	c.mu.Lock()
	c.state.previewBusy = true
	c.state.previewErr = ""
	c.mu.Unlock()
	c.fireNotify()
	preview, err := c.gateway.GetPreview(ctx, shareCode)
	c.mu.Lock()
	c.state.previewBusy = false
	if err != nil {
		c.state.previewErr = err.Error()
	} else {
		c.state.preview = &preview
	}
	c.mu.Unlock()
	c.fireNotify()
	if err != nil {
		return contracts.SharePreview{}, err
	}
	return preview, nil
}

// ClearPreview 关闭只读回放。
func (c *ShareController) ClearPreview() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.state.preview = nil
	c.state.previewErr = ""
	c.mu.Unlock()
	c.fireNotify()
}

// ClearResult 清除上一次发布/导入结论。
func (c *ShareController) ClearResult() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.state.record = nil
	c.state.failure = nil
	c.state.importResult = nil
	c.state.importFailure = nil
	c.state.preflight = nil
	c.state.publishProgress = nil
	c.state.importProgress = nil
	c.mu.Unlock()
	c.fireNotify()
}

// Close 停止后续请求。
func (c *ShareController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
}

func (c *ShareController) fireNotify() {
	if c == nil {
		return
	}
	c.mu.Lock()
	notify := c.notify
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
}
