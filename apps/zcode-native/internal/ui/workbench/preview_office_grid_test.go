package workbench

import (
	"math"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

func TestExcelGridDragShiftCopyAndReadOnly(t *testing.T) {
	sheet := officeTestSheet(0, "数据", 4, 4)
	sheet.Cells = []contracts.OfficeCell{
		officeTestCell(0, 0, "中文"), officeTestCell(0, 1, "99.00"),
		officeTestCell(1, 0, "2026-12-03"), officeTestCell(1, 1, "TRUE"),
	}
	sheet.Cells[1].Formula = "=SUM(A1:A9)"
	w, _ := setupExcelWorkbench(t, sheet)
	if w.tab.SourceType != contracts.PreviewSourceOffice {
		t.Fatalf("source = %q", w.tab.SourceType)
	}
	a := officeTestRect(t, w.tester, "单元格 A1")
	b := officeTestRect(t, w.tester, "单元格 B2")
	w.tester.Press(a.X+12, a.Y+12)
	w.tester.Move(b.X+12, b.Y+12)
	w.tester.Release(b.X+12, b.Y+12)
	w.tester.Frame()
	if !w.tester.Focused("Excel 表格") {
		t.Fatal("实际 grid 未获得焦点")
	}
	w.tester.Key(ui.Cmd, ui.KeyC)
	w.tester.Frame()
	if got := w.tester.Clipboard(); got != "中文\t99.00\n2026-12-03\tTRUE" {
		t.Fatalf("拖选复制 = %q", got)
	}
	officeTestClick(t, w.tester, "单元格 A1")
	// Tester.Press 不带已持有修饰键；ClickWith 才发送真实 Shift 指针事件。
	if err := w.tester.ClickWith(ui.Shift, "单元格 B2"); err != nil {
		t.Fatal(err)
	}
	w.tester.Frame()
	w.tester.Command("copy")
	if got := w.tester.Clipboard(); got != "中文\t99.00\n2026-12-03\tTRUE" {
		t.Fatalf("Shift 扩选/系统 Copy = %q", got)
	}
	before := *w.snapshot().Office.Sheet
	w.tester.SetClipboard("不可写")
	w.tester.Type("输入不应编辑")
	w.tester.Command("paste")
	w.tester.Command("pasteAndMatchStyle")
	w.tester.Command("delete")
	w.tester.Key(0, ui.KeyDelete)
	w.tester.Key(0, ui.KeyBackspace)
	w.tester.Key(ui.Cmd, ui.KeyV)
	w.tester.Command("cut")
	w.tester.Frame()
	if !reflect.DeepEqual(before, *w.snapshot().Office.Sheet) {
		t.Fatal("只读输入改变了 app 工作表模型")
	}
	if active, _ := w.tester.TextInputActive(); active {
		t.Fatal("只读 grid 不应启用文本编辑/IME")
	}
	w.tester.Key(ui.Cmd, ui.KeyA)
	w.tester.Key(ui.Cmd, ui.KeyC)
	if got := w.tester.Clipboard(); got != contracts.OfficeSheetSelectionText(sheet, 0, 0, 3, 3) {
		t.Fatalf("Ctrl/Cmd+A = %q", got)
	}
	w.tester.Command("selectAll")
	w.tester.Command("copy")
	if got := w.tester.Clipboard(); got != contracts.OfficeSheetSelectionText(sheet, 0, 0, 3, 3) {
		t.Fatalf("系统 SelectAll = %q", got)
	}
}

func TestExcelGridMergeHeadersAndNavigation(t *testing.T) {
	sheet := officeTestSheet(0, "合并", 6, 5)
	sheet.Cells = []contracts.OfficeCell{officeTestCell(0, 0, "合并中文"), officeTestCell(2, 0, "整行")}
	sheet.Merges = []contracts.OfficeMerge{{Row: 0, Column: 0, RowSpan: 2, ColumnSpan: 2}}
	w, _ := setupExcelWorkbench(t, sheet)
	merged := officeTestRect(t, w.tester, "单元格 A1")
	if math.Abs(float64(merged.W-192)) > 0.001 || math.Abs(float64(merged.H-56)) > 0.001 {
		t.Fatalf("merge 真实二维尺寸 = %+v", merged)
	}
	if _, ok := w.tester.Find("单元格 B2"); ok {
		t.Fatal("merge 覆盖单元格不应另画网格线/文字")
	}
	// 在合并区域右下角点击，仍应选中整个 A1:B2，而非被遮住的 B2。
	w.tester.Press(merged.X+merged.W-12, merged.Y+merged.H-12)
	w.tester.Release(merged.X+merged.W-12, merged.Y+merged.H-12)
	w.tester.Command("copy")
	if got := w.tester.Clipboard(); got != "合并中文\t\n\t" {
		t.Fatalf("merge 点击复制 = %q", got)
	}
	w.tester.Key(0, ui.KeyRight)
	if s := w.grid().selection; s.focusRow != 0 || s.focusCol != 2 {
		t.Fatalf("右键应跳过合并区域: %+v", s)
	}
	w.tester.Key(0, ui.KeyHome)
	w.tester.Key(0, ui.KeyDown)
	if s := w.grid().selection; s.focusRow != 2 || s.focusCol != 0 {
		t.Fatalf("下键应跳过合并区域: %+v", s)
	}
	w.tester.Key(0, ui.KeyTab)
	w.tester.Key(ui.Shift, ui.KeyTab)
	w.tester.Key(0, ui.KeyEnter)
	if s := w.grid().selection; s.focusRow != 3 || s.focusCol != 0 {
		t.Fatalf("Tab/Shift+Tab/Enter 移动 = %+v", s)
	}
	w.tester.Key(ui.Shift, ui.KeyRight)
	if s := w.grid().selection; s.anchorRow != 3 || s.anchorCol != 0 || s.focusCol != 1 {
		t.Fatalf("Shift+Arrow 扩展 = %+v", s)
	}
	officeTestClick(t, w.tester, "第 3 行")
	w.tester.Command("copy")
	if got := w.tester.Clipboard(); got != "整行\t\t\t\t" {
		t.Fatalf("行 header 复制 = %q", got)
	}
	officeTestClick(t, w.tester, "A 列")
	w.tester.Command("copy")
	if got := w.tester.Clipboard(); got != "合并中文\t\n\t\n整行\t\n\t\n\t\n\t" {
		t.Fatalf("列 header 与 merge 扩展复制 = %q", got)
	}
}

func TestExcelFrozenRowsAndColumnsStayPinned(t *testing.T) {
	sheet := officeTestSheet(0, "冻结", 200, 20)
	sheet.FrozenRows, sheet.FrozenColumns = 1, 1
	sheet.Cells = []contracts.OfficeCell{
		officeTestCell(0, 0, "冻结格"), officeTestCell(0, 1, "冻结行右"),
		officeTestCell(1, 0, "冻结列下"), officeTestCell(50, 5, "滚动格"),
	}
	w, _ := setupExcelWorkbench(t, sheet)
	gridRect := officeTestRect(t, w.tester, "Excel 表格")
	w.tester.Scroll(gridRect.X+gridRect.W/2, gridRect.Y+gridRect.H/2, 400, 700)
	w.tester.Frame()
	if w.grid().scroll.Y <= 0 || w.grid().scroll.X <= 0 {
		t.Fatalf("未滚动: %+v", w.grid().scroll)
	}
	a1 := officeTestRect(t, w.tester, "单元格 A1")
	if !w.tester.HasText("冻结格") || a1.Y > gridRect.Y+officeColHeaderHeight+28+1 ||
		a1.X > gridRect.X+officeRowHeaderWidth+96+1 {
		t.Fatalf("冻结格未停在原位: rect=%+v grid=%+v", a1, gridRect)
	}
	officeTestClick(t, w.tester, "单元格 A1")
	if s := w.grid().selection; s.focusRow != 0 || s.focusCol != 0 {
		t.Fatalf("冻结区命中=%+v", s)
	}
	// 冻结带下方的指针必须加上滚动量，命中的是真实滚动行而非被遮挡的行。
	x, y := gridRect.X+officeRowHeaderWidth+96+20, gridRect.Y+officeColHeaderHeight+28+5
	w.tester.Press(x, y)
	w.tester.Release(x, y)
	w.tester.Frame()
	if s := w.grid().selection; s.focusRow <= 0 || s.focusCol <= 0 {
		t.Fatalf("滚动区命中=%+v", s)
	}
}

func TestExcelGridVirtualizesAndScrollsToKeyboardSelection(t *testing.T) {
	sheet := officeTestSheet(0, "长表", 3000, 180)
	sheet.RowHeights[1], sheet.ColumnWidths[1] = 0, 0
	sheet.Cells = []contracts.OfficeCell{
		officeTestCell(0, 0, "开头"), officeTestCell(100, 80, "不应首帧绘制"),
		officeTestCell(2999, 179, "末尾"),
	}
	w, _ := setupExcelWorkbench(t, sheet)
	if _, ok := w.tester.Find("第 2 行"); ok {
		t.Fatal("隐藏 row 应保持尺寸 0")
	}
	if _, ok := w.tester.Find("B 列"); ok {
		t.Fatal("隐藏 column 应保持尺寸 0")
	}
	if w.tester.HasText("不应首帧绘制") || w.tester.HasText("末尾") {
		t.Fatal("不可见 cells 不应构建/绘制")
	}
	cache := w.grid().cache
	officeTestClick(t, w.tester, "单元格 A1")
	w.tester.Key(0, ui.KeyRight)
	w.tester.Key(0, ui.KeyDown)
	if s := w.grid().selection; s.focusRow != 2 || s.focusCol != 2 {
		t.Fatalf("键盘未跳过隐藏尺寸: %+v", s)
	}
	r := officeTestRect(t, w.tester, "Excel 表格")
	w.tester.Scroll(r.X+r.W/2, r.Y+r.H/2, 480, 700)
	w.tester.Frame()
	if scroll := w.grid().scroll; scroll.X <= 0 || scroll.Y <= 0 {
		t.Fatalf("实际双向滚动 = %+v", scroll)
	}
	if cache != w.grid().cache {
		t.Fatal("每帧不应重建 cells/累计尺寸索引")
	}
	if w.tester.HasText("开头") {
		t.Fatal("滚出视口的 cell 不应继续构建")
	}
	w.tester.Key(ui.Cmd, ui.KeyEnd)
	w.tester.Frame()
	if s := w.grid().selection; s.focusRow != 2999 || s.focusCol != 179 {
		t.Fatalf("Ctrl/Cmd+End = %+v", s)
	}
	if !w.tester.HasText("末尾") || w.grid().scroll.X <= 0 || w.grid().scroll.Y <= 0 {
		t.Fatal("keyboard scroll-to-selected 未显示末尾")
	}
	w.tester.Key(ui.Cmd, ui.KeyHome)
	if s := w.grid().selection; s.focusRow != 0 || s.focusCol != 0 {
		t.Fatalf("Ctrl/Cmd+Home = %+v", s)
	}
	w.tester.Key(0, ui.KeyPageDown)
	if w.grid().selection.focusRow <= 2 || w.grid().scroll.Y <= 0 {
		t.Fatal("PageDown 应按 viewport 移动并滚动")
	}
	w.tester.Key(0, ui.KeyPageUp)
	w.tester.Key(0, ui.KeyEnd)
	if s := w.grid().selection; s.focusCol != 179 {
		t.Fatalf("Home/End 保留 grid 语义 = %+v", s)
	}
	w.tester.Key(0, ui.KeyHome)
	if w.grid().selection.focusCol != 0 {
		t.Fatal("Home 未回到当前行首列")
	}
}
