package workbench

import (
	"sort"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

type officeGridRuntime struct {
	version   uint64
	scroll    *ui.ScrollState
	cache     *officeGridCache
	selection officeGridSelection
	viewport  ui.Rect
	reveal    bool
	jump      *officeGridPoint
	// frozenRows/Cols 是当前 sheet 的冻结区，绘制与命中使用相同边界。
	frozenRows int
	frozenCols int
}

type officeGridPoint struct{ row, col int }

type officeGridCache struct {
	cells  map[[2]int]int
	rows   officeGridAxis
	cols   officeGridAxis
	merges []contracts.OfficeMerge
	tree   *officeMergeNode
}

type officeGridAxis struct {
	offsets []float64
	shown   []int
}

func newOfficeGridAxis(sizes []float64) officeGridAxis {
	axis := officeGridAxis{offsets: make([]float64, len(sizes)+1)}
	for i, size := range sizes {
		axis.offsets[i+1] = axis.offsets[i] + size
		if size > 0 {
			axis.shown = append(axis.shown, i)
		}
	}
	return axis
}

func (a officeGridAxis) total() float64 { return a.offsets[len(a.offsets)-1] }

func (a officeGridAxis) visible(start, end float64) []int {
	first := sort.Search(len(a.shown), func(i int) bool { return a.offsets[a.shown[i]+1] > start })
	last := sort.Search(len(a.shown), func(i int) bool { return a.offsets[a.shown[i]] >= end })
	return a.shown[first:max(first, last)]
}

func (a officeGridAxis) at(position float64) int {
	if len(a.shown) == 0 {
		return -1
	}
	i := sort.Search(len(a.shown), func(i int) bool { return a.offsets[a.shown[i]+1] > position })
	return a.shown[min(i, len(a.shown)-1)]
}

func (a officeGridAxis) edge(last bool) int {
	if len(a.shown) == 0 {
		return -1
	}
	if last {
		return a.shown[len(a.shown)-1]
	}
	return a.shown[0]
}

func (a officeGridAxis) step(index, delta int) int {
	if len(a.shown) == 0 {
		return -1
	}
	i := sort.SearchInts(a.shown, index)
	if i == len(a.shown) || a.shown[i] != index {
		if delta < 0 {
			i--
		}
	} else {
		i += delta
	}
	return a.shown[max(0, min(i, len(a.shown)-1))]
}

func (v *View) officeGrid(tabID string, version uint64, sheetIndex int) *officeGridRuntime {
	runtime := v.officeRuntime(tabID)
	grid := runtime.grid[sheetIndex]
	if grid == nil || grid.version != version {
		grid = &officeGridRuntime{version: version, scroll: &ui.ScrollState{}, selection: emptyOfficeGridSelection()}
		runtime.grid[sheetIndex] = grid
	}
	return grid
}

func (g *officeGridRuntime) index(sheet *contracts.OfficeSheet) *officeGridCache {
	g.frozenRows, g.frozenCols = sheet.FrozenRows, sheet.FrozenColumns
	if g.cache != nil {
		return g.cache
	}
	cache := &officeGridCache{cells: make(map[[2]int]int, len(sheet.Cells)),
		rows: newOfficeGridAxis(sheet.RowHeights), cols: newOfficeGridAxis(sheet.ColumnWidths), merges: sheet.Merges}
	for i, cell := range sheet.Cells {
		cache.cells[[2]int{cell.Row, cell.Column}] = i
	}
	ids := make([]int, len(sheet.Merges))
	for i := range ids {
		ids[i] = i
	}
	cache.tree = buildOfficeMergeTree(sheet.Merges, ids)
	g.cache = cache
	return cache
}

// 合并区域按行区间建树，避免大 sheet 每帧遍历所有 merges 或展开巨型 merge 的每个 cell。
type officeMergeNode struct {
	center int
	cross  []int
	left   *officeMergeNode
	right  *officeMergeNode
}

func buildOfficeMergeTree(merges []contracts.OfficeMerge, ids []int) *officeMergeNode {
	if len(ids) == 0 {
		return nil
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := merges[ids[i]], merges[ids[j]]
		return a.Row+a.RowSpan/2 < b.Row+b.RowSpan/2
	})
	middle := merges[ids[len(ids)/2]]
	node := &officeMergeNode{center: middle.Row + middle.RowSpan/2}
	var left, right []int
	for _, id := range ids {
		merge := merges[id]
		switch {
		case merge.Row+merge.RowSpan-1 < node.center:
			left = append(left, id)
		case merge.Row > node.center:
			right = append(right, id)
		default:
			node.cross = append(node.cross, id)
		}
	}
	sort.Slice(node.cross, func(i, j int) bool { return merges[node.cross[i]].Column < merges[node.cross[j]].Column })
	node.left, node.right = buildOfficeMergeTree(merges, left), buildOfficeMergeTree(merges, right)
	return node
}

func (n *officeMergeNode) query(merges []contracts.OfficeMerge, r0, c0, r1, c1 int, visit func(int)) {
	if n == nil || r0 > r1 || c0 > c1 {
		return
	}
	end := sort.Search(len(n.cross), func(i int) bool { return merges[n.cross[i]].Column > c1 })
	for _, id := range n.cross[:end] {
		m := merges[id]
		if m.Row <= r1 && m.Row+m.RowSpan-1 >= r0 && m.Column+m.ColumnSpan-1 >= c0 {
			visit(id)
		}
	}
	if r0 < n.center {
		n.left.query(merges, r0, c0, r1, c1, visit)
	}
	if r1 > n.center {
		n.right.query(merges, r0, c0, r1, c1, visit)
	}
}

func (c *officeGridCache) mergeAt(row, col int) (contracts.OfficeMerge, bool) {
	var result contracts.OfficeMerge
	found := false
	c.tree.query(c.merges, row, col, row, col, func(id int) { result, found = c.merges[id], true })
	return result, found
}

func (c *officeGridCache) cell(sheet *contracts.OfficeSheet, row, col int) contracts.OfficeCell {
	if index, ok := c.cells[[2]int{row, col}]; ok {
		return sheet.Cells[index]
	}
	return contracts.OfficeCell{Row: row, Column: col}
}

func (c *officeGridCache) rect(row, col, rowSpan, colSpan int) ui.Rect {
	return ui.Rect{X: float32(c.cols.offsets[col]), Y: float32(c.rows.offsets[row]),
		W: float32(c.cols.offsets[col+colSpan] - c.cols.offsets[col]),
		H: float32(c.rows.offsets[row+rowSpan] - c.rows.offsets[row])}
}
