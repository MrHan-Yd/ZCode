package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func presentationTestPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func presentationTestModel() contracts.PptxModel {
	pages := make([]contracts.PptxPageInfo, 0, 2)
	for index := 0; index < 2; index++ {
		pages = append(pages, contracts.PptxPageInfo{
			Index: index, SlidePart: "ppt/slides/slide" + string(rune('1'+index)) + ".xml",
			Elements: []contracts.PptxElement{{
				SlideIndex: index, SlidePart: "ppt/slides/slide" + string(rune('1'+index)) + ".xml",
				NodeID: "2", NodeName: "Title", NodeType: contracts.PptxElementShape,
				Text: "标题", Bounds: contracts.PptxBounds{X: 0, Y: 0, Width: 100, Height: 40}, ZIndex: 0,
			}},
		})
	}
	return contracts.PptxModel{Kind: "pptx", Width: 960, Height: 540, Pages: pages}
}

type presentationTestDoc struct {
	model   contracts.PptxModel
	mu      sync.Mutex
	renders []struct {
		index int
		scale float64
	}
	thumbs  []int
	render  func(context.Context, int, float64) (contracts.PptxPageRender, error)
	export  func(context.Context) ([]byte, error)
	closed  chan struct{}
	once    sync.Once
	pngData []byte
}

func (d *presentationTestDoc) Model() contracts.PptxModel { return d.model }

func (d *presentationTestDoc) RenderPage(ctx context.Context, index int, scale float64) (contracts.PptxPageRender, error) {
	d.mu.Lock()
	d.renders = append(d.renders, struct {
		index int
		scale float64
	}{index, scale})
	fn := d.render
	d.mu.Unlock()
	if fn != nil {
		return fn(ctx, index, scale)
	}
	width, height := 96, 54
	return contracts.PptxPageRender{Index: index, Width: width, Height: height, Scale: scale,
		PNG: d.pngData, Chars: []contracts.PDFCharBox{{Rune: '标', Left: 0, Top: 0, Right: 8, Bottom: 8}}}, nil
}

func (d *presentationTestDoc) RenderThumbnail(ctx context.Context, index int, scale float64) (contracts.PptxPageRender, error) {
	d.mu.Lock()
	d.thumbs = append(d.thumbs, index)
	d.mu.Unlock()
	return contracts.PptxPageRender{Index: index, Width: 96, Height: 54, Scale: scale, PNG: d.pngData}, nil
}

func (d *presentationTestDoc) ExportPDF(context.Context) ([]byte, error) {
	if d.export != nil {
		return d.export(context.Background())
	}
	return []byte("%PDF-1.4 test"), nil
}

func (d *presentationTestDoc) Close() { d.once.Do(func() { close(d.closed) }) }

type presentationTestEngine struct {
	open func(context.Context, ports.PresentationSource) (ports.PresentationDocument, error)
}

func (e presentationTestEngine) OpenPresentation(ctx context.Context, source ports.PresentationSource) (ports.PresentationDocument, error) {
	return e.open(ctx, source)
}

type presentationTestSaver struct {
	mu       sync.Mutex
	name     string
	data     []byte
	canceled bool
	err      error
}

func (s *presentationTestSaver) SavePDF(_ context.Context, name string, data []byte) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.name, s.data = name, append([]byte(nil), data...)
	if s.err != nil || s.canceled {
		return "", s.canceled, s.err
	}
	return "/tmp/" + name, false, nil
}

func TestPresentationLoadsRendersZoomThumbnailAndExport(t *testing.T) {
	scope := fileTreeTestScope()
	data := bytes.Repeat([]byte("pptx"), 50000)
	source := &pdfTestSource{data: data, size: int64(len(data))}
	model := presentationTestModel()
	doc := &presentationTestDoc{model: model, closed: make(chan struct{}), pngData: presentationTestPNG(t, 96, 54)}
	engine := presentationTestEngine{open: func(_ context.Context, input ports.PresentationSource) (ports.PresentationDocument, error) {
		if !bytes.Equal(input.Data, data) {
			t.Errorf("授权字节未完整传递")
		}
		return doc, nil
	}}
	saver := &presentationTestSaver{}
	c := NewFilePreviewController(source, nil, nil, nil, nil)
	c.SetPresentationEngine(engine)
	c.SetPresentationPDFSaver(saver)
	defer c.Close()
	if !c.Open(scope, "/w/deck.pptx", 0) {
		t.Fatal("PPTX 打开未被接纳")
	}
	waitPDF(t, "PPTX ready", func() bool { return c.View(scope.Key(), "/w/deck.pptx").Presentation.Ready })
	waitPDF(t, "PPTX first render", func() bool {
		return len(c.View(scope.Key(), "/w/deck.pptx").Presentation.PageRender.PNG) > 0
	})
	view := c.View(scope.Key(), "/w/deck.pptx").Presentation
	if view.Page != 1 || view.ZoomPercent != 100 || view.Model.Pages[0].SlidePart == "" {
		t.Fatalf("初始快照异常: %+v", view)
	}
	if strings.TrimSpace(view.SourceFingerprint) == "" {
		t.Fatal("缺少来源指纹")
	}

	if !c.SetPresentationPage(scope.Key(), "/w/deck.pptx", 2) {
		t.Fatal("切页失败")
	}
	waitPDF(t, "PPTX second page", func() bool {
		v := c.View(scope.Key(), "/w/deck.pptx").Presentation
		return v.Page == 2 && v.PageRender.Index == 1 && len(v.PageRender.PNG) > 0
	})
	if !c.SetPresentationZoom(scope.Key(), "/w/deck.pptx", 150) {
		t.Fatal("缩放失败")
	}
	waitPDF(t, "PPTX zoom render", func() bool {
		doc.mu.Lock()
		defer doc.mu.Unlock()
		if len(doc.renders) == 0 {
			return false
		}
		last := doc.renders[len(doc.renders)-1]
		return last.scale == contracts.PptxPixelScale(150, model.Width, model.Height)
	})
	doc.mu.Lock()
	last := doc.renders[len(doc.renders)-1]
	doc.mu.Unlock()
	if last.scale != contracts.PptxPixelScale(150, model.Width, model.Height) {
		t.Fatalf("渲染倍率 = %v", last.scale)
	}

	if !c.RequestPresentationThumbnail(scope.Key(), "/w/deck.pptx", 0, 0.2) {
		t.Fatal("缩略图请求失败")
	}
	waitPDF(t, "PPTX thumbnail", func() bool {
		_, ok := c.View(scope.Key(), "/w/deck.pptx").Presentation.Thumbnails[0]
		return ok
	})
	if !c.ExportPresentationPDF(scope.Key(), "/w/deck.pptx") {
		t.Fatal("导出未开始")
	}
	waitPDF(t, "PPTX export", func() bool {
		v := c.View(scope.Key(), "/w/deck.pptx").Presentation
		return !v.Exporting && v.ExportNotice != ""
	})
	saver.mu.Lock()
	name, saved := saver.name, string(saver.data)
	saver.mu.Unlock()
	if name != "deck.pdf" || !strings.HasPrefix(saved, "%PDF-") {
		t.Fatalf("保存结果 name=%q data=%q", name, saved)
	}

	c.ClosePreview(scope.Key(), "/w/deck.pptx")
	select {
	case <-doc.closed:
	case <-time.After(time.Second):
		t.Fatal("PPTX 文档未释放")
	}
}

func TestPresentationWatchReloadsAndRetriesIncompleteWrite(t *testing.T) {
	scope := fileTreeTestScope()
	data := bytes.Repeat([]byte("pptx"), 20000)
	source := &pdfTestSource{data: data, size: int64(len(data))}
	model := presentationTestModel()
	first := &presentationTestDoc{model: model, closed: make(chan struct{}), pngData: presentationTestPNG(t, 96, 54)}
	second := &presentationTestDoc{model: model, closed: make(chan struct{}), pngData: presentationTestPNG(t, 96, 54)}
	var mu sync.Mutex
	calls := 0
	engine := presentationTestEngine{open: func(_ context.Context, _ ports.PresentationSource) (ports.PresentationDocument, error) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		switch n {
		case 1:
			return first, nil
		case 2:
			// 模拟 watch 触发时文件仍在写入：读取完整性检查失败后应自动重试。
			return nil, errors.New("PPTX 文件在读取过程中发生变化")
		default:
			return second, nil
		}
	}}
	watcher := newFakeTreeWatcher()
	c := NewFilePreviewController(source, nil, nil, nil, nil)
	c.SetPresentationEngine(engine)
	c.SetFileWatcher(watcher)
	defer c.Close()
	c.Open(scope, "/w/watch.pptx", 0)
	waitPDF(t, "PPTX watch ready", func() bool {
		return c.View(scope.Key(), "/w/watch.pptx").Presentation.Ready
	})
	select {
	case <-watcher.subscribed:
	case <-time.After(time.Second):
		t.Fatal("PPTX 未订阅目录 watch")
	}
	watcher.emit(t, "/w")
	waitPDF(t, "watch 重试成功", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return calls >= 3
	})
	waitPDF(t, "重试后 ready", func() bool {
		return c.View(scope.Key(), "/w/watch.pptx").Presentation.Ready
	})
	mu.Lock()
	total := calls
	mu.Unlock()
	if total < 3 {
		t.Fatalf("未执行重试: %d", total)
	}
	c.ClosePreview(scope.Key(), "/w/watch.pptx")
	waitPDF(t, "watch 释放", func() bool { return watcher.watchedCount() == 0 })
}

func TestPresentationReferenceNavigatesAndDetectsChangedSource(t *testing.T) {
	scope := fileTreeTestScope()
	data := []byte("pptx")
	source := &pdfTestSource{data: data, size: int64(len(data))}
	doc := &presentationTestDoc{model: presentationTestModel(), closed: make(chan struct{}), pngData: presentationTestPNG(t, 96, 54)}
	opened := make(chan struct{}, 1)
	engine := presentationTestEngine{open: func(_ context.Context, _ ports.PresentationSource) (ports.PresentationDocument, error) {
		select {
		case opened <- struct{}{}:
		default:
		}
		return doc, nil
	}}
	c := NewFilePreviewController(source, nil, nil, nil, nil)
	c.SetPresentationEngine(engine)
	defer c.Close()
	fingerprint := "sha256:" + strings.Repeat("b", 64)
	if !c.OpenPresentationReference(scope, "/w/ref.pptx", 1, fingerprint) {
		t.Fatal("引用打开未被接纳")
	}
	<-opened
	waitPDF(t, "引用页就绪", func() bool {
		v := c.View(scope.Key(), "/w/ref.pptx").Presentation
		return v.Ready && v.Page == 2 && v.ReferencePage == 2
	})
	if !c.View(scope.Key(), "/w/ref.pptx").Presentation.ReferenceChanged {
		t.Fatal("来源指纹变化未提示")
	}
}
