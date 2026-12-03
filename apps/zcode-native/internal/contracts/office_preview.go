package contracts

import (
	"fmt"
	"math"
	"net/url"
	"strings"
	"unicode"
)

type OfficePreviewKind string

const (
	OfficeDOCX             OfficePreviewKind = "docx"
	OfficeDOC              OfficePreviewKind = "doc"
	OfficeExcel            OfficePreviewKind = "excel"
	OfficeMaxFileBytes                       = 25 << 20
	OfficeMaxPages                           = 2048
	OfficeMaxDocumentChars                   = 2_000_000
	OfficeMaxSheets                          = 1024
	OfficeMaxCells                           = 1_000_000
	OfficeMaxRows                            = 1_048_576
	OfficeMaxColumns                         = 16_384
	OfficeMaxPagePixels                      = 24_000_000
	OfficeMaxPageSide                        = 8192
)

func GetOfficePreviewKind(path string) OfficePreviewKind {
	path = strings.ToLower(strings.TrimSpace(path))
	switch {
	case strings.HasSuffix(path, ".docx"):
		return OfficeDOCX
	case strings.HasSuffix(path, ".doc"):
		return OfficeDOC
	case strings.HasSuffix(path, ".xlsx"), strings.HasSuffix(path, ".xlsm"), strings.HasSuffix(path, ".xls"):
		return OfficeExcel
	default:
		return ""
	}
}

// SanitizeOfficeHref 与原版 Office 链接合同一致，不允许本地协议或相对 relationship。
func SanitizeOfficeHref(href string) string {
	href = strings.TrimSpace(href)
	if href == "" {
		return ""
	}
	for _, ch := range href {
		if ch <= 0x1f || ch >= 0x7f && ch <= 0x9f {
			return ""
		}
	}
	if strings.HasPrefix(href, "#") {
		if len(href) <= 1 {
			return ""
		}
		for _, ch := range href {
			if unicode.IsSpace(ch) || strings.ContainsRune("<>\"'", ch) {
				return ""
			}
		}
		return href
	}
	u, err := url.Parse(href)
	if err != nil || u.Host == "" || (strings.ToLower(u.Scheme) != "http" && strings.ToLower(u.Scheme) != "https") {
		return ""
	}
	return href
}

type OfficeAnchor struct {
	ID   string  `json:"id"`
	Left float64 `json:"left"`
	Top  float64 `json:"top"`
}

type OfficeLink struct {
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Href   string  `json:"href"`
}

type OfficePageInfo struct {
	Index   int            `json:"index"`
	Width   float64        `json:"width"`
	Height  float64        `json:"height"`
	Chars   []PDFCharBox   `json:"chars"`
	Links   []OfficeLink   `json:"links"`
	Anchors []OfficeAnchor `json:"anchors"`
}

func (p OfficePageInfo) Validate() error {
	if p.Index < 0 || !officeDimension(p.Width) || !officeDimension(p.Height) {
		return fmt.Errorf("Word 页面尺寸或索引无效")
	}
	if err := (PDFTextPage{Page: p.Index, Chars: p.Chars}).Validate(); err != nil {
		return err
	}
	for _, ch := range p.Chars {
		if !officeFinite(ch.Left, ch.Top, ch.Right, ch.Bottom) {
			return fmt.Errorf("Word 字符几何无效")
		}
	}
	if len(p.Links) > PDFMaxLinks || len(p.Anchors) > PDFMaxTextChars {
		return fmt.Errorf("Word 链接/锚点超过上限")
	}
	for _, link := range p.Links {
		if !officeFinite(link.Left, link.Top, link.Right, link.Bottom) || link.Right < link.Left || link.Bottom < link.Top || SanitizeOfficeHref(link.Href) != link.Href {
			return fmt.Errorf("Word 链接无效")
		}
	}
	for _, anchor := range p.Anchors {
		if anchor.ID == "" || !officeFinite(anchor.Left, anchor.Top) {
			return fmt.Errorf("Word 锚点无效")
		}
	}
	return nil
}

type OfficeSheetInfo struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	Rows    int    `json:"rows"`
	Columns int    `json:"columns"`
}

func (s OfficeSheetInfo) Validate() error {
	if s.Index < 0 || strings.TrimSpace(s.Name) == "" || s.Rows < 0 || s.Rows > OfficeMaxRows || s.Columns < 0 || s.Columns > OfficeMaxColumns {
		return fmt.Errorf("Excel 工作表信息无效")
	}
	return nil
}

type OfficeModel struct {
	Kind   OfficePreviewKind `json:"kind"`
	Pages  []OfficePageInfo  `json:"pages,omitempty"`
	Sheets []OfficeSheetInfo `json:"sheets,omitempty"`
}

func (m OfficeModel) Validate() error {
	switch m.Kind {
	case OfficeDOCX, OfficeDOC:
		if len(m.Pages) == 0 || len(m.Pages) > OfficeMaxPages || len(m.Sheets) != 0 {
			return fmt.Errorf("Word 页数无效或超过上限")
		}
		chars := 0
		for i, page := range m.Pages {
			if page.Index != i {
				return fmt.Errorf("Word 页面顺序无效")
			}
			if err := page.Validate(); err != nil {
				return err
			}
			chars += len(page.Chars)
		}
		if chars > OfficeMaxDocumentChars {
			return fmt.Errorf("Word 全文字符超过上限")
		}
	case OfficeExcel:
		if len(m.Sheets) == 0 || len(m.Sheets) > OfficeMaxSheets || len(m.Pages) != 0 {
			return fmt.Errorf("Excel 没有可显示的工作表或超过上限")
		}
		seen := map[int]bool{}
		for _, sheet := range m.Sheets {
			if seen[sheet.Index] {
				return fmt.Errorf("Excel 工作表索引重复")
			}
			seen[sheet.Index] = true
			if err := sheet.Validate(); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("Office 预览类型无效")
	}
	return nil
}

func OfficeFitScale(availableWidth, naturalWidth float64) float64 {
	if !officeDimension(availableWidth) || !officeDimension(naturalWidth) {
		return 1
	}
	return math.Min(1, availableWidth/naturalWidth)
}

func officeDimension(value float64) bool { return value > 0 && officeFinite(value) }
func officeFinite(values ...float64) bool {
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return false
		}
	}
	return true
}
