package workbench

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type wordTestDocument struct {
	model  contracts.OfficeModel
	png    []byte
	closed chan struct{}
	once   sync.Once
}

func (d *wordTestDocument) Model() contracts.OfficeModel { return d.model }
func (d *wordTestDocument) RenderPage(_ context.Context, index int) (contracts.OfficePageRender, error) {
	return contracts.OfficePageRender{Index: index, Width: 200, Height: 320, PNG: d.png}, nil
}
func (d *wordTestDocument) ReadSheet(context.Context, int) (contracts.OfficeSheet, error) {
	return contracts.OfficeSheet{}, errors.New("not spreadsheet")
}
func (d *wordTestDocument) Close() { d.once.Do(func() { close(d.closed) }) }

type wordTestEngine struct{ doc *wordTestDocument }

func (e wordTestEngine) Open(context.Context, ports.OfficeSource) (ports.OfficeDocument, error) {
	return e.doc, nil
}

func setupWordWorkbench(t *testing.T) (*View, *ui.Tester, contracts.WorkspaceScope, *app.FilePreviewController, contracts.SidePaneTab) {
	t.Helper()
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 200, 320))); err != nil {
		t.Fatal(err)
	}
	chars := func(text string) []contracts.PDFCharBox {
		var result []contracts.PDFCharBox
		for i, r := range []rune(text) {
			result = append(result, contracts.PDFCharBox{Rune: r, Left: 10 + float64(i)*10, Top: 10, Right: 20 + float64(i)*10, Bottom: 24})
		}
		return result
	}
	doc := &wordTestDocument{closed: make(chan struct{}), png: pngData.Bytes(), model: contracts.OfficeModel{Kind: contracts.OfficeDOCX, Pages: []contracts.OfficePageInfo{
		{Index: 0, Width: 200, Height: 320, Chars: chars("中文😀\n"), Links: []contracts.OfficeLink{{Left: 60, Top: 40, Right: 100, Bottom: 56, Href: "https://example.com/docs"}, {Left: 60, Top: 60, Right: 100, Bottom: 76, Href: "#last"}}},
		{Index: 1, Width: 200, Height: 320, Chars: chars("下一页"), Anchors: []contracts.OfficeAnchor{{ID: "last", Left: 10, Top: 10}}},
	}}}
	scope := contracts.WorkspaceScope{WorkspacePath: draftTestWorkspace, WorkspacePurpose: contracts.WorkspacePurposeProject}
	path := scope.WorkspacePath + "/document.docx"
	source := &fileBrowserTestSource{pdfs: map[string][]byte{path: []byte("word test bytes")}}
	deps := testDeps()
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatal(err)
	}
	preview := app.NewFilePreviewController(source, nil, nil, nil, nil)
	preview.SetOfficeEngine(wordTestEngine{doc: doc})
	t.Cleanup(preview.Close)
	deps.Preview = preview
	view := New(deps)
	tester := ui.NewTester(view.Content, 1200, 1000)
	view.openFilePreview(scope, path, 0)
	waitPDFView(t, "Word ready", func() bool { tester.Frame(); return preview.View(scope.Key(), path).Office.Ready })
	tab := view.deps.Layout.SidePane(scope.Key()).Tabs[0]
	waitPDFView(t, "Word bitmap", func() bool {
		tester.Frame()
		return view.officeRuntime(tab.ID).word != nil && len(view.officeRuntime(tab.ID).word.bitmaps) > 0
	})
	return view, tester, scope, preview, tab
}

func TestWordNativeSelectionAcrossPagesAndCopy(t *testing.T) {
	view, tester, _, _, tab := setupWordWorkbench(t)
	first, ok := tester.Find("Word 第 1 页")
	if !ok {
		t.Fatal("Word page1 missing")
	}
	second, ok := tester.Find("Word 第 2 页")
	if !ok {
		t.Fatal("Word page2 missing")
	}
	tester.Press(first.X+12, first.Y+15)
	tester.Move(second.X+24, second.Y+15)
	tester.Release(second.X+24, second.Y+15)
	tester.Frame()
	if !tester.Focused("Word 文档") {
		t.Fatal("Word文档未获得焦点")
	}
	tester.Key(ui.Cmd, ui.KeyC)
	tester.Frame()
	if got := tester.Clipboard(); got != "中文😀\n下一" {
		t.Fatalf("跨页Unicode复制=%q selection=%+v", got, view.officeRuntime(tab.ID).word.selection)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Command("copy")
	if got := tester.Clipboard(); got != "中文😀\n下一页" {
		t.Fatalf("全文选择复制=%q", got)
	}
	tester.Key(0, ui.KeyEscape)
	if s := view.officeRuntime(tab.ID).word.selection; s.anchorPage != -1 {
		t.Fatalf("Escape未清选区:%+v", s)
	}
}

func TestWordEscapeCancelsPressBeforeRelease(t *testing.T) {
	view, tester, _, _, tab := setupWordWorkbench(t)
	first, ok := tester.Find("Word 第 1 页")
	if !ok {
		t.Fatal("Word page1 missing")
	}
	// 按下链接后 Escape 取消手势；松手不能被解释为点击打开外链。
	tester.Press(first.X+70, first.Y+48)
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	tester.Release(first.X+70, first.Y+48)
	tester.Frame()
	if got := tester.OpenedURLs(); len(got) != 0 {
		t.Fatalf("取消的手势仍打开链接: %v", got)
	}
	if s := view.officeRuntime(tab.ID).word.selection; s.anchorPage != -1 || s.dragging {
		t.Fatalf("Escape 未清掉进行中的手势: %+v", s)
	}
}

func TestWordNativeLinksScrollingAndRelease(t *testing.T) {
	view, tester, scope, preview, tab := setupWordWorkbench(t)
	tester.SetSize(1200, 600)
	tester.Frame()
	first, ok := tester.Find("Word 第 1 页")
	if !ok {
		t.Fatal("Word page1 missing")
	}
	tester.ClickAt(first.X+70, first.Y+48)
	tester.Frame()
	if got := tester.OpenedURLs(); len(got) != 1 || got[0] != "https://example.com/docs" {
		t.Fatalf("安全外链=%v", got)
	}
	tester.ClickAt(first.X+70, first.Y+68)
	tester.Frame()
	runtime := view.officeRuntime(tab.ID).word
	if runtime.scroll.Y <= 0 {
		t.Fatal("内部锚点未滚动")
	}
	tester.Key(0, ui.KeyHome)
	tester.Frame()
	if runtime.scroll.Y != 0 {
		t.Fatalf("Home scroll=%v", runtime.scroll.Y)
	}
	tester.Key(0, ui.KeyEnd)
	tester.Frame()
	if runtime.scroll.Y != runtime.scroll.MaxY {
		t.Fatal("End未滚到末尾")
	}
	view.closeSidePaneTab(scope.Key(), tab.ID, false)
	if _, ok := view.state.preview.office[tab.ID]; ok {
		t.Fatal("关闭tab未释放Wordruntime")
	}
	if preview.View(scope.Key(), tab.SourcePath).Path != "" {
		t.Fatal("关闭tab未释放Wordmodel")
	}
}
