package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// Office 模型与 ActiveSheet 只读 app 快照；这里仅持有 tab 的阅读位置与输入意图。
// 输入回调 → 局部 pending → 下一构建帧执行，不能在回调里直接调用 Context 的 IO。
type officeViewRuntime struct {
	version     uint64
	grid        map[int]*officeGridRuntime
	copyPending string
	copyQueued  bool
	linkPending string
	word        *wordViewRuntime
}

func (v *View) officeRuntime(tabID string) *officeViewRuntime {
	if v.state.preview.office == nil {
		v.state.preview.office = map[string]*officeViewRuntime{}
	}
	entry := v.state.preview.office[tabID]
	if entry == nil {
		entry = &officeViewRuntime{grid: map[int]*officeGridRuntime{}}
		v.state.preview.office[tabID] = entry
	}
	return entry
}

func (v *View) releaseOfficeRuntime(tabID string) {
	delete(v.state.preview.office, tabID)
}

func (v *View) previewOfficePanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView) {
	runtime := v.officeRuntime(tab.ID)
	if runtime.version != view.Office.Version {
		// 重载推进文档代际：旧索引/选区和未执行链接不能套用到新文档。
		runtime.version = view.Office.Version
		runtime.grid = map[int]*officeGridRuntime{}
		runtime.copyPending, runtime.linkPending, runtime.copyQueued = "", "", false
	}
	if runtime.copyQueued {
		text := runtime.copyPending
		runtime.copyPending, runtime.copyQueued = "", false
		c.WriteClipboard(text)
		c.Toast("已复制选中内容")
	}
	if href := runtime.linkPending; href != "" {
		runtime.linkPending = ""
		// 内部锚点由 Word/Excel 模型命中处理，绝不交给系统打开。
		if safe := contracts.SanitizeOfficeHref(href); safe != "" && !strings.HasPrefix(safe, "#") {
			c.OpenURL(safe)
		}
	}
	if view.Office.Error != "" {
		v.officeErrorState(c, palette, tab, view.Office.ErrorKind, view.Office.Error)
		return
	}
	if view.Error != "" {
		v.officeErrorState(c, palette, tab, view.ErrorKind, view.Error)
		return
	}
	if view.Office.Loading {
		v.hint(c, palette, "正在读取 Office 文档…")
		return
	}
	if !view.Office.Ready {
		v.hint(c, palette, "Office 文档尚未就绪。")
		return
	}
	switch view.Office.Model.Kind {
	case contracts.OfficeDOCX, contracts.OfficeDOC:
		v.previewWordPanel(c, palette, tab, view)
	case contracts.OfficeExcel:
		v.previewExcelPanel(c, palette, tab, view)
	default:
		v.officeErrorState(c, palette, tab, contracts.PreviewErrorUnsupported, "未知 Office 预览类型。")
	}
}

func (v *View) officeErrorState(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	kind contracts.PreviewErrorKind, detail string) {
	message := detail
	switch kind {
	case contracts.PreviewErrorMissing:
		message = "Office 文件不存在或已移动。"
	case contracts.PreviewErrorTooLarge:
		message = "Office 文档超过预览资源上限。"
	case contracts.PreviewErrorUnsupported:
		message = "该文件或当前连接不支持 Office 预览。"
	case contracts.PreviewErrorEngine:
		// 既有 previewErrorState 的引擎分支只适用于 PDF，不能误报 Office 缺依赖。
		message = "Office 内容引擎未安装。"
	}
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		v.hint(c, palette, message)
		if detail != "" && detail != message {
			v.hint(c, palette, detail)
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "重试", ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) && v.deps.Preview != nil {
			v.deps.Preview.ReloadSource(tab.WorkspaceKey, contracts.PreviewSourceOffice, tab.SourcePath)
		}
	})
}
