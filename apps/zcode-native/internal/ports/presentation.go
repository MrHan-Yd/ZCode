package ports

import (
	"context"
	"errors"

	"zcode-native/internal/contracts"
)

// ErrPresentationEngineUnavailable 表示 PPTX 内容引擎缺失或启动失败。
var ErrPresentationEngineUnavailable = errors.New("PPTX 内容引擎未安装")

// PresentationSource 是受控内容引擎的只读输入；Data 只来自 Host 授权读取。
type PresentationSource struct {
	Path string
	Data []byte
}

// PresentationDocument 只提供只读模型、页面渲染与 PDF 导出，不暴露编辑/保存。
type PresentationDocument interface {
	Model() contracts.PptxModel
	// RenderPage 渲染一页并返回字符框与链接；scale 为幻灯片坐标的像素倍率。
	RenderPage(ctx context.Context, index int, scale float64) (contracts.PptxPageRender, error)
	// RenderThumbnail 只截图，不测量字符/链接，用于缩略图。
	RenderThumbnail(ctx context.Context, index int, scale float64) (contracts.PptxPageRender, error)
	// ExportPDF 在内容上下文中排版全部可见页并返回 PDF 字节。
	ExportPDF(ctx context.Context) ([]byte, error)
	Close()
}

// PresentationEngine 打开授权字节并返回独立文档租约。
type PresentationEngine interface {
	OpenPresentation(ctx context.Context, source PresentationSource) (PresentationDocument, error)
}

// PresentationPDFSaver 是导出 PDF 的平台保存端口；取消不视为错误。
type PresentationPDFSaver interface {
	SavePDF(ctx context.Context, suggestedName string, data []byte) (path string, canceled bool, err error)
}
