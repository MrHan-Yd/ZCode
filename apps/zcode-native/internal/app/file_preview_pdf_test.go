package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// pdfTestSource 实现 FileBrowserSource + FileRangeSource，供 ND25 控制器测试。
type pdfTestSource struct {
	mu     sync.Mutex
	data   []byte
	size   int64
	ranges int
	reads  []int64
}

func (s *pdfTestSource) ReadDir(context.Context, string, bool) ([]contracts.FileNode, error) {
	return nil, nil
}

func (s *pdfTestSource) StatFile(context.Context, string) (contracts.FileStat, error) {
	return contracts.FileStat{Path: "/w/doc.pdf", Type: "file", Size: s.size}, nil
}

func (s *pdfTestSource) ReadTextFile(context.Context, string, int, int) (contracts.FileTextSlice, error) {
	return contracts.FileTextSlice{}, nil
}

func (s *pdfTestSource) ReadMediaPreview(context.Context, string, int) (contracts.FileMediaPreview, error) {
	return contracts.FileMediaPreview{}, errors.New("unsupported")
}

func (s *pdfTestSource) SearchWorkspaceFiles(context.Context, string, string, string, int) ([]contracts.FileEntry, error) {
	return nil, nil
}

func (s *pdfTestSource) ReadFileRange(_ context.Context, _ string, offset int64, length int) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ranges++
	s.reads = append(s.reads, offset)
	if offset >= int64(len(s.data)) {
		return nil, nil
	}
	end := offset + int64(length)
	if end > int64(len(s.data)) {
		end = int64(len(s.data))
	}
	return append([]byte(nil), s.data[offset:end]...), nil
}

type pdfTestDoc struct {
	mu        sync.Mutex
	pages     int
	info      contracts.PDFPageInfo
	renders   []contracts.PDFPageBitmap
	renderErr error
	closed    chan struct{}
	closeOnce sync.Once
}

func newPDFTestDoc(pages int) *pdfTestDoc {
	return &pdfTestDoc{
		pages:  pages,
		info:   contracts.PDFPageInfo{Index: 0, WidthPoints: 200, HeightPoints: 300},
		closed: make(chan struct{}),
	}
}

func (d *pdfTestDoc) PageCount() int { return d.pages }

func (d *pdfTestDoc) PageInfo(_ context.Context, page int) (contracts.PDFPageInfo, error) {
	info := d.info
	info.Index = page
	return info, nil
}

func (d *pdfTestDoc) RenderPage(_ context.Context, page int, scale float64) (contracts.PDFPageBitmap, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.renderErr != nil {
		return contracts.PDFPageBitmap{}, d.renderErr
	}
	bitmap := contracts.PDFPageBitmap{
		Page: page, Width: 4, Height: 4, Stride: 16, Pix: make([]byte, 16), Scale: scale,
	}
	d.renders = append(d.renders, bitmap)
	return bitmap, nil
}

func (d *pdfTestDoc) PageText(_ context.Context, page int) (contracts.PDFTextPage, error) {
	return contracts.PDFTextPage{Page: page, Chars: []contracts.PDFCharBox{
		{Rune: 'H', Left: 0, Top: 0, Right: 10, Bottom: 10},
		{Rune: 'i', Left: 10, Top: 0, Right: 20, Bottom: 10},
	}}, nil
}

func (d *pdfTestDoc) PageLinks(context.Context, int) ([]contracts.PDFLink, error) {
	return nil, nil
}

func (d *pdfTestDoc) Close() {
	d.closeOnce.Do(func() { close(d.closed) })
}

func (d *pdfTestDoc) renderCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.renders)
}

func (d *pdfTestDoc) lastRender() contracts.PDFPageBitmap {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.renders) == 0 {
		return contracts.PDFPageBitmap{}
	}
	return d.renders[len(d.renders)-1]
}

type pdfTestEngine struct {
	mu       sync.Mutex
	doc      *pdfTestDoc
	openErr  error
	sources  []ports.PDFSource
	openCall chan struct{}
}

func (e *pdfTestEngine) Open(_ context.Context, source ports.PDFSource) (ports.PDFDocument, error) {
	e.mu.Lock()
	e.sources = append(e.sources, source)
	doc, err := e.doc, e.openErr
	opened := e.openCall
	e.mu.Unlock()
	if opened != nil {
		select {
		case opened <- struct{}{}:
		default:
		}
	}
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, errors.New("no document")
	}
	return doc, nil
}

func (e *pdfTestEngine) lastSource() ports.PDFSource {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.sources) == 0 {
		return ports.PDFSource{}
	}
	return e.sources[len(e.sources)-1]
}

func waitPDF(t *testing.T, what string, fn func() bool) {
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

func TestPDFPreviewLoadsSmallFileAndNavigates(t *testing.T) {
	scope := fileTreeTestScope()
	data := []byte("%PDF-1.4 small")
	source := &pdfTestSource{data: data, size: int64(len(data))}
	doc := newPDFTestDoc(3)
	engine := &pdfTestEngine{doc: doc}
	controller := NewFilePreviewController(source, nil, engine, nil, nil)
	defer controller.Close()
	if !controller.OpenSource(scope, contracts.PreviewSourcePDF, "/w/doc.pdf", 0) {
		t.Fatal("打开 PDF 预览失败")
	}
	waitPDF(t, "首次渲染", func() bool {
		view := controller.ViewSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf")
		return view.PDFReady && view.PDFBitmapVersion > 0 && view.PDFBitmap.Page == 0
	})
	opened := engine.lastSource()
	if string(opened.Data) != string(data) || opened.Reader != nil {
		t.Fatalf("小文件应整档读取: %+v", opened)
	}
	view := controller.ViewSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf")
	if view.PDFPage != 1 || view.PDFZoom != 1 || view.PDFPageCount != 3 {
		t.Fatalf("初始状态 = page %d zoom %v count %d", view.PDFPage, view.PDFZoom, view.PDFPageCount)
	}
	if len(view.PDFText.Chars) != 2 || view.PDFText.Chars[0].Rune != 'H' {
		t.Fatalf("文本层 = %+v", view.PDFText.Chars)
	}
	if !controller.SetPDFPage(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf", 9) {
		t.Fatal("切页失败")
	}
	waitPDF(t, "第二页渲染", func() bool {
		view := controller.ViewSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf")
		return view.PDFPage == 3 && view.PDFBitmap.Page == 2
	})
	if !controller.SetPDFZoom(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf", 2) {
		t.Fatal("缩放失败")
	}
	waitPDF(t, "缩放渲染", func() bool {
		view := controller.ViewSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf")
		want := contracts.PDFPixelScale(2, 200, 300)
		return view.PDFZoom == 2 && len(view.PDFBitmap.Pix) > 0 && view.PDFBitmap.Scale == want
	})
	controller.CloseSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf")
	select {
	case <-doc.closed:
	case <-time.After(time.Second):
		t.Fatal("关闭标签后文档未释放")
	}
}

func TestPDFPreviewUsesRangeForLargeFile(t *testing.T) {
	scope := fileTreeTestScope()
	source := &pdfTestSource{data: []byte("%PDF-1.4 large"), size: contracts.PDFFullReadMaxBytes + 1024}
	doc := newPDFTestDoc(1)
	engine := &pdfTestEngine{doc: doc}
	controller := NewFilePreviewController(source, nil, engine, nil, nil)
	defer controller.Close()
	if !controller.OpenSource(scope, contracts.PreviewSourcePDF, "/w/doc.pdf", 0) {
		t.Fatal("打开大 PDF 失败")
	}
	waitPDF(t, "大文件打开", func() bool {
		return controller.ViewSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf").PDFReady
	})
	opened := engine.lastSource()
	if opened.Reader == nil || len(opened.Data) != 0 || opened.Size != source.size {
		t.Fatalf("大文件应走 range: %+v", opened)
	}
}

func TestPDFPreviewReloadKeepsPageAndZoom(t *testing.T) {
	scope := fileTreeTestScope()
	data := []byte("%PDF-1.4 reload")
	source := &pdfTestSource{data: data, size: int64(len(data))}
	doc := newPDFTestDoc(3)
	engine := &pdfTestEngine{doc: doc}
	controller := NewFilePreviewController(source, nil, engine, nil, nil)
	defer controller.Close()
	controller.OpenSource(scope, contracts.PreviewSourcePDF, "/w/doc.pdf", 0)
	waitPDF(t, "首次渲染", func() bool {
		return controller.ViewSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf").PDFReady
	})
	controller.SetPDFPage(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf", 2)
	waitPDF(t, "第二页", func() bool {
		return controller.ViewSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf").PDFPage == 2
	})
	controller.SetPDFZoom(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf", 1.5)
	waitPDF(t, "缩放", func() bool {
		return controller.ViewSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf").PDFZoom == 1.5
	})
	secondDoc := newPDFTestDoc(3)
	engine.mu.Lock()
	engine.doc = secondDoc
	engine.mu.Unlock()
	if !controller.ReloadSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf") {
		t.Fatal("重新加载失败")
	}
	waitPDF(t, "重新加载", func() bool {
		view := controller.ViewSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf")
		return view.PDFReady && view.PDFPage == 2 && view.PDFZoom == 1.5 && view.PDFBitmap.Page == 1
	})
}

func TestPDFPreviewEngineUnavailable(t *testing.T) {
	scope := fileTreeTestScope()
	data := []byte("%PDF-1.4")
	source := &pdfTestSource{data: data, size: int64(len(data))}
	engine := &pdfTestEngine{openErr: ports.ErrPDFEngineUnavailable}
	controller := NewFilePreviewController(source, nil, engine, nil, nil)
	defer controller.Close()
	controller.OpenSource(scope, contracts.PreviewSourcePDF, "/w/doc.pdf", 0)
	waitPDF(t, "引擎错误", func() bool {
		return controller.ViewSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf").PDFErrKind == contracts.PreviewErrorEngine
	})
	view := controller.ViewSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf")
	if view.PDFReady || view.PDFError == "" {
		t.Fatalf("引擎缺失状态 = %+v", view)
	}
}

func TestPDFPreviewWithoutEngineShowsUnavailable(t *testing.T) {
	scope := fileTreeTestScope()
	source := &pdfTestSource{data: []byte("%PDF-1.4"), size: 8}
	controller := NewFilePreviewController(source, nil, nil, nil, nil)
	defer controller.Close()
	controller.OpenSource(scope, contracts.PreviewSourcePDF, "/w/doc.pdf", 0)
	waitPDF(t, "未接线错误", func() bool {
		return controller.ViewSource(scope.Key(), contracts.PreviewSourcePDF, "/w/doc.pdf").PDFErrKind == contracts.PreviewErrorUnsupported
	})
}
