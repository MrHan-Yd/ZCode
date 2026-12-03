package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND21/ND24 侧栏预览：source 路由、面包屑与头部动作。
// 正文按来源分派到文本/图片/媒体；状态由 app.FilePreviewController 唯一拥有。

type previewViewState struct {
	lists         map[string]*ui.ListState
	comment       *ui.TextBuffer
	commentTab    string
	commentError  string
	anchorApplied map[string]int
	notice        string
	// modes 是 Markdown/SVG 的源码(1)/预览(0)模式；wrap 是代码换行开关。
	modes     map[string]int
	wrap      map[string]bool
	fontSize  map[string]int
	zoom      map[string]float32
	images    map[string]*previewImageRuntime
	media     map[string]*previewMediaRuntime
	immersive map[string]bool
	// ND25 PDF：滚动位置、页码输入、选区与位图缓存按 tab 隔离。
	pdfScroll     map[string]*ui.ScrollState
	pdfPageInput  map[string]string
	pdfInputPage  map[string]int
	pdfInputFocus map[string]bool
	pdfSelection  map[string]*pdfSelectionState
	pdfBitmaps    map[string]*pdfBitmapRuntime
	pdfViewport   map[string]ui.Rect
	// 输入回调不在构建帧内，复制/外链意图先入队，下一帧再执行。
	pdfCopyPending map[string]string
	pdfLinkPending map[string]string
	// ND26 Office：只读阅读 runtime 按 tab 隔离，不保存工作表选择事实。
	office map[string]*officeViewRuntime
	// ND27 PPTX：滚动、页码输入、缩略图缓存、元素/文字选区与评论草稿按 tab 隔离。
	pptx map[string]*pptxViewRuntime
}

func newPreviewViewState() previewViewState {
	return previewViewState{
		lists:          map[string]*ui.ListState{},
		anchorApplied:  map[string]int{},
		modes:          map[string]int{},
		wrap:           map[string]bool{},
		fontSize:       map[string]int{},
		zoom:           map[string]float32{},
		images:         map[string]*previewImageRuntime{},
		media:          map[string]*previewMediaRuntime{},
		immersive:      map[string]bool{},
		pdfScroll:      map[string]*ui.ScrollState{},
		pdfPageInput:   map[string]string{},
		pdfInputPage:   map[string]int{},
		pdfInputFocus:  map[string]bool{},
		pdfSelection:   map[string]*pdfSelectionState{},
		pdfBitmaps:     map[string]*pdfBitmapRuntime{},
		pdfViewport:    map[string]ui.Rect{},
		pdfCopyPending: map[string]string{},
		pdfLinkPending: map[string]string{},
		office:         map[string]*officeViewRuntime{},
		pptx:           map[string]*pptxViewRuntime{},
	}
}

func (v *View) previewList(tabID string) *ui.ListState {
	if v.state.preview.lists == nil {
		v.state.preview.lists = map[string]*ui.ListState{}
	}
	list := v.state.preview.lists[tabID]
	if list == nil {
		list = &ui.ListState{}
		v.state.preview.lists[tabID] = list
	}
	return list
}

func (v *View) previewFontSize(tabID string) int {
	if size := v.state.preview.fontSize[tabID]; size > 0 {
		return size
	}
	return int(tokens.CodeDefaultFontSize)
}

func (v *View) filePreviewPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab) {
	if v.deps.Preview == nil {
		v.hint(c, palette, "预览未接线。")
		return
	}
	scope, ok := v.scopeForKey(tab.WorkspaceKey)
	if !ok {
		v.hint(c, palette, "找不到该文件的 workspace。")
		return
	}
	sourceType := contracts.ResolvePreviewSourceType(tab.SourceType, tab.SourcePath)
	view := v.deps.Preview.ViewSource(scope.Key(), sourceType, tab.SourcePath)
	if view.Path == "" {
		// 布局恢复出的标签没有预览状态：按来源路径重新打开一次。
		v.deps.Preview.OpenSource(scope, sourceType, tab.SourcePath, tab.LineAnchor)
		view = v.deps.Preview.ViewSource(scope.Key(), sourceType, tab.SourcePath)
	}
	if view.SourceType == "" {
		view.SourceType = sourceType
	}
	immersive := v.state.preview.immersive[tab.ID]
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space2)).Children(func() {
		if immersive {
			// 沉浸模式隐藏头部；保留一个可见出口，避免只能靠再次打开标签退出。
			ui.Row(c).FillWidth().Children(func() {
				if controls.Button(c, controls.ButtonOptions{
					Label: "退出全屏", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					v.togglePreviewImmersive(tab.ID)
				}
			})
		} else {
			v.previewHeader(c, palette, tab, scope, view)
		}
		v.previewBody(c, palette, tab, scope, view)
	})
}

func (v *View) previewHeader(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	scope contracts.WorkspaceScope, view contracts.FilePreviewView) {
	breadcrumb := strings.Join(view.Breadcrumbs, " / ")
	if breadcrumb == "" {
		breadcrumb = view.Title
	}
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Wrap().Children(func() {
			ui.Text(c, breadcrumb).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground)).
				Tooltip(view.Path)
			ui.Column(c).Fill()
			v.previewHeaderActions(c, palette, tab, scope, view)
		})
		v.previewMetaLine(c, palette, tab, view)
		v.previewModeActions(c, palette, tab, view)
		if v.state.preview.notice != "" {
			v.hint(c, palette, v.state.preview.notice)
		}
	})
}

func (v *View) previewHeaderActions(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	scope contracts.WorkspaceScope, view contracts.FilePreviewView) {
	if controls.Button(c, controls.ButtonOptions{
		Label: "重新加载", ParentRadius: tokens.RadiusMD, Palette: &palette,
	}) {
		v.deps.Preview.ReloadSource(scope.Key(), view.SourceType, tab.SourcePath)
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: "复制路径", ParentRadius: tokens.RadiusMD, Palette: &palette,
	}) {
		c.WriteClipboard(view.Path)
		c.Toast("路径已复制")
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: "资源管理器", ParentRadius: tokens.RadiusMD, Palette: &palette,
	}) {
		v.revealFile(view.Path)
	}
}

func (v *View) previewMetaLine(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView) {
	switch view.SourceType {
	case contracts.PreviewSourceImage:
		if view.ImageLoaded {
			v.hint(c, palette, fmt.Sprintf("%s · %s",
				formatFileSize(view.ImageTotalBytes), languageLabel(view.ImageMediaType)))
		}
	case contracts.PreviewSourceMedia:
		if view.MediaReady || view.MediaLoading {
			v.hint(c, palette, fmt.Sprintf("%s · %s",
				languageLabel(string(view.MediaKind)), languageLabel(view.MediaPreparation.MediaType)))
		}
	default:
		if view.Loaded {
			v.hint(c, palette, fmt.Sprintf("%d 行 · %s · %s",
				view.Slice.LineCount(), formatFileSize(view.Slice.TotalBytes), languageLabel(view.Language)))
		}
	}
	if view.LineAnchor > 0 {
		v.hint(c, palette, fmt.Sprintf("已定位到第 %d 行", view.LineAnchor))
	}
}

func (v *View) previewModeActions(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView) {
	sourceType := view.SourceType
	path := tab.SourcePath
	// 文件树的 .svg 走图片来源，没有源码视图；源码/预览只用于内联 text 与 Markdown 文件。
	showMode := sourceType == contracts.PreviewSourceText ||
		(sourceType == contracts.PreviewSourceFile && contracts.IsMarkdownPreviewPath(path))
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Wrap().Children(func() {
		if showMode {
			mode := v.previewMode(tab.ID)
			labels := []string{"预览", "源码"}
			controls.Tabs(c, &mode, labels, controls.TabsOptions{})
			v.state.preview.modes[tab.ID] = mode
		}
		if sourceType == contracts.PreviewSourceFile && !contracts.IsMarkdownPreviewPath(path) &&
			!contracts.IsSVGPreviewPath(path) {
			wrap := v.state.preview.wrap[tab.ID]
			controls.Toggle(c, &wrap, controls.ToggleOptions{
				Label: "换行", ParentRadius: tokens.RadiusMD,
			})
			v.state.preview.wrap[tab.ID] = wrap
			size := v.previewFontSize(tab.ID)
			if controls.Button(c, controls.ButtonOptions{
				Label: "字号-", ParentRadius: tokens.RadiusMD, Palette: &palette,
				Disabled: size <= 10,
			}) {
				v.state.preview.fontSize[tab.ID] = size - 1
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: fmt.Sprintf("字号 %d", size), ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				v.state.preview.fontSize[tab.ID] = int(tokens.CodeDefaultFontSize)
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "字号+", ParentRadius: tokens.RadiusMD, Palette: &palette,
				Disabled: size >= 24,
			}) {
				v.state.preview.fontSize[tab.ID] = size + 1
			}
		}
		if sourceType == contracts.PreviewSourceImage && view.ImageLoaded {
			v.previewZoomActions(c, palette, tab, view)
		}
		if sourceType == contracts.PreviewSourceMedia && view.MediaReady &&
			view.MediaKind == contracts.PreviewMediaVideo {
			immersive := v.state.preview.immersive[tab.ID]
			label := "全屏"
			if immersive {
				label = "退出全屏"
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: label, ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				v.togglePreviewImmersive(tab.ID)
			}
		}
	})
}

func (v *View) previewMode(tabID string) int {
	if mode, ok := v.state.preview.modes[tabID]; ok {
		return mode
	}
	return 0
}

func (v *View) previewBody(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	scope contracts.WorkspaceScope, view contracts.FilePreviewView) {
	switch view.SourceType {
	case contracts.PreviewSourceImage:
		v.previewImagePanel(c, palette, tab, view)
	case contracts.PreviewSourceMedia:
		v.previewMediaPanel(c, palette, tab, view)
	case contracts.PreviewSourcePDF:
		v.previewPDFPanel(c, palette, tab, view)
	case contracts.PreviewSourceOffice:
		v.previewOfficePanel(c, palette, tab, view)
	case contracts.PreviewSourcePptx:
		v.previewPptxPanel(c, palette, tab, view)
	case contracts.PreviewSourcePatch, contracts.PreviewSourceMultiFileDiff:
		v.hint(c, palette, "补丁与多文件 diff 来自会话工具结果，随后续内容视图接线。")
	default:
		v.previewTextPanel(c, palette, tab, scope, view)
	}
}

func (v *View) scopeForKey(key string) (contracts.WorkspaceScope, bool) {
	for _, scope := range v.deps.Workspaces.Scopes() {
		if scope.Key() == key {
			return scope, true
		}
	}
	return contracts.WorkspaceScope{}, false
}

// draftScopeForWorkspace 优先使用同 workspace 的聚焦 pane 会话；否则退回未绑定会话的草稿。
func (v *View) draftScopeForWorkspace(workspaceKey string) (contracts.DraftScope, bool) {
	if v.deps.Layout != nil {
		layout := v.deps.Layout.PaneLayout()
		if binding, ok := layout.Panes[layout.FocusedPaneID]; ok &&
			binding.WorkspaceScope.Validate() == nil && binding.WorkspaceScope.Key() == workspaceKey {
			return contracts.NewDraftScope(binding.WorkspaceScope, binding.SessionID), true
		}
		for _, binding := range layout.Panes {
			if binding.WorkspaceScope.Validate() == nil && binding.WorkspaceScope.Key() == workspaceKey {
				return contracts.NewDraftScope(binding.WorkspaceScope, binding.SessionID), true
			}
		}
	}
	scope, ok := v.scopeForKey(workspaceKey)
	if !ok {
		return contracts.DraftScope{}, false
	}
	return contracts.NewDraftScope(contracts.PaneWorkspaceScope{
		WorkspacePath:     scope.WorkspacePath,
		WorkspaceIdentity: scope.WorkspaceIdentity,
	}, ""), true
}

func formatFileSize(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	if bytes < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
}

func languageLabel(language string) string {
	if strings.TrimSpace(language) == "" {
		return "纯文本"
	}
	return language
}
