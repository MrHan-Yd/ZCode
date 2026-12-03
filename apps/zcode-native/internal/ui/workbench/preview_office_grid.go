package workbench

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

const (
	officeRowHeaderWidth  = float32(tokens.Space6 * 2)
	officeColHeaderHeight = float32(tokens.ControlHeight6)
)

func (v *View) previewExcelPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView) {
	o := view.Office
	grid := v.officeGrid(tab.ID, o.Version, o.ActiveSheet)
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		if o.SheetLoading {
			ui.Column(c).Fill().FillWidth().Children(func() { v.hint(c, palette, "正在读取工作表…") })
		} else if o.SheetError != "" {
			ui.Column(c).Fill().FillWidth().Children(func() { v.hint(c, palette, "工作表读取失败："+o.SheetError) })
		} else if o.Sheet == nil || o.Sheet.Index != o.ActiveSheet {
			ui.Column(c).Fill().FillWidth().Children(func() { v.hint(c, palette, "工作表尚未就绪。") })
		} else if o.Sheet.Rows == 0 || o.Sheet.Columns == 0 {
			ui.Column(c).Fill().FillWidth().Children(func() { v.hint(c, palette, "工作表为空。") })
		} else {
			v.officeSheetGrid(c, palette, tab, view, grid)
		}
		v.officeSheetTabs(c, palette, tab, view)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Wrap().Children(func() {
			label := "只读"
			if o.Sheet != nil {
				label = fmt.Sprintf("%s · %d 行 × %d 列 · 只读", o.Sheet.Name, o.Sheet.Rows, o.Sheet.Columns)
			}
			v.hint(c, palette, label)
			if o.Sheet != nil && grid.selection.valid() {
				r0, c0, r1, c1 := grid.selection.bounds(grid.cache)
				v.hint(c, palette, contracts.OfficeCellAddress(r0, c0)+":"+contracts.OfficeCellAddress(r1, c1))
				if controls.Button(c, controls.ButtonOptions{
					Label: "复制选区", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					v.copyOfficeGrid(tab.ID, o.Sheet, grid)
				}
			}
		})
	})
}

func (v *View) officeSheetTabs(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView) {
	if len(view.Office.Model.Sheets) <= 1 {
		return
	}
	// 这个 draft 只在本帧用于原生 TabsBase 的输入，不是第二个 ActiveSheet owner。
	selected := view.Office.ActiveSheet
	var changed bool
	ui.ScrollHorizontal(c).FillWidth().Height(float32(tokens.ControlHeight8)).Shrink(0).Children(func() {
		// TabsBase 必须在滚动容器内构造；先构造再 Children 不会改变原有父节点。
		tabs := ui.TabsBase(c, &selected, len(view.Office.Model.Sheets))
		tabs.List.Gap(float32(tokens.Space1)).Label("工作表导航").Children(func() {
			for i, sheet := range view.Office.Model.Sheets {
				on := i == view.Office.ActiveSheet
				// TabsBase 在构造 Tab 时已经初始化身份，事后 Key 会触发 MyGo panic。
				item := tabs.Tab(i).Padding(float32(tokens.Space1), float32(tokens.Space2)).
					Radius(float32(tokens.RadiusSM)).Label("工作表 " + sheet.Name).
					FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForeground)).
					FocusRingColor(palette.MustColor(tokens.ColorInputBorderFocused))
				if on {
					item.Background(palette.MustColor(tokens.ColorSelected)).FontWeight(600)
				}
				item.Children(func() { ui.Text(c, sheet.Name).SingleLine() })
			}
		})
		changed = tabs.List.Changed()
	})
	if changed && selected != view.Office.ActiveSheet {
		v.setOfficeSheet(tab, view.Office, selected)
	}
}

func (v *View) setOfficeSheet(tab contracts.SidePaneTab, office contracts.OfficePreviewView, index int) bool {
	if v.deps.Preview == nil || !v.deps.Preview.SetOfficeSheet(tab.WorkspaceKey, tab.SourcePath, index) {
		return false
	}
	if index != office.ActiveSheet {
		// 切 sheet 清理两端选区，但滚动和索引继续按 tab/sheet 保留。
		runtime := v.officeRuntime(tab.ID)
		for _, grid := range runtime.grid {
			grid.selection, grid.reveal = emptyOfficeGridSelection(), false
		}
	}
	return true
}

func (v *View) officeSheetGrid(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView, grid *officeGridRuntime) {
	sheet := view.Office.Sheet
	cache := grid.index(sheet)
	if grid.jump != nil {
		point := *grid.jump
		grid.jump = nil
		grid.selectPoint(cache, point.row, point.col, false)
		grid.reveal = true
	}
	scroller := ui.ScrollBoth(c).Key(fmt.Sprintf("%s:excel:%d", tab.ID, sheet.Index)).
		FillWidth().Grow(1).Basis(0).TrackScroll(grid.scroll).Label("Excel 表格").
		Role(ui.RoleGrid).ReadOnly(true).Multiselectable(true).
		RowCount(sheet.Rows + 1).ColumnCount(sheet.Columns + 1).
		Focusable().FocusRingColor(palette.MustColor(tokens.ColorInputBorderFocused)).
		Background(palette.MustColor(tokens.ColorCard))
	bounds := scroller.Bounds()
	if bounds.W > 0 && bounds.H > 0 {
		grid.viewport = bounds
	}
	width, height := grid.viewport.W, grid.viewport.H
	if width <= 0 || height <= 0 {
		width, height = c.Size()
	}
	if grid.reveal {
		grid.scrollToSelection(cache, width, height)
		grid.reveal = false
	}
	frozenRows := min(sheet.FrozenRows, len(cache.rows.offsets)-1)
	frozenCols := min(sheet.FrozenColumns, len(cache.cols.offsets)-1)
	frozen := officeFrozen{cache: cache, scroll: grid.scroll, rows: frozenRows, cols: frozenCols}
	visibleRows := cache.rows.visible(float64(grid.scroll.Y), float64(grid.scroll.Y+height-officeColHeaderHeight))
	visibleCols := cache.cols.visible(float64(grid.scroll.X), float64(grid.scroll.X+width-officeRowHeaderWidth))
	pinnedRows := frozen.pinnedAxis(visibleRows, frozenRows, len(cache.rows.offsets)-1)
	pinnedCols := frozen.pinnedAxis(visibleCols, frozenCols, len(cache.cols.offsets)-1)
	merged := map[[2]int]int{}
	var scrolledMerges, pinnedMerges []int
	if len(pinnedRows) > 0 && len(pinnedCols) > 0 {
		cache.tree.query(cache.merges, pinnedRows[0], pinnedCols[0], pinnedRows[len(pinnedRows)-1],
			pinnedCols[len(pinnedCols)-1], func(id int) {
				m := cache.merges[id]
				if m.Row < frozenRows || m.Column < frozenCols {
					pinnedMerges = append(pinnedMerges, id)
				} else {
					scrolledMerges = append(scrolledMerges, id)
				}
				for _, row := range pinnedRows {
					if row < m.Row || row >= m.Row+m.RowSpan {
						continue
					}
					for _, col := range pinnedCols {
						if col >= m.Column && col < m.Column+m.ColumnSpan {
							merged[[2]int{row, col}] = id
						}
					}
				}
			})
	}
	scroller.Children(func() {
		// absolute cells 的父节点是定尺寸内容，而非 scroller；否则 MyGo 不会平移它们。
		ui.Column(c).Size(max(float32(cache.cols.total())+officeRowHeaderWidth, width),
			max(float32(cache.rows.total())+officeColHeaderHeight, height)).Shrink(0).Children(func() {
			for _, row := range visibleRows {
				for _, col := range visibleCols {
					if row < frozenRows || col < frozenCols {
						continue
					}
					if _, covered := merged[[2]int{row, col}]; !covered {
						v.officeDrawCell(c, palette, cache, sheet, grid, row, col, 1, 1)
					}
				}
			}
			for _, id := range scrolledMerges {
				m := cache.merges[id]
				v.officeDrawCell(c, palette, cache, sheet, grid, m.Row, m.Column, m.RowSpan, m.ColumnSpan)
			}
			// 冻结行/列用“内容坐标 + 当前滚动量”绘制，视觉上停在原位且仍被 scroller 裁剪。
			for _, row := range pinnedRows {
				for _, col := range pinnedCols {
					if _, covered := merged[[2]int{row, col}]; covered || row >= frozenRows && col >= frozenCols {
						continue
					}
					v.officeDrawCellRect(c, palette, cache, sheet, grid,
						frozen.rect(row, col, 1, 1), row, col, 1, 1)
				}
			}
			for _, id := range pinnedMerges {
				m := cache.merges[id]
				v.officeDrawCellRect(c, palette, cache, sheet, grid,
					frozen.rect(m.Row, m.Column, m.RowSpan, m.ColumnSpan), m.Row, m.Column, m.RowSpan, m.ColumnSpan)
			}
			v.officeGridSelectionOverlay(c, palette, cache, grid, frozen)
			v.officeGridHeaders(c, palette, cache, grid, pinnedRows, pinnedCols, frozen)
		})
	})
	scroller.HandleInput(func(event ui.InputEvent) bool { return v.handleOfficeGridInput(tab, view, grid, event) })
}

func (v *View) officeGridHeaders(c *ui.Context, palette theme.Palette, cache *officeGridCache,
	grid *officeGridRuntime, rows, cols []int, frozen officeFrozen) {
	foreground := palette.MustColor(tokens.ColorForegroundSubtle)
	background := palette.MustColor(tokens.ColorHeader)
	border := palette.MustColor(tokens.ColorBorder)
	font := float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))
	for _, col := range cols {
		x, w := float32(cache.cols.offsets[col]), float32(cache.cols.offsets[col+1]-cache.cols.offsets[col])
		if col < frozen.cols {
			x += grid.scroll.X
		}
		label := strings.TrimRight(contracts.OfficeCellAddress(0, col), "0123456789")
		ui.Column(c).Absolute().Left(x+officeRowHeaderWidth).Top(grid.scroll.Y).Size(w, officeColHeaderHeight).
			Background(background).Border(0.5, border).Center().Role(ui.RoleColumnHeader).
			Label(label + " 列").ColumnIndex(col + 2).Children(func() {
			ui.Text(c, label).FontSize(font).TextColor(foreground).SingleLine()
		})
	}
	for _, row := range rows {
		y, h := float32(cache.rows.offsets[row]), float32(cache.rows.offsets[row+1]-cache.rows.offsets[row])
		if row < frozen.rows {
			y += grid.scroll.Y
		}
		ui.Column(c).Absolute().Left(grid.scroll.X).Top(y+officeColHeaderHeight).Size(officeRowHeaderWidth, h).
			Background(background).Border(0.5, border).Center().Role(ui.RoleRowHeader).
			Label(fmt.Sprintf("第 %d 行", row+1)).RowIndex(row + 2).Children(func() {
			ui.Text(c, strconv.Itoa(row+1)).FontSize(font).TextColor(foreground).SingleLine()
		})
	}
	ui.Column(c).Absolute().Left(grid.scroll.X).Top(grid.scroll.Y).
		Size(officeRowHeaderWidth, officeColHeaderHeight).Background(background).Border(0.5, border).Label("选择全部单元格")
}

func (v *View) officeGridSelectionOverlay(c *ui.Context, palette theme.Palette, cache *officeGridCache,
	grid *officeGridRuntime, frozen officeFrozen) {
	if !grid.selection.valid() {
		return
	}
	r0, c0, r1, c1 := grid.selection.bounds(cache)
	for _, rows := range splitFrozen(r0, r1, frozen.rows) {
		for _, cols := range splitFrozen(c0, c1, frozen.cols) {
			r := frozen.rect(rows[0], cols[0], rows[1]-rows[0]+1, cols[1]-cols[0]+1)
			ui.Column(c).Absolute().Left(r.X+officeRowHeaderWidth).Top(r.Y+officeColHeaderHeight).Size(r.W, r.H).
				PassThrough().Background(palette.MustColor(tokens.ColorSelected)).Border(1, palette.MustColor(tokens.ColorForegroundSubtle))
		}
	}
}
