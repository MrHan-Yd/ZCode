package contracts

import (
	"encoding/json"
	"fmt"
	"time"
)

// Agent 命令结果外壳；字段与 browserCommandResultSchema 严格同源。
// 复杂载荷（snapshot/element/value）以原始 JSON 透传，避免 Go 再写一套 schema。

// BrowserErrorCode 是共享错误码。
type BrowserErrorCode string

const (
	BrowserErrorBackendUnavailable    BrowserErrorCode = "backend_unavailable"
	BrowserErrorCapabilityUnsupported BrowserErrorCode = "capability_unsupported"
	BrowserErrorDuplicateRequestID    BrowserErrorCode = "duplicate_request_id"
	BrowserErrorRefNotFound           BrowserErrorCode = "ref_not_found"
	BrowserErrorNavigationBlocked     BrowserErrorCode = "navigation_blocked"
	BrowserErrorTimeout               BrowserErrorCode = "timeout"
	BrowserErrorRendererUnreachable   BrowserErrorCode = "renderer_unreachable"
	BrowserErrorCancelled             BrowserErrorCode = "cancelled"
	BrowserErrorExecution             BrowserErrorCode = "execution_error"
)

// BrowserCommandError 对应共享 error 对象。
type BrowserCommandError struct {
	Code       BrowserErrorCode `json:"code"`
	Message    string           `json:"message"`
	SideEffect string           `json:"sideEffect,omitempty"`
}

// BrowserImage 对应 screenshot 结果。
type BrowserImage struct {
	Base64   string `json:"base64"`
	MIMEType string `json:"mimeType"`
}

// BrowserResponseMeta 对应 browserResponseMetaSchema。
type BrowserResponseMeta struct {
	BrowserUse        bool     `json:"browserUse"`
	BackendType       string   `json:"backendType"`
	BrowserID         string   `json:"browserId"`
	BrowserGeneration uint64   `json:"browserGeneration"`
	OpenTabIDs        []string `json:"openTabIds"`
	TabID             string   `json:"tabId,omitempty"`
	CurrentURL        string   `json:"currentUrl,omitempty"`
	Lifecycle         string   `json:"lifecycle,omitempty"`
}

// BrowserCommandResult 是 Host 回传的最终结果。
type BrowserCommandResult struct {
	OK        bool                  `json:"ok"`
	State     *BrowserPageState     `json:"state,omitempty"`
	Snapshot  json.RawMessage       `json:"snapshot,omitempty"`
	Image     *BrowserImage         `json:"image,omitempty"`
	Tabs      *[]BrowserTabSummary  `json:"tabs,omitempty"`
	UserTabs  *[]BrowserUserTabInfo `json:"userTabs,omitempty"`
	Tab       *BrowserTabSummary    `json:"tab,omitempty"`
	Value     json.RawMessage       `json:"value,omitempty"`
	Element   json.RawMessage       `json:"element,omitempty"`
	Dialog    json.RawMessage       `json:"dialog,omitempty"`
	Recording json.RawMessage       `json:"recording,omitempty"`
	Error     *BrowserCommandError  `json:"error,omitempty"`
	Meta      *BrowserResponseMeta  `json:"meta,omitempty"`
	ElapsedMs float64               `json:"elapsedMs"`
}

// NewBrowserMeta 构造必填 meta；OpenTabIDs 始终非 nil，空列表序列化为 []。
func NewBrowserMeta(browserID string, generation uint64, openTabIDs []string) *BrowserResponseMeta {
	if openTabIDs == nil {
		openTabIDs = []string{}
	}
	return &BrowserResponseMeta{
		BrowserUse:        true,
		BackendType:       "cdp",
		BrowserID:         browserID,
		BrowserGeneration: generation,
		OpenTabIDs:        openTabIDs,
	}
}

// BrowserElapsed 返回毫秒耗时；负数按 0 处理。
func BrowserElapsed(started time.Time) float64 {
	elapsed := time.Since(started).Seconds() * 1000
	if elapsed < 0 {
		return 0
	}
	return elapsed
}

// ErrorBrowserResult 构造失败结果。
func ErrorBrowserResult(code BrowserErrorCode, message string, started time.Time) BrowserCommandResult {
	return BrowserCommandResult{
		OK:        false,
		Error:     &BrowserCommandError{Code: code, Message: message},
		ElapsedMs: BrowserElapsed(started),
	}
}

// ErrorBrowserResultWithSideEffect 构造带副作用标记的失败结果。
func ErrorBrowserResultWithSideEffect(code BrowserErrorCode, message, sideEffect string, started time.Time) BrowserCommandResult {
	return BrowserCommandResult{
		OK:        false,
		Error:     &BrowserCommandError{Code: code, Message: message, SideEffect: sideEffect},
		ElapsedMs: BrowserElapsed(started),
	}
}

// ValidateRawObject 校验透传载荷是非空 JSON 对象且不超过上限。
func ValidateRawObject(raw json.RawMessage, name string, maxBytes int) error {
	if len(raw) == 0 {
		return fmt.Errorf("%s 为空", name)
	}
	if maxBytes > 0 && len(raw) > maxBytes {
		return fmt.Errorf("%s 超过上限", name)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return fmt.Errorf("%s 不是对象", name)
	}
	return nil
}

// BrowserPlaywrightResult 是 playwright 动作的页面载荷；二选一。
type BrowserPlaywrightResult struct {
	Value    json.RawMessage
	ImagePNG []byte
}
