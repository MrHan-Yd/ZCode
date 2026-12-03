package contracts

import (
	"math"
	"strings"
	"testing"
)

func TestPDFZoomAndPixelScale(t *testing.T) {
	cases := map[float64]float64{-1: 1, 0: 1, 0.1: 0.25, 0.25: 0.25, 1: 1, 4: 4, 9: 4}
	for input, want := range cases {
		if got := ClampPDFZoom(input); got != want {
			t.Errorf("ClampPDFZoom(%v) = %v, want %v", input, got, want)
		}
	}
	if got := PDFPixelScale(1, 612, 792); math.Abs(got-2) > 0.001 {
		t.Fatalf("100%% 像素倍率 = %v, want 2", got)
	}
	huge := PDFPixelScale(4, 5000, 5000)
	if huge*5000 > PDFMaxRenderSide+1 {
		t.Fatalf("大页面像素倍率未收敛: %v", huge)
	}
	pixels := PDFPixelScale(4, 612, 792) * 612 * PDFPixelScale(4, 612, 792) * 792
	if pixels > PDFMaxRenderPixels*1.01 {
		t.Fatalf("像素上限失效: %v", pixels)
	}
}

func pdfChar(r rune, left, top, right, bottom float64) PDFCharBox {
	return PDFCharBox{Rune: r, Left: left, Top: top, Right: right, Bottom: bottom}
}

func TestPDFSelectionTextAndRects(t *testing.T) {
	chars := []PDFCharBox{
		pdfChar('H', 10, 10, 20, 30),
		pdfChar('i', 20, 10, 25, 30),
		pdfChar('!', 30, 10, 35, 30),
		pdfChar('N', 10, 40, 22, 60),
		pdfChar('o', 22, 40, 34, 60),
	}
	if got := PDFSelectedText(chars, 0, 2); got != "Hi!" {
		t.Fatalf("单行文本 = %q", got)
	}
	if got := PDFSelectedText(chars, 0, 4); got != "Hi!\nNo" {
		t.Fatalf("跨行文本 = %q", got)
	}
	rects := PDFSelectionRects(chars, 0, 4)
	if len(rects) != 2 {
		t.Fatalf("选区矩形 = %+v", rects)
	}
	if rects[0][0] != 10 || rects[0][2] != 35 || rects[1][1] != 40 || rects[1][3] != 60 {
		t.Fatalf("选区矩形坐标 = %+v", rects)
	}
	spaced := []PDFCharBox{
		pdfChar('a', 0, 0, 10, 20),
		pdfChar('b', 22, 0, 32, 20),
	}
	if got := PDFSelectedText(spaced, 0, 1); got != "a b" {
		t.Fatalf("间距空格 = %q", got)
	}
}

func TestPDFCharAndWordHitTesting(t *testing.T) {
	chars := []PDFCharBox{
		pdfChar('H', 10, 10, 20, 30),
		pdfChar('e', 20, 10, 28, 30),
		pdfChar('l', 28, 10, 32, 30),
		pdfChar('l', 32, 10, 36, 30),
		pdfChar('o', 36, 10, 46, 30),
		pdfChar(' ', 46, 10, 52, 30),
		pdfChar('X', 52, 10, 62, 30),
	}
	if index := PDFCharIndexAt(chars, 21, 20); index != 1 {
		t.Fatalf("命中索引 = %d, want 1", index)
	}
	if index := PDFCharIndexAt(chars, 200, 20); index != 6 {
		t.Fatalf("行尾最近索引 = %d, want 6", index)
	}
	start, end := PDFWordRange(chars, 2)
	if start != 0 || end != 4 {
		t.Fatalf("词范围 = %d-%d, want 0-4", start, end)
	}
	if start, end := PDFWordRange(chars, 6); start != 6 || end != 6 {
		t.Fatalf("标点/空格范围 = %d-%d", start, end)
	}
}

func TestPDFLinkSafetyAndHit(t *testing.T) {
	for _, uri := range []string{"https://example.com", "http://example.com/a", "mailto:a@b.c"} {
		if !IsSafePDFLink(uri) {
			t.Errorf("%q 应允许", uri)
		}
	}
	for _, uri := range []string{"javascript:alert(1)", "file:///etc/passwd", "data:text/html,x", "", "not a url"} {
		if IsSafePDFLink(uri) {
			t.Errorf("%q 应拒绝", uri)
		}
	}
	links := []PDFLink{
		{Left: 0, Top: 0, Right: 100, Bottom: 20, URI: "https://a"},
		{Left: 10, Top: 5, Right: 50, Bottom: 15, PageIndex: 2},
	}
	link, ok := PDFLinkAt(links, 20, 10)
	if !ok || link.PageIndex != 2 {
		t.Fatalf("后绘制链接应优先: %+v %v", link, ok)
	}
	if _, ok := PDFLinkAt(links, 200, 200); ok {
		t.Fatal("未命中不应返回链接")
	}
}

func TestPDFSelectionClamps(t *testing.T) {
	if start, end := PDFNormalizeSelection(5, 2, 4); start != 2 || end != 3 {
		t.Fatalf("裁剪 = %d-%d", start, end)
	}
	if start, end := PDFNormalizeSelection(-1, 3, 4); start != -1 || end != -1 {
		t.Fatalf("空选择 = %d-%d", start, end)
	}
	if !strings.Contains(PDFSelectedText(nil, 0, 0), "") {
		t.Fatal("空字符页应返回空串")
	}
}

func TestPDFBitmapValidation(t *testing.T) {
	valid := PDFPageBitmap{Page: 0, Width: 2, Height: 2, Stride: 8, Pix: make([]byte, 16), Scale: 1}
	if err := valid.Validate(); err != nil {
		t.Fatalf("有效位图被拒绝: %v", err)
	}
	bad := valid
	bad.Stride = 4
	if err := bad.Validate(); err == nil {
		t.Fatal("步长错误应被拒绝")
	}
	bad = valid
	bad.Pix = bad.Pix[:8]
	if err := bad.Validate(); err == nil {
		t.Fatal("缓冲区不足应被拒绝")
	}
}
