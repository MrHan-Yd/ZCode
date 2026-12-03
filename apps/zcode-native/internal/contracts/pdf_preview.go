package contracts

import (
	"fmt"
	"math"
	"strings"
)

// 本文件是 ND25 PDF 预览的纯合同：读取阈值、倍率/像素上限、页信息、
// 字符框、链接与选区文本拼接。字符框统一为“显示坐标、左上原点、PDF 点”，
// UI 只需按倍率换算，不重复处理页面旋转。

const (
	// PDFRangeChunkBytes 与原版 fileService.readFileRange 的分段默认值一致。
	PDFRangeChunkBytes = 256 << 10
	// PDFFullReadMaxBytes 是整档读取阈值；超过后使用 range 懒加载。
	PDFFullReadMaxBytes = 2 << 20
	// PDFRenderDensity 是 100% 倍率下的目标像素密度。
	PDFRenderDensity = 2
	// PDFMaxRenderPixels 限制单页位图，避免 400% 缩放大页面耗尽内存。
	PDFMaxRenderPixels = 24_000_000
	// PDFMaxRenderSide 限制单边像素，兼容 GPU 纹理上限。
	PDFMaxRenderSide = 8192
	// PDFMaxTextChars 限制单页字符数；超限不静默截断，直接报错。
	PDFMaxTextChars = 200_000
	// PDFMaxLinks 限制单页链接数。
	PDFMaxLinks = 2048

	PDFMinScale = 0.25
	PDFMaxScale = 4.0
	PDFZoomStep = 0.25
	// PDFZoomDelayMs 是连续缩放停顿后提交渲染的延迟。
	PDFZoomDelayMs = 180
)

// ClampPDFZoom 把倍率限制在 25%–400%。
func ClampPDFZoom(zoom float64) float64 {
	if math.IsNaN(zoom) || zoom <= 0 {
		return 1
	}
	if zoom < PDFMinScale {
		return PDFMinScale
	}
	if zoom > PDFMaxScale {
		return PDFMaxScale
	}
	return zoom
}

// PDFPixelScale 返回相对 PDF 点的渲染像素倍率：显示倍率 × 目标密度，
// 再按单页像素与单边上限收敛。结果始终为正。
func PDFPixelScale(zoom, widthPoints, heightPoints float64) float64 {
	zoom = ClampPDFZoom(zoom)
	if widthPoints <= 0 || heightPoints <= 0 {
		return zoom * PDFRenderDensity
	}
	scale := zoom * PDFRenderDensity
	maxByPixels := math.Sqrt(PDFMaxRenderPixels / (widthPoints * heightPoints))
	maxBySide := PDFMaxRenderSide / math.Max(widthPoints, heightPoints)
	scale = math.Min(scale, math.Min(maxByPixels, maxBySide))
	if scale < 0.05 {
		scale = 0.05
	}
	return scale
}

// PDFPageInfo 是一个页面的显示信息；Rotation 为 0/90/180/270。
type PDFPageInfo struct {
	Index        int     `json:"index"`
	WidthPoints  float64 `json:"widthPoints"`
	HeightPoints float64 `json:"heightPoints"`
	Rotation     int     `json:"rotation"`
}

// Validate 校验页信息；宽高必须为正，旋转角必须合法。
func (p PDFPageInfo) Validate() error {
	if p.Index < 0 {
		return fmt.Errorf("PDF 页索引不能为负")
	}
	if p.WidthPoints <= 0 || p.HeightPoints <= 0 {
		return fmt.Errorf("PDF 页尺寸无效")
	}
	switch p.Rotation {
	case 0, 90, 180, 270:
		return nil
	default:
		return fmt.Errorf("PDF 页旋转角无效: %d", p.Rotation)
	}
}

// PDFPageBitmap 是渲染后的 RGBA 位图；Page 为 0-based 页索引。
type PDFPageBitmap struct {
	Page   int     `json:"page"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Stride int     `json:"stride"`
	Pix    []byte  `json:"-"`
	Scale  float64 `json:"scale"`
}

// Validate 校验位图尺寸、步长与缓冲区长度。
func (b PDFPageBitmap) Validate() error {
	if b.Page < 0 {
		return fmt.Errorf("PDF 位图页索引不能为负")
	}
	if b.Width <= 0 || b.Height <= 0 {
		return fmt.Errorf("PDF 位图尺寸无效")
	}
	if b.Width*b.Height > PDFMaxRenderPixels {
		return fmt.Errorf("PDF 位图超过像素上限")
	}
	if b.Stride < b.Width*4 {
		return fmt.Errorf("PDF 位图步长无效")
	}
	if len(b.Pix) < b.Stride*b.Height {
		return fmt.Errorf("PDF 位图缓冲区不足")
	}
	if b.Scale <= 0 {
		return fmt.Errorf("PDF 位图倍率无效")
	}
	return nil
}

// PDFCharBox 是一个字符的显示矩形，单位为 PDF 点，左上原点。
type PDFCharBox struct {
	Rune   rune    `json:"rune"`
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
}

// PDFTextPage 是一页的字符框集合。
type PDFTextPage struct {
	Page  int          `json:"page"`
	Chars []PDFCharBox `json:"chars"`
}

// Validate 校验字符页上限与矩形有效性。
func (t PDFTextPage) Validate() error {
	if t.Page < 0 {
		return fmt.Errorf("PDF 文本页索引不能为负")
	}
	if len(t.Chars) > PDFMaxTextChars {
		return fmt.Errorf("PDF 单页字符数超过上限")
	}
	for i, ch := range t.Chars {
		if ch.Right < ch.Left || ch.Bottom < ch.Top {
			return fmt.Errorf("PDF 字符框无效: index=%d", i)
		}
	}
	return nil
}

// PDFLink 是一个链接矩形；PageIndex 为 0-based 文档内页，-1 表示外部 URI。
type PDFLink struct {
	Left      float64 `json:"left"`
	Top       float64 `json:"top"`
	Right     float64 `json:"right"`
	Bottom    float64 `json:"bottom"`
	PageIndex int     `json:"pageIndex"`
	URI       string  `json:"uri,omitempty"`
}

// Validate 校验链接矩形与目标。
func (l PDFLink) Validate() error {
	if l.Right < l.Left || l.Bottom < l.Top {
		return fmt.Errorf("PDF 链接矩形无效")
	}
	if l.PageIndex < 0 && strings.TrimSpace(l.URI) == "" {
		return fmt.Errorf("PDF 链接缺少目标")
	}
	return nil
}
