package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"zcode-native/internal/contracts"
)

// Playwright / 固定等待 / 元素高亮：内容引擎的扩展能力。

// Playwright 执行一条 playwright 动作，返回 value 或 PNG。
func (e *Engine) Playwright(ctx context.Context, tabID string, action json.RawMessage, timeoutMs int) (contracts.BrowserPlaywrightResult, error) {
	if err := contracts.ValidateRawObject(action, "浏览器 playwright 动作", contracts.BrowserMaxSnapshotBytes); err != nil {
		return contracts.BrowserPlaywrightResult{}, err
	}
	params := map[string]any{"tabId": tabID, "action": action}
	if timeoutMs > 0 {
		params["timeoutMs"] = timeoutMs
	}
	var result struct {
		Value json.RawMessage `json:"value"`
		Image *struct {
			Base64 string `json:"base64"`
		} `json:"image"`
	}
	if _, err := e.core.Call(ctx, "playwright", params, &result); err != nil {
		return contracts.BrowserPlaywrightResult{}, err
	}
	out := contracts.BrowserPlaywrightResult{Value: result.Value}
	if result.Image != nil && result.Image.Base64 != "" {
		png, err := base64.StdEncoding.DecodeString(result.Image.Base64)
		if err != nil || len(png) == 0 {
			return contracts.BrowserPlaywrightResult{}, fmt.Errorf("浏览器 playwright 截图无效")
		}
		if len(png) > contracts.BrowserMaxScreenshotBytes {
			return contracts.BrowserPlaywrightResult{}, fmt.Errorf("浏览器 playwright 截图超过上限")
		}
		out.ImagePNG = png
	}
	return out, nil
}

// WaitTimeout 执行固定等待；timeoutMs 由调用方限制。
func (e *Engine) WaitTimeout(ctx context.Context, tabID string, timeoutMs int) error {
	_, err := e.core.Call(ctx, "playwrightWaitForTimeout", map[string]any{"tabId": tabID, "timeoutMs": timeoutMs}, nil)
	return err
}

// Highlight 在页面内短暂高亮选择器命中的元素。
func (e *Engine) Highlight(ctx context.Context, tabID, selector string, durationMs int) error {
	params := map[string]any{"tabId": tabID, "selector": selector}
	if durationMs > 0 {
		params["durationMs"] = durationMs
	}
	_, err := e.core.Call(ctx, "highlight", params, nil)
	return err
}

// ClearCache 清理 HTTP 缓存与 service worker/cache storage，保留 Cookie。
func (e *Engine) ClearCache(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	_, err := e.core.Call(ctx, "clearCache", nil, &raw)
	return raw, err
}

// ClearAll 关闭页面并删除浏览器 profile。
func (e *Engine) ClearAll(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	_, err := e.core.Call(ctx, "clearAll", nil, &raw)
	return raw, err
}

// SetCertMode 重启内容进程并应用新的证书策略。
func (e *Engine) SetCertMode(ctx context.Context, mode string) (json.RawMessage, error) {
	var raw json.RawMessage
	_, err := e.core.Call(ctx, "setCertMode", map[string]any{"mode": mode}, &raw)
	return raw, err
}

// ImportChromeData 通过 Chromium 读取 Chrome Cookie 数据库副本。
func (e *Engine) ImportChromeData(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	_, err := e.core.Call(ctx, "importChromeData", nil, &raw)
	return raw, err
}

// RecordStart 启动一次录制。
func (e *Engine) RecordStart(ctx context.Context, tabID string, options json.RawMessage) (json.RawMessage, error) {
	params := map[string]any{"tabId": tabID}
	if len(options) > 0 {
		params["options"] = options
	}
	var raw json.RawMessage
	_, err := e.core.Call(ctx, "recordingStart", params, &raw)
	return raw, err
}

// RecordStatus 查询录制任务。
func (e *Engine) RecordStatus(ctx context.Context, recordingID string) (json.RawMessage, error) {
	var raw json.RawMessage
	_, err := e.core.Call(ctx, "recordingStatus", map[string]any{"recordingId": recordingID}, &raw)
	return raw, err
}

// RecordCancel 取消录制任务。
func (e *Engine) RecordCancel(ctx context.Context, recordingID string) (json.RawMessage, error) {
	var raw json.RawMessage
	_, err := e.core.Call(ctx, "recordingCancel", map[string]any{"recordingId": recordingID}, &raw)
	return raw, err
}
