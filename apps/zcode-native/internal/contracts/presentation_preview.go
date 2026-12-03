package contracts

import (
	"fmt"
	"strings"
)

// 本文件是 ND27 PPTX 预览的纯合同：页数/大小、元素与链接模型及其校验。
// 元素几何统一为“幻灯片坐标、左上原点”，与原版 PresentationPageElement 一致。
//
// 唯一来源是 @aiden0z/pptx-renderer（Apache-2.0）在受控内容进程中的真实排版结果，
// 不用文本抽取或截图代替元素/文字/链接几何。

const (
	// PptxMaxPages 限制演示文稿页数，与 Word 完整文档上限一致。
	PptxMaxPages = 2048
	// PptxMaxFileBytes 限制授权读取的 PPTX 原始字节；与原版 25 MiB 一致。
	PptxMaxFileBytes = 25 << 20
	// PptxMaxPageElements 限制单页元素数量。
	PptxMaxPageElements = 5000
	// PptxMaxDocumentElements 限制整份演示文稿元素总数。
	PptxMaxDocumentElements = 100_000
	// PptxMaxTextChars 限制单页字符框数量。
	PptxMaxTextChars = 200_000
	// PptxMaxDocumentChars 限制整份演示文稿字符框总数。
	PptxMaxDocumentChars = 2_000_000
	// PptxMaxLinks 限制单页链接矩形数量。
	PptxMaxLinks = 2048
	// PptxMaxRenderPixels 限制单页位图像素总量。
	PptxMaxRenderPixels = 24_000_000
	// PptxMaxRenderSide 限制单边像素，兼容 GPU 纹理上限。
	PptxMaxRenderSide = 8192
	// PptxRenderDensity 是 100% 倍率下的目标像素密度。
	PptxRenderDensity = 2

	PptxMinZoomPercent  = 25
	PptxMaxZoomPercent  = 300
	PptxZoomStepPercent = 25
	// PptxZoomDelayMs 是连续缩放停顿后提交渲染的延迟。
	PptxZoomDelayMs = 180
)

// PptxElementType 与 @aiden0z/pptx-renderer 的元素类型一致。
type PptxElementType string

const (
	PptxElementShape     PptxElementType = "shape"
	PptxElementPicture   PptxElementType = "picture"
	PptxElementChart     PptxElementType = "chart"
	PptxElementTable     PptxElementType = "table"
	PptxElementTableCell PptxElementType = "table-cell"
)

// IsValidPptxElementType 判断元素类型是否属于当前合同。
func IsValidPptxElementType(kind PptxElementType) bool {
	switch kind {
	case PptxElementShape, PptxElementPicture, PptxElementChart, PptxElementTable, PptxElementTableCell:
		return true
	default:
		return false
	}
}

// PptxBounds 是幻灯片坐标系中的矩形。
type PptxBounds struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Validate 校验矩形有效性。
func (b PptxBounds) Validate() error {
	if !pptxFinite(b.X, b.Y, b.Width, b.Height) || b.Width < 0 || b.Height < 0 {
		return fmt.Errorf("PPTX 元素矩形无效")
	}
	return nil
}

// PptxElement 是一页中可命/可引用的稳定元素；表格单元格单独成项，保留表格身份。
type PptxElement struct {
	SlideIndex int             `json:"slideIndex"`
	SlidePart  string          `json:"slidePart"`
	NodeID     string          `json:"nodeId"`
	NodePath   string          `json:"nodePath,omitempty"`
	NodeName   string          `json:"nodeName"`
	NodeType   PptxElementType `json:"nodeType"`
	Text       string          `json:"text,omitempty"`
	Bounds     PptxBounds      `json:"bounds"`
	ZIndex     int             `json:"zIndex"`
	RowIndex   int             `json:"rowIndex,omitempty"`
	CellIndex  int             `json:"cellIndex,omitempty"`
}

// Validate 校验元素身份、类型、几何与表格单元格坐标。
func (e PptxElement) Validate(pageIndex int) error {
	if e.SlideIndex != pageIndex || e.SlideIndex < 0 {
		return fmt.Errorf("PPTX 元素页索引不一致")
	}
	if strings.TrimSpace(e.SlidePart) == "" || !strings.HasPrefix(e.SlidePart, "ppt/slides/") ||
		!strings.HasSuffix(e.SlidePart, ".xml") {
		return fmt.Errorf("PPTX 元素缺少幻灯片部件")
	}
	if strings.TrimSpace(e.NodeID) == "" || e.NodeID != strings.TrimSpace(e.NodeID) {
		return fmt.Errorf("PPTX 元素缺少节点身份")
	}
	if !IsValidPptxElementType(e.NodeType) {
		return fmt.Errorf("PPTX 元素类型无效: %q", e.NodeType)
	}
	if err := e.Bounds.Validate(); err != nil {
		return err
	}
	if e.ZIndex < 0 || e.ZIndex > PptxMaxPageElements {
		return fmt.Errorf("PPTX 元素层级无效")
	}
	if e.NodeType == PptxElementTableCell {
		if e.RowIndex < 0 || e.CellIndex < 0 {
			return fmt.Errorf("PPTX 表格单元格缺少行列坐标")
		}
	}
	if len(e.Text) > MaxContextReferenceTextSize {
		return fmt.Errorf("PPTX 元素文字超过上限")
	}
	if len(e.NodePath) > MaxReferenceFieldBytes {
		return fmt.Errorf("PPTX 元素路径超过上限")
	}
	return nil
}

// PptxLink 是一个链接矩形；TargetSlide 为 nil 时按 Href 处理。
// TargetSlide 为 0-based 文档内页索引；外部链接必须通过 Office 链接清洗。
type PptxLink struct {
	Left        float64 `json:"left"`
	Top         float64 `json:"top"`
	Right       float64 `json:"right"`
	Bottom      float64 `json:"bottom"`
	Href        string  `json:"href,omitempty"`
	TargetSlide *int    `json:"targetSlide,omitempty"`
}

// Validate 校验链接矩形与目标；内部跳转与安全外链二选一。
func (l PptxLink) Validate() error {
	if !pptxFinite(l.Left, l.Top, l.Right, l.Bottom) || l.Right < l.Left || l.Bottom < l.Top {
		return fmt.Errorf("PPTX 链接矩形无效")
	}
	if l.TargetSlide != nil {
		if *l.TargetSlide < 0 || *l.TargetSlide >= PptxMaxPages {
			return fmt.Errorf("PPTX 链接目标页无效")
		}
		if strings.TrimSpace(l.Href) != "" {
			return fmt.Errorf("PPTX 链接目标二义")
		}
		return nil
	}
	if strings.TrimSpace(l.Href) == "" || SanitizeOfficeHref(l.Href) != l.Href {
		return fmt.Errorf("PPTX 链接目标不安全或缺失")
	}
	return nil
}

// IsExternal 判断链接是否需要交给系统打开。
func (l PptxLink) IsExternal() bool {
	return l.TargetSlide == nil && l.Href != "" && !strings.HasPrefix(l.Href, "#")
}

// PptxPageInfo 是一页的稳定模型；Chars/Links 在渲染结果中回填。
type PptxPageInfo struct {
	Index     int           `json:"index"`
	SlidePart string        `json:"slidePart"`
	Hidden    bool          `json:"hidden,omitempty"`
	Elements  []PptxElement `json:"elements"`
}

// Validate 校验页身份、元素规模与表格单元格身份。
func (p PptxPageInfo) Validate() error {
	if p.Index < 0 || p.Index >= PptxMaxPages {
		return fmt.Errorf("PPTX 页索引无效")
	}
	if strings.TrimSpace(p.SlidePart) == "" {
		return fmt.Errorf("PPTX 页缺少幻灯片部件")
	}
	if len(p.Elements) == 0 || len(p.Elements) > PptxMaxPageElements {
		return fmt.Errorf("PPTX 页元素数量无效")
	}
	for _, element := range p.Elements {
		if err := element.Validate(p.Index); err != nil {
			return err
		}
	}
	return nil
}

// PptxModel 是一份演示文稿的只读模型；页宽高为幻灯片坐标单位。
type PptxModel struct {
	Kind   string         `json:"kind,omitempty"`
	Width  float64        `json:"width"`
	Height float64        `json:"height"`
	Pages  []PptxPageInfo `json:"pages"`
}

// HasValidKind 判断引擎返回的类型标签；空值兼容早期调用方。
func (m PptxModel) HasValidKind() bool {
	return m.Kind == "" || m.Kind == "pptx"
}

// Validate 校验页数、尺寸与元素总规模。
func (m PptxModel) Validate() error {
	if !m.HasValidKind() {
		return fmt.Errorf("PPTX 模型类型无效")
	}
	if !pptxDimension(m.Width) || !pptxDimension(m.Height) {
		return fmt.Errorf("PPTX 幻灯片尺寸无效")
	}
	if len(m.Pages) == 0 || len(m.Pages) > PptxMaxPages {
		return fmt.Errorf("PPTX 页数无效或超过上限")
	}
	elements := 0
	for index, page := range m.Pages {
		if page.Index != index {
			return fmt.Errorf("PPTX 页顺序无效")
		}
		if err := page.Validate(); err != nil {
			return err
		}
		elements += len(page.Elements)
	}
	if elements > PptxMaxDocumentElements {
		return fmt.Errorf("PPTX 全文元素超过上限")
	}
	return nil
}

// PptxPageRender 是一次页面渲染结果；Chars/Links 为幻灯片坐标。
