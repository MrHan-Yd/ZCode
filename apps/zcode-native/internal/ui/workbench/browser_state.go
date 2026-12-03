package workbench

import (
	"github.com/egoist/mygo/ui"
)

// 浏览器面板的局部状态：地址栏草稿、viewport 输入、帧缓存与最近一次表面几何。
// 人类 display 偏好归 app.BrowserController；这里只保留未提交输入。

type browserViewState struct {
	address        map[string]string
	addressFocused map[string]bool
	widthDraft     map[string]string
	heightDraft    map[string]string
	widthFocused   map[string]bool
	heightFocused  map[string]bool
	frames         map[string]*browserFrameEntry
	surfaces       map[string]browserSurfaceGeom
	pressed        map[string]bool
	promptDraft    map[string]string
	picking        map[string]bool
	settingsOpen   map[string]bool
	clearAllArmed  map[string]bool
}

type browserFrameEntry struct {
	seq    uint64
	source ui.ImageSource
	err    string
}

// browserSurfaceGeom 记录上一帧的绘制区域，用于输入坐标换算。
type browserSurfaceGeom struct {
	surfaceW float32
	surfaceH float32
	displayW float32
	displayH float32
	offsetX  float32
	offsetY  float32
	cssW     float32
	cssH     float32
}

func newBrowserViewState() browserViewState {
	return browserViewState{
		address:        map[string]string{},
		addressFocused: map[string]bool{},
		widthDraft:     map[string]string{},
		heightDraft:    map[string]string{},
		widthFocused:   map[string]bool{},
		heightFocused:  map[string]bool{},
		frames:         map[string]*browserFrameEntry{},
		surfaces:       map[string]browserSurfaceGeom{},
		pressed:        map[string]bool{},
		promptDraft:    map[string]string{},
		picking:        map[string]bool{},
		settingsOpen:   map[string]bool{},
		clearAllArmed:  map[string]bool{},
	}
}
