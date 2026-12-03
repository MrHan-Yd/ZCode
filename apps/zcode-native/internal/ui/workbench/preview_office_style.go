package workbench

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func officeContentColor(value string, fallback ui.Color) ui.Color {
	if contracts.ValidOfficeColor(value) {
		return ui.Hex(value)
	}
	return fallback
}

func (v *View) officeDrawCell(c *ui.Context, palette theme.Palette, cache *officeGridCache,
	sheet *contracts.OfficeSheet, grid *officeGridRuntime, row, col, rowSpan, colSpan int) {
	v.officeDrawCellRect(c, palette, cache, sheet, grid, cache.rect(row, col, rowSpan, colSpan),
		row, col, rowSpan, colSpan)
}

// officeDrawCellRect 允许冻结区使用 pin 后的内容坐标；其余绘制语义与原格完全相同。
func (v *View) officeDrawCellRect(c *ui.Context, palette theme.Palette, cache *officeGridCache,
	sheet *contracts.OfficeSheet, grid *officeGridRuntime, r ui.Rect, row, col, rowSpan, colSpan int) {
	cell := cache.cell(sheet, row, col)
	style := cell.Style
	if r.W <= 0 || r.H <= 0 {
		return
	}
	foreground := officeContentColor(style.Foreground, palette.MustColor(tokens.ColorForeground))
	background := officeContentColor(style.Background, palette.MustColor(tokens.ColorCard))
	fontSize := float32(style.FontSize)
	if fontSize <= 0 {
		fontSize = float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))
	}
	alignment, vertical := ui.Start, ui.End
	switch strings.ToLower(style.Alignment) {
	case "center", "centre":
		alignment = ui.Center
	case "right", "end":
		alignment = ui.End
	}
	switch strings.ToLower(style.VerticalAlignment) {
	case "top", "start":
		vertical = ui.Start
	case "center", "middle":
		vertical = ui.Center
	}
	element := ui.Column(c).Key([2]int{row, col}).Absolute().
		Left(r.X+officeRowHeaderWidth).Top(r.Y+officeColHeaderHeight).Size(r.W, r.H).
		Clip().Background(background).Border(0.5, palette.MustColor(tokens.ColorBorder)).
		Label("单元格 " + contracts.OfficeCellAddress(row, col)).Role(ui.RoleCell).ReadOnly(true).
		RowIndex(row + 2).ColumnIndex(col + 2).RowSpan(rowSpan).ColumnSpan(colSpan).
		FontSize(fontSize).TextColor(foreground).TextAlign(alignment).
		Justify(vertical).Padding(float32(tokens.Space1))
	if style.FontFamily != "" {
		element.Font(style.FontFamily)
	}
	if style.Bold {
		element.Bold()
	}
	if style.Italic {
		element.Italic()
	}
	if grid.selection.valid() {
		r0, c0, r1, c1 := grid.selection.bounds(cache)
		element.AccessSelected(row <= r1 && row+rowSpan-1 >= r0 && col <= c1 && col+colSpan-1 >= c0)
	}
	element.Children(func() {
		text := ui.Text(c, cell.Text).FillWidth().Shrink(0).PreserveSpaces()
		if !style.Wrap {
			text.NoWrap()
		}
		if contracts.SanitizeOfficeHref(cell.Href) != "" {
			text.Underline()
		}
	})
	element.DrawOver(func(p *ui.Painter, bounds ui.Rect) {
		officeDrawCellBorders(p, bounds, grid.viewport, style)
	})
}

func officeDrawCellBorders(p *ui.Painter, r, viewport ui.Rect, style contracts.OfficeCellStyle) {
	borders := []*contracts.OfficeCellBorder{style.BorderTop, style.BorderRight, style.BorderBottom, style.BorderLeft}
	for side, border := range borders {
		if border == nil || border.Width <= 0 || !contracts.ValidOfficeColor(border.Color) || border.Style == "none" {
			continue
		}
		width := float32(border.Width)
		x, y, length := r.X, r.Y+width/2, r.W
		vertical := side == 1 || side == 3
		switch side {
		case 1:
			x, y, length = r.X+r.W-width/2, r.Y, r.H
		case 2:
			y = r.Y + r.H - width/2
		case 3:
			x, y, length = r.X+width/2, r.Y, r.H
		}
		color := ui.Hex(border.Color)
		line := func(start, end, shift, thickness float32) {
			if vertical {
				p.Line(x+shift, y+start, x+shift, y+end, thickness, color)
			} else {
				p.Line(x+start, y+shift, x+end, y+shift, thickness, color)
			}
		}
		switch strings.ToLower(border.Style) {
		case "double":
			line(0, length, -width/3, width/3)
			line(0, length, width/3, width/3)
		case "dotted", "dashed", "dashdot", "dashdotdot", "mediumdashed", "mediumdashdot", "mediumdashdotdot", "slantdashdot":
			// 只迭代可见边界的 dash，巨型 merge 不会按整条离屏边界生成绘制操作。
			// MyGo Painter 不暴露 clip 查询；使用已布局的表格视口限制离屏 dash。
			view := viewport
			start, end := max(view.X-x, 0), min(view.X+view.W-x, length)
			if vertical {
				start, end = max(view.Y-y, 0), min(view.Y+view.H-y, length)
			}
			dash := max(width*3, 1)
			if strings.ToLower(border.Style) == "dotted" {
				dash = max(width, 1)
			}
			step := dash * 2
			start = float32(math.Floor(float64(start/step))) * step
			for offset := start; offset < end; offset += step {
				line(offset, min(offset+dash, length), 0, width)
			}
		default:
			line(0, length, 0, width)
		}
	}
}
