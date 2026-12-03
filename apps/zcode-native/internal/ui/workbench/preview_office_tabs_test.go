package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestExcelSheetTabsKeyboardAndIndependentScroll(t *testing.T) {
	sheets := []struct {
		name string
		rows int
	}{{"数据一", 100}, {"中文二表", 150}, {"数据三", 100}}
	w, _ := setupExcelWorkbench(t, officeTestSheet(0, sheets[0].name, sheets[0].rows, 8), officeTestSheet(1, sheets[1].name, sheets[1].rows, 8), officeTestSheet(2, sheets[2].name, sheets[2].rows, 8))
	if _, ok := w.tester.Find("工作表导航"); !ok {
		t.Fatal("多sheet导航不存在")
	}
	grid := w.grid()
	grid.scroll.Y = 300
	w.tester.Frame()
	if err := w.tester.Click("工作表 中文二表"); err != nil {
		t.Fatal(err)
	}
	waitPDFView(t, "第二sheet", func() bool {
		w.tester.Frame()
		return w.snapshot().Office.ActiveSheet == 1 && w.snapshot().Office.Sheet != nil
	})
	if !w.tester.Focused("工作表 中文二表") {
		t.Fatal("点击sheet后焦点未保留")
	}
	w.grid().scroll.Y = 500
	w.tester.Frame()
	w.tester.Key(0, ui.KeyEnd)
	waitPDFView(t, "End选择末表", func() bool {
		w.tester.Frame()
		return w.snapshot().Office.ActiveSheet == 2 && w.snapshot().Office.Sheet != nil
	})
	if !w.tester.Focused("工作表 数据三") {
		t.Fatal("End后焦点未到末sheet")
	}
	w.tester.Key(0, ui.KeyRight)
	waitPDFView(t, "右键环绕首表", func() bool {
		w.tester.Frame()
		return w.snapshot().Office.ActiveSheet == 0 && w.snapshot().Office.Sheet != nil
	})
	if got := w.grid().scroll.Y; got != 300 {
		t.Fatalf("首表滚动位置未恢复=%v", got)
	}
	w.tester.Key(0, ui.KeyLeft)
	waitPDFView(t, "左键环绕末表", func() bool {
		w.tester.Frame()
		return w.snapshot().Office.ActiveSheet == 2 && w.snapshot().Office.Sheet != nil
	})
	w.tester.Key(0, ui.KeyHome)
	waitPDFView(t, "Home首表", func() bool {
		w.tester.Frame()
		return w.snapshot().Office.ActiveSheet == 0 && w.snapshot().Office.Sheet != nil
	})
}

func TestExcelSingleSheetHasNoTabsAndLinkSafety(t *testing.T) {
	sheet := officeTestSheet(0, "单表", 4, 4)
	sheet.Cells = append(sheet.Cells, officeTestCell(0, 0, "安全外链"))
	sheet.Cells[0].Href = "https://example.com/docs"
	w, _ := setupExcelWorkbench(t, sheet)
	if _, ok := w.tester.Find("工作表导航"); ok {
		t.Fatal("单sheet不应渲染tabs")
	}
	officeTestClick(t, w.tester, "单元格 A1")
	if got := w.tester.OpenedURLs(); len(got) != 1 || got[0] != sheet.Cells[0].Href {
		t.Fatalf("外链=%v", got)
	}
	w.view.openOfficeCellLink(w.tab, w.snapshot().Office, "javascript:alert(1)")
	w.tester.Frame()
	if len(w.tester.OpenedURLs()) != 1 {
		t.Fatal("危险scheme不应打开")
	}
	w.view.openOfficeCellLink(w.tab, w.snapshot().Office, "#不存在!A1")
	w.tester.Frame()
	if w.snapshot().Office.ActiveSheet != 0 || len(w.tester.OpenedURLs()) != 1 {
		t.Fatal("未知内部锚点不应系统打开")
	}
}
