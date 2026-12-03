package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"zcode-native/internal/contracts"
)

// Agent 浏览器命令入口：校验 scope/ownership，转内容引擎，按共享结果合同回传。
// 页面动作的原始字段不在这里重写；只解释路由、生命周期与结果外壳。

type browserExecuteRequest struct {
	RequestID         string          `json:"requestId"`
	SessionID         string          `json:"sessionId"`
	TurnID            string          `json:"turnId"`
	WorkspaceKey      string          `json:"workspaceKey"`
	WorkspacePath     string          `json:"workspacePath"`
	WorkspaceIdentity string          `json:"workspaceIdentity"`
	RemoteSessionID   string          `json:"remoteSessionId"`
	ClientMode        string          `json:"clientMode"`
	Command           json.RawMessage `json:"command"`
}

func (r browserExecuteRequest) scope() BrowserTabScope {
	return BrowserTabScope{
		WorkspaceKey: r.WorkspaceKey, WorkspacePath: r.WorkspacePath,
		WorkspaceIdentity: r.WorkspaceIdentity, SessionID: r.SessionID,
		RemoteSessionID: r.RemoteSessionID, ClientMode: r.ClientMode,
	}
}

// ListBrowserBackends 实现内容桥的 discovery。
func (c *BrowserController) ListBrowserBackends(context.Context) (json.RawMessage, error) {
	if c == nil || !c.Available() {
		return nil, fmt.Errorf("浏览器内容引擎未安装")
	}
	capabilities := []map[string]string{
		{"id": "snapshot", "description": "读取可交互元素与语义 DOM"},
		{"id": "click", "description": "按 ref 或坐标点击"},
		{"id": "fill", "description": "填写输入框"},
		{"id": "press", "description": "按键与组合键"},
		{"id": "screenshot", "description": "视口或元素截图"},
		{"id": "tabs", "description": "标签枚举、接管与交付"},
	}
	return json.Marshal(map[string]any{
		"browsers": []map[string]any{{
			"id":         c.browserID,
			"generation": c.Generation(),
			"type":       "cdp",
			"name":       "ZCode Native Browser",
			"capabilities": map[string]any{
				"tab": capabilities,
			},
		}},
	})
}

// ExecuteBrowserCommand 实现内容桥的 execute。
func (c *BrowserController) ExecuteBrowserCommand(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	var request browserExecuteRequest
	if err := json.Unmarshal(raw, &request); err != nil || strings.TrimSpace(request.RequestID) == "" {
		return nil, fmt.Errorf("浏览器执行请求无效")
	}
	started := time.Now()
	command, err := contracts.DecodeBrowserCommand(request.Command)
	if err != nil {
		result := contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		return json.Marshal(result)
	}
	result := c.dispatchAgentCommand(ctx, request, command, started)
	return json.Marshal(result)
}

func (c *BrowserController) dispatchAgentCommand(ctx context.Context, request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	if c == nil || !c.Available() {
		return contracts.ErrorBrowserResult(contracts.BrowserErrorBackendUnavailable, "浏览器内容引擎不可用", started)
	}
	switch command.Method {
	case "cancelRequest":
		return c.cancelAgentRequest(request, command, started)
	case "turnEnded":
		c.endTurn(request)
		return c.okResult(request, "", nil, started)
	case "closeSession":
		c.closeAgentSession(request)
		return c.okResult(request, "", nil, started)
	}
	c.mu.Lock()
	if _, exists := c.running[request.RequestID]; exists {
		c.mu.Unlock()
		return contracts.ErrorBrowserResult(contracts.BrowserErrorDuplicateRequestID, "浏览器 requestId 已在运行", started)
	}
	runCtx, cancel := context.WithTimeout(ctx, contracts.BrowserCommandTimeout)
	scope := request.scope()
	c.running[request.RequestID] = browserRunningRequest{scope: scope, turnID: request.TurnID, cancel: cancel}
	c.mu.Unlock()
	defer func() {
		cancel()
		c.mu.Lock()
		if entry, ok := c.running[request.RequestID]; ok && entry.cancel != nil {
			// only remove our own entry; a replacement is never created for the same id.
			delete(c.running, request.RequestID)
		}
		c.mu.Unlock()
	}()

	if command.NeedsTab() || isTabCommand(command.Method) {
		return c.dispatchTabOrPage(runCtx, request, command, started)
	}
	return c.dispatchPage(runCtx, request, command, started)
}

func isTabCommand(method string) bool {
	switch method {
	case "newTab", "list", "listUserTabs", "claimTab", "activateTab", "close",
		"finalizeTabs", "markDeliverable", "markHandoff", "nameSession", "finalize",
		"browserVisibilityGet", "browserVisibilitySet", "browserViewportSet", "browserViewportReset":
		return true
	default:
		return false
	}
}

func (c *BrowserController) cancelAgentRequest(request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	target, err := command.String("requestId")
	if err != nil {
		return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
	}
	c.mu.Lock()
	entry, ok := c.running[target]
	if ok && entry.scope.Key() == request.scope().Key() && entry.scope.SessionID == request.SessionID {
		entry.cancel()
	}
	c.mu.Unlock()
	value, _ := json.Marshal(map[string]bool{"cancelled": ok})
	return contracts.BrowserCommandResult{OK: true, Value: value, ElapsedMs: contracts.BrowserElapsed(started)}
}

func (c *BrowserController) endTurn(request browserExecuteRequest) {
	scope := request.scope()
	c.mu.Lock()
	for id, entry := range c.running {
		if entry.scope.Key() != scope.Key() || entry.scope.SessionID != scope.SessionID {
			continue
		}
		if request.TurnID != "" && entry.turnID != "" && entry.turnID != request.TurnID {
			continue
		}
		entry.cancel()
		_ = id
	}
	for _, tab := range c.tabs {
		if tab.shell.WorkspaceKey != scope.Key() || tab.shell.SessionID != request.SessionID {
			continue
		}
		if tab.shell.Lifecycle == contracts.BrowserLifecycleHandoff {
			continue
		}
		if tab.shell.Lifecycle == contracts.BrowserLifecycleDeliverable || tab.shell.Origin == contracts.BrowserOriginUser {
			c.releaseToUserLocked(tab)
		}
	}
	c.mu.Unlock()
	c.invalidate()
}

func (c *BrowserController) closeAgentSession(request browserExecuteRequest) {
	scope := request.scope()
	c.mu.Lock()
	for _, entry := range c.running {
		if entry.scope.Key() == scope.Key() && entry.scope.SessionID == request.SessionID {
			entry.cancel()
		}
	}
	for _, tab := range c.tabs {
		if tab.shell.WorkspaceKey == scope.Key() && tab.shell.SessionID == request.SessionID {
			c.releaseToUserLocked(tab)
		}
	}
	delete(c.sessionNames, browserScopeKey(scope))
	c.mu.Unlock()
	c.invalidate()
}

func (c *BrowserController) releaseToUserLocked(tab *browserTab) {
	tab.shell.Origin = contracts.BrowserOriginUser
	tab.shell.Claimable = true
	tab.shell.Lifecycle = contracts.BrowserLifecycleActive
	for key, active := range c.activeByScope {
		if active == tab.shell.TabID {
			delete(c.activeByScope, key)
		}
	}
}

func (c *BrowserController) dispatchTabOrPage(ctx context.Context, request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	switch command.Method {
	case "newTab":
		return c.agentNewTab(ctx, request, started)
	case "list":
		return c.agentList(request, started)
	case "listUserTabs":
		return c.agentListUserTabs(request, started)
	case "claimTab":
		return c.agentClaimTab(ctx, request, command, started)
	case "activateTab":
		return c.agentActivateTab(ctx, request, command, started)
	case "close":
		return c.agentClose(ctx, request, command, started)
	case "finalizeTabs":
		return c.agentFinalizeTabs(request, command, started)
	case "markDeliverable", "markHandoff", "finalize":
		return c.agentMark(request, command, started)
	case "nameSession":
		return c.agentNameSession(request, command, started)
	case "browserVisibilityGet":
		return c.agentVisibilityGet(request, started)
	case "browserVisibilitySet":
		return c.agentVisibilitySet(ctx, request, command, started)
	case "browserViewportSet":
		return c.agentViewportSet(ctx, request, command, started)
	case "browserViewportReset":
		return c.agentViewportReset(ctx, request, command, started)
	}
	tab, failure := c.resolveAgentTabLocked(request, command)
	if failure != nil {
		return *failure
	}
	return c.dispatchPageWithTab(ctx, request, command, tab, started)
}

func (c *BrowserController) resolveAgentTabLocked(request browserExecuteRequest, command contracts.BrowserCommand) (string, *contracts.BrowserCommandResult) {
	scope := request.scope()
	c.mu.Lock()
	defer c.mu.Unlock()
	tabID := command.TabID()
	if tabID == "" {
		tabID = c.activeByScope[browserScopeKey(scope)]
		if tabID == "" {
			for index := len(c.order) - 1; index >= 0; index-- {
				candidate := c.tabs[c.order[index]]
				if candidate != nil && candidate.shell.WorkspaceKey == scope.Key() &&
					candidate.shell.SessionID == request.SessionID {
					tabID = candidate.shell.TabID
					break
				}
			}
		}
	}
	tab := c.tabs[tabID]
	if tab == nil {
		result := contracts.ErrorBrowserResult(contracts.BrowserErrorRefNotFound, "当前会话没有可用的浏览器标签", time.Now())
		return "", &result
	}
	if tab.shell.WorkspaceKey != scope.Key() {
		result := contracts.ErrorBrowserResult(contracts.BrowserErrorRefNotFound, "浏览器标签不属于当前 workspace", time.Now())
		return "", &result
	}
	if tab.shell.Origin != contracts.BrowserOriginAgent || tab.shell.SessionID != request.SessionID {
		result := contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, "浏览器标签未被当前会话接管", time.Now())
		return "", &result
	}
	return tabID, nil
}

func (c *BrowserController) scopeTabsLocked(scope BrowserTabScope, sessionID string) []string {
	ids := make([]string, 0, len(c.order))
	for _, tabID := range c.order {
		tab := c.tabs[tabID]
		if tab == nil || tab.shell.WorkspaceKey != scope.Key() || tab.shell.SessionID != sessionID {
			continue
		}
		if tab.shell.Origin != contracts.BrowserOriginAgent {
			continue
		}
		ids = append(ids, tabID)
	}
	return ids
}

func (c *BrowserController) tabSummaryLocked(tab *browserTab, active bool) contracts.BrowserTabSummary {
	summary := contracts.BrowserTabSummary{
		TabID: tab.shell.TabID, URL: tab.shell.URL, Title: tab.shell.Title,
		Viewport: contracts.BrowserViewportSize{Width: tab.shell.Viewport.Width, Height: tab.shell.Viewport.Height},
		Active:   active,
	}
	if tab.shell.Lifecycle != contracts.BrowserLifecycleActive && tab.shell.Lifecycle != contracts.BrowserLifecycleClosed {
		summary.Lifecycle = string(tab.shell.Lifecycle)
	}
	return summary
}

func (c *BrowserController) okResult(request browserExecuteRequest, tabID string, fill func(*contracts.BrowserCommandResult), started time.Time) contracts.BrowserCommandResult {
	result := contracts.BrowserCommandResult{OK: true, ElapsedMs: contracts.BrowserElapsed(started)}
	if fill != nil {
		fill(&result)
	}
	c.applyMeta(&result, request, tabID)
	return result
}

func (c *BrowserController) applyMeta(result *contracts.BrowserCommandResult, request browserExecuteRequest, tabID string) {
	scope := request.scope()
	openIDs := []string{}
	c.mu.Lock()
	for _, id := range c.scopeTabsLocked(scope, request.SessionID) {
		openIDs = append(openIDs, id)
	}
	meta := contracts.NewBrowserMeta(c.browserID, c.Generation(), openIDs)
	if tabID != "" {
		if tab := c.tabs[tabID]; tab != nil {
			meta.TabID = tabID
			meta.CurrentURL = tab.shell.URL
			meta.Lifecycle = string(tab.shell.Lifecycle)
		}
	}
	c.mu.Unlock()
	result.Meta = meta
}
