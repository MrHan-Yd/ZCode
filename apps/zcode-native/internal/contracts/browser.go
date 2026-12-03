package contracts

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// 本文件是 ND28 浏览器标签、页面状态、帧与事件的纯合同；不包含进程或 UI 依赖。
// 协议字段与 packages/shared/src/browser-use 保持同源，新增字段必须同步原版 schema。

const (
	// BrowserMaxTabs 是每个窗口的逻辑标签上限。
	BrowserMaxTabs = 32
	// BrowserDefaultViewportWidth/Height 是 Agent 新建标签的固定 CSS 视口。
	BrowserDefaultViewportWidth  = 1280
	BrowserDefaultViewportHeight = 720
	// BrowserViewport 边界与共享协议 BROWSER_VIEWPORT_LIMITS 对齐。
	BrowserMinViewportWidth  = 320
	BrowserMaxViewportWidth  = 3840
	BrowserMinViewportHeight = 320
	BrowserMaxViewportHeight = 2160
	BrowserMinDPR            = 1
	BrowserMaxDPR            = 2
	// BrowserCommandTimeout 是单条 Agent 命令的预算；Host 侧另有 30s 外层预算。
	BrowserCommandTimeout = 30 * time.Second
	// BrowserMaxScreenshotBytes 限制单张 PNG 解码前的大小。
	BrowserMaxScreenshotBytes = 32 << 20
	// BrowserMaxSnapshotBytes 限制单个快照 JSON 的大小。
	BrowserMaxSnapshotBytes = 4 << 20
	// BrowserMaxFrameBytes 与 Node 侧单帧上限一致。
	BrowserMaxFrameBytes = 8 << 20
)

// BrowserViewport 是运行态 CSS 视口与设备像素比。
type BrowserViewport struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	DPR    float64 `json:"dpr,omitempty"`
}

// DefaultAgentViewport 返回 Agent 标签默认视口。
func DefaultAgentViewport() BrowserViewport {
	return BrowserViewport{Width: BrowserDefaultViewportWidth, Height: BrowserDefaultViewportHeight, DPR: 1}
}

// Validate 校验视口数值有限且落在共享边界内。
func (v BrowserViewport) Validate() error {
	if math.IsNaN(v.Width) || math.IsNaN(v.Height) || math.IsInf(v.Width, 0) || math.IsInf(v.Height, 0) {
		return fmt.Errorf("浏览器视口不是有限数值")
	}
	if v.Width < BrowserMinViewportWidth || v.Width > BrowserMaxViewportWidth ||
		v.Height < BrowserMinViewportHeight || v.Height > BrowserMaxViewportHeight {
		return fmt.Errorf("浏览器视口超出范围")
	}
	if v.DPR != 0 && (v.DPR < BrowserMinDPR || v.DPR > BrowserMaxDPR) {
		return fmt.Errorf("浏览器设备像素比超出范围")
	}
	return nil
}

// Clamp 把视口收敛到共享边界；零值按默认 Agent 视口处理。
func (v BrowserViewport) Clamp() BrowserViewport {
	if v.Width <= 0 || v.Height <= 0 {
		return DefaultAgentViewport()
	}
	out := BrowserViewport{
		Width:  math.Min(BrowserMaxViewportWidth, math.Max(BrowserMinViewportWidth, math.Round(v.Width))),
		Height: math.Min(BrowserMaxViewportHeight, math.Max(BrowserMinViewportHeight, math.Round(v.Height))),
		DPR:    v.DPR,
	}
	if out.DPR <= 0 {
		out.DPR = 1
	}
	out.DPR = math.Min(BrowserMaxDPR, math.Max(BrowserMinDPR, out.DPR))
	return out
}

// BrowserPageState 对应 browserPageStateSchema。
type BrowserPageState struct {
	URL            string  `json:"url"`
	Title          string  `json:"title"`
	CanGoBack      bool    `json:"canGoBack"`
	CanGoForward   bool    `json:"canGoForward"`
	ScrollX        float64 `json:"scrollX,omitempty"`
	ScrollY        float64 `json:"scrollY,omitempty"`
	ViewportWidth  float64 `json:"viewportWidth,omitempty"`
	ViewportHeight float64 `json:"viewportHeight,omitempty"`
}

// BrowserTabOrigin 表示标签是人类还是 Agent 打开。
type BrowserTabOrigin string

const (
	BrowserOriginUser  BrowserTabOrigin = "user"
	BrowserOriginAgent BrowserTabOrigin = "agent"
)

// BrowserLifecycle 对应共享 lifecycle（closed 只用于关闭结果）。
type BrowserLifecycle string

const (
	BrowserLifecycleActive      BrowserLifecycle = "active"
	BrowserLifecycleDeliverable BrowserLifecycle = "deliverable"
	BrowserLifecycleHandoff     BrowserLifecycle = "handoff"
	BrowserLifecycleClosed      BrowserLifecycle = "closed"
)

// BrowserResidency 是标签驻留状态；语义保留，ACK 点由内容引擎内部完成。
type BrowserResidency string

const (
	BrowserResidencyLiveVisible    BrowserResidency = "live-visible"
	BrowserResidencyLiveBackground BrowserResidency = "live-background"
	BrowserResidencySuspended      BrowserResidency = "suspended"
	BrowserResidencyRestoring      BrowserResidency = "restoring"
)

// BrowserTab 是原生侧唯一标签壳；页面运行态归内容引擎。
type BrowserTab struct {
	TabID             string
	WorkspaceKey      string
	WorkspacePath     string
	WorkspaceIdentity string
	SessionID         string
	RemoteSessionID   string
	ClientMode        string
	Origin            BrowserTabOrigin
	Lifecycle         BrowserLifecycle
	Claimable         bool
	Title             string
	URL               string
	FaviconURL        string
	Residency         BrowserResidency
	Generation        uint64
	Viewport          BrowserViewport
	OpenedAt          int64
	LastSelectedAt    int64
}

// Validate 校验标签壳的最小不变量。
func (t BrowserTab) Validate() error {
	if strings.TrimSpace(t.TabID) == "" {
		return fmt.Errorf("浏览器标签缺少 tabId")
	}
	if t.Origin != BrowserOriginUser && t.Origin != BrowserOriginAgent {
		return fmt.Errorf("浏览器标签 origin 无效")
	}
	switch t.Lifecycle {
	case BrowserLifecycleActive, BrowserLifecycleDeliverable, BrowserLifecycleHandoff, BrowserLifecycleClosed:
	default:
		return fmt.Errorf("浏览器标签 lifecycle 无效")
	}
	return nil
}

// BrowserTabSummary 对应 browserTabSummarySchema。
type BrowserTabSummary struct {
	TabID     string              `json:"tabId"`
	URL       string              `json:"url"`
	Title     string              `json:"title"`
	Viewport  BrowserViewportSize `json:"viewport"`
	Active    bool                `json:"active,omitempty"`
	Lifecycle string              `json:"lifecycle,omitempty"`
}

// BrowserViewportSize 是 tab 摘要里的真实 CSS 视口。
type BrowserViewportSize struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// BrowserUserTabInfo 对应 browserUserTabInfoSchema。
type BrowserUserTabInfo struct {
	ID         string `json:"id"`
	LastOpened string `json:"lastOpened,omitempty"`
	TabGroup   string `json:"tabGroup,omitempty"`
	Title      string `json:"title,omitempty"`
	URL        string `json:"url,omitempty"`
}

// BrowserDialog 对应 browserDialogSchema。
type BrowserDialog struct {
	Type          string `json:"type"`
	Message       string `json:"message"`
	DefaultPrompt string `json:"defaultPrompt,omitempty"`
}

// BrowserDownload 是下载跟踪条目；不作为 Agent 命令结果的顶层字段。
type BrowserDownload struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	State    string `json:"state"`
	Path     string `json:"path,omitempty"`
	Error    string `json:"error,omitempty"`
}

// BrowserFrame 是一帧 JPEG；Data 已解码，seq 单调递增。
type BrowserFrame struct {
	TabID  string
	Seq    uint64
	Width  int
	Height int
	DPR    float64
	JPEG   []byte
}

// BrowserEventKind 是内容引擎事件判别。
type BrowserEventKind string

const (
	BrowserEventFrame        BrowserEventKind = "frame"
	BrowserEventState        BrowserEventKind = "state"
	BrowserEventFavicon      BrowserEventKind = "favicon"
	BrowserEventDialog       BrowserEventKind = "dialog"
	BrowserEventDialogClosed BrowserEventKind = "dialogClosed"
	BrowserEventDownload     BrowserEventKind = "download"
	BrowserEventPopup        BrowserEventKind = "popup"
	BrowserEventCrashed      BrowserEventKind = "crashed"
	BrowserEventClosed       BrowserEventKind = "closed"
)

// BrowserEvent 是内容引擎主动上报的事实；app 只做投影，不反向写页面。
type BrowserEvent struct {
	Kind     BrowserEventKind
	TabID    string
	Frame    *BrowserFrame
	State    *BrowserPageState
	URL      string
	Dialog   *BrowserDialog
	Download *BrowserDownload
	PopupID  string
	Error    string
}
