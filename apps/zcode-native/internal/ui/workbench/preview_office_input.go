package workbench

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

func (v *View) handleOfficeGridInput(tab contracts.SidePaneTab, view contracts.FilePreviewView,
	grid *officeGridRuntime, event ui.InputEvent) bool {
	if grid.cache == nil || view.Office.Sheet == nil {
		return false
	}
	s := &grid.selection
	cache := grid.cache
	switch event.Kind {
	case ui.InputPointerDown:
		if event.Button != 0 {
			return false
		}
		row, col, mode := grid.hit(event)
		if row < 0 || col < 0 {
			return false
		}
		grid.selectHeader(cache, row, col, mode, event.Mods&ui.Shift != 0)
		s.dragging, s.moved, s.pressX, s.pressY = true, false, event.X, event.Y
		return true
	case ui.InputPointerMove:
		if !s.dragging {
			return false
		}
		grid.dragScroll(event)
		row, col, _ := grid.hit(event)
		grid.selectHeader(cache, row, col, s.mode, true)
		return true
	case ui.InputPointerUp:
		if !s.dragging {
			return false
		}
		s.dragging = false
		if !event.Canceled && !s.moved && s.mode == 0 && event.Mods&ui.Shift == 0 {
			row, col, _ := grid.hit(event)
			if m, ok := cache.mergeAt(row, col); ok {
				row, col = m.Row, m.Column
			}
			v.openOfficeCellLink(tab, view.Office, cache.cell(view.Office.Sheet, row, col).Href)
		}
		return true
	case ui.InputText, ui.InputCompose:
		// 只读 grid 不接入 TextInputClient；消费文本防止其进入其他编辑/快捷键路径。
		return true
	case ui.InputCommand:
		switch event.Text {
		case "copy", "cut":
			v.copyOfficeGrid(tab.ID, view.Office.Sheet, grid)
		case "selectAll":
			grid.selectHeader(cache, 0, 0, 3, false)
		case "paste", "pasteAndMatchStyle", "delete", "undo", "redo", "bold", "italic", "underline", "alignLeft", "alignCenter", "alignRight":
		default:
			return false
		}
		return true
	case ui.InputKeyDown:
		if event.Mods&ui.Cmd != 0 {
			switch event.Key {
			case ui.KeyC, ui.KeyX:
				v.copyOfficeGrid(tab.ID, view.Office.Sheet, grid)
				return true
			case ui.KeyA:
				grid.selectHeader(cache, 0, 0, 3, false)
				return true
			case ui.KeyV, ui.KeyZ, ui.KeyY:
				return true
			}
		}
		if event.Key == ui.KeyDelete || event.Key == ui.KeyBackspace {
			return true
		}
		if event.Key == ui.KeyEscape {
			grid.selection = emptyOfficeGridSelection()
			return true
		}
		return grid.moveKey(event)
	default:
		return false // ScrollBoth 唯一处理滚轮/触控板双向滚动。
	}
}

func (v *View) copyOfficeGrid(tabID string, sheet *contracts.OfficeSheet, grid *officeGridRuntime) {
	if sheet == nil || !grid.selection.valid() {
		return
	}
	r0, c0, r1, c1 := grid.selection.bounds(grid.cache)
	if int64(r1-r0+1)*int64(c1-c0+1) > contracts.OfficeMaxCells {
		v.state.preview.notice = "选区超过复制单元格上限。"
		return
	}
	// 只在明确复制意图时使用合同生成 TSV，不在每帧扫描 cell 列表。
	runtime := v.officeRuntime(tabID)
	runtime.copyPending = contracts.OfficeSheetSelectionText(*sheet, r0, c0, r1, c1)
	runtime.copyQueued = true
}

func (g *officeGridRuntime) moveKey(event ui.InputEvent) bool {
	cache, s := g.cache, &g.selection
	row, col := s.focusRow, s.focusCol
	if !s.valid() {
		row, col = cache.rows.edge(false), cache.cols.edge(false)
	}
	if row < 0 || col < 0 {
		return false
	}
	cmd, shift := event.Mods&ui.Cmd != 0, event.Mods&ui.Shift != 0
	merge, merged := cache.mergeAt(row, col)
	switch event.Key {
	case ui.KeyLeft:
		if merged {
			col = merge.Column
		}
		if cmd {
			col = cache.cols.edge(false)
		} else {
			col = cache.cols.step(col, -1)
		}
	case ui.KeyRight:
		if merged {
			col = merge.Column + merge.ColumnSpan - 1
		}
		if cmd {
			col = cache.cols.edge(true)
		} else {
			col = cache.cols.step(col, 1)
		}
	case ui.KeyUp:
		if merged {
			row = merge.Row
		}
		if cmd {
			row = cache.rows.edge(false)
		} else {
			row = cache.rows.step(row, -1)
		}
	case ui.KeyDown:
		if merged {
			row = merge.Row + merge.RowSpan - 1
		}
		if cmd {
			row = cache.rows.edge(true)
		} else {
			row = cache.rows.step(row, 1)
		}
	case ui.KeyHome:
		col = cache.cols.edge(false)
		if cmd {
			row = cache.rows.edge(false)
		}
	case ui.KeyEnd:
		col = cache.cols.edge(true)
		if cmd {
			row = cache.rows.edge(true)
		}
	case ui.KeyPageUp, ui.KeyPageDown:
		distance := float64(max(g.viewport.H-officeColHeaderHeight, 1))
		if event.Key == ui.KeyPageUp {
			distance = -distance
		}
		row = cache.rows.at(cache.rows.offsets[row] + distance)
	case ui.KeyTab:
		if shift {
			if merged {
				col = merge.Column
			}
			if col == cache.cols.edge(false) && row > cache.rows.edge(false) {
				row, col = cache.rows.step(row, -1), cache.cols.edge(true)
			} else {
				col = cache.cols.step(col, -1)
			}
		} else {
			if merged {
				col = merge.Column + merge.ColumnSpan - 1
			}
			if col == cache.cols.edge(true) && row < cache.rows.edge(true) {
				row, col = cache.rows.step(row, 1), cache.cols.edge(false)
			} else {
				col = cache.cols.step(col, 1)
			}
		}
		shift = false
	case ui.KeyEnter:
		if shift {
			if merged {
				row = merge.Row
			}
			row = cache.rows.step(row, -1)
		} else {
			if merged {
				row = merge.Row + merge.RowSpan - 1
			}
			row = cache.rows.step(row, 1)
		}
		shift = false
	default:
		return false
	}
	g.selectPoint(cache, row, col, shift)
	s.mode, g.reveal = 0, true
	return true
}
