package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zcode-native/internal/contracts"
)

// 页面命令：把共享 schema 字段映射为内容引擎动作；结果按共享合同填写。

func (c *BrowserController) dispatchPage(ctx context.Context, request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	if command.Method == "capabilities" {
		raw, err := c.engine.Capabilities(ctx)
		if err != nil {
			return browserErrorResult(err, started)
		}
		result := c.okResult(request, "", nil, started)
		result.Value = raw
		return result
	}
	tabID, failure := c.resolveAgentTabLocked(request, command)
	if failure != nil {
		return *failure
	}
	return c.dispatchPageWithTab(ctx, request, command, tabID, started)
}

func (c *BrowserController) dispatchPageWithTab(ctx context.Context, request browserExecuteRequest, command contracts.BrowserCommand, tabID string, started time.Time) contracts.BrowserCommandResult {
	if err := c.ensurePage(ctx, tabID); err != nil {
		return browserErrorResult(err, started)
	}
	switch command.Method {
	case "navigate":
		target, err := command.String("url")
		if err != nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		}
		if err := validateBrowserURL(target); err != nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorNavigationBlocked, err.Error(), started)
		}
		return c.agentPageState(ctx, request, tabID, started, func(ctx context.Context) (contracts.BrowserPageState, error) {
			return c.engine.Navigate(ctx, tabID, target)
		})
	case "back", "forward", "reload":
		return c.agentPageState(ctx, request, tabID, started, func(ctx context.Context) (contracts.BrowserPageState, error) {
			return c.engine.History(ctx, tabID, command.Method)
		})
	case "getState":
		return c.agentPageState(ctx, request, tabID, started, func(ctx context.Context) (contracts.BrowserPageState, error) {
			return c.engine.State(ctx, tabID)
		})
	case "snapshot":
		options, err := browserSnapshotOptions(command)
		if err != nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		}
		raw, err := c.engine.Snapshot(ctx, tabID, options)
		if err != nil {
			return browserErrorResult(err, started)
		}
		result := c.okResult(request, tabID, nil, started)
		result.Snapshot = raw
		return result
	case "screenshot":
		options, err := browserScreenshotOptions(command)
		if err != nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		}
		png, err := c.engine.Screenshot(ctx, tabID, options)
		if err != nil {
			return browserErrorResult(err, started)
		}
		result := c.okResult(request, tabID, nil, started)
		result.Image = &contracts.BrowserImage{Base64: base64.StdEncoding.EncodeToString(png), MIMEType: "image/png"}
		return result
	case "elementInfo":
		x, err := command.Number("x")
		if err != nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		}
		y, err := command.Number("y")
		if err != nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		}
		raw, err := c.engine.ElementInfo(ctx, tabID, x, y)
		if err != nil {
			return browserErrorResult(err, started)
		}
		result := c.okResult(request, tabID, nil, started)
		if raw != nil {
			result.Element = raw
		}
		return result
	case "evaluate":
		expression, err := command.String("expression")
		if err != nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		}
		raw, err := c.engine.Evaluate(ctx, tabID, expression)
		if err != nil {
			return browserErrorResult(err, started)
		}
		result := c.okResult(request, tabID, nil, started)
		result.Value = raw
		return result
	case "waitFor":
		options, err := browserWaitOptions(command)
		if err != nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		}
		if err := c.engine.WaitFor(ctx, tabID, options); err != nil {
			return browserErrorResult(err, started)
		}
		return c.okResult(request, tabID, nil, started)
	case "getDialog":
		raw, err := c.engine.GetDialog(ctx, tabID)
		if err != nil {
			return browserErrorResult(err, started)
		}
		result := c.okResult(request, tabID, nil, started)
		result.Dialog = raw
		return result
	case "handleDialog":
		accept, err := command.Bool("accept", false)
		if err != nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		}
		prompt, _ := command.OptionalString("promptText")
		if err := c.engine.HandleDialog(ctx, tabID, accept, prompt); err != nil {
			return browserErrorResult(err, started)
		}
		return c.okResult(request, tabID, nil, started)
	case "click", "fill", "type", "press", "cuaKeypress", "scroll", "cuaScroll",
		"domCuaScroll", "hover", "select", "check", "drag", "cuaDrag":
		action, err := c.browserAction(tabID, command)
		if err != nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		}
		if err := c.engine.Act(ctx, tabID, action, 15_000); err != nil {
			return browserErrorResult(err, started)
		}
		return c.okResult(request, tabID, nil, started)
	case "playwright":
		action := command.Raw("action")
		if action == nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, "playwright 缺少 action", started)
		}
		playwright, err := c.engine.Playwright(ctx, tabID, action, 0)
		if err != nil {
			return browserErrorResult(err, started)
		}
		result := c.okResult(request, tabID, nil, started)
		if len(playwright.Value) > 0 {
			result.Value = playwright.Value
		}
		if len(playwright.ImagePNG) > 0 {
			result.Image = &contracts.BrowserImage{Base64: base64.StdEncoding.EncodeToString(playwright.ImagePNG), MIMEType: "image/png"}
		}
		return result
	case "playwrightWaitForTimeout":
		timeout, err := command.Int("timeoutMs", 0)
		if err != nil || timeout < 0 || timeout > 30_000 {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, "playwrightWaitForTimeout.timeoutMs 无效", started)
		}
		if err := c.engine.WaitTimeout(ctx, tabID, timeout); err != nil {
			return browserErrorResult(err, started)
		}
		return c.okResult(request, tabID, nil, started)
	case "recordingStart":
		options := command.Raw("options")
		raw, err := c.engine.RecordStart(ctx, tabID, options)
		if err != nil {
			return browserErrorResult(err, started)
		}
		result := c.okResult(request, tabID, nil, started)
		result.Recording = raw
		return result
	case "recordingStatus":
		recordingID, err := command.String("recordingId")
		if err != nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		}
		raw, err := c.engine.RecordStatus(ctx, recordingID)
		if err != nil {
			return browserErrorResult(err, started)
		}
		outputPath, _ := command.OptionalString("outputPath")
		raw = materializeRecording(raw, request.WorkspacePath, outputPath)
		result := c.okResult(request, tabID, nil, started)
		result.Recording = raw
		return result
	case "recordingCancel":
		recordingID, err := command.String("recordingId")
		if err != nil {
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		}
		raw, err := c.engine.RecordCancel(ctx, recordingID)
		if err != nil {
			return browserErrorResult(err, started)
		}
		result := c.okResult(request, tabID, nil, started)
		result.Recording = raw
		return result
	default:
		return contracts.ErrorBrowserResult(contracts.BrowserErrorCapabilityUnsupported, "不支持的浏览器命令 "+command.Method, started)
	}
}

func (c *BrowserController) agentPageState(ctx context.Context, request browserExecuteRequest, tabID string, started time.Time, call func(context.Context) (contracts.BrowserPageState, error)) contracts.BrowserCommandResult {
	c.mu.Lock()
	if tab := c.tabs[tabID]; tab != nil {
		tab.loading = true
	}
	c.mu.Unlock()
	state, err := call(ctx)
	c.mu.Lock()
	if tab := c.tabs[tabID]; tab != nil {
		tab.loading = false
		if err == nil {
			tab.lastError = ""
			tab.state = state
			tab.shell.URL = state.URL
			tab.shell.Title = state.Title
			if state.ViewportWidth > 0 && state.ViewportHeight > 0 {
				tab.shell.Viewport.Width = state.ViewportWidth
				tab.shell.Viewport.Height = state.ViewportHeight
			}
		} else {
			tab.lastError = err.Error()
		}
	}
	c.mu.Unlock()
	c.invalidate()
	if err != nil {
		return browserErrorResult(err, started)
	}
	result := c.okResult(request, tabID, nil, started)
	stateCopy := state
	result.State = &stateCopy
	return result
}

func validateBrowserURL(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("浏览器地址为空")
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("浏览器地址无效")
	}
	switch parsed.Scheme {
	case "http", "https":
		if parsed.Host == "" {
			return fmt.Errorf("浏览器地址缺少主机")
		}
		return nil
	case "about":
		if parsed.Opaque != "blank" && parsed.Path != "blank" {
			return fmt.Errorf("不允许的浏览器地址")
		}
		return nil
	default:
		return fmt.Errorf("不允许导航到 %s 协议", parsed.Scheme)
	}
}

func browserSnapshotOptions(command contracts.BrowserCommand) (json.RawMessage, error) {
	options := map[string]any{}
	if command.Has("maxElements") {
		value, err := command.Int("maxElements", 0)
		if err != nil || value <= 0 || value > 1000 {
			return nil, fmt.Errorf("snapshot.maxElements 无效")
		}
		options["maxElements"] = value
	}
	if command.Has("includeHidden") {
		value, err := command.Bool("includeHidden", false)
		if err != nil {
			return nil, err
		}
		options["includeHidden"] = value
	}
	return json.Marshal(options)
}

func browserScreenshotOptions(command contracts.BrowserCommand) (json.RawMessage, error) {
	options := map[string]any{}
	if command.Has("ref") {
		ref, _ := command.OptionalString("ref")
		options["ref"] = ref
	}
	if command.Has("fullPage") {
		value, err := command.Bool("fullPage", false)
		if err != nil {
			return nil, err
		}
		if value && command.Has("clip") {
			return nil, fmt.Errorf("fullPage 与 clip 不能同时使用")
		}
		options["fullPage"] = value
	}
	if command.Has("clip") {
		options["clip"] = command.Raw("clip")
	}
	return json.Marshal(options)
}

func browserWaitOptions(command contracts.BrowserCommand) (json.RawMessage, error) {
	options := map[string]any{}
	count := 0
	for _, key := range []string{"selector", "text", "textGone"} {
		if command.Has(key) {
			value, err := command.OptionalString(key)
			if err != nil {
				return nil, err
			}
			options[key] = value
			count++
		}
	}
	if count != 1 {
		return nil, fmt.Errorf("waitFor 需要 selector、text 或 textGone 之一")
	}
	if command.Has("timeoutMs") {
		value, err := command.Int("timeoutMs", 15_000)
		if err != nil || value < 0 || value > 30_000 {
			return nil, fmt.Errorf("waitFor.timeoutMs 无效")
		}
		options["timeoutMs"] = value
	}
	return json.Marshal(options)
}

func materializeRecording(raw json.RawMessage, workspacePath, outputPath string) json.RawMessage {
	if len(raw) == 0 || strings.TrimSpace(outputPath) == "" || strings.TrimSpace(workspacePath) == "" {
		return raw
	}
	var job struct {
		Status   string `json:"status"`
		Artifact *struct {
			Path string `json:"path"`
		} `json:"artifact"`
	}
	if json.Unmarshal(raw, &job) != nil || job.Status != "completed" || job.Artifact == nil || job.Artifact.Path == "" {
		return raw
	}
	clean := filepath.Clean(outputPath)
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") || !strings.HasSuffix(strings.ToLower(clean), ".webm") {
		return raw
	}
	target := filepath.Join(workspacePath, clean)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return raw
	}
	source, err := os.Open(job.Artifact.Path)
	if err != nil {
		return raw
	}
	defer source.Close()
	destination, err := os.Create(target)
	if err != nil {
		return raw
	}
	if _, err := io.Copy(destination, source); err != nil {
		destination.Close()
		_ = os.Remove(target)
		return raw
	}
	_ = destination.Close()
	job.Artifact.Path = target
	if updated, err := json.Marshal(job); err == nil {
		return updated
	}
	return raw
}
