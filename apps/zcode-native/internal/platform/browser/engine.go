// Package browser 实现 ND28 浏览器内容进程：每窗口一个持久 Chromium，tab 由引擎页面租约承载。
package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/platform/contentengine"
	"zcode-native/internal/ports"
)

// Config 是浏览器引擎的装配参数。
type Config struct {
	ProfileDir  string
	DownloadDir string
	CertMode    string
}

// Engine 包装通用内容进程传输并暴露端口方法。
type Engine struct {
	core *contentengine.Engine
}

// NewEngine 构造浏览器引擎；进程按首次调用懒启动。
func NewEngine(cfg Config) *Engine {
	certMode := cfg.CertMode
	if certMode == "" {
		certMode = "system"
	}
	return &Engine{core: contentengine.New(contentengine.Config{
		HelperEnv:   "ZCODE_BROWSER_HELPER",
		HelperParts: []string{"scripts", "native", "browser", "main.mjs"},
		NodeEnv:     "ZCODE_BROWSER_NODE_PATH",
		Unavailable: ports.ErrBrowserEngineUnavailable,
		MaxBytes:    160 << 20,
		Env: []string{
			"ZCODE_BROWSER_PROFILE_DIR=" + cfg.ProfileDir,
			"ZCODE_BROWSER_DOWNLOAD_DIR=" + cfg.DownloadDir,
			"ZCODE_BROWSER_CERT_MODE=" + certMode,
		},
	})}
}

// SetEventHandler 转发 decoded 事件；handler 在读取协程内执行。
func (e *Engine) SetEventHandler(handler func(contracts.BrowserEvent)) {
	e.core.SetEventHandler(func(raw json.RawMessage) {
		event, ok := decodeEvent(raw)
		if ok && handler != nil {
			handler(event)
		}
	})
}

func decodeEvent(raw json.RawMessage) (contracts.BrowserEvent, bool) {
	var message struct {
		Event    string                      `json:"event"`
		TabID    string                      `json:"tabId"`
		Seq      uint64                      `json:"seq"`
		Width    int                         `json:"width"`
		Height   int                         `json:"height"`
		DPR      float64                     `json:"dpr"`
		Format   string                      `json:"format"`
		Data     string                      `json:"data"`
		State    *contracts.BrowserPageState `json:"state"`
		Dialog   *contracts.BrowserDialog    `json:"dialog"`
		Download *contracts.BrowserDownload  `json:"download"`
		URL      string                      `json:"url"`
		PopupID  string                      `json:"popupId"`
		Error    string                      `json:"error"`
	}
	if json.Unmarshal(raw, &message) != nil {
		return contracts.BrowserEvent{}, false
	}
	event := contracts.BrowserEvent{Kind: contracts.BrowserEventKind(message.Event), TabID: message.TabID}
	switch event.Kind {
	case contracts.BrowserEventFrame:
		if message.Width <= 0 || message.Height <= 0 || message.Width > 8192 || message.Height > 8192 {
			return contracts.BrowserEvent{}, false
		}
		if len(message.Data) > contracts.BrowserMaxFrameBytes {
			return contracts.BrowserEvent{}, false
		}
		jpeg, err := base64.StdEncoding.DecodeString(message.Data)
		if err != nil || len(jpeg) == 0 {
			return contracts.BrowserEvent{}, false
		}
		event.Frame = &contracts.BrowserFrame{
			TabID: message.TabID, Seq: message.Seq, Width: message.Width,
			Height: message.Height, DPR: message.DPR, JPEG: jpeg,
		}
	case contracts.BrowserEventState:
		event.State = message.State
	case contracts.BrowserEventFavicon:
		event.URL = message.URL
	case contracts.BrowserEventDialog:
		event.Dialog = message.Dialog
	case contracts.BrowserEventDownload:
		event.Download = message.Download
	case contracts.BrowserEventPopup:
		event.PopupID = message.PopupID
		event.URL = message.URL
	case contracts.BrowserEventCrashed, contracts.BrowserEventClosed, contracts.BrowserEventDialogClosed:
	default:
		return contracts.BrowserEvent{}, false
	}
	return event, true
}

// Generation 返回内容进程代际。
func (e *Engine) Generation() uint64 { return e.core.Generation() }

// Close 关闭内容进程；幂等。
func (e *Engine) Close() { e.core.Close() }

func (e *Engine) OpenTab(ctx context.Context, tabID, url string, viewport contracts.BrowserViewport) (contracts.BrowserPageState, error) {
	return e.openTab(ctx, tabID, url, viewport)
}

func (e *Engine) openTab(ctx context.Context, tabID, url string, viewport contracts.BrowserViewport) (contracts.BrowserPageState, error) {
	viewport = viewport.Clamp()
	var state contracts.BrowserPageState
	_, err := e.core.Call(ctx, "openTab", map[string]any{
		"tabId": tabID, "url": url, "viewport": viewport,
	}, &state)
	if err != nil {
		if ctx.Err() != nil {
			// 取消后引擎可能已经建页；后台幂等关闭，避免遗留 tab。
			go func() {
				closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = e.CloseTab(closeCtx, tabID)
			}()
		}
		return contracts.BrowserPageState{}, err
	}
	return state, nil
}

func (e *Engine) CloseTab(ctx context.Context, tabID string) error {
	_, err := e.core.Call(ctx, "closeTab", map[string]any{"tabId": tabID}, nil)
	return err
}

func (e *Engine) AdoptPopup(ctx context.Context, popupID, tabID string) (contracts.BrowserPageState, error) {
	var state contracts.BrowserPageState
	_, err := e.core.Call(ctx, "adoptPopup", map[string]any{"popupId": popupID, "tabId": tabID}, &state)
	return state, err
}

func (e *Engine) ClosePopup(ctx context.Context, popupID string) error {
	_, err := e.core.Call(ctx, "closePopup", map[string]any{"popupId": popupID}, nil)
	return err
}

func (e *Engine) Navigate(ctx context.Context, tabID, url string) (contracts.BrowserPageState, error) {
	var state contracts.BrowserPageState
	_, err := e.core.Call(ctx, "navigate", map[string]any{"tabId": tabID, "url": url}, &state)
	return state, err
}

func (e *Engine) History(ctx context.Context, tabID, action string) (contracts.BrowserPageState, error) {
	var state contracts.BrowserPageState
	_, err := e.core.Call(ctx, "history", map[string]any{"tabId": tabID, "action": action}, &state)
	return state, err
}

func (e *Engine) State(ctx context.Context, tabID string) (contracts.BrowserPageState, error) {
	var state contracts.BrowserPageState
	_, err := e.core.Call(ctx, "state", map[string]any{"tabId": tabID}, &state)
	return state, err
}

func (e *Engine) SetViewport(ctx context.Context, tabID string, viewport contracts.BrowserViewport) (contracts.BrowserViewport, error) {
	viewport = viewport.Clamp()
	var applied contracts.BrowserViewport
	_, err := e.core.Call(ctx, "setViewport", map[string]any{"tabId": tabID, "viewport": viewport}, &applied)
	return applied, err
}

func (e *Engine) Input(ctx context.Context, tabID string, events []contracts.BrowserInputEvent) error {
	if err := contracts.ValidateBrowserInputs(events); err != nil {
		return err
	}
	_, err := e.core.Call(ctx, "input", map[string]any{"tabId": tabID, "events": events}, nil)
	return err
}

func (e *Engine) StartFrames(ctx context.Context, tabID string) error {
	_, err := e.core.Call(ctx, "startFrames", map[string]any{"tabId": tabID}, nil)
	return err
}

func (e *Engine) StopFrames(ctx context.Context, tabID string) error {
	_, err := e.core.Call(ctx, "stopFrames", map[string]any{"tabId": tabID}, nil)
	return err
}

func (e *Engine) Screenshot(ctx context.Context, tabID string, options json.RawMessage) ([]byte, error) {
	params := map[string]any{"tabId": tabID}
	if len(options) > 0 {
		params["options"] = options
	}
	var result struct {
		PNG string `json:"png"`
	}
	if _, err := e.core.Call(ctx, "screenshot", params, &result); err != nil {
		return nil, err
	}
	png, err := base64.StdEncoding.DecodeString(result.PNG)
	if err != nil || len(png) == 0 {
		return nil, fmt.Errorf("浏览器截图结果无效")
	}
	if len(png) > contracts.BrowserMaxScreenshotBytes {
		return nil, fmt.Errorf("浏览器截图超过上限")
	}
	return png, nil
}

func (e *Engine) Snapshot(ctx context.Context, tabID string, options json.RawMessage) (json.RawMessage, error) {
	params := map[string]any{"tabId": tabID}
	if len(options) > 0 {
		params["options"] = options
	}
	var raw json.RawMessage
	if _, err := e.core.Call(ctx, "snapshot", params, &raw); err != nil {
		return nil, err
	}
	if err := contracts.ValidateRawObject(raw, "浏览器快照", contracts.BrowserMaxSnapshotBytes); err != nil {
		return nil, err
	}
	return raw, nil
}

func (e *Engine) ElementInfo(ctx context.Context, tabID string, x, y float64) (json.RawMessage, error) {
	var raw json.RawMessage
	if _, err := e.core.Call(ctx, "elementInfo", map[string]any{"tabId": tabID, "x": x, "y": y}, &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if err := contracts.ValidateRawObject(raw, "浏览器元素", contracts.BrowserMaxSnapshotBytes); err != nil {
		return nil, err
	}
	return raw, nil
}

func (e *Engine) Act(ctx context.Context, tabID string, action json.RawMessage, timeoutMs int) error {
	if err := contracts.ValidateRawObject(action, "浏览器动作", contracts.BrowserMaxSnapshotBytes); err != nil {
		return err
	}
	params := map[string]any{"tabId": tabID, "action": action}
	if timeoutMs > 0 {
		params["timeoutMs"] = timeoutMs
	}
	_, err := e.core.Call(ctx, "action", params, nil)
	return err
}

func (e *Engine) Evaluate(ctx context.Context, tabID, expression string) (json.RawMessage, error) {
	var result struct {
		Value json.RawMessage `json:"value"`
	}
	if _, err := e.core.Call(ctx, "evaluate", map[string]any{"tabId": tabID, "expression": expression}, &result); err != nil {
		return nil, err
	}
	if len(result.Value) == 0 {
		return json.RawMessage("null"), nil
	}
	return result.Value, nil
}

func (e *Engine) WaitFor(ctx context.Context, tabID string, options json.RawMessage) error {
	if err := contracts.ValidateRawObject(options, "浏览器等待条件", contracts.BrowserMaxSnapshotBytes); err != nil {
		return err
	}
	_, err := e.core.Call(ctx, "waitFor", map[string]any{"tabId": tabID, "options": options}, nil)
	return err
}

func (e *Engine) GetDialog(ctx context.Context, tabID string) (json.RawMessage, error) {
	var result struct {
		Dialog json.RawMessage `json:"dialog"`
	}
	if _, err := e.core.Call(ctx, "getDialog", map[string]any{"tabId": tabID}, &result); err != nil {
		return nil, err
	}
	if len(result.Dialog) == 0 {
		return json.RawMessage("null"), nil
	}
	return result.Dialog, nil
}

func (e *Engine) HandleDialog(ctx context.Context, tabID string, accept bool, promptText string) error {
	params := map[string]any{"tabId": tabID, "accept": accept}
	if promptText != "" {
		params["promptText"] = promptText
	}
	_, err := e.core.Call(ctx, "handleDialog", params, nil)
	return err
}

func (e *Engine) Downloads(ctx context.Context, tabID string) (json.RawMessage, error) {
	var result struct {
		Downloads json.RawMessage `json:"downloads"`
	}
	if _, err := e.core.Call(ctx, "downloads", map[string]any{"tabId": tabID}, &result); err != nil {
		return nil, err
	}
	if len(result.Downloads) == 0 {
		return json.RawMessage("[]"), nil
	}
	return result.Downloads, nil
}

func (e *Engine) Capabilities(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	if _, err := e.core.Call(ctx, "capabilities", nil, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// ErrorCode 把平台错误映射为共享错误码。
func ErrorCode(err error) contracts.BrowserErrorCode {
	if err == nil {
		return ""
	}
	var remote *contentengine.RemoteError
	if errors.As(err, &remote) && remote.Code != "" {
		return contracts.BrowserErrorCode(remote.Code)
	}
	if errors.Is(err, ports.ErrBrowserEngineUnavailable) {
		return contracts.BrowserErrorBackendUnavailable
	}
	if errors.Is(err, context.Canceled) {
		return contracts.BrowserErrorCancelled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return contracts.BrowserErrorTimeout
	}
	return contracts.BrowserErrorExecution
}

// ErrorSideEffect 返回引擎报告的副作用标记。
func ErrorSideEffect(err error) string {
	var remote *contentengine.RemoteError
	if errors.As(err, &remote) {
		return remote.SideEffect
	}
	return ""
}

var _ ports.BrowserEngine = (*Engine)(nil)
