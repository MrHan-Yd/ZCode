package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// BrowserController 是窗口内浏览器标签壳、人类 viewport 偏好、dialog/download 投影
// 与 Agent 命令路由的唯一 owner。页面运行态仍归 ports.BrowserEngine。
type BrowserController struct {
	mu        sync.Mutex
	engine    ports.BrowserEngine
	browserID string
	notify    func()

	tabs             map[string]*browserTab
	order            []string
	activeByScope    map[string]string
	focusRequest     string
	visibleTabID     string
	preferences      map[string]BrowserViewportPreference
	sessionNames     map[string]string
	running          map[string]browserRunningRequest
	downloadNotices  []BrowserDownloadNotice
	pendingDownloads []BrowserDownloadNotice
	openError        string
	settingsPath     string
	settings         BrowserSettings
	settingsNotice   string
	certMode         string
	closed           bool
}

type browserTab struct {
	shell      contracts.BrowserTab
	state      contracts.BrowserPageState
	preference BrowserViewportPreference
	visible    bool
	loading    bool
	crashed    bool
	pageClosed bool
	lastError  string
	frameJPEG  []byte
	frameSeq   uint64
	dialog     *contracts.BrowserDialog
	downloads  map[string]contracts.BrowserDownload
}

type browserRunningRequest struct {
	scope  BrowserTabScope
	turnID string
	cancel context.CancelFunc
}

// BrowserTabScope 是标签与 Agent 命令的隔离上下文。
type BrowserTabScope struct {
	WorkspaceKey      string
	WorkspacePath     string
	WorkspaceIdentity string
	SessionID         string
	RemoteSessionID   string
	ClientMode        string
}

// Key 返回身份 key，规则与工作台一致。
func (s BrowserTabScope) Key() string {
	if identity := strings.TrimSpace(s.WorkspaceIdentity); identity != "" {
		return identity
	}
	return s.WorkspacePath
}

// BrowserViewportPreference 是人类浏览器的显示偏好；Agent viewport 不读写它。
type BrowserViewportPreference struct {
	Mode   string
	Width  float64
	Height float64
	Zoom   string
}

// DefaultBrowserViewportPreference 与共享协议默认值一致。
func DefaultBrowserViewportPreference() BrowserViewportPreference {
	return BrowserViewportPreference{Mode: "normal", Width: 393, Height: 852, Zoom: "fit"}
}

// Validate 校验偏好枚举与尺寸。
func (p BrowserViewportPreference) Validate() error {
	if p.Mode != "normal" && p.Mode != "responsive" {
		return fmt.Errorf("浏览器 viewport 模式无效")
	}
	if p.Width < contracts.BrowserMinViewportWidth || p.Width > contracts.BrowserMaxViewportWidth ||
		p.Height < contracts.BrowserMinViewportHeight || p.Height > contracts.BrowserMaxViewportHeight {
		return fmt.Errorf("浏览器 viewport 偏好超出范围")
	}
	switch p.Zoom {
	case "fit", "50", "75", "100", "125", "150", "200":
	default:
		return fmt.Errorf("浏览器缩放偏好无效")
	}
	return nil
}

// BrowserTabView 是 UI 只读投影。
type BrowserTabView struct {
	ID           string
	Title        string
	URL          string
	FaviconURL   string
	WorkspaceKey string
	SessionID    string
	Origin       string
	Claimable    bool
	Lifecycle    string
	Residency    string
	CanGoBack    bool
	CanGoForward bool
	Loading      bool
	Crashed      bool
	PageClosed   bool
	Error        string
	Viewport     contracts.BrowserViewport
	HasFrame     bool
	FrameSeq     uint64
	Preference   BrowserViewportPreference
}

// BrowserDownloadNotice 是下载完成后的 UI 提示。
type BrowserDownloadNotice struct {
	TabID    string
	Filename string
	Path     string
	Failed   string
}

// NewBrowserController 构造浏览器控制器；engine 为 nil 时降级为不可用。
func NewBrowserController(engine ports.BrowserEngine, browserID string, notify func()) *BrowserController {
	controller := &BrowserController{
		engine:        engine,
		browserID:     browserID,
		notify:        notify,
		tabs:          map[string]*browserTab{},
		activeByScope: map[string]string{},
		preferences:   map[string]BrowserViewportPreference{},
		sessionNames:  map[string]string{},
		running:       map[string]browserRunningRequest{},
		certMode:      "system",
		settings:      BrowserSettings{BrowserUse: true, CertMode: "system"},
	}
	if engine != nil {
		engine.SetEventHandler(controller.HandleEvent)
	}
	return controller
}

// SetNotify 替换重绘回调。
func (c *BrowserController) SetNotify(notify func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.notify = notify
	c.mu.Unlock()
}

// Available 判断浏览器引擎是否可用。
func (c *BrowserController) Available() bool { return c != nil && c.engine != nil }

// BrowserID 返回窗口内浏览器实例 id。
func (c *BrowserController) BrowserID() string { return c.browserID }

// Generation 返回内容进程代际。
func (c *BrowserController) Generation() uint64 {
	if c == nil || c.engine == nil {
		return 0
	}
	return c.engine.Generation()
}

// CertificateMode 返回当前证书策略（下次启动内容进程生效）。
func (c *BrowserController) CertificateMode() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.certMode
}

// Tabs 返回 workspace 内的浏览器标签投影。
func (c *BrowserController) Navigate(ctx context.Context, tabID, url string) (contracts.BrowserPageState, error) {
	return c.pageStateCall(ctx, tabID, func(ctx context.Context) (contracts.BrowserPageState, error) {
		return c.engine.Navigate(ctx, tabID, url)
	})
}

// History 执行后退/前进/刷新。
func (c *BrowserController) History(ctx context.Context, tabID, action string) (contracts.BrowserPageState, error) {
	return c.pageStateCall(ctx, tabID, func(ctx context.Context) (contracts.BrowserPageState, error) {
		return c.engine.History(ctx, tabID, action)
	})
}

// State 读取页面状态。
func (c *BrowserController) State(ctx context.Context, tabID string) (contracts.BrowserPageState, error) {
	return c.pageStateCall(ctx, tabID, func(ctx context.Context) (contracts.BrowserPageState, error) {
		return c.engine.State(ctx, tabID)
	})
}

func (c *BrowserController) pageStateCall(ctx context.Context, tabID string, call func(context.Context) (contracts.BrowserPageState, error)) (contracts.BrowserPageState, error) {
	if c == nil || c.engine == nil {
		return contracts.BrowserPageState{}, ports.ErrBrowserEngineUnavailable
	}
	c.mu.Lock()
	tab := c.tabs[tabID]
	if tab != nil {
		tab.loading = true
	}
	c.mu.Unlock()
	state, err := call(ctx)
	c.mu.Lock()
	if current := c.tabs[tabID]; current != nil {
		current.loading = false
		if err == nil {
			current.lastError = ""
			current.state = state
			current.shell.URL, current.shell.Title = state.URL, state.Title
			if state.ViewportWidth > 0 && state.ViewportHeight > 0 {
				current.shell.Viewport.Width = state.ViewportWidth
				current.shell.Viewport.Height = state.ViewportHeight
			}
		} else {
			current.lastError = err.Error()
		}
	}
	c.mu.Unlock()
	c.invalidate()
	return state, err
}

// SetVisible 由 UI 报告当前真正展示的浏览器标签；空串表示没有可见页面。
func (c *BrowserController) Dialog(tabID string) (contracts.BrowserDialog, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	tab := c.tabs[tabID]
	if tab == nil || tab.dialog == nil {
		return contracts.BrowserDialog{}, false
	}
	return *tab.dialog, true
}

// HandleDialog 接受或取消弹窗。
func (c *BrowserController) HandleDialog(ctx context.Context, tabID string, accept bool, promptText string) error {
	if c == nil || c.engine == nil {
		return ports.ErrBrowserEngineUnavailable
	}
	err := c.engine.HandleDialog(ctx, tabID, accept, promptText)
	if err == nil {
		c.mu.Lock()
		if tab := c.tabs[tabID]; tab != nil {
			tab.dialog = nil
		}
		c.mu.Unlock()
		c.invalidate()
	}
	return err
}

// Downloads 返回标签的下载记录。
func (c *BrowserController) Downloads(tabID string) []contracts.BrowserDownload {
	c.mu.Lock()
	defer c.mu.Unlock()
	tab := c.tabs[tabID]
	if tab == nil {
		return nil
	}
	items := make([]contracts.BrowserDownload, 0, len(tab.downloads))
	for _, item := range tab.downloads {
		items = append(items, item)
	}
	return items
}

// Close 关闭内容进程并释放帧。
func (c *BrowserController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.tabs = map[string]*browserTab{}
	c.order = nil
	c.visibleTabID = ""
	c.mu.Unlock()
	if c.engine != nil {
		c.engine.Close()
	}
}

func (c *BrowserController) invalidate() {
	c.mu.Lock()
	notify := c.notify
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
}

func (c *BrowserController) setActiveLocked(scope BrowserTabScope, tabID string) {
	c.activeByScope[browserScopeKey(scope)] = tabID
}

func browserScopeKey(scope BrowserTabScope) string {
	return scope.Key() + "\x00" + scope.SessionID + "\x00" + scope.RemoteSessionID
}

func normalizeURL(url string) string {
	url = strings.TrimSpace(url)
	if url == "" {
		return "about:blank"
	}
	return url
}

func randomID() string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buffer)
}
