package workbench

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type officeTestDocument struct {
	sheets    []contracts.OfficeSheet
	readError error
	readGate  <-chan struct{}
	closed    chan struct{}
	closeOnce sync.Once
}

func (d *officeTestDocument) Model() contracts.OfficeModel {
	model := contracts.OfficeModel{Kind: contracts.OfficeExcel}
	for _, sheet := range d.sheets {
		model.Sheets = append(model.Sheets, contracts.OfficeSheetInfo{
			Index: sheet.Index, Name: sheet.Name, Rows: sheet.Rows, Columns: sheet.Columns,
		})
	}
	return model
}

func (d *officeTestDocument) RenderPage(context.Context, int) (contracts.OfficePageRender, error) {
	return contracts.OfficePageRender{}, errors.New("Excel 不提供 Word 页面")
}

func (d *officeTestDocument) ReadSheet(ctx context.Context, index int) (contracts.OfficeSheet, error) {
	if d.readGate != nil {
		select {
		case <-d.readGate:
		case <-ctx.Done():
			return contracts.OfficeSheet{}, ctx.Err()
		}
	}
	if d.readError != nil {
		return contracts.OfficeSheet{}, d.readError
	}
	if index < 0 || index >= len(d.sheets) {
		return contracts.OfficeSheet{}, errors.New("工作表不存在")
	}
	return d.sheets[index], nil
}

func (d *officeTestDocument) Close() {
	d.closeOnce.Do(func() { close(d.closed) })
}

type officeTestEngine struct {
	document *officeTestDocument
	err      error
}

func (e officeTestEngine) Open(context.Context, ports.OfficeSource) (ports.OfficeDocument, error) {
	return e.document, e.err
}

func officeTestSheet(index int, name string, rows, columns int) contracts.OfficeSheet {
	sheet := contracts.OfficeSheet{Index: index, Name: name, Rows: rows, Columns: columns,
		RowHeights: make([]float64, rows), ColumnWidths: make([]float64, columns)}
	for i := range sheet.RowHeights {
		sheet.RowHeights[i] = 28
	}
	for i := range sheet.ColumnWidths {
		sheet.ColumnWidths[i] = 96
	}
	return sheet
}

func officeTestCell(row, column int, text string) contracts.OfficeCell {
	return contracts.OfficeCell{Row: row, Column: column, Text: text,
		Style: contracts.OfficeCellStyle{FontSize: 14}}
}

type officeTestWorkbench struct {
	view    *View
	tester  *ui.Tester
	scope   contracts.WorkspaceScope
	preview *app.FilePreviewController
	tab     contracts.SidePaneTab
	path    string
}

func setupOfficeWorkbench(t *testing.T, engine ports.OfficeEngine) officeTestWorkbench {
	t.Helper()
	source := &fileBrowserTestSource{pdfs: map[string][]byte{draftTestWorkspace + "/book.xlsx": []byte("office test bytes")}}
	deps := testDeps()
	scope := contracts.WorkspaceScope{WorkspacePath: draftTestWorkspace, WorkspacePurpose: contracts.WorkspacePurposeProject}
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatal(err)
	}
	preview := app.NewFilePreviewController(source, nil, nil, nil, nil)
	preview.SetOfficeEngine(engine)
	deps.Preview = preview
	view := New(deps)
	tester := ui.NewTester(view.Content, 1200, 900)
	t.Cleanup(preview.Close)
	path := scope.WorkspacePath + "/book.xlsx"
	view.openFilePreview(scope, path, 0)
	tester.Frame()
	tab := view.deps.Layout.SidePane(scope.Key()).Tabs[0]
	return officeTestWorkbench{view, tester, scope, preview, tab, path}
}

func setupExcelWorkbench(t *testing.T, sheets ...contracts.OfficeSheet) (officeTestWorkbench, *officeTestDocument) {
	t.Helper()
	doc := &officeTestDocument{sheets: sheets, closed: make(chan struct{})}
	w := setupOfficeWorkbench(t, officeTestEngine{document: doc})
	waitPDFView(t, "Excel 工作表就绪", func() bool {
		w.tester.Frame()
		return w.snapshot().Office.Sheet != nil
	})
	w.tester.Frame()
	return w, doc
}

func (w officeTestWorkbench) snapshot() contracts.FilePreviewView {
	return w.preview.ViewSource(w.scope.Key(), contracts.PreviewSourceOffice, w.path)
}

func (w officeTestWorkbench) grid() *officeGridRuntime {
	return w.view.officeRuntime(w.tab.ID).grid[w.snapshot().Office.ActiveSheet]
}

func officeTestRect(t *testing.T, tester *ui.Tester, label string) ui.Rect {
	t.Helper()
	tester.Frame()
	rect, ok := tester.Find(label)
	if !ok || rect.W <= 0 || rect.H <= 0 {
		t.Fatalf("找不到 %q: %+v", label, rect)
	}
	return rect
}

func officeTestClick(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	r := officeTestRect(t, tester, label)
	tester.Press(r.X+r.W/2, r.Y+r.H/2)
	tester.Release(r.X+r.W/2, r.Y+r.H/2)
	tester.Frame()
}
