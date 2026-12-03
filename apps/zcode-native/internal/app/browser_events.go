package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zcode-native/internal/contracts"
)

// HandleEvent 把内容引擎事件投影到标签壳；不向页面回写状态。
func (c *BrowserController) HandleEvent(event contracts.BrowserEvent) {
	if c == nil {
		return
	}
	var adoptPopupID, openerTabID string
	var completed *contracts.BrowserDownload
	notify := false
	c.mu.Lock()
	tab := c.tabs[event.TabID]
	switch event.Kind {
	case contracts.BrowserEventFrame:
		if tab != nil && event.Frame != nil {
			tab.frameJPEG = event.Frame.JPEG
			tab.frameSeq = event.Frame.Seq
			notify = true
		}
	case contracts.BrowserEventState:
		if tab != nil && event.State != nil {
			tab.state = *event.State
			tab.shell.URL = event.State.URL
			tab.shell.Title = event.State.Title
			if event.State.ViewportWidth > 0 && event.State.ViewportHeight > 0 {
				tab.shell.Viewport.Width = event.State.ViewportWidth
				tab.shell.Viewport.Height = event.State.ViewportHeight
			}
			tab.loading = false
			tab.crashed = false
			notify = true
		}
	case contracts.BrowserEventFavicon:
		if tab != nil {
			tab.shell.FaviconURL = event.URL
			notify = true
		}
	case contracts.BrowserEventDialog:
		if tab != nil && event.Dialog != nil {
			tab.dialog = event.Dialog
			notify = true
		}
	case contracts.BrowserEventDialogClosed:
		if tab != nil {
			tab.dialog = nil
			notify = true
		}
	case contracts.BrowserEventDownload:
		if tab != nil && event.Download != nil {
			tab.downloads[event.Download.ID] = *event.Download
			notify = true
			if event.Download.State == "completed" {
				copy := *event.Download
				completed = &copy
			}
		}
	case contracts.BrowserEventPopup:
		// 只接管能定位到受控 opener 的弹窗；未知来源的页面不能在这里关闭。
		if tab != nil {
			openerTabID = tab.shell.TabID
			adoptPopupID = event.PopupID
		}
	case contracts.BrowserEventCrashed:
		if tab != nil {
			tab.crashed = true
			tab.loading = false
			tab.shell.Residency = contracts.BrowserResidencySuspended
			notify = true
		}
	case contracts.BrowserEventClosed:
		if tab != nil {
			c.removeTabLocked(tab.shell.TabID)
			notify = true
		}
	}
	c.mu.Unlock()
	if notify {
		c.invalidate()
	}
	if completed != nil {
		go c.completeDownload(event.TabID, *completed)
	}
	if adoptPopupID != "" {
		go c.adoptPopup(adoptPopupID, openerTabID)
	}
}

func (c *BrowserController) removeTabLocked(tabID string) {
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
}

func (c *BrowserController) removeOrderLocked(tabID string) {
	for index, candidate := range c.order {
		if candidate == tabID {
			c.order = append(c.order[:index], c.order[index+1:]...)
			return
		}
	}
}

// adoptPopup 把引擎登记的弹窗接管为普通标签，继承 opener 的 scope 与 origin。
func (c *BrowserController) adoptPopup(popupID, openerTabID string) {
	if c == nil || c.engine == nil {
		return
	}
	c.mu.Lock()
	opener := c.tabs[openerTabID]
	if opener == nil || c.closed {
		c.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = c.engine.ClosePopup(ctx, popupID)
		return
	}
	origin := opener.shell.Origin
	claimable := opener.shell.Claimable
	lifecycle := opener.shell.Lifecycle
	scope := BrowserTabScope{
		WorkspaceKey: opener.shell.WorkspaceKey, WorkspacePath: opener.shell.WorkspacePath,
		WorkspaceIdentity: opener.shell.WorkspaceIdentity, SessionID: opener.shell.SessionID,
		RemoteSessionID: opener.shell.RemoteSessionID, ClientMode: opener.shell.ClientMode,
	}
	preference := opener.preference
	c.mu.Unlock()

	tabID := "browser-" + randomID()
	ctx, cancel := context.WithTimeout(context.Background(), contracts.BrowserCommandTimeout)
	defer cancel()
	state, err := c.engine.AdoptPopup(ctx, popupID, tabID)
	if err != nil {
		_ = c.engine.ClosePopup(ctx, popupID)
		return
	}
	c.mu.Lock()
	c.tabs[tabID] = &browserTab{
		shell: contracts.BrowserTab{
			TabID: tabID, WorkspaceKey: scope.Key(), WorkspacePath: scope.WorkspacePath,
			WorkspaceIdentity: scope.WorkspaceIdentity, SessionID: scope.SessionID,
			RemoteSessionID: scope.RemoteSessionID, ClientMode: scope.ClientMode,
			Origin: origin, Lifecycle: lifecycle, Claimable: claimable,
			Title: state.Title, URL: state.URL, Residency: contracts.BrowserResidencyLiveBackground,
			Generation: c.engine.Generation(), Viewport: stateViewport(state),
		},
		state: state, preference: preference, downloads: map[string]contracts.BrowserDownload{},
	}
	c.order = append(c.order, tabID)
	c.preferences[tabID] = preference
	c.focusRequest = tabID
	c.mu.Unlock()
	c.invalidate()
}

func stateViewport(state contracts.BrowserPageState) contracts.BrowserViewport {
	viewport := contracts.BrowserViewport{Width: state.ViewportWidth, Height: state.ViewportHeight, DPR: 1}
	if viewport.Width <= 0 || viewport.Height <= 0 {
		return contracts.DefaultAgentViewport()
	}
	return viewport.Clamp()
}

// completeDownload 把内容引擎临时文件复制到用户下载目录；危险扩展名先等待用户确认。
func (c *BrowserController) completeDownload(tabID string, download contracts.BrowserDownload) {
	if download.Path == "" {
		return
	}
	if dangerousDownloadName(download.Filename) {
		c.mu.Lock()
		c.pendingDownloads = append(c.pendingDownloads, BrowserDownloadNotice{
			TabID: tabID, Filename: download.Filename, Path: download.Path,
		})
		c.mu.Unlock()
		c.invalidate()
		return
	}
	target := download.Path
	if dir, err := userDownloadDir(); err == nil {
		if name, err := copyDownloadFile(download.Path, dir, download.Filename); err == nil {
			target = name
		}
	}
	c.mu.Lock()
	if tab := c.tabs[tabID]; tab != nil {
		entry := tab.downloads[download.ID]
		entry.Path = target
		tab.downloads[download.ID] = entry
	}
	c.downloadNotices = append(c.downloadNotices, BrowserDownloadNotice{
		TabID: tabID, Filename: download.Filename, Path: target,
	})
	c.mu.Unlock()
	c.invalidate()
}

// TakeDownloadNotices 返回并清空待提示的下载。
func (c *BrowserController) TakeDownloadNotices() []BrowserDownloadNotice {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.downloadNotices) == 0 {
		return nil
	}
	notices := c.downloadNotices
	c.downloadNotices = nil
	return notices
}

func userDownloadDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", fmt.Errorf("未找到用户目录")
	}
	dir := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func copyDownloadFile(source, dir, filename string) (string, error) {
	name := strings.TrimSpace(filepath.Base(filename))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "download"
	}
	target := filepath.Join(dir, name)
	for index := 1; index < 1000; index++ {
		if _, err := os.Stat(target); os.IsNotExist(err) {
			break
		}
		ext := filepath.Ext(name)
		base := strings.TrimSuffix(name, ext)
		target = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, index, ext))
	}
	sourceFile, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer sourceFile.Close()
	targetFile, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(targetFile, sourceFile); err != nil {
		targetFile.Close()
		_ = os.Remove(target)
		return "", err
	}
	if err := targetFile.Close(); err != nil {
		return "", err
	}
	return target, nil
}

// TakeOpenError 返回并清空一次打开标签失败提示。
func (c *BrowserController) TakeOpenError() string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	message := c.openError
	c.openError = ""
	return message
}

// PendingDownloads 返回等待确认的危险下载。
func (c *BrowserController) PendingDownloads() []BrowserDownloadNotice {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]BrowserDownloadNotice(nil), c.pendingDownloads...)
}

// ResolveDownload 处理危险下载确认；接受后复制到下载目录，拒绝则删除临时文件。
func (c *BrowserController) ResolveDownload(path string, accept bool) {
	c.mu.Lock()
	index := -1
	var notice BrowserDownloadNotice
	for i, candidate := range c.pendingDownloads {
		if candidate.Path == path {
			index, notice = i, candidate
			break
		}
	}
	if index < 0 {
		c.mu.Unlock()
		return
	}
	c.pendingDownloads = append(c.pendingDownloads[:index], c.pendingDownloads[index+1:]...)
	c.mu.Unlock()
	if !accept {
		_ = os.Remove(path)
		c.mu.Lock()
		if tab := c.tabs[notice.TabID]; tab != nil {
			for id, entry := range tab.downloads {
				if entry.Path == path {
					entry.State = "cancelled"
					entry.Path = ""
					tab.downloads[id] = entry
				}
			}
		}
		c.downloadNotices = append(c.downloadNotices, BrowserDownloadNotice{TabID: notice.TabID, Filename: notice.Filename})
		c.mu.Unlock()
		c.invalidate()
		return
	}
	target := path
	if dir, err := userDownloadDir(); err == nil {
		if name, err := copyDownloadFile(path, dir, notice.Filename); err == nil {
			target = name
		}
	}
	c.mu.Lock()
	if tab := c.tabs[notice.TabID]; tab != nil {
		for id, entry := range tab.downloads {
			if entry.Path == path {
				entry.Path = target
				tab.downloads[id] = entry
			}
		}
	}
	c.downloadNotices = append(c.downloadNotices, BrowserDownloadNotice{TabID: notice.TabID, Filename: notice.Filename, Path: target})
	c.mu.Unlock()
	c.invalidate()
}

func dangerousDownloadName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".exe", ".msi", ".msix", ".bat", ".cmd", ".ps1", ".sh", ".js", ".jse", ".vbs", ".scr", ".com", ".jar", ".pif":
		return true
	default:
		return false
	}
}
