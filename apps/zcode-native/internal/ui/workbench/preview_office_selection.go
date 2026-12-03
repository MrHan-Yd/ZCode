package workbench

import (
	"math"

	"github.com/egoist/mygo/ui"
)

type officeGridSelection struct {
	anchorRow, anchorCol int
	focusRow, focusCol   int
	dragging, moved      bool
	pressX, pressY       float32
	mode                 int // 0 cells，1 整行，2 整列，3 全选。
	cachedKey            [4]int
	cachedBounds         [4]int
	cachedIndex          *officeGridCache
}

func emptyOfficeGridSelection() officeGridSelection {
	return officeGridSelection{anchorRow: -1, anchorCol: -1, focusRow: -1, focusCol: -1}
}

func (s *officeGridSelection) valid() bool {
	return s.anchorRow >= 0 && s.anchorCol >= 0 && s.focusRow >= 0 && s.focusCol >= 0
}

func (s *officeGridSelection) bounds(cache *officeGridCache) (r0, c0, r1, c1 int) {
	if !s.valid() || cache == nil {
		return -1, -1, -1, -1
	}
	key := [4]int{s.anchorRow, s.anchorCol, s.focusRow, s.focusCol}
	if s.cachedIndex == cache && s.cachedKey == key {
		b := s.cachedBounds
		return b[0], b[1], b[2], b[3]
	}
	r0, c0, r1, c1 = min(s.anchorRow, s.focusRow), min(s.anchorCol, s.focusCol),
		max(s.anchorRow, s.focusRow), max(s.anchorCol, s.focusCol)
	// 合并区域必须完整入选；跨边界扩展后再次查相邻 merge，结果仅在选区变化时计算。
	for {
		old := [4]int{r0, c0, r1, c1}
		cache.tree.query(cache.merges, r0, c0, r1, c1, func(id int) {
			m := cache.merges[id]
			r0, c0, r1, c1 = min(r0, m.Row), min(c0, m.Column),
				max(r1, m.Row+m.RowSpan-1), max(c1, m.Column+m.ColumnSpan-1)
		})
		if old == [4]int{r0, c0, r1, c1} {
			break
		}
	}
	s.cachedKey, s.cachedIndex, s.cachedBounds = key, cache, [4]int{r0, c0, r1, c1}
	return
}

func (g *officeGridRuntime) selectPoint(cache *officeGridCache, row, col int, extend bool) {
	if row < 0 || col < 0 {
		return
	}
	if merge, ok := cache.mergeAt(row, col); ok {
		row, col = merge.Row, merge.Column
	}
	if !extend || !g.selection.valid() {
		g.selection.anchorRow, g.selection.anchorCol = row, col
	}
	g.selection.focusRow, g.selection.focusCol = row, col
}

func (g *officeGridRuntime) selectHeader(cache *officeGridCache, row, col, mode int, extend bool) {
	s := &g.selection
	rows, cols := len(cache.rows.offsets)-1, len(cache.cols.offsets)-1
	switch mode {
	case 1:
		if !extend || !s.valid() {
			s.anchorRow = row
		}
		s.anchorCol, s.focusRow, s.focusCol = 0, row, cols-1
	case 2:
		if !extend || !s.valid() {
			s.anchorCol = col
		}
		s.anchorRow, s.focusRow, s.focusCol = 0, rows-1, col
	case 3:
		s.anchorRow, s.anchorCol, s.focusRow, s.focusCol = 0, 0, rows-1, cols-1
	default:
		g.selectPoint(cache, row, col, extend)
	}
	s.mode = mode
}

func (g *officeGridRuntime) hit(event ui.InputEvent) (row, col, mode int) {
	frozenRows := min(g.frozenRows, len(g.cache.rows.offsets)-1)
	frozenCols := min(g.frozenCols, len(g.cache.cols.offsets)-1)
	localY := float64(event.Y - officeColHeaderHeight)
	localX := float64(event.X - officeRowHeaderWidth)
	// 冻结带内的指针直接用未滚动坐标；带外才加上滚动量，避免命中冻结区下方的隐藏行。
	y, x := localY, localX
	if localY >= g.cache.rows.offsets[frozenRows] {
		y += float64(g.scroll.Y)
	}
	if localX >= g.cache.cols.offsets[frozenCols] {
		x += float64(g.scroll.X)
	}
	row, col = g.cache.rows.at(y), g.cache.cols.at(x)
	switch {
	case event.X < officeRowHeaderWidth && event.Y < officeColHeaderHeight:
		mode = 3
	case event.X < officeRowHeaderWidth:
		mode = 1
	case event.Y < officeColHeaderHeight:
		mode = 2
	}
	return
}

func (g *officeGridRuntime) scrollToSelection(cache *officeGridCache, width, height float32) {
	if !g.selection.valid() {
		return
	}
	row, col := g.selection.focusRow, g.selection.focusCol
	r := cache.rect(row, col, 1, 1)
	if m, ok := cache.mergeAt(row, col); ok {
		r = cache.rect(m.Row, m.Column, m.RowSpan, m.ColumnSpan)
	}
	visible := func(offset, start, size, view float32) float32 {
		view = max(view, 1)
		if start < offset || size >= view {
			return max(start, 0)
		}
		if start+size > offset+view {
			return max(start+size-view, 0)
		}
		return offset
	}
	g.scroll.X = visible(g.scroll.X, r.X, r.W, width-officeRowHeaderWidth)
	g.scroll.Y = visible(g.scroll.Y, r.Y, r.H, height-officeColHeaderHeight)
}

func (g *officeGridRuntime) dragScroll(event ui.InputEvent) {
	// pointer capture 允许拖出视口；按指针越界距离滚动，不用 timeout 掩盖输入/帧顺序。
	if event.X < officeRowHeaderWidth {
		g.scroll.X = max(0, g.scroll.X+event.X-officeRowHeaderWidth)
	} else if event.X > g.viewport.W {
		g.scroll.X = min(g.scroll.MaxX, g.scroll.X+event.X-g.viewport.W)
	}
	if event.Y < officeColHeaderHeight {
		g.scroll.Y = max(0, g.scroll.Y+event.Y-officeColHeaderHeight)
	} else if event.Y > g.viewport.H {
		g.scroll.Y = min(g.scroll.MaxY, g.scroll.Y+event.Y-g.viewport.H)
	}
	if math.Hypot(float64(event.X-g.selection.pressX), float64(event.Y-g.selection.pressY)) > 3 {
		g.selection.moved = true
	}
}
