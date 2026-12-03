package contracts

import (
	"math"
	"testing"
)

func TestOfficeFormatAndLinkContract(t *testing.T) {
	for path, want := range map[string]OfficePreviewKind{
		" C:/a.DOCX ": OfficeDOCX, "a.doc": OfficeDOC, "a.XLSX": OfficeExcel,
		"a.xlsm": OfficeExcel, "a.xls": OfficeExcel, "a.pdf": "", "a.docxt": "",
	} {
		if got := GetOfficePreviewKind(path); got != want {
			t.Errorf("%q = %q, want %q", path, got, want)
		}
	}
	for _, href := range []string{"https://example.com/a?q=b", "http://example.com/", "#bookmark"} {
		if got := SanitizeOfficeHref(href); got != href {
			t.Errorf("安全链接被拒绝: %q", href)
		}
	}
	for _, href := range []string{"javascript:alert(1)", "java\nscript:alert(1)", "file:///x", "mailto:a@b.c", "data:image/png,x", "relative", "#", "#a b", "#a'", "https://example.com/\x7f"} {
		if got := SanitizeOfficeHref(href); got != "" {
			t.Errorf("危险链接未拒绝: %q", href)
		}
	}
	if OfficeFitScale(400, 800) != 0.5 || OfficeFitScale(1200, 800) != 1 || OfficeFitScale(math.NaN(), 800) != 1 {
		t.Fatal("宽度适配应只缩小不放大")
	}
}

func TestOfficeModelValidation(t *testing.T) {
	model := OfficeModel{Kind: OfficeDOCX, Pages: []OfficePageInfo{{Index: 0, Width: 794, Height: 1123}}}
	if err := model.Validate(); err != nil {
		t.Fatal(err)
	}
	model.Pages[0].Width = math.Inf(1)
	if model.Validate() == nil {
		t.Fatal("非有限几何未被拒绝")
	}
	if (OfficeModel{Kind: OfficeDOC}).Validate() == nil {
		t.Fatal("无页面应报错")
	}
	if (OfficeModel{Kind: OfficeExcel, Sheets: []OfficeSheetInfo{{Index: 0, Name: "中文"}, {Index: 0, Name: "重复"}}}).Validate() == nil {
		t.Fatal("重复sheet索引未被拒绝")
	}
}

func TestOfficeSheetSelectionAndBounds(t *testing.T) {
	sheet := OfficeSheet{Index: 0, Name: "工作表", Rows: 2, Columns: 2, ColumnWidths: []float64{80, 100}, RowHeights: []float64{24, 28},
		Cells: []OfficeCell{{Row: 0, Column: 0, Text: "中文", Style: OfficeCellStyle{FontSize: 14}},
			{Row: 0, Column: 1, Text: "99.00", Formula: "SUM(A1:A2)", Style: OfficeCellStyle{FontSize: 14}},
			{Row: 1, Column: 0, Text: "合并", Style: OfficeCellStyle{FontSize: 14}}},
		Merges: []OfficeMerge{{Row: 1, Column: 0, RowSpan: 1, ColumnSpan: 2}}}
	if err := sheet.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := OfficeSheetSelectionText(sheet, 1, 1, 0, 0); got != "中文\t99.00\n合并\t" {
		t.Fatalf("选区 = %q", got)
	}
	for _, entry := range []struct {
		row, col int
		want     string
	}{{0, 0, "A1"}, {9, 25, "Z10"}, {0, 26, "AA1"}, {0, 16383, "XFD1"}} {
		if got := OfficeCellAddress(entry.row, entry.col); got != entry.want {
			t.Errorf("地址=%q", got)
		}
	}
	sheet.Cells[0].Href = "javascript:alert(1)"
	if sheet.Validate() == nil {
		t.Fatal("危险cell链接未拒绝")
	}
	sheet.Cells[0].Href = ""
	sheet.Merges[0].ColumnSpan = 3
	if sheet.Validate() == nil {
		t.Fatal("越界merge未拒绝")
	}
}
