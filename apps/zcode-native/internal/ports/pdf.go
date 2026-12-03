package ports

import (
	"context"
	"errors"

	"zcode-native/internal/contracts"
)

// ErrPDFEngineUnavailable 表示本机没有可加载的 PDF 引擎；UI 显示明确安装提示。
var ErrPDFEngineUnavailable = errors.New("pdfium: PDF 引擎不可用")

// PDFRangeReader 是 PDF 懒加载读取端口；offset/length 以字节为单位。
type PDFRangeReader interface {
	ReadRange(ctx context.Context, offset int64, length int) ([]byte, error)
}

// PDFSource 是打开文档的数据来源：Data 非空时整档读取，否则用 Size+Reader 懒加载。
type PDFSource struct {
	Path   string
	Size   int64
	Data   []byte
	Reader PDFRangeReader
}

// Valid 判断来源是否可用。
func (s PDFSource) Valid() bool {
	return len(s.Data) > 0 || (s.Reader != nil && s.Size > 0)
}

// PDFDocument 是已打开的 PDF 文档；实现必须串行化同一文档调用。
type PDFDocument interface {
	// PageCount 返回总页数（>=1）。
	PageCount() int
	// PageInfo 返回页尺寸与旋转；page 为 0-based。
	PageInfo(ctx context.Context, page int) (contracts.PDFPageInfo, error)
	// RenderPage 以 scale 像素/点渲染整页 RGBA 位图。
	RenderPage(ctx context.Context, page int, scale float64) (contracts.PDFPageBitmap, error)
	// PageText 返回页面的字符框；无文本时返回空集合。
	PageText(ctx context.Context, page int) (contracts.PDFTextPage, error)
	// PageLinks 返回页面的外链与内页跳转。
	PageLinks(ctx context.Context, page int) ([]contracts.PDFLink, error)
	// Close 释放文档与回调资源；重复调用无副作用。
	Close()
}

// PDFEngine 打开 PDF 文档；实现缺失时返回 ErrPDFEngineUnavailable。
type PDFEngine interface {
	Open(ctx context.Context, source PDFSource) (PDFDocument, error)
}

// FileRangeSource 是 file.readFileRange 端口，供 PDF 分片读取使用。
type FileRangeSource interface {
	ReadFileRange(ctx context.Context, path string, offset int64, length int) ([]byte, error)
}
