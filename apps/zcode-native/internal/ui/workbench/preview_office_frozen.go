package workbench

import "github.com/egoist/mygo/ui"

// officeFrozen 表示当前 sheet 的冻结行列；冻结区在内容坐标上加上滚动量，
// 因而随内容平移后仍停在视口原位，并与普通单元格共用同一套命中/绘制。
type officeFrozen struct {
	cache  *officeGridCache
	scroll *ui.ScrollState
	rows   int
	cols   int
}

func (f officeFrozen) height() float64 { return f.cache.rows.offsets[f.rows] }
func (f officeFrozen) width() float64  { return f.cache.cols.offsets[f.cols] }

func (f officeFrozen) rect(row, col, rowSpan, colSpan int) ui.Rect {
	r := f.cache.rect(row, col, rowSpan, colSpan)
	if row < f.rows {
		r.Y += f.scroll.Y
	}
	if col < f.cols {
		r.X += f.scroll.X
	}
	return r
}

// pinnedAxis 把冻结索引与滚动可见索引合并，避免冻结区滚出可见集合后消失。
func (f officeFrozen) pinnedAxis(visible []int, frozen, last int) []int {
	result := make([]int, 0, len(visible)+frozen)
	for i := 0; i < frozen && i <= last; i++ {
		result = append(result, i)
	}
	for _, index := range visible {
		if index >= frozen {
			result = append(result, index)
		}
	}
	return result
}

// splitFrozen 把一个闭区间按冻结边界拆成“冻结/滚动”两段，选区覆盖层分别定位。
func splitFrozen(start, end, boundary int) [][2]int {
	if boundary <= start || boundary > end {
		return [][2]int{{start, end}}
	}
	return [][2]int{{start, boundary - 1}, {boundary, end}}
}
