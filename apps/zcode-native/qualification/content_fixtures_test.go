package qualification

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// ND01-B0：B01–B03 样本集必须结构有效。这里只校验样本本身（zip 部件、
// XML 标记、PDF xref/EOF），不校验任何渲染保真；保真仍由 ND25–ND28 实测。
func TestFidelityFixtures(t *testing.T) {
	t.Run("静态样本", func(t *testing.T) {
		cases := map[string][]string{
			"web-basic.html":       {"<!doctype html>", `id="sample-table"`, "contenteditable", "nd01_cookie", "data:image/png;base64,"},
			"web-dom.html":         {`data-element-id="card-a"`, `id="card-b-list"`, "picked"},
			"diagram.mmd":          {"flowchart TD", "开始"},
			"diagram-sequence.mmd": {"sequenceDiagram", "用户"},
			"diagram-class.mmd":    {"classDiagram", "Terminal"},
			"diagram-error.mmd":    {"flowchart TD", "开始 --> B"},
			"formula.tex":          {`\int_{0}^{1}`, `\begin{pmatrix}`, `\sum_{i=1}^{n}`},
			"formula-error.tex":    {`\frac{1}{$`, `\begin{pmatrix}`},
		}
		for name, markers := range cases {
			b, err := os.ReadFile(filepath.Join("testdata", "fidelity", name))
			if err != nil {
				t.Errorf("读取 %s: %v", name, err)
				continue
			}
			for _, marker := range markers {
				if !strings.Contains(string(b), marker) {
					t.Errorf("%s 缺少标记 %q", name, marker)
				}
			}
		}
	})

	t.Run("DOCX", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "sample.docx")
		writeDOCX(t, path)
		files := readZip(t, path)
		requireParts(t, files, []string{
			"[Content_Types].xml",
			"_rels/.rels",
			"word/document.xml",
			"word/styles.xml",
			"word/_rels/document.xml.rels",
		})
		doc := files["word/document.xml"]
		for _, marker := range []string{"ND01 DOCX 标题", "<w:tbl>", "<w:sectPr>"} {
			if !strings.Contains(doc, marker) {
				t.Errorf("document.xml 缺少 %q", marker)
			}
		}
	})

	t.Run("XLSX", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "sample.xlsx")
		writeXLSX(t, path)
		files := readZip(t, path)
		requireParts(t, files, []string{
			"[Content_Types].xml",
			"_rels/.rels",
			"xl/workbook.xml",
			"xl/_rels/workbook.xml.rels",
			"xl/worksheets/sheet1.xml",
			"xl/worksheets/sheet2.xml",
			"xl/styles.xml",
		})
		if !strings.Contains(files["xl/worksheets/sheet1.xml"], "SUM(B1:C2)") {
			t.Error("sheet1 缺少公式")
		}
		if !strings.Contains(files["xl/worksheets/sheet2.xml"], "mergeCell") {
			t.Error("sheet2 缺少合并单元格")
		}
	})

	t.Run("PPTX", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "sample.pptx")
		writePPTX(t, path)
		files := readZip(t, path)
		requireParts(t, files, []string{
			"[Content_Types].xml",
			"_rels/.rels",
			"ppt/presentation.xml",
			"ppt/_rels/presentation.xml.rels",
			"ppt/slides/slide1.xml",
			"ppt/slides/slide2.xml",
			"ppt/slides/_rels/slide1.xml.rels",
			"ppt/slides/_rels/slide2.xml.rels",
			"ppt/slideMasters/slideMaster1.xml",
			"ppt/slideMasters/_rels/slideMaster1.xml.rels",
			"ppt/slideLayouts/slideLayout1.xml",
			"ppt/slideLayouts/_rels/slideLayout1.xml.rels",
			"ppt/theme/theme1.xml",
		})
		if !strings.Contains(files["ppt/slides/slide1.xml"], "ND01 PPTX slide 1") {
			t.Error("slide1 缺少标题文本")
		}
		if !strings.Contains(files["ppt/slides/slide2.xml"], "ND01 PPTX slide 2") {
			t.Error("slide2 缺少标题文本")
		}
	})

	t.Run("PDF", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "sample.pdf")
		if err := os.WriteFile(path, buildPDF(), 0o644); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		for _, marker := range []string{"%PDF-1.4", "/Subtype /Link", "https://example.com/", "startxref", "%%EOF"} {
			if !strings.Contains(text, marker) {
				t.Errorf("PDF 缺少 %q", marker)
			}
		}
		if strings.Count(text, " 00000 n \n") != 6 {
			t.Errorf("PDF xref 条目数=%d，期望 6", strings.Count(text, " 00000 n \n"))
		}
	})
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("创建 %s: %v", name, err)
		}
		if _, err := io.WriteString(w, files[name]); err != nil {
			t.Fatalf("写入 %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("关闭 zip: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("写入 %s: %v", path, err)
	}
}

func readZip(t *testing.T, path string) map[string]string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("打开 %s: %v", path, err)
	}
	defer zr.Close()
	files := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("打开部件 %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("读取部件 %s: %v", f.Name, err)
		}
		files[f.Name] = string(b)
	}
	return files
}

func requireParts(t *testing.T, files map[string]string, parts []string) {
	t.Helper()
	for _, part := range parts {
		if _, ok := files[part]; !ok {
			t.Errorf("缺少 OOXML 部件 %q", part)
		}
	}
}

const xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`

func writeDOCX(t *testing.T, path string) {
	t.Helper()
	files := map[string]string{
		"[Content_Types].xml": xmlHeader + `
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
  <Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>
</Types>`,
		"_rels/.rels": xmlHeader + `
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`,
		"word/_rels/document.xml.rels": xmlHeader + `
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"/>`,
		"word/styles.xml": xmlHeader + `
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault><w:rPr><w:sz w:val="24"/></w:rPr></w:rPrDefault>
    <w:pPrDefault/>
  </w:docDefaults>
</w:styles>`,
		"word/document.xml": xmlHeader + `
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:r><w:rPr><w:b/></w:rPr><w:t>ND01 DOCX 标题</w:t></w:r></w:p>
    <w:p><w:r><w:t>正文段落，包含</w:t></w:r><w:r><w:rPr><w:i/></w:rPr><w:t>斜体</w:t></w:r><w:r><w:t>与结束。</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr><w:tblW w:w="0" w:type="auto"/></w:tblPr>
      <w:tblGrid><w:gridCol w:w="3000"/><w:gridCol w:w="3000"/></w:tblGrid>
      <w:tr>
        <w:tc><w:tcPr><w:tcW w:w="3000" w:type="dxa"/></w:tcPr><w:p><w:r><w:t>列一</w:t></w:r></w:p></w:tc>
        <w:tc><w:tcPr><w:tcW w:w="3000" w:type="dxa"/></w:tcPr><w:p><w:r><w:t>列二</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
    <w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr>
  </w:body>
</w:document>`,
	}
	writeZip(t, path, files)
}

func writeXLSX(t *testing.T, path string) {
	t.Helper()
	files := map[string]string{
		"[Content_Types].xml": xmlHeader + `
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
  <Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/worksheets/sheet2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
</Types>`,
		"_rels/.rels": xmlHeader + `
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`,
		"xl/workbook.xml": xmlHeader + `
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="Sheet1" sheetId="1" r:id="rId1"/>
    <sheet name="Sheet2" sheetId="2" r:id="rId2"/>
  </sheets>
</workbook>`,
		"xl/_rels/workbook.xml.rels": xmlHeader + `
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`,
		"xl/styles.xml": xmlHeader + `
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts>
  <fills count="1"><fill><patternFill patternType="none"/></fill></fills>
  <borders count="1"><border/></borders>
  <cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>
  <cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/></cellXfs>
</styleSheet>`,
		"xl/worksheets/sheet1.xml": xmlHeader + `
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <dimension ref="A1:C3"/>
  <sheetData>
    <row r="1"><c r="A1" t="inlineStr"><is><t>ND01</t></is></c><c r="B1"><v>1</v></c><c r="C1"><v>2</v></c></row>
    <row r="2"><c r="A2" t="inlineStr"><is><t>求和</t></is></c><c r="B2"><v>1</v></c><c r="C2"><v>2</v></c></row>
    <row r="3"><c r="A3" t="inlineStr"><is><t>公式</t></is></c><c r="B3"><f>SUM(B1:C2)</f><v>6</v></c></row>
  </sheetData>
</worksheet>`,
		"xl/worksheets/sheet2.xml": xmlHeader + `
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <dimension ref="A1:B2"/>
  <sheetData>
    <row r="1"><c r="A1" t="inlineStr"><is><t>合并单元格标题</t></is></c><c r="B1"/></row>
    <row r="2"><c r="A2" t="inlineStr"><is><t>第二行</t></is></c><c r="B2"><v>42</v></c></row>
  </sheetData>
  <mergeCells count="1"><mergeCell ref="A1:B1"/></mergeCells>
</worksheet>`,
	}
	writeZip(t, path, files)
}

func writePPTX(t *testing.T, path string) {
	t.Helper()
	const (
		nsA = `http://schemas.openxmlformats.org/drawingml/2006/main`
		nsR = `http://schemas.openxmlformats.org/officeDocument/2006/relationships`
		nsP = `http://schemas.openxmlformats.org/presentationml/2006/main`
	)
	slide := func(title string) string {
		return xmlHeader + fmt.Sprintf(`
<p:sld xmlns:a="%s" xmlns:r="%s" xmlns:p="%s">
  <p:cSld>
    <p:spTree>
      <p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>
      <p:grpSpPr/>
      <p:sp>
        <p:nvSpPr><p:cNvPr id="2" name="Title 1"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr/></p:nvSpPr>
        <p:spPr><a:xfrm><a:off x="914400" y="457200"/><a:ext cx="7315200" cy="1143000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr>
        <p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="zh-CN" sz="2400"/><a:t>%s</a:t></a:r></a:p></p:txBody>
      </p:sp>
    </p:spTree>
  </p:cSld>
  <p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>
</p:sld>`, nsA, nsR, nsP, title)
	}
	files := map[string]string{
		"[Content_Types].xml": xmlHeader + fmt.Sprintf(`
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>
  <Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"/>
  <Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/>
  <Override PartName="/ppt/slides/slide1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>
  <Override PartName="/ppt/slides/slide2.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>
  <Override PartName="/ppt/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>
</Types>`),
		"_rels/.rels": xmlHeader + `
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>
</Relationships>`,
		"ppt/presentation.xml": xmlHeader + fmt.Sprintf(`
<p:presentation xmlns:a="%s" xmlns:r="%s" xmlns:p="%s">
  <p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>
  <p:sldIdLst><p:sldId id="256" r:id="rId2"/><p:sldId id="257" r:id="rId3"/></p:sldIdLst>
  <p:sldSz cx="9144000" cy="6858000"/>
  <p:notesSz cx="6858000" cy="9144000"/>
</p:presentation>`, nsA, nsR, nsP),
		"ppt/_rels/presentation.xml.rels": xmlHeader + fmt.Sprintf(`
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="slideMasters/slideMaster1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide2.xml"/>
</Relationships>`),
		"ppt/slides/slide1.xml": slide("ND01 PPTX slide 1"),
		"ppt/slides/slide2.xml": slide("ND01 PPTX slide 2"),
		"ppt/slides/_rels/slide1.xml.rels": xmlHeader + `
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
</Relationships>`,
		"ppt/slides/_rels/slide2.xml.rels": xmlHeader + `
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
</Relationships>`,
		"ppt/slideMasters/slideMaster1.xml": xmlHeader + fmt.Sprintf(`
<p:sldMaster xmlns:a="%s" xmlns:r="%s" xmlns:p="%s">
  <p:cSld>
    <p:spTree>
      <p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>
      <p:grpSpPr/>
    </p:spTree>
  </p:cSld>
  <p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>
  <p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst>
  <p:txStyles><p:titleStyle/><p:bodyStyle/><p:otherStyle/></p:txStyles>
</p:sldMaster>`, nsA, nsR, nsP),
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": xmlHeader + `
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="../theme/theme1.xml"/>
</Relationships>`,
		"ppt/slideLayouts/slideLayout1.xml": xmlHeader + fmt.Sprintf(`
<p:sldLayout xmlns:a="%s" xmlns:r="%s" xmlns:p="%s" type="blank" preserve="1">
  <p:cSld name="Blank">
    <p:spTree>
      <p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>
      <p:grpSpPr/>
    </p:spTree>
  </p:cSld>
  <p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>
</p:sldLayout>`, nsA, nsR, nsP),
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": xmlHeader + `
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/>
</Relationships>`,
		"ppt/theme/theme1.xml": xmlHeader + `
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="ND01">
  <a:themeElements>
    <a:clrScheme name="ND01">
      <a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1>
      <a:lt1><a:sysClr val="window" lastClr="FFFFFF"/></a:lt1>
      <a:dk2><a:srgbClr val="1F497D"/></a:dk2>
      <a:lt2><a:srgbClr val="EEECE1"/></a:lt2>
      <a:accent1><a:srgbClr val="4F81BD"/></a:accent1>
      <a:accent2><a:srgbClr val="C0504D"/></a:accent2>
      <a:accent3><a:srgbClr val="9BBB59"/></a:accent3>
      <a:accent4><a:srgbClr val="8064A2"/></a:accent4>
      <a:accent5><a:srgbClr val="4BACC6"/></a:accent5>
      <a:accent6><a:srgbClr val="F79646"/></a:accent6>
      <a:hlink><a:srgbClr val="0000FF"/></a:hlink>
      <a:folHlink><a:srgbClr val="800080"/></a:folHlink>
    </a:clrScheme>
    <a:fontScheme name="ND01">
      <a:majorFont><a:latin typeface="Calibri"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont>
      <a:minorFont><a:latin typeface="Calibri"/><a:ea typeface=""/><a:cs typeface=""/></a:minorFont>
    </a:fontScheme>
    <a:fmtScheme name="ND01">
      <a:fillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:fillStyleLst>
      <a:lnStyleLst><a:ln w="9525" cap="flat" cmpd="sng" algn="ctr"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:prstDash val="solid"/></a:ln></a:lnStyleLst>
      <a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst>
      <a:bgFillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:bgFillStyleLst>
    </a:fmtScheme>
  </a:themeElements>
</a:theme>`,
	}
	writeZip(t, path, files)
}

// buildPDF 生成一个结构完整的最小 PDF：单页、Helvetica 文本、URI 链接注解。
func buildPDF() []byte {
	var b bytes.Buffer
	var offsets []int
	b.WriteString("%PDF-1.4\n")
	obj := func(body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R /Annots [6 0 R] >>")
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	content := "BT /F1 18 Tf 72 700 Td (ND01 PDF sample) Tj ET"
	obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	obj("<< /Type /Annot /Subtype /Link /Rect [72 690 260 712] /Border [0 0 0] /A << /S /URI /URI (https://example.com/) >> >>")
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return b.Bytes()
}
