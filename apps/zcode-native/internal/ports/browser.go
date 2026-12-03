// Package ports 定义原生应用依赖的端口接口。
//
// 只描述能力与生命周期，不包含实现；实现由 platform/transport 提供，
// 由 cmd 组装根接入。依赖方向：ports -> contracts。
package ports

import (
	"context"
	"encoding/json"
	"errors"

	"zcode-native/internal/contracts"
)

// ErrBrowserEngineUnavailable 表示浏览器内容引擎缺失或无法启动。
var ErrBrowserEngineUnavailable = errors.New("浏览器内容引擎未安装")

// BrowserCodeError 是内容引擎返回的结构化错误；由 platform 层的实现满足。
type BrowserCodeError interface {
	error
	BrowserCode() string
	BrowserSideEffect() string
}

// BrowserEngine 是每窗口浏览器内容进程的端口。
//
// tab 壳、ownership 与人类偏好归 app；这里只执行页面动作并上报事件。
type BrowserEngine interface {
	OpenTab(ctx context.Context, tabID, url string, viewport contracts.BrowserViewport) (contracts.BrowserPageState, error)
	CloseTab(ctx context.Context, tabID string) error
	AdoptPopup(ctx context.Context, popupID, tabID string) (contracts.BrowserPageState, error)
	ClosePopup(ctx context.Context, popupID string) error
	Navigate(ctx context.Context, tabID, url string) (contracts.BrowserPageState, error)
	History(ctx context.Context, tabID, action string) (contracts.BrowserPageState, error)
	State(ctx context.Context, tabID string) (contracts.BrowserPageState, error)
	SetViewport(ctx context.Context, tabID string, viewport contracts.BrowserViewport) (contracts.BrowserViewport, error)
	Input(ctx context.Context, tabID string, events []contracts.BrowserInputEvent) error
	StartFrames(ctx context.Context, tabID string) error
	StopFrames(ctx context.Context, tabID string) error
	Screenshot(ctx context.Context, tabID string, options json.RawMessage) ([]byte, error)
	Snapshot(ctx context.Context, tabID string, options json.RawMessage) (json.RawMessage, error)
	ElementInfo(ctx context.Context, tabID string, x, y float64) (json.RawMessage, error)
	Act(ctx context.Context, tabID string, action json.RawMessage, timeoutMs int) error
	Evaluate(ctx context.Context, tabID, expression string) (json.RawMessage, error)
	WaitFor(ctx context.Context, tabID string, options json.RawMessage) error
	GetDialog(ctx context.Context, tabID string) (json.RawMessage, error)
	HandleDialog(ctx context.Context, tabID string, accept bool, promptText string) error
	Downloads(ctx context.Context, tabID string) (json.RawMessage, error)
	Playwright(ctx context.Context, tabID string, action json.RawMessage, timeoutMs int) (contracts.BrowserPlaywrightResult, error)
	WaitTimeout(ctx context.Context, tabID string, timeoutMs int) error
	Highlight(ctx context.Context, tabID, selector string, durationMs int) error
	ClearCache(ctx context.Context) (json.RawMessage, error)
	ClearAll(ctx context.Context) (json.RawMessage, error)
	SetCertMode(ctx context.Context, mode string) (json.RawMessage, error)
	ImportChromeData(ctx context.Context) (json.RawMessage, error)
	RecordStart(ctx context.Context, tabID string, options json.RawMessage) (json.RawMessage, error)
	RecordStatus(ctx context.Context, recordingID string) (json.RawMessage, error)
	RecordCancel(ctx context.Context, recordingID string) (json.RawMessage, error)
	Capabilities(ctx context.Context) (json.RawMessage, error)
	SetEventHandler(handler func(contracts.BrowserEvent))
	Generation() uint64
	Close()
}
