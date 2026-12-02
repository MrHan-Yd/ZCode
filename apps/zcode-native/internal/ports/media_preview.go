package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// MediaPreviewSource 是 ND24 媒体预览的准备端口。
//
// Host 负责授权本地路径或返回远端 URL/内联字节；原生端只消费结果，
// 不自行拼接媒体 URL，也不为播放另起读取通道。
type MediaPreviewSource interface {
	// PrepareMediaPreview 返回指定媒体的可播放来源。
	PrepareMediaPreview(ctx context.Context, path string, kind contracts.PreviewMediaKind) (contracts.MediaPreviewPreparation, error)
	// ReleaseMediaPreview 释放 Host 侧预览租约；本地路径或无 previewId 时为空操作。
	ReleaseMediaPreview(ctx context.Context, previewID string) error
}
