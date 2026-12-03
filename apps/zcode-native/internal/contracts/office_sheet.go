package contracts

import (
	"fmt"
	"strconv"
	"strings"
)

type OfficeCellBorder struct {
	Color string  `json:"color"`
	Width float64 `json:"width"`
	Style string  `json:"style"`
}

type OfficeCellStyle struct {
	FontFamily        string            `json:"fontFamily"`
	FontSize          float64           `json:"fontSize"`
	Bold              bool              `json:"bold"`
	Italic            bool              `json:"italic"`
	Foreground        string            `json:"foreground"`
	Background        string            `json:"background"`
	Alignment         string            `json:"alignment"`
	VerticalAlignment string            `json:"verticalAlignment"`
	Wrap              bool              `json:"wrap"`
	BorderTop         *OfficeCellBorder `json:"borderTop,omitempty"`
	BorderRight       *OfficeCellBorder `json:"borderRight,omitempty"`
	BorderBottom      *OfficeCellBorder `json:"borderBottom,omitempty"`
	BorderLeft        *OfficeCellBorder `json:"borderLeft,omitempty"`
}

type OfficeCell struct {
	Row     int             `json:"row"`
	Column  int             `json:"column"`
	Text    string          `json:"text"`
	Formula string          `json:"formula,omitempty"`
	Style   OfficeCellStyle `json:"style"`
	Href    string          `json:"href,omitempty"`
}

type OfficeMerge struct {
	Row        int `json:"row"`
	Column     int `json:"column"`
	RowSpan    int `json:"rowSpan"`
	ColumnSpan int `json:"columnSpan"`
}

type OfficeSheet struct {
	Index         int           `json:"index"`
	Name          string        `json:"name"`
	Rows          int           `json:"rows"`
	Columns       int           `json:"columns"`
	ColumnWidths  []float64     `json:"columnWidths"`
	RowHeights    []float64     `json:"rowHeights"`
	Cells         []OfficeCell  `json:"cells"`
	Merges        []OfficeMerge `json:"merges"`
	FrozenRows    int           `json:"frozenRows"`
	FrozenColumns int           `json:"frozenColumns"`
}

func (s OfficeSheet) Validate() error {
	if err := (OfficeSheetInfo{Index: s.Index, Name: s.Name, Rows: s.Rows, Columns: s.Columns}).Validate(); err != nil {
		return err
	}
	if len(s.ColumnWidths) != s.Columns || len(s.RowHeights) != s.Rows || len(s.Cells) > OfficeMaxCells {
		return fmt.Errorf("Excel 尺寸或单元格数量无效/超过上限")
	}
	for _, size := range s.ColumnWidths {
		if !officeFinite(size) || size < 0 || size > 10000 {
			return fmt.Errorf("Excel 列宽无效")
		}
	}
	for _, size := range s.RowHeights {
		if !officeFinite(size) || size < 0 || size > 10000 {
			return fmt.Errorf("Excel 行高无效")
		}
	}
	seen := map[[2]int]bool{}
	for _, cell := range s.Cells {
		key := [2]int{cell.Row, cell.Column}
		if cell.Row < 0 || cell.Row >= s.Rows || cell.Column < 0 || cell.Column >= s.Columns || seen[key] {
			return fmt.Errorf("Excel 单元格位置无效或重复")
		}
		seen[key] = true
		if cell.Href != "" && SanitizeOfficeHref(cell.Href) != cell.Href {
			return fmt.Errorf("Excel 链接无效")
		}
		if !officeFinite(cell.Style.FontSize) || cell.Style.FontSize <= 0 || cell.Style.FontSize > 1000 {
			return fmt.Errorf("Excel 字号无效")
		}
		for _, color := range []string{cell.Style.Foreground, cell.Style.Background} {
			if color != "" && !ValidOfficeColor(color) {
				return fmt.Errorf("Excel 颜色无效")
			}
		}
		for _, border := range []*OfficeCellBorder{cell.Style.BorderTop, cell.Style.BorderRight, cell.Style.BorderBottom, cell.Style.BorderLeft} {
			if border != nil && (!ValidOfficeColor(border.Color) || !officeFinite(border.Width) || border.Width < 0 || border.Width > 100) {
				return fmt.Errorf("Excel 边框无效")
			}
		}
	}
	for _, merge := range s.Merges {
		if merge.Row < 0 || merge.Column < 0 || merge.RowSpan < 1 || merge.ColumnSpan < 1 || merge.RowSpan > s.Rows-merge.Row || merge.ColumnSpan > s.Columns-merge.Column {
			return fmt.Errorf("Excel 合并区域无效")
		}
	}
	if s.FrozenRows < 0 || s.FrozenRows > s.Rows || s.FrozenColumns < 0 || s.FrozenColumns > s.Columns {
		return fmt.Errorf("Excel 冻结区域无效")
	}
	return nil
}

func ValidOfficeColor(color string) bool {
	if len(color) != 7 && len(color) != 9 || color[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(color[1:], 16, 32)
	return err == nil
}

func OfficeCellAddress(row, column int) string {
	if row < 0 || column < 0 {
		return ""
	}
	var label string
	for column++; column > 0; column = (column - 1) / 26 {
		label = string(rune('A'+(column-1)%26)) + label
	}
	return label + strconv.Itoa(row+1)
}

// OfficeSheetSelectionText 保留矩形单元格选区的 TSV 语义，不把公式重新求值。
func OfficeSheetSelectionText(sheet OfficeSheet, anchorRow, anchorCol, focusRow, focusCol int) string {
	if sheet.Rows <= 0 || sheet.Columns <= 0 || anchorRow < 0 || anchorCol < 0 || focusRow < 0 || focusCol < 0 {
		return ""
	}
	r0, r1 := min(anchorRow, focusRow), min(max(anchorRow, focusRow), sheet.Rows-1)
	c0, c1 := min(anchorCol, focusCol), min(max(anchorCol, focusCol), sheet.Columns-1)
	if r0 > r1 || c0 > c1 || int64(r1-r0+1)*int64(c1-c0+1) > OfficeMaxCells {
		return ""
	}
	cells := make(map[[2]int]string, len(sheet.Cells))
	for _, cell := range sheet.Cells {
		cells[[2]int{cell.Row, cell.Column}] = cell.Text
	}
	var text strings.Builder
	for row := r0; row <= r1; row++ {
		if row > r0 {
			text.WriteByte('\n')
		}
		for col := c0; col <= c1; col++ {
			if col > c0 {
				text.WriteByte('\t')
			}
			text.WriteString(cells[[2]int{row, col}])
		}
	}
	return text.String()
}
