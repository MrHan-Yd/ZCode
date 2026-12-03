package app

import (
	"context"
	"fmt"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// 标签与帧的只读投影、人类 viewport 偏好与输入转发。

func (c *BrowserController) Tabs(workspaceKey string) []BrowserTabView {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	views := make([]BrowserTabView, 0, len(c.order))
	for _, tabID := range c.order {
		tab := c.tabs[tabID]
		if tab == nil || (workspaceKey != "" && tab.shell.WorkspaceKey != workspaceKey) {
			continue
		}
		views = append(views, c.viewLocked(tab))
	}
	return views
}

// Tab 返回单个标签投影。
func (c *BrowserController) Tab(tabID string) (BrowserTabView, bool) {
	if c == nil {
		return BrowserTabView{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	tab := c.tabs[tabID]
	if tab == nil {
		return BrowserTabView{}, false
	}
	return c.viewLocked(tab), true
}

func (c *BrowserController) viewLocked(tab *browserTab) BrowserTabView {
	return BrowserTabView{
		ID:           tab.shell.TabID,
		Title:        tab.shell.Title,
		URL:          tab.shell.URL,
		FaviconURL:   tab.shell.FaviconURL,
		WorkspaceKey: tab.shell.WorkspaceKey,
		SessionID:    tab.shell.SessionID,
		Origin:       string(tab.shell.Origin),
		Claimable:    tab.shell.Claimable,
		Lifecycle:    string(tab.shell.Lifecycle),
		Residency:    string(tab.shell.Residency),
		CanGoBack:    tab.state.CanGoBack,
		CanGoForward: tab.state.CanGoForward,
		Loading:      tab.loading,
		Crashed:      tab.crashed,
		PageClosed:   tab.pageClosed,
		Error:        tab.lastError,
		Viewport:     tab.shell.Viewport,
		HasFrame:     len(tab.frameJPEG) > 0,
		FrameSeq:     tab.frameSeq,
		Preference:   tab.preference,
	}
}

// Frame 返回最新一帧 JPEG 的副本。
func (c *BrowserController) Frame(tabID string) (uint64, []byte, bool) {
	if c == nil {
		return 0, nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	tab := c.tabs[tabID]
	if tab == nil || len(tab.frameJPEG) == 0 {
		return 0, nil, false
	}
	jpeg := append([]byte(nil), tab.frameJPEG...)
	return tab.frameSeq, jpeg, true
}

// Preference 返回标签的人类显示偏好。
func (c *BrowserController) Preference(tabID string) BrowserViewportPreference {
	c.mu.Lock()
	defer c.mu.Unlock()
	if preference, ok := c.preferences[tabID]; ok {
		return preference
	}
	return DefaultBrowserViewportPreference()
}

// SetPreference 更新人类显示偏好；由 UI 在用户操作后调用。
func (c *BrowserController) SetPreference(tabID string, preference BrowserViewportPreference) error {
	if err := preference.Validate(); err != nil {
		return err
	}
	c.mu.Lock()
	if c.tabs[tabID] == nil {
		c.mu.Unlock()
		return fmt.Errorf("浏览器标签不存在")
	}
	c.preferences[tabID] = preference
	c.mu.Unlock()
	c.invalidate()
	return nil
}

// SetViewport 把 CSS 视口应用到页面；相同尺寸不重复下发。
func (c *BrowserController) SetViewport(ctx context.Context, tabID string, viewport contracts.BrowserViewport) error {
	if c == nil || c.engine == nil {
		return ports.ErrBrowserEngineUnavailable
	}
	viewport = viewport.Clamp()
	c.mu.Lock()
	tab := c.tabs[tabID]
	if tab == nil {
		c.mu.Unlock()
		return fmt.Errorf("浏览器标签不存在")
	}
	if tab.shell.Viewport == viewport {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	callCtx, cancel := context.WithTimeout(ctx, contracts.BrowserCommandTimeout)
	defer cancel()
	applied, err := c.engine.SetViewport(callCtx, tabID, viewport)
	if err != nil {
		return err
	}
	c.mu.Lock()
	if current := c.tabs[tabID]; current != nil {
		current.shell.Viewport = applied
	}
	c.mu.Unlock()
	return nil
}

// SendInput 把一批人类输入转发到页面。
func (c *BrowserController) SendInput(ctx context.Context, tabID string, events []contracts.BrowserInputEvent) error {
	if c == nil || c.engine == nil {
		return ports.ErrBrowserEngineUnavailable
	}
	if err := contracts.ValidateBrowserInputs(events); err != nil {
		return err
	}
	return c.engine.Input(ctx, tabID, events)
}

// OpenHumanTab 打开用户浏览器标签并设为可见；返回 tabId。
