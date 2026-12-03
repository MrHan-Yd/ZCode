package contracts

import (
	"fmt"
	"math"
)

type PptxPageRender struct {
	Index  int          `json:"index"`
	Width  int          `json:"width"`
	Height int          `json:"height"`
	Scale  float64      `json:"scale"`
	PNG    []byte       `json:"png"`
	Chars  []PDFCharBox `json:"chars,omitempty"`
	Links  []PptxLink   `json:"links,omitempty"`
}

// Validate 校验位图尺寸、倍率、字符框与链接规模。
func (r PptxPageRender) Validate() error {
	if r.Index < 0 || r.Index >= PptxMaxPages {
		return fmt.Errorf("PPTX 渲染页索引无效")
	}
	if r.Width <= 0 || r.Height <= 0 || r.Width > PptxMaxRenderSide || r.Height > PptxMaxRenderSide ||
		r.Width*r.Height > PptxMaxRenderPixels {
		return fmt.Errorf("PPTX 页面位图尺寸无效或超过上限")
	}
	if !pptxFinite(r.Scale) || r.Scale <= 0 {
		return fmt.Errorf("PPTX 页面渲染倍率无效")
	}
	if len(r.PNG) == 0 {
		return fmt.Errorf("PPTX 页面位图为空")
	}
	if len(r.Chars) > PptxMaxTextChars {
		return fmt.Errorf("PPTX 单页字符超过上限")
	}
	for _, ch := range r.Chars {
		if !pptxFinite(ch.Left, ch.Top, ch.Right, ch.Bottom) || ch.Right < ch.Left || ch.Bottom < ch.Top {
			return fmt.Errorf("PPTX 字符框无效")
		}
	}
	if len(r.Links) > PptxMaxLinks {
		return fmt.Errorf("PPTX 单页链接超过上限")
	}
	for _, link := range r.Links {
		if err := link.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// ClampPptxZoomPercent 把缩放百分比限制在 25%–300%。
func ClampPptxZoomPercent(percent int) int {
	if percent < PptxMinZoomPercent {
		return PptxMinZoomPercent
	}
	if percent > PptxMaxZoomPercent {
		return PptxMaxZoomPercent
	}
	return percent
}

// ClampPptxPageNumber 把 1-based 页码收敛到 1..pageCount。
func ClampPptxPageNumber(page, pageCount int) int {
	if pageCount <= 0 {
		return 1
	}
	if page < 1 {
		return 1
	}
	if page > pageCount {
		return pageCount
	}
	return page
}

// PptxPixelScale 返回相对幻灯片坐标的渲染像素倍率；按像素与单边上限收敛。
func PptxPixelScale(zoomPercent int, width, height float64) float64 {
	zoom := float64(ClampPptxZoomPercent(zoomPercent)) / 100 * PptxRenderDensity
	if !pptxDimension(width) || !pptxDimension(height) {
		return zoom
	}
	maxByPixels := math.Sqrt(PptxMaxRenderPixels / (width * height))
	maxBySide := PptxMaxRenderSide / math.Max(width, height)
	scale := math.Min(zoom, math.Min(maxByPixels, maxBySide))
	if scale < 0.05 {
		scale = 0.05
	}
	return scale
}

// PptxElementAt 返回点 (x,y) 命中的元素；表格单元格优先，其次按层级从高到低。
// 调用方传入的元素几何为幻灯片坐标。
func PptxElementAt(elements []PptxElement, x, y float64) (PptxElement, bool) {
	best := -1
	for index, element := range elements {
		bounds := element.Bounds
		if x < bounds.X || y < bounds.Y || x > bounds.X+bounds.Width || y > bounds.Y+bounds.Height {
			continue
		}
		if best < 0 {
			best = index
			continue
		}
		current := elements[best]
		cellPriority := pptxCellPriority(element) - pptxCellPriority(current)
		if cellPriority > 0 || cellPriority == 0 && element.ZIndex >= current.ZIndex {
			best = index
		}
	}
	if best < 0 {
		return PptxElement{}, false
	}
	return elements[best], true
}

func pptxCellPriority(element PptxElement) int {
	if element.NodeType == PptxElementTableCell {
		return 1
	}
	return 0
}

// PptxLinkAt 返回点 (x,y) 命中的最后一个链接；后绘制的优先。
func PptxLinkAt(links []PptxLink, x, y float64) (PptxLink, bool) {
	for index := len(links) - 1; index >= 0; index-- {
		link := links[index]
		if x >= link.Left && x <= link.Right && y >= link.Top && y <= link.Bottom {
			return link, true
		}
	}
	return PptxLink{}, false
}

// PptxPreviewView 是 PPTX 标签的只读快照；文档/渲染结果仍由 app 控制器拥有。
type PptxPreviewView struct {
	Loading   bool
	Ready     bool
	Error     string
	ErrorKind PreviewErrorKind
	Version   uint64

	Model       PptxModel
	Page        int // 1-based
	ZoomPercent int
	Rendering   bool
	RenderError string
	PageRender  PptxPageRender
	// RenderVersion 随每次页面渲染推进；UI 用它失效位图解码与选区。
	RenderVersion uint64
	Thumbnails    map[int]PptxPageRender
	ThumbErrors   map[int]string
	// SourceFingerprint 是当前文档字节的 sha256:<hex>；反向打开引用时用于比对。
	SourceFingerprint string
	// ReferencePage/ReferenceChanged 描述最近一次元素引用跳转；ReferencePage 为 1-based。
	ReferencePage    int
	ReferenceChanged bool

	Exporting    bool
	ExportError  string
	ExportNotice string
}

// CurrentPage 返回 0-based 当前页索引；无页时返回 -1。
func (v PptxPreviewView) CurrentPage() int {
	if len(v.Model.Pages) == 0 {
		return -1
	}
	index := v.Page - 1
	if index < 0 || index >= len(v.Model.Pages) {
		return 0
	}
	return index
}

func pptxDimension(value float64) bool { return value > 0 && pptxFinite(value) }

func pptxFinite(values ...float64) bool {
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return false
		}
	}
	return true
}
