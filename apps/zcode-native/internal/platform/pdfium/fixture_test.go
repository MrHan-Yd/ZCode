package pdfium

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// buildTestPDF 生成两页测试 PDF：第一页带 Helvetica 文本与外链注释，
// 第二页 /Rotate 90。只用于引擎测试，不进入产品路径。
func buildTestPDF() []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 5 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 300] " +
			"/Resources << /Font << /F1 7 0 R >> >> /Contents 4 0 R /Annots [8 0 R] >>",
		streamObject("BT /F1 18 Tf 20 250 Td (Hello PDF) Tj ET"),
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 300] /Rotate 90 " +
			"/Resources << /Font << /F1 7 0 R >> >> /Contents 6 0 R >>",
		streamObject("BT /F1 12 Tf 20 200 Td (Rotated) Tj ET"),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		"<< /Type /Annot /Subtype /Link /Rect [20 240 120 270] /Border [0 0 0] " +
			"/A << /S /URI /URI (https://example.com/nd25) >> >>",
	}
	return assemblePDF(objects)
}

func streamObject(content string) string {
	return fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content)
}

// buildCJKPDF 生成使用 UniGB-UCS2-H CMap 的中文样本；字体本身不嵌入，
// 由 PDFium 的系统字体回退渲染，同时验证 ToUnicode 文本提取。
func buildCJKPDF() []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 300] " +
			"/Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>",
		streamObject("BT /F1 24 Tf 20 250 Td <4E2D6587> Tj ET"),
		"<< /Type /Font /Subtype /Type0 /BaseFont /STSong-Light " +
			"/Encoding /UniGB-UCS2-H /DescendantFonts [6 0 R] >>",
		"<< /Type /Font /Subtype /CIDFontType0 /BaseFont /STSong-Light " +
			"/CIDSystemInfo << /Registry (Adobe) /Ordering (GB1) /Supplement 4 >> " +
			"/FontDescriptor 7 0 R /DW 1000 >>",
		"<< /Type /FontDescriptor /FontName /STSong-Light /Flags 4 " +
			"/FontBBox [-25 -254 1000 880] /ItalicAngle 0 /Ascent 880 /Descent -120 " +
			"/CapHeight 880 /StemV 80 >>",
	}
	return assemblePDF(objects)
}

func assemblePDF(objects []string) []byte {
	var buffer bytes.Buffer
	buffer.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, object := range objects {
		offsets[i+1] = buffer.Len()
		fmt.Fprintf(&buffer, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := buffer.Len()
	fmt.Fprintf(&buffer, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&buffer, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buffer, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return buffer.Bytes()
}

// countingReader 统计 range 回调并模拟分片读取。
type countingReader struct {
	data  []byte
	calls int
}

func (r *countingReader) ReadRange(_ context.Context, offset int64, length int) ([]byte, error) {
	r.calls++
	if offset < 0 || offset >= int64(len(r.data)) {
		return nil, nil
	}
	end := offset + int64(length)
	if end > int64(len(r.data)) {
		end = int64(len(r.data))
	}
	return append([]byte(nil), r.data[offset:end]...), nil
}

// embeddedTestText 是嵌入字体样本的文本；GID 由系统字体 cmap 决定。
const embeddedTestText = "Embed"

// findEmbeddedTestFont 返回一个可嵌入的 TrueType 字体；没有时返回空串。
func findEmbeddedTestFont() string {
	candidates := []string{
		`C:\Windows\Fonts\arial.ttf`,
		`C:\Windows\Fonts\segoeui.ttf`,
		`C:\Windows\Fonts\tahoma.ttf`,
		"/System/Library/Fonts/Supplemental/Arial.ttf",
		"/Library/Fonts/Arial.ttf",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
	}
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// buildEmbeddedFontPDF 生成嵌入 TrueType 的 PDF：CIDToGIDMap 为 Identity，
// 文本用 GID 编码，ToUnicode 把 GID 映射回 Unicode，验证嵌入字体渲染与选择。
func buildEmbeddedFontPDF(fontPath string) ([]byte, error) {
	fontData, err := os.ReadFile(fontPath)
	if err != nil {
		return nil, err
	}
	parsed, err := sfnt.Parse(fontData)
	if err != nil {
		return nil, err
	}
	var buffer sfnt.Buffer
	gids := make([]uint16, 0, len(embeddedTestText))
	unicodeByGID := map[uint16]rune{}
	widths := make([]int, 0, len(embeddedTestText))
	unitsPerEm := parsed.UnitsPerEm()
	for _, r := range embeddedTestText {
		gid, err := parsed.GlyphIndex(&buffer, r)
		if err != nil {
			return nil, err
		}
		gids = append(gids, uint16(gid))
		unicodeByGID[uint16(gid)] = r
		advance, err := parsed.GlyphAdvance(&buffer, gid, fixed.I(int(unitsPerEm)), font.HintingNone)
		if err != nil {
			return nil, err
		}
		widths = append(widths, (int(advance)/64)*1000/int(unitsPerEm))
	}
	// PDF 宽度单位是 1000/em；缺少 /W 时 DW=1000 会让每个 CID 占满 1em，
	// 与 TrueType 实际字宽不符，字符框之间会出现假空隙。
	var widthArray strings.Builder
	widthArray.WriteString("[")
	for i, gid := range gids {
		fmt.Fprintf(&widthArray, "%d [%d] ", gid, widths[i])
	}
	widthArray.WriteString("]")
	var content strings.Builder
	content.WriteString("BT /F1 24 Tf 20 250 Td <")
	for _, gid := range gids {
		fmt.Fprintf(&content, "%04X", gid)
	}
	content.WriteString("> Tj ET")
	var cmap strings.Builder
	cmap.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n")
	cmap.WriteString("/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n")
	cmap.WriteString("/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n")
	cmap.WriteString("1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	fmt.Fprintf(&cmap, "%d beginbfchar\n", len(gids))
	for gid, r := range unicodeByGID {
		fmt.Fprintf(&cmap, "<%04X> <%04X>\n", gid, r)
	}
	cmap.WriteString("endbfchar\nendcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 300] " +
			"/Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>",
		streamObject(content.String()),
		"<< /Type /Font /Subtype /Type0 /BaseFont /EmbeddedTest /Encoding /Identity-H " +
			"/DescendantFonts [6 0 R] /ToUnicode 8 0 R >>",
		"<< /Type /Font /Subtype /CIDFontType2 /BaseFont /EmbeddedTest " +
			"/CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> " +
			"/FontDescriptor 7 0 R /CIDToGIDMap /Identity /DW 1000 /W " + widthArray.String() + " >>",
		"<< /Type /FontDescriptor /FontName /EmbeddedTest /Flags 32 " +
			"/FontBBox [-1000 -1000 2000 2000] /ItalicAngle 0 /Ascent 900 /Descent -200 " +
			"/CapHeight 900 /StemV 80 /FontFile2 9 0 R >>",
		streamObject(cmap.String()),
		fmt.Sprintf("<< /Length %d /Length1 %d >>\nstream\n%s\nendstream",
			len(fontData), len(fontData), string(fontData)),
	}
	return assemblePDF(objects), nil
}
