package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type officeTestDoc struct {
	model  contracts.OfficeModel
	read   func(context.Context, int) (contracts.OfficeSheet, error)
	render func(context.Context, int) (contracts.OfficePageRender, error)
	closed chan struct{}
	once   sync.Once
}

func (d *officeTestDoc) Model() contracts.OfficeModel { return d.model }
func (d *officeTestDoc) ReadSheet(ctx context.Context, index int) (contracts.OfficeSheet, error) {
	return d.read(ctx, index)
}
func (d *officeTestDoc) RenderPage(ctx context.Context, index int) (contracts.OfficePageRender, error) {
	return d.render(ctx, index)
}
func (d *officeTestDoc) Close() { d.once.Do(func() { close(d.closed) }) }

type officeTestEngine struct {
	open func(context.Context, ports.OfficeSource) (ports.OfficeDocument, error)
}

func (e officeTestEngine) Open(ctx context.Context, source ports.OfficeSource) (ports.OfficeDocument, error) {
	return e.open(ctx, source)
}

func newOfficeWordDoc() *officeTestDoc {
	return &officeTestDoc{model: contracts.OfficeModel{Kind: contracts.OfficeDOCX, Pages: []contracts.OfficePageInfo{{Index: 0, Width: 794, Height: 1123}}}, closed: make(chan struct{})}
}
func officeTestSheet(index int) contracts.OfficeSheet {
	return contracts.OfficeSheet{Index: index, Name: "Sheet", Rows: 1, Columns: 1, ColumnWidths: []float64{80}, RowHeights: []float64{24},
		Cells: []contracts.OfficeCell{{Row: 0, Column: 0, Text: "99.00", Formula: "SUM(A1:A2)", Style: contracts.OfficeCellStyle{FontSize: 14}}}}
}

func TestOfficeLoadsAuthorizedBytesAndReleases(t *testing.T) {
	scope := fileTreeTestScope()
	data := bytes.Repeat([]byte("office"), 100000)
	source := &pdfTestSource{data: data, size: int64(len(data))}
	doc := newOfficeWordDoc()
	engine := officeTestEngine{open: func(_ context.Context, s ports.OfficeSource) (ports.OfficeDocument, error) {
		if s.Kind != contracts.OfficeDOCX || !bytes.Equal(s.Data, data) {
			t.Errorf("授权字节未完整传递")
		}
		return doc, nil
	}}
	c := NewFilePreviewController(source, nil, nil, nil, nil)
	c.SetOfficeEngine(engine)
	defer c.Close()
	c.Open(scope, "/w/file.docx", 0)
	waitPDF(t, "Office ready", func() bool { return c.View(scope.Key(), "/w/file.docx").Office.Ready })
	source.mu.Lock()
	reads := source.ranges
	source.mu.Unlock()
	if reads < 2 {
		t.Fatal("Office应按Host公开范围读取")
	}
	c.ClosePreview(scope.Key(), "/w/file.docx")
	select {
	case <-doc.closed:
	case <-time.After(time.Second):
		t.Fatal("文档未释放")
	}
}

func TestOfficeCloseCancelsOpenAndRejectsLateDocument(t *testing.T) {
	scope := fileTreeTestScope()
	source := &pdfTestSource{data: []byte("docx"), size: 4}
	doc := newOfficeWordDoc()
	entered := make(chan struct{})
	release := make(chan struct{})
	cancelled := make(chan struct{})
	engine := officeTestEngine{open: func(ctx context.Context, _ ports.OfficeSource) (ports.OfficeDocument, error) {
		close(entered)
		<-ctx.Done()
		close(cancelled)
		<-release
		return doc, nil
	}}
	c := NewFilePreviewController(source, nil, nil, nil, nil)
	c.SetOfficeEngine(engine)
	defer c.Close()
	c.Open(scope, "/w/late.docx", 0)
	<-entered
	c.ClosePreview(scope.Key(), "/w/late.docx")
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("关闭未取消引擎open")
	}
	close(release)
	select {
	case <-doc.closed:
	case <-time.After(time.Second):
		t.Fatal("迟到租约未关闭")
	}
	if got := c.View(scope.Key(), "/w/late.docx"); got.Path != "" {
		t.Fatal("迟到open恢复了关闭标签")
	}
}

func TestOfficeReloadRejectsOldOpen(t *testing.T) {
	scope := fileTreeTestScope()
	source := &pdfTestSource{data: []byte("docx"), size: 4}
	first, second := newOfficeWordDoc(), newOfficeWordDoc()
	entered := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	calls := 0
	engine := officeTestEngine{open: func(_ context.Context, _ ports.OfficeSource) (ports.OfficeDocument, error) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			close(entered)
			<-release
			return first, nil
		}
		return second, nil
	}}
	c := NewFilePreviewController(source, nil, nil, nil, nil)
	c.SetOfficeEngine(engine)
	defer c.Close()
	c.Open(scope, "/w/reload.docx", 0)
	<-entered
	c.Reload(scope.Key(), "/w/reload.docx")
	waitPDF(t, "second open", func() bool { return c.View(scope.Key(), "/w/reload.docx").Office.Ready })
	close(release)
	select {
	case <-first.closed:
	case <-time.After(time.Second):
		t.Fatal("旧打开租约未释放")
	}
	c.mu.Lock()
	actual := c.previews[previewKey(scope.Key(), contracts.PreviewSourceOffice, "/w/reload.docx")].office.document
	c.mu.Unlock()
	if actual != second {
		t.Fatal("旧open覆盖新文档")
	}
}

func TestOfficeSheetChangeRejectsLateSheet(t *testing.T) {
	scope := fileTreeTestScope()
	source := &pdfTestSource{data: []byte("xlsx"), size: 4}
	entered, release := make(chan struct{}), make(chan struct{})
	doc := &officeTestDoc{closed: make(chan struct{}), model: contracts.OfficeModel{Kind: contracts.OfficeExcel, Sheets: []contracts.OfficeSheetInfo{{Index: 0, Name: "One", Rows: 1, Columns: 1}, {Index: 1, Name: "Two", Rows: 1, Columns: 1}}},
		read: func(_ context.Context, index int) (contracts.OfficeSheet, error) {
			if index == 0 {
				close(entered)
				<-release
			}
			return officeTestSheet(index), nil
		}}
	c := NewFilePreviewController(source, nil, nil, nil, nil)
	c.SetOfficeEngine(officeTestEngine{open: func(context.Context, ports.OfficeSource) (ports.OfficeDocument, error) { return doc, nil }})
	defer c.Close()
	c.Open(scope, "/w/sheet.xlsx", 0)
	<-entered
	if !c.SetOfficeSheet(scope.Key(), "/w/sheet.xlsx", 1) {
		t.Fatal("切sheet失败")
	}
	waitPDF(t, "second sheet", func() bool {
		v := c.View(scope.Key(), "/w/sheet.xlsx").Office
		return v.Sheet != nil && v.Sheet.Index == 1
	})
	close(release)
	waitPDF(t, "late finish", func() bool {
		v := c.View(scope.Key(), "/w/sheet.xlsx").Office
		return v.Sheet != nil && v.ActiveSheet == 1 && v.Sheet.Index == 1
	})
}

func TestOfficePageRenderAndCancellation(t *testing.T) {
	scope := fileTreeTestScope()
	source := &pdfTestSource{data: []byte("docx"), size: 4}
	doc := newOfficeWordDoc()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	doc.render = func(context.Context, int) (contracts.OfficePageRender, error) {
		return contracts.OfficePageRender{Index: 0, Width: 4, Height: 4, PNG: buffer.Bytes()}, nil
	}
	c := NewFilePreviewController(source, nil, nil, nil, nil)
	c.SetOfficeEngine(officeTestEngine{open: func(context.Context, ports.OfficeSource) (ports.OfficeDocument, error) { return doc, nil }})
	defer c.Close()
	c.Open(scope, "/w/page.docx", 0)
	waitPDF(t, "ready", func() bool { return c.View(scope.Key(), "/w/page.docx").Office.Ready })
	if !c.RequestOfficePage(scope.Key(), "/w/page.docx", 0) {
		t.Fatal("请求页失败")
	}
	waitPDF(t, "render", func() bool { return len(c.View(scope.Key(), "/w/page.docx").Office.PageRenders) > 0 })
	if c.RequestOfficePage(scope.Key(), "/w/page.docx", 2) {
		t.Fatal("越界页应拒绝")
	}
}

func TestOfficeFailuresAndReadLimits(t *testing.T) {
	for name, entry := range map[string]struct {
		size   int64
		engine ports.OfficeEngine
		want   contracts.PreviewErrorKind
	}{
		"engine": {4, nil, contracts.PreviewErrorEngine},
		"limit":  {contracts.OfficeMaxFileBytes + 1, officeTestEngine{}, contracts.PreviewErrorTooLarge},
		"corrupt": {4, officeTestEngine{open: func(context.Context, ports.OfficeSource) (ports.OfficeDocument, error) {
			return nil, errors.New("损坏的Office文档")
		}}, contracts.PreviewErrorFailed},
	} {
		t.Run(name, func(t *testing.T) {
			scope := fileTreeTestScope()
			source := &pdfTestSource{data: []byte("docx"), size: entry.size}
			c := NewFilePreviewController(source, nil, nil, nil, nil)
			c.SetOfficeEngine(entry.engine)
			defer c.Close()
			c.Open(scope, "/w/fail.docx", 0)
			waitPDF(t, "failure", func() bool { return c.View(scope.Key(), "/w/fail.docx").Office.ErrorKind == entry.want })
			if c.View(scope.Key(), "/w/fail.docx").Office.Ready {
				t.Fatal("错误不能标ready")
			}
		})
	}
}
