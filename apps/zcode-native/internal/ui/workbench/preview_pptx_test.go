package workbench

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type pptxTestDocument struct {
	model    contracts.PptxModel
	pagePNG  []byte
	thumbPNG []byte
	closed   chan struct{}
	once     sync.Once
	mu       sync.Mutex
	renders  []int
}

func (d *pptxTestDocument) Model() contracts.PptxModel { return d.model }

func (d *pptxTestDocument) RenderPage(_ context.Context, index int, scale float64) (contracts.PptxPageRender, error) {
	d.mu.Lock()
	d.renders = append(d.renders, index)
	d.mu.Unlock()
	chars := []contracts.PDFCharBox{
		{Rune: '标', Left: 10, Top: 10, Right: 20, Bottom: 24},
		{Rune: '题', Left: 20, Top: 10, Right: 30, Bottom: 24},
		{Rune: '内', Left: 30, Top: 10, Right: 40, Bottom: 24},
		{Rune: '容', Left: 40, Top: 10, Right: 50, Bottom: 24},
	}
	if index == 1 {
		chars = []contracts.PDFCharBox{{Rune: '二', Left: 10, Top: 10, Right: 20, Bottom: 24}}
	}
	return contracts.PptxPageRender{Index: index, Width: 96, Height: 54, Scale: scale,
		PNG: d.pagePNG, Chars: chars,
		Links: []contracts.PptxLink{{Left: 60, Top: 40, Right: 100, Bottom: 56, Href: "https://example.com/nd27"}}}, nil
}

func (d *pptxTestDocument) RenderThumbnail(_ context.Context, index int, scale float64) (contracts.PptxPageRender, error) {
	return contracts.PptxPageRender{Index: index, Width: 96, Height: 54, Scale: scale, PNG: d.thumbPNG}, nil
}

func (d *pptxTestDocument) ExportPDF(context.Context) ([]byte, error) {
	return []byte("%PDF-1.4 native test"), nil
}

func (d *pptxTestDocument) Close() { d.once.Do(func() { close(d.closed) }) }

type pptxTestEngine struct{ doc *pptxTestDocument }

func (e pptxTestEngine) OpenPresentation(context.Context, ports.PresentationSource) (ports.PresentationDocument, error) {
	return e.doc, nil
}

type pptxTestSaver struct {
	mu   sync.Mutex
	name string
	data []byte
}

func (s *pptxTestSaver) SavePDF(_ context.Context, name string, data []byte) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.name, s.data = name, append([]byte(nil), data...)
	return "/tmp/" + name, false, nil
}

func setupPptxWorkbench(t *testing.T) (*View, *ui.Tester, contracts.WorkspaceScope, *app.FilePreviewController,
	*pptxTestDocument, contracts.SidePaneTab) {
	t.Helper()
	var pagePNG, thumbPNG bytes.Buffer
	if err := png.Encode(&pagePNG, image.NewRGBA(image.Rect(0, 0, 96, 54))); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&thumbPNG, image.NewRGBA(image.Rect(0, 0, 96, 54))); err != nil {
		t.Fatal(err)
	}
	element := contracts.PptxElement{SlideIndex: 0, SlidePart: "ppt/slides/slide1.xml",
		NodeID: "2", NodeName: "Title", NodeType: contracts.PptxElementShape, Text: "标题内容",
		Bounds: contracts.PptxBounds{X: 0, Y: 0, Width: 120, Height: 60}, ZIndex: 0}
	second := element
	second.SlideIndex = 1
	second.SlidePart = "ppt/slides/slide2.xml"
	second.Text = "第二页"
	doc := &pptxTestDocument{
		model: contracts.PptxModel{Kind: "pptx", Width: 960, Height: 540, Pages: []contracts.PptxPageInfo{
			{Index: 0, SlidePart: "ppt/slides/slide1.xml", Elements: []contracts.PptxElement{element}},
			{Index: 1, SlidePart: "ppt/slides/slide2.xml", Elements: []contracts.PptxElement{second}},
		}},
		pagePNG: pagePNG.Bytes(), thumbPNG: thumbPNG.Bytes(), closed: make(chan struct{}),
	}
	scope := contracts.WorkspaceScope{WorkspacePath: draftTestWorkspace, WorkspacePurpose: contracts.WorkspacePurposeProject}
	path := scope.WorkspacePath + "/deck.pptx"
	source := &fileBrowserTestSource{pdfs: map[string][]byte{path: []byte("pptx test bytes")}}
	deps := testDeps()
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatal(err)
	}
	preview := app.NewFilePreviewController(source, nil, nil, nil, nil)
	preview.SetPresentationEngine(pptxTestEngine{doc: doc})
	preview.SetPresentationPDFSaver(&pptxTestSaver{})
	t.Cleanup(preview.Close)
	deps.Preview = preview
	view := New(deps)
	tester := ui.NewTester(view.Content, 1200, 1000)
	view.openFilePreview(scope, path, 0)
	tab := contracts.SidePaneTab{}
	waitPDFView(t, "PPTX ready", func() bool {
		tester.Frame()
		tabs := view.deps.Layout.SidePane(scope.Key()).Tabs
		if len(tabs) == 0 {
			return false
		}
		tab = tabs[0]
		return preview.View(scope.Key(), path).Presentation.Ready &&
			len(preview.View(scope.Key(), path).Presentation.PageRender.PNG) > 0 &&
			view.pptxRuntime(tab.ID).viewport.W > 0
	})
	// 尺寸在 viewport 首次非零后的下一帧才收敛；补两帧让页面按实际可用宽度排版。
	tester.Frame()
	tester.Frame()
	return view, tester, scope, preview, doc, tab
}

func TestPptxSelectionCopyAndPageNavigation(t *testing.T) {
	view, tester, scope, preview, _, tab := setupPptxWorkbench(t)
	page, ok := tester.Find("PPTX 第 1 页")
	if !ok {
		t.Fatalf("PPTX 页面缺失: %v", tester.Texts())
	}
	scaleX := page.W / 960
	scaleY := page.H / 540
	tester.Press(page.X+float32(12*scaleX), page.Y+float32(16*scaleY))
	tester.Move(page.X+float32(48*scaleX), page.Y+float32(16*scaleY))
	tester.Release(page.X+float32(48*scaleX), page.Y+float32(16*scaleY))
	tester.Frame()
	tester.Key(ui.Cmd, ui.KeyC)
	tester.Frame()
	if got := tester.Clipboard(); got != "标题内容" {
		t.Fatalf("PPTX 复制=%q selection=%+v", got, view.pptxRuntime(tab.ID).selection)
	}
	if err := tester.Click("下一页"); err != nil {
		t.Fatal(err)
	}
	waitPDFView(t, "PPTX 第二页", func() bool {
		tester.Frame()
		return preview.View(scope.Key(), tab.SourcePath).Presentation.Page == 2
	})
	if _, ok := tester.Find("PPTX 第 2 页"); !ok {
		t.Fatalf("第二页未渲染: %v", tester.Texts())
	}
}

func TestPptxElementSelectionAddsReferenceAndExports(t *testing.T) {
	view, tester, scope, preview, _, tab := setupPptxWorkbench(t)
	if err := tester.Click("元素选取"); err != nil {
		t.Fatalf("选择模式入口缺失: %v", err)
	}
	page, ok := tester.Find("PPTX 第 1 页")
	if !ok {
		t.Fatal("PPTX 页面缺失")
	}
	scaleX := page.W / 960
	scaleY := page.H / 540
	tester.Press(page.X+float32(60*scaleX), page.Y+float32(30*scaleY))
	tester.Release(page.X+float32(60*scaleX), page.Y+float32(30*scaleY))
	tester.Frame()
	runtime := view.pptxRuntime(tab.ID)
	if runtime.selected == nil || runtime.selected.NodeID != "2" {
		t.Fatalf("元素未选中: %+v", runtime.selected)
	}
	if err := tester.Click("AI 编辑"); err != nil {
		t.Fatalf("AI 编辑入口缺失: %v", err)
	}
	if err := tester.Click("加入对话"); err != nil {
		t.Fatalf("加入对话入口缺失: %v text=%v", err, tester.Texts())
	}
	tester.Frame()
	draftScope := contracts.NewDraftScope(contracts.PaneWorkspaceScope{WorkspacePath: scope.WorkspacePath}, "")
	draft := view.deps.Drafts.Snapshot(draftScope)
	if len(draft.References) != 1 || draft.References[0].Kind != contracts.ReferenceKindPptxElement {
		t.Fatalf("元素引用未写入草稿: %+v", draft.References)
	}
	if draft.References[0].Context.ElementID != "2" || draft.References[0].Context.SourcePath == "" {
		t.Fatalf("引用身份错误: %+v", draft.References[0].Context)
	}
	if err := tester.Click("导出 PDF"); err != nil {
		t.Fatalf("导出入口缺失: %v", err)
	}
	waitPDFView(t, "PPTX 导出完成", func() bool {
		tester.Frame()
		v := preview.View(scope.Key(), tab.SourcePath).Presentation
		return !v.Exporting && v.ExportNotice != ""
	})
}
