package workbench

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type pdfViewTestDoc struct {
	mu        sync.Mutex
	pages     int
	renders   int
	closed    chan struct{}
	closeOnce sync.Once
}

func newPDFViewTestDoc(pages int) *pdfViewTestDoc {
	return &pdfViewTestDoc{pages: pages, closed: make(chan struct{})}
}

func (d *pdfViewTestDoc) PageCount() int { return d.pages }

func (d *pdfViewTestDoc) PageInfo(_ context.Context, page int) (contracts.PDFPageInfo, error) {
	return contracts.PDFPageInfo{Index: page, WidthPoints: 200, HeightPoints: 300}, nil
}

func (d *pdfViewTestDoc) RenderPage(_ context.Context, page int, scale float64) (contracts.PDFPageBitmap, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.renders++
	return contracts.PDFPageBitmap{
		Page: page, Width: 8, Height: 8, Stride: 32, Pix: make([]byte, 32*8), Scale: scale,
	}, nil
}

func (d *pdfViewTestDoc) PageText(_ context.Context, page int) (contracts.PDFTextPage, error) {
	return contracts.PDFTextPage{Page: page, Chars: []contracts.PDFCharBox{
		{Rune: 'H', Left: 10, Top: 10, Right: 20, Bottom: 24},
		{Rune: 'i', Left: 20, Top: 10, Right: 25, Bottom: 24},
	}}, nil
}

func (d *pdfViewTestDoc) PageLinks(context.Context, int) ([]contracts.PDFLink, error) {
	return []contracts.PDFLink{{Left: 10, Top: 40, Right: 80, Bottom: 60, URI: "https://example.com"}}, nil
}

func (d *pdfViewTestDoc) Close() {
	d.closeOnce.Do(func() { close(d.closed) })
}

func (d *pdfViewTestDoc) renderCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.renders
}

type pdfViewTestEngine struct {
	doc     *pdfViewTestDoc
	openErr error
}

func (e *pdfViewTestEngine) Open(context.Context, ports.PDFSource) (ports.PDFDocument, error) {
	if e.openErr != nil {
		return nil, e.openErr
	}
	if e.doc == nil {
		return nil, ports.ErrPDFEngineUnavailable
	}
	return e.doc, nil
}

func setupPDFPreview(t *testing.T, engine ports.PDFEngine) (*View, *ui.Tester, contracts.WorkspaceScope, *fileBrowserTestSource, *app.FilePreviewController) {
	t.Helper()
	source := &fileBrowserTestSource{
		dirs:   map[string][]contracts.FileNode{},
		texts:  map[string]string{},
		images: map[string]contracts.FileMediaPreview{},
		pdfs:   map[string][]byte{},
	}
	deps := testDeps()
	scope := contracts.WorkspaceScope{
		WorkspacePath:    draftTestWorkspace,
		WorkspacePurpose: contracts.WorkspacePurposeProject,
	}
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatalf("登记 workspace 失败: %v", err)
	}
	preview := app.NewFilePreviewController(source, nil, engine, nil, nil)
	deps.Preview = preview
	view := New(deps)
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	return view, tester, scope, source, preview
}

func waitPDFView(t *testing.T, what string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待超时：%s", what)
}

func TestPreviewPDFRendersAndNavigates(t *testing.T) {
	doc := newPDFViewTestDoc(3)
	view, tester, scope, source, preview := setupPDFPreview(t, &pdfViewTestEngine{doc: doc})
	defer preview.Close()
	path := scope.WorkspacePath + "/doc.pdf"
	source.pdfs[path] = []byte("%PDF-1.4 fake")
	view.openFilePreview(scope, path, 0)
	waitWorkbenchText(t, tester, "下一页")
	waitWorkbenchText(t, tester, "/ 3")
	tab := view.deps.Layout.SidePane(scope.Key()).Tabs[0]
	if tab.SourceType != contracts.PreviewSourcePDF {
		t.Fatalf("tab source = %q", tab.SourceType)
	}
	waitPDFView(t, "位图缓存", func() bool {
		tester.Frame()
		return view.state.preview.pdfBitmaps[tab.ID] != nil
	})
	if err := tester.Click("下一页"); err != nil {
		t.Fatalf("点击下一页失败: %v", err)
	}
	waitPDFView(t, "第二页", func() bool {
		tester.Frame()
		return preview.ViewSource(scope.Key(), contracts.PreviewSourcePDF, path).PDFPage == 2
	})
	tester.Frame()
	if entry := view.state.preview.pdfBitmaps[tab.ID]; entry == nil || entry.version == 0 {
		t.Fatalf("第二页位图缓存 = %+v", entry)
	}
	if err := tester.Click("放大"); err != nil {
		t.Fatalf("点击放大失败: %v", err)
	}
	waitPDFView(t, "放大到 125%", func() bool {
		tester.Frame()
		return preview.ViewSource(scope.Key(), contracts.PreviewSourcePDF, path).PDFZoom == 1.25
	})
	view.closeSidePaneTab(scope.Key(), tab.ID, false)
	if _, ok := view.state.preview.pdfBitmaps[tab.ID]; ok {
		t.Fatal("关闭标签应移除位图缓存")
	}
	select {
	case <-doc.closed:
	case <-time.After(time.Second):
		t.Fatal("关闭标签应释放文档")
	}
}

func TestPreviewPDFSelectsAndCopiesText(t *testing.T) {
	doc := newPDFViewTestDoc(1)
	view, tester, scope, source, preview := setupPDFPreview(t, &pdfViewTestEngine{doc: doc})
	defer preview.Close()
	path := scope.WorkspacePath + "/select.pdf"
	source.pdfs[path] = []byte("%PDF-1.4 select")
	view.openFilePreview(scope, path, 0)
	waitWorkbenchText(t, tester, "下一页")
	tester.Frame()
	rect, ok := tester.Find("PDF 页面")
	if !ok {
		t.Fatal("未找到 PDF 页面元素")
	}
	// 字符 H/i 位于页面点 (10,10)-(25,24)；100% 倍率下与 DIP 同尺度。
	tester.Press(rect.X+12, rect.Y+15)
	tester.Move(rect.X+24, rect.Y+15)
	tester.Release(rect.X+24, rect.Y+15)
	tester.Frame()
	tab := view.deps.Layout.SidePane(scope.Key()).Tabs[0]
	selection := view.state.preview.pdfSelection[tab.ID]
	if selection == nil || selection.anchor < 0 || selection.focus < 0 {
		t.Fatalf("拖选未生效: selection=%+v rect=%+v", selection, rect)
	}
	if !tester.Focused("PDF 页面") {
		t.Fatal("PDF 页面未获得焦点")
	}
	tester.Key(ui.Cmd, ui.KeyC)
	tester.Frame()
	if got := tester.Clipboard(); got != "Hi" {
		t.Fatalf("复制文本 = %q, want Hi", got)
	}
}

func TestPreviewPDFOpensLinkOnClick(t *testing.T) {
	doc := newPDFViewTestDoc(1)
	view, tester, scope, source, preview := setupPDFPreview(t, &pdfViewTestEngine{doc: doc})
	defer preview.Close()
	path := scope.WorkspacePath + "/link.pdf"
	source.pdfs[path] = []byte("%PDF-1.4 link")
	view.openFilePreview(scope, path, 0)
	waitWorkbenchText(t, tester, "下一页")
	tester.Frame()
	rect, ok := tester.Find("PDF 页面")
	if !ok {
		t.Fatal("未找到 PDF 页面元素")
	}
	// 链接矩形位于页面点 (10,40)-(80,60)。
	tester.Press(rect.X+20, rect.Y+50)
	tester.Release(rect.X+20, rect.Y+50)
	tester.Frame()
	urls := tester.OpenedURLs()
	if len(urls) != 1 || urls[0] != "https://example.com" {
		t.Fatalf("打开链接 = %v", urls)
	}
}

func TestPreviewPDFEngineUnavailable(t *testing.T) {
	view, tester, scope, source, preview := setupPDFPreview(t, &pdfViewTestEngine{openErr: ports.ErrPDFEngineUnavailable})
	defer preview.Close()
	path := scope.WorkspacePath + "/doc.pdf"
	source.pdfs[path] = []byte("%PDF-1.4 fake")
	view.openFilePreview(scope, path, 0)
	waitWorkbenchText(t, tester, "PDF 引擎未安装，请先运行 scripts/native/fetch-pdfium.sh。")
}
