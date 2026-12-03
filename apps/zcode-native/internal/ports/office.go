package ports

import (
	"context"
	"errors"

	"zcode-native/internal/contracts"
)

var ErrOfficeEngineUnavailable = errors.New("Office 内容引擎未安装")

type OfficeSource struct {
	Path string
	Kind contracts.OfficePreviewKind
	Data []byte
}

// OfficeDocument 只提供读取与排版，不暴露修改、公式求值、宏或文件保存。
type OfficeDocument interface {
	Model() contracts.OfficeModel
	RenderPage(ctx context.Context, index int) (contracts.OfficePageRender, error)
	ReadSheet(ctx context.Context, index int) (contracts.OfficeSheet, error)
	Close()
}

type OfficeEngine interface {
	Open(ctx context.Context, source OfficeSource) (OfficeDocument, error)
}
