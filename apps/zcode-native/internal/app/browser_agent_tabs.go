package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// 标签管理命令：只改壳、ownership 与生命周期，不写页面事实。

func (c *BrowserController) agentNewTab(ctx context.Context, request browserExecuteRequest, started time.Time) contracts.BrowserCommandResult {
	if err := c.enforceLimit(ctx); err != nil {
		return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
	}
	tabID := "browser-" + randomID()
	viewport := contracts.DefaultAgentViewport()
	state, err := c.engine.OpenTab(ctx, tabID, "about:blank", viewport)
	if err != nil {
		return browserErrorResult(err, started)
	}
	scope := request.scope()
	c.mu.Lock()
	c.tabs[tabID] = &browserTab{
		shell: contracts.BrowserTab{
			TabID: tabID, WorkspaceKey: scope.Key(), WorkspacePath: scope.WorkspacePath,
			WorkspaceIdentity: scope.WorkspaceIdentity, SessionID: request.SessionID,
			RemoteSessionID: request.RemoteSessionID, ClientMode: request.ClientMode,
			Origin: contracts.BrowserOriginAgent, Lifecycle: contracts.BrowserLifecycleActive,
			Title: state.Title, URL: state.URL, Residency: contracts.BrowserResidencyLiveBackground,
			Generation: c.engine.Generation(), Viewport: viewport,
		},
		state: state, preference: DefaultBrowserViewportPreference(),
		downloads: map[string]contracts.BrowserDownload{},
	}
	c.order = append(c.order, tabID)
	c.setActiveLocked(scope, tabID)
	c.focusRequest = tabID
	tab := c.tabs[tabID]
	summary := c.tabSummaryLocked(tab, true)
	c.mu.Unlock()
	return c.okResult(request, tabID, func(result *contracts.BrowserCommandResult) { result.Tab = &summary }, started)
}

func (c *BrowserController) agentList(request browserExecuteRequest, started time.Time) contracts.BrowserCommandResult {
	scope := request.scope()
	c.mu.Lock()
	activeID := c.activeByScope[browserScopeKey(scope)]
	ids := c.scopeTabsLocked(scope, request.SessionID)
	if activeID == "" && len(ids) > 0 {
		activeID = ids[len(ids)-1]
	}
	summaries := make([]contracts.BrowserTabSummary, 0, len(ids))
	for _, id := range ids {
		if tab := c.tabs[id]; tab != nil {
			summaries = append(summaries, c.tabSummaryLocked(tab, id == activeID))
		}
	}
	c.mu.Unlock()
	result := contracts.BrowserCommandResult{Tabs: &summaries, ElapsedMs: contracts.BrowserElapsed(started), OK: true}
	c.applyMeta(&result, request, activeID)
	return result
}

func (c *BrowserController) agentListUserTabs(request browserExecuteRequest, started time.Time) contracts.BrowserCommandResult {
	scope := request.scope()
	c.mu.Lock()
	items := make([]contracts.BrowserUserTabInfo, 0)
	for _, tabID := range c.order {
		tab := c.tabs[tabID]
		if tab == nil || tab.shell.WorkspaceKey != scope.Key() || !tab.shell.Claimable {
			continue
		}
		if tab.shell.Origin != contracts.BrowserOriginUser {
			continue
		}
		if tab.shell.SessionID != "" && tab.shell.SessionID != request.SessionID {
			continue
		}
		if tab.shell.RemoteSessionID != request.RemoteSessionID {
			continue
		}
		items = append(items, contracts.BrowserUserTabInfo{
			ID: tab.shell.TabID, Title: tab.shell.Title, URL: tab.shell.URL,
			TabGroup: c.sessionNames[browserScopeKey(scope)],
		})
	}
	c.mu.Unlock()
	result := contracts.BrowserCommandResult{UserTabs: &items, OK: true, ElapsedMs: contracts.BrowserElapsed(started)}
	c.applyMeta(&result, request, "")
	return result
}

func (c *BrowserController) agentClaimTab(ctx context.Context, request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	tabID, err := command.String("tabId")
	if err != nil {
		return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
	}
	scope := request.scope()
	c.mu.Lock()
	tab := c.tabs[tabID]
	if tab == nil || tab.shell.WorkspaceKey != scope.Key() || tab.shell.RemoteSessionID != request.RemoteSessionID {
		c.mu.Unlock()
		return contracts.ErrorBrowserResult(contracts.BrowserErrorRefNotFound, "浏览器标签不存在或不属于当前 scope", started)
	}
	if tab.shell.Origin == contracts.BrowserOriginAgent && tab.shell.SessionID == request.SessionID {
		summary := c.tabSummaryLocked(tab, true)
		c.mu.Unlock()
		return c.okResult(request, tabID, func(result *contracts.BrowserCommandResult) { result.Tab = &summary }, started)
	}
	if !tab.shell.Claimable {
		c.mu.Unlock()
		return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, "浏览器标签不可接管", started)
	}
	if tab.shell.SessionID != "" && tab.shell.SessionID != request.SessionID {
		c.mu.Unlock()
		return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, "浏览器标签属于其它会话", started)
	}
	tab.shell.Origin = contracts.BrowserOriginAgent
	tab.shell.Claimable = false
	tab.shell.SessionID = request.SessionID
	tab.shell.RemoteSessionID = request.RemoteSessionID
	tab.shell.ClientMode = request.ClientMode
	tab.shell.Lifecycle = contracts.BrowserLifecycleActive
	tab.shell.Viewport = contracts.DefaultAgentViewport()
	c.setActiveLocked(scope, tabID)
	c.focusRequest = tabID
	summary := c.tabSummaryLocked(tab, true)
	c.mu.Unlock()
	// claim 后改用 Agent 固定 viewport，人类显示偏好不参与执行尺寸。
	_ = c.SetViewport(ctx, tabID, contracts.DefaultAgentViewport())
	return c.okResult(request, tabID, func(result *contracts.BrowserCommandResult) { result.Tab = &summary }, started)
}

func (c *BrowserController) agentActivateTab(ctx context.Context, request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	tabID, err := command.String("tabId")
	if err != nil {
		return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
	}
	scope := request.scope()
	c.mu.Lock()
	tab := c.tabs[tabID]
	if tab == nil || tab.shell.WorkspaceKey != scope.Key() || tab.shell.Origin != contracts.BrowserOriginAgent || tab.shell.SessionID != request.SessionID {
		c.mu.Unlock()
		return contracts.ErrorBrowserResult(contracts.BrowserErrorRefNotFound, "浏览器标签不属于当前会话", started)
	}
	c.setActiveLocked(scope, tabID)
	c.focusRequest = tabID
	summary := c.tabSummaryLocked(tab, true)
	c.mu.Unlock()
	return c.okResult(request, tabID, func(result *contracts.BrowserCommandResult) { result.Tab = &summary }, started)
}

func (c *BrowserController) agentClose(ctx context.Context, request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	tabID, failure := c.resolveAgentTabLocked(request, command)
	if failure != nil {
		return *failure
	}
	if err := c.CloseTab(ctx, tabID); err != nil {
		return browserErrorResult(err, started)
	}
	result := contracts.BrowserCommandResult{OK: true, ElapsedMs: contracts.BrowserElapsed(started)}
	c.applyMeta(&result, request, tabID)
	if result.Meta != nil {
		result.Meta.Lifecycle = string(contracts.BrowserLifecycleClosed)
	}
	return result
}

func (c *BrowserController) agentFinalizeTabs(request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	var keep []struct {
		TabID  string `json:"tabId"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(command.Raw("keep"), &keep); err != nil {
		return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, "finalizeTabs.keep 无效", started)
	}
	c.mu.Lock()
	for _, entry := range keep {
		tab := c.tabs[entry.TabID]
		if tab == nil || tab.shell.Origin != contracts.BrowserOriginAgent || tab.shell.SessionID != request.SessionID {
			continue
		}
		switch entry.Status {
		case "handoff":
			tab.shell.Lifecycle = contracts.BrowserLifecycleHandoff
		case "deliverable":
			tab.shell.Lifecycle = contracts.BrowserLifecycleDeliverable
			c.releaseToUserLocked(tab)
		}
	}
	c.mu.Unlock()
	c.invalidate()
	return c.okResult(request, "", nil, started)
}

func (c *BrowserController) agentMark(request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	tabID := command.TabID()
	if tabID == "" {
		var failure *contracts.BrowserCommandResult
		tabID, failure = c.resolveAgentTabLocked(request, command)
		if failure != nil {
			return *failure
		}
	}
	c.mu.Lock()
	tab := c.tabs[tabID]
	if tab == nil {
		c.mu.Unlock()
		return contracts.ErrorBrowserResult(contracts.BrowserErrorRefNotFound, "浏览器标签不存在", started)
	}
	switch command.Method {
	case "markDeliverable":
		tab.shell.Lifecycle = contracts.BrowserLifecycleDeliverable
	case "markHandoff":
		tab.shell.Lifecycle = contracts.BrowserLifecycleHandoff
	case "finalize":
		deliverable, err := command.Bool("deliverable", true)
		if err != nil {
			c.mu.Unlock()
			return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
		}
		if deliverable {
			tab.shell.Lifecycle = contracts.BrowserLifecycleDeliverable
		} else {
			tab.shell.Lifecycle = contracts.BrowserLifecycleActive
		}
	}
	summary := c.tabSummaryLocked(tab, false)
	c.mu.Unlock()
	c.invalidate()
	return c.okResult(request, tabID, func(result *contracts.BrowserCommandResult) { result.Tab = &summary }, started)
}

func (c *BrowserController) agentNameSession(request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	name, err := command.String("name")
	if err != nil {
		return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
	}
	c.mu.Lock()
	c.sessionNames[browserScopeKey(request.scope())] = name
	c.mu.Unlock()
	return c.okResult(request, "", nil, started)
}

func (c *BrowserController) agentVisibilityGet(request browserExecuteRequest, started time.Time) contracts.BrowserCommandResult {
	scope := request.scope()
	c.mu.Lock()
	visible := false
	if tab := c.tabs[c.visibleTabID]; tab != nil && tab.shell.WorkspaceKey == scope.Key() && tab.shell.SessionID == request.SessionID {
		visible = true
	}
	c.mu.Unlock()
	value := json.RawMessage("false")
	if visible {
		value = json.RawMessage("true")
	}
	result := contracts.BrowserCommandResult{OK: true, Value: value, ElapsedMs: contracts.BrowserElapsed(started)}
	c.applyMeta(&result, request, "")
	return result
}

func (c *BrowserController) agentVisibilitySet(ctx context.Context, request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	visible, err := command.Bool("visible", true)
	if err != nil {
		return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
	}
	scope := request.scope()
	if visible {
		c.mu.Lock()
		tabID := c.activeByScope[browserScopeKey(scope)]
		c.focusRequest = tabID
		c.mu.Unlock()
		c.invalidate()
		return c.okResult(request, tabID, nil, started)
	}
	c.mu.Lock()
	current := c.tabs[c.visibleTabID]
	hide := current != nil && current.shell.WorkspaceKey == scope.Key() && current.shell.SessionID == request.SessionID
	c.mu.Unlock()
	if hide {
		c.SetVisible("")
	}
	return c.okResult(request, "", nil, started)
}

func (c *BrowserController) agentViewportSet(ctx context.Context, request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	tabID, failure := c.resolveAgentTabLocked(request, command)
	if failure != nil {
		return *failure
	}
	width, err := command.Number("width")
	if err != nil {
		return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
	}
	height, err := command.Number("height")
	if err != nil {
		return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, err.Error(), started)
	}
	viewport := contracts.BrowserViewport{Width: width, Height: height, DPR: 1}.Clamp()
	if err := c.SetViewport(ctx, tabID, viewport); err != nil {
		return browserErrorResult(err, started)
	}
	return c.okResult(request, tabID, nil, started)
}

func (c *BrowserController) agentViewportReset(ctx context.Context, request browserExecuteRequest, command contracts.BrowserCommand, started time.Time) contracts.BrowserCommandResult {
	tabID, failure := c.resolveAgentTabLocked(request, command)
	if failure != nil {
		return *failure
	}
	if err := c.SetViewport(ctx, tabID, contracts.DefaultAgentViewport()); err != nil {
		return browserErrorResult(err, started)
	}
	return c.okResult(request, tabID, nil, started)
}

func browserErrorResult(err error, started time.Time) contracts.BrowserCommandResult {
	if err == nil {
		return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, "浏览器命令失败", started)
	}
	var coded ports.BrowserCodeError
	if errors.As(err, &coded) && coded.BrowserCode() != "" {
		return contracts.ErrorBrowserResultWithSideEffect(
			contracts.BrowserErrorCode(coded.BrowserCode()), coded.Error(), coded.BrowserSideEffect(), started,
		)
	}
	switch {
	case errors.Is(err, ports.ErrBrowserEngineUnavailable):
		return contracts.ErrorBrowserResult(contracts.BrowserErrorBackendUnavailable, "浏览器内容引擎不可用", started)
	case errors.Is(err, context.Canceled):
		return contracts.ErrorBrowserResultWithSideEffect(contracts.BrowserErrorCancelled, "浏览器命令已取消", "uncertain", started)
	case errors.Is(err, context.DeadlineExceeded):
		return contracts.ErrorBrowserResult(contracts.BrowserErrorTimeout, "浏览器命令超时", started)
	}
	message := strings.TrimSpace(err.Error())
	if message == "" {
		message = "浏览器命令失败"
	}
	return contracts.ErrorBrowserResult(contracts.BrowserErrorExecution, message, started)
}
