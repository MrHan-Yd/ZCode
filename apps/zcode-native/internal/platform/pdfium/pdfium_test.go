package pdfium

import (
	"context"
	"math"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// 真实 PDFium 测试需要本地 .deps；缺失时跳过而不是伪装通过。
func testEngine(t *testing.T) *Engine {
	t.Helper()
	engine := NewEngine()
	if !engine.Available() {
		t.Skip("未找到 PDFium 动态库；先运行 scripts/native/fetch-pdfium.sh")
	}
	return engine
}

func TestEngineRendersTextAndLinks(t *testing.T) {
	engine := testEngine(t)
	defer engine.Close()
	data := buildTestPDF()
	doc, err := engine.Open(context.Background(), ports.PDFSource{Data: data, Size: int64(len(data))})
	if err != nil {
		t.Fatalf("打开 PDF 失败: %v", err)
	}
	defer doc.Close()
	if doc.PageCount() != 2 {
		t.Fatalf("页数 = %d, want 2", doc.PageCount())
	}
	info, err := doc.PageInfo(context.Background(), 0)
	if err != nil {
		t.Fatalf("页信息失败: %v", err)
	}
	if info.WidthPoints != 200 || info.HeightPoints != 300 || info.Rotation != 0 {
		t.Fatalf("页 1 信息 = %+v", info)
	}
	rotated, err := doc.PageInfo(context.Background(), 1)
	if err != nil {
		t.Fatalf("旋转页信息失败: %v", err)
	}
	if rotated.Rotation != 90 || rotated.WidthPoints != 300 || rotated.HeightPoints != 200 {
		t.Fatalf("旋转页信息 = %+v", rotated)
	}
	bitmap, err := doc.RenderPage(context.Background(), 0, 1)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if err := bitmap.Validate(); err != nil {
		t.Fatalf("位图无效: %v", err)
	}
	nonWhite := 0
	for i := 0; i+3 < len(bitmap.Pix); i += 4 {
		if bitmap.Pix[i] != 0xFF || bitmap.Pix[i+1] != 0xFF || bitmap.Pix[i+2] != 0xFF {
			nonWhite++
		}
	}
	if nonWhite < 50 {
		t.Fatalf("渲染结果几乎全白，非白像素 = %d", nonWhite)
	}
	textPage, err := doc.PageText(context.Background(), 0)
	if err != nil {
		t.Fatalf("提取文本失败: %v", err)
	}
	for _, ch := range textPage.Chars {
		if ch.Left < 0 || ch.Top < 0 || ch.Right > 200 || ch.Bottom > 300 {
			t.Fatalf("文本字符超出页面: %+v", ch)
		}
	}
	selected := contracts.PDFSelectedText(textPage.Chars, 0, len(textPage.Chars)-1)
	if !strings.Contains(selected, "Hello") || !strings.Contains(selected, "PDF") {
		t.Fatalf("文本 = %q, want Hello/PDF", selected)
	}
	links, err := doc.PageLinks(context.Background(), 0)
	if err != nil {
		t.Fatalf("提取链接失败: %v", err)
	}
	found := false
	for _, link := range links {
		if link.URI == "https://example.com/nd25" {
			found = true
			if link.Right <= link.Left || link.Bottom <= link.Top {
				t.Fatalf("链接矩形无效: %+v", link)
			}
			// PDF Rect [20 240 120 270] 在 200×300 页面上应映射到左上原点。
			if math.Abs(link.Left-20) > 1 || math.Abs(link.Top-30) > 1 ||
				math.Abs(link.Right-120) > 1 || math.Abs(link.Bottom-60) > 1 {
				t.Fatalf("链接坐标 = %+v, want 20/30/120/60", link)
			}
		}
	}
	if !found {
		t.Fatalf("未找到 URI 链接: %+v", links)
	}
	for _, link := range links {
		if link.Left < 0 || link.Top < 0 || link.Right > 200 || link.Bottom > 300 {
			t.Fatalf("链接超出页面: %+v", link)
		}
	}
}

func TestEngineCJKTextAndSystemFont(t *testing.T) {
	engine := testEngine(t)
	defer engine.Close()
	data := buildCJKPDF()
	doc, err := engine.Open(context.Background(), ports.PDFSource{Data: data})
	if err != nil {
		t.Fatalf("打开中文 PDF 失败: %v", err)
	}
	defer doc.Close()
	text, err := doc.PageText(context.Background(), 0)
	if err != nil {
		t.Fatalf("提取中文文本失败: %v", err)
	}
	selected := contracts.PDFSelectedText(text.Chars, 0, len(text.Chars)-1)
	if !strings.Contains(selected, "中文") {
		t.Fatalf("中文文本 = %q, want 中文", selected)
	}
	bitmap, err := doc.RenderPage(context.Background(), 0, 1)
	if err != nil {
		t.Fatalf("中文渲染失败: %v", err)
	}
	nonWhite := 0
	for i := 0; i+3 < len(bitmap.Pix); i += 4 {
		if bitmap.Pix[i] != 0xFF || bitmap.Pix[i+1] != 0xFF || bitmap.Pix[i+2] != 0xFF {
			nonWhite++
		}
	}
	if nonWhite < 50 {
		t.Fatalf("中文未渲染出字形，非白像素 = %d", nonWhite)
	}
}

func TestEngineEmbeddedFontRendersAndSelects(t *testing.T) {
	fontPath := findEmbeddedTestFont()
	if fontPath == "" {
		t.Skip("未找到可用于嵌入的 TrueType 字体")
	}
	engine := testEngine(t)
	defer engine.Close()
	data, err := buildEmbeddedFontPDF(fontPath)
	if err != nil {
		t.Fatalf("构造嵌入字体 PDF 失败: %v", err)
	}
	doc, err := engine.Open(context.Background(), ports.PDFSource{Data: data})
	if err != nil {
		t.Fatalf("打开嵌入字体 PDF 失败: %v", err)
	}
	defer doc.Close()
	text, err := doc.PageText(context.Background(), 0)
	if err != nil {
		t.Fatalf("提取文本失败: %v", err)
	}
	selected := contracts.PDFSelectedText(text.Chars, 0, len(text.Chars)-1)
	if !strings.Contains(selected, embeddedTestText) {
		t.Fatalf("嵌入字体文本 = %q, want %q", selected, embeddedTestText)
	}
	bitmap, err := doc.RenderPage(context.Background(), 0, 1)
	if err != nil {
		t.Fatalf("嵌入字体渲染失败: %v", err)
	}
	nonWhite := 0
	for i := 0; i+3 < len(bitmap.Pix); i += 4 {
		if bitmap.Pix[i] != 0xFF || bitmap.Pix[i+1] != 0xFF || bitmap.Pix[i+2] != 0xFF {
			nonWhite++
		}
	}
	if nonWhite < 50 {
		t.Fatalf("嵌入字体未渲染出字形，非白像素 = %d", nonWhite)
	}
}

func TestEngineRotatedPageTextCoordinates(t *testing.T) {
	engine := testEngine(t)
	defer engine.Close()
	data := buildTestPDF()
	doc, err := engine.Open(context.Background(), ports.PDFSource{Data: data})
	if err != nil {
		t.Fatalf("打开 PDF 失败: %v", err)
	}
	defer doc.Close()
	text, err := doc.PageText(context.Background(), 1)
	if err != nil {
		t.Fatalf("旋转页文本失败: %v", err)
	}
	if len(text.Chars) == 0 {
		t.Fatal("旋转页没有文本")
	}
	var sumX, sumY float64
	for _, ch := range text.Chars {
		if ch.Left < 0 || ch.Top < 0 || ch.Right > 300 || ch.Bottom > 200 {
			t.Fatalf("旋转页字符超出显示范围: %+v", ch)
		}
		sumX += (ch.Left + ch.Right) / 2
		sumY += (ch.Top + ch.Bottom) / 2
	}
	avgX := sumX / float64(len(text.Chars))
	avgY := sumY / float64(len(text.Chars))
	// /Rotate 90 顺时针后，原页面上方的文字应出现在显示页右侧。
	if avgX < 150 || avgY > 100 {
		t.Fatalf("旋转坐标未按顺时针映射: avgX=%.1f avgY=%.1f", avgX, avgY)
	}
}

func TestEngineCorruptDocument(t *testing.T) {
	engine := testEngine(t)
	defer engine.Close()
	_, err := engine.Open(context.Background(), ports.PDFSource{Data: []byte("not a pdf")})
	if err == nil {
		t.Fatal("损坏样本应返回错误")
	}
	if !strings.Contains(err.Error(), "损坏") && !strings.Contains(err.Error(), "格式") {
		t.Fatalf("错误文案 = %v", err)
	}
}

func TestEngineRangeDocument(t *testing.T) {
	engine := testEngine(t)
	defer engine.Close()
	data := buildTestPDF()
	reader := &countingReader{data: data}
	doc, err := engine.Open(context.Background(), ports.PDFSource{
		Size: int64(len(data)), Reader: reader,
	})
	if err != nil {
		t.Fatalf("range 打开失败: %v", err)
	}
	defer doc.Close()
	bitmap, err := doc.RenderPage(context.Background(), 0, 1)
	if err != nil {
		t.Fatalf("range 渲染失败: %v", err)
	}
	if len(bitmap.Pix) == 0 {
		t.Fatal("range 渲染无位图")
	}
	if reader.calls == 0 {
		t.Fatal("range 回调未被调用")
	}
}

func TestEngineClosedDocumentRejectsCalls(t *testing.T) {
	engine := testEngine(t)
	defer engine.Close()
	data := buildTestPDF()
	doc, err := engine.Open(context.Background(), ports.PDFSource{Data: data})
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}
	doc.Close()
	if _, err := doc.RenderPage(context.Background(), 0, 1); err == nil {
		t.Fatal("关闭后的文档应拒绝渲染")
	}
}
