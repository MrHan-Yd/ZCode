package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// 人类标签的创建、关闭与可见性；Agent 的生命周期命令在 browser_agent_tabs.go。

func (c *BrowserController) OpenHumanTab(ctx context.Context, scope BrowserTabScope, url string, preference BrowserViewportPreference) (string, error) {
	if c == nil || c.engine == nil {
		return "", ports.ErrBrowserEngineUnavailable
	}
	if err := preference.Validate(); err != nil {
		return "", err
	}
	if err := c.enforceLimit(ctx); err != nil {
		return "", err
	}
	tabID := "browser-" + randomID()
	viewport := contracts.DefaultAgentViewport()
	if preference.Mode == "responsive" {
		viewport = contracts.BrowserViewport{Width: preference.Width, Height: preference.Height, DPR: 1}.Clamp()
	}
	state, err := c.engine.OpenTab(ctx, tabID, normalizeURL(url), viewport)
	if err != nil {
		c.mu.Lock()
		c.openError = err.Error()
		c.mu.Unlock()
		c.invalidate()
		return "", err
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		_ = c.engine.CloseTab(context.Background(), tabID)
		return "", errors.New("浏览器已关闭")
	}
	tab := &browserTab{
		shell: contracts.BrowserTab{
			TabID: tabID, WorkspaceKey: scope.Key(), WorkspacePath: scope.WorkspacePath,
			WorkspaceIdentity: scope.WorkspaceIdentity, SessionID: scope.SessionID,
			RemoteSessionID: scope.RemoteSessionID, ClientMode: scope.ClientMode,
			Origin: contracts.BrowserOriginUser, Lifecycle: contracts.BrowserLifecycleActive,
			Claimable: true, Title: state.Title, URL: state.URL,
			Residency: contracts.BrowserResidencyLiveBackground, Generation: c.engine.Generation(),
			Viewport: viewport,
		},
		state: state, preference: preference, downloads: map[string]contracts.BrowserDownload{},
	}
	c.tabs[tabID] = tab
	c.order = append(c.order, tabID)
	c.preferences[tabID] = preference
	c.focusRequest = tabID
	c.setActiveLocked(scope, tabID)
	c.mu.Unlock()
	c.invalidate()
	return tabID, nil
}

// CloseTab 关闭页面并移除标签壳；幂等。
func (c *BrowserController) CloseTab(ctx context.Context, tabID string) error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	tab := c.tabs[tabID]
	if tab == nil {
		c.mu.Unlock()
		return nil
	}
	delete(c.tabs, tabID)
	delete(c.preferences, tabID)
	c.removeOrderLocked(tabID)
	if c.visibleTabID == tabID {
		c.visibleTabID = ""
	}
	if c.focusRequest == tabID {
		c.focusRequest = ""
	}
	for key, active := range c.activeByScope {
		if active == tabID {
			delete(c.activeByScope, key)
		}
	}
	c.mu.Unlock()
	if c.engine != nil {
		_ = c.engine.CloseTab(ctx, tabID)
	}
	c.invalidate()
	return nil
}

// Navigate 导航到 http/https 地址。

func (c *BrowserController) SetVisible(tabID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.visibleTabID == tabID {
		c.mu.Unlock()
		return
	}
	previous := c.visibleTabID
	c.visibleTabID = tabID
	if old := c.tabs[previous]; old != nil {
		old.visible = false
		old.shell.Residency = contracts.BrowserResidencyLiveBackground
	}
	if next := c.tabs[tabID]; next != nil {
		next.visible = true
		next.shell.Residency = contracts.BrowserResidencyLiveVisible
	}
	c.mu.Unlock()
	if c.engine != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		if previous != "" {
			_ = c.engine.StopFrames(ctx, previous)
		}
		if tabID != "" {
			go func() {
				defer cancel()
				if c.ensurePage(ctx, tabID) == nil {
					_ = c.engine.StartFrames(ctx, tabID)
				}
			}()
		} else {
			cancel()
		}
	}
	c.invalidate()
}

// TakeFocusRequest 返回并清空一次“切到该标签”的请求，供 UI 激活侧栏标签。
func (c *BrowserController) TakeFocusRequest() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	request := c.focusRequest
	c.focusRequest = ""
	return request
}

// VisibleTabID 返回当前可见标签。
func (c *BrowserController) VisibleTabID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.visibleTabID
}

// Dialog 返回标签当前的 JS 弹窗。

// Highlight 在页面内短暂高亮选择器命中的元素；用于引用反向打开定位。
func (c *BrowserController) Highlight(ctx context.Context, tabID, selector string) error {
	if c == nil || c.engine == nil {
		return ports.ErrBrowserEngineUnavailable
	}
	if selector == "" {
		return nil
	}
	callCtx, cancel := context.WithTimeout(ctx, contracts.BrowserCommandTimeout)
	defer cancel()
	return c.engine.Highlight(callCtx, tabID, selector, 2000)
}

// RequestFocus 请求 UI 切到指定标签；只在标签存在时生效。
func (c *BrowserController) RequestFocus(tabID string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	tab := c.tabs[tabID]
	if tab != nil {
		c.focusRequest = tabID
	}
	c.mu.Unlock()
	if tab != nil {
		c.invalidate()
	}
	return tab != nil
}

// FindTabByURL 返回 workspace 内 URL 匹配的标签（用于 web 元素引用反向打开）。
func (c *BrowserController) FindTabByURL(workspaceKey, url string) (string, bool) {
	if c == nil || url == "" {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, tabID := range c.order {
		tab := c.tabs[tabID]
		if tab == nil || tab.shell.WorkspaceKey != workspaceKey {
			continue
		}
		if tab.shell.URL == url {
			return tabID, true
		}
	}
	return "", false
}

// ElementInfo 返回视口坐标命中的元素事实，供人类元素 picker 生成引用。
func (c *BrowserController) ElementInfo(ctx context.Context, tabID string, x, y float64) (json.RawMessage, error) {
	if c == nil || c.engine == nil {
		return nil, ports.ErrBrowserEngineUnavailable
	}
	callCtx, cancel := context.WithTimeout(ctx, contracts.BrowserCommandTimeout)
	defer cancel()
	return c.engine.ElementInfo(callCtx, tabID, x, y)
}

// ensurePage 在标签被淘汰后按最后 URL 重建页面；代际与 residency 同步推进。
func (c *BrowserController) ensurePage(ctx context.Context, tabID string) error {
	if c == nil || c.engine == nil {
		return ports.ErrBrowserEngineUnavailable
	}
	c.mu.Lock()
	tab := c.tabs[tabID]
	if tab == nil {
		c.mu.Unlock()
		return fmt.Errorf("浏览器标签不存在")
	}
	if !tab.pageClosed {
		c.mu.Unlock()
		return nil
	}
	target := normalizeURL(tab.shell.URL)
	viewport := tab.shell.Viewport
	tab.shell.Residency = contracts.BrowserResidencyRestoring
	c.mu.Unlock()
	state, err := c.engine.OpenTab(ctx, tabID, target, viewport)
	c.mu.Lock()
	if current := c.tabs[tabID]; current != nil {
		if err != nil {
			current.pageClosed = true
			current.shell.Residency = contracts.BrowserResidencySuspended
			current.lastError = err.Error()
		} else {
			current.pageClosed = false
			current.crashed = false
			current.lastError = ""
			current.state = state
			current.shell.URL = state.URL
			current.shell.Title = state.Title
			current.shell.Generation = c.engine.Generation()
			if current.visible {
				current.shell.Residency = contracts.BrowserResidencyLiveVisible
			} else {
				current.shell.Residency = contracts.BrowserResidencyLiveBackground
			}
		}
	}
	c.mu.Unlock()
	c.invalidate()
	return err
}

// enforceLimit 在新建标签前淘汰最老的受保护外标签，保留壳与最后 URL。
func (c *BrowserController) enforceLimit(ctx context.Context) error {
	if c == nil || c.engine == nil {
		return ports.ErrBrowserEngineUnavailable
	}
	c.mu.Lock()
	if len(c.tabs) < contracts.BrowserMaxTabs {
		c.mu.Unlock()
		return nil
	}
	victim := c.evictCandidateLocked()
	if victim == "" {
		c.mu.Unlock()
		return fmt.Errorf("浏览器标签数量达到上限且没有可淘汰标签")
	}
	if tab := c.tabs[victim]; tab != nil {
		tab.pageClosed = true
		tab.frameJPEG = nil
		tab.frameSeq = 0
		tab.shell.Residency = contracts.BrowserResidencySuspended
	}
	c.mu.Unlock()
	_ = c.engine.CloseTab(ctx, victim)
	c.invalidate()
	return nil
}

func (c *BrowserController) evictCandidateLocked() string {
	for _, tabID := range c.order {
		tab := c.tabs[tabID]
		if tab == nil || tab.pageClosed || tab.visible || tab.dialog != nil {
			continue
		}
		pending := false
		for _, download := range tab.downloads {
			if download.State == "pending" {
				pending = true
				break
			}
		}
		if !pending {
			return tabID
		}
	}
	return ""
}
