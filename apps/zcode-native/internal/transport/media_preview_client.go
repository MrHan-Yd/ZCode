package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// MediaPreviewClient 把 ND24 媒体预览映射到 Host 的 media-preview channel。
//
// 只做编码与严格解码；播放器、位置与缓存属于 UI 层。
type MediaPreviewClient struct {
	conn ports.ChannelConn
}

// NewMediaPreviewClient 用已握手连接构造客户端。
func NewMediaPreviewClient(conn ports.ChannelConn) (*MediaPreviewClient, error) {
	if conn == nil {
		return nil, fmt.Errorf("media-preview client 需要已握手的 channel")
	}
	return &MediaPreviewClient{conn: conn}, nil
}

// PrepareMediaPreview 调用 media-preview.prepare。
func (c *MediaPreviewClient) PrepareMediaPreview(ctx context.Context, path string, kind contracts.PreviewMediaKind) (contracts.MediaPreviewPreparation, error) {
	if strings.TrimSpace(path) == "" {
		return contracts.MediaPreviewPreparation{}, fmt.Errorf("媒体预览需要路径")
	}
	if !contracts.IsValidPreviewMediaKind(kind) {
		return contracts.MediaPreviewPreparation{}, fmt.Errorf("未知媒体类别 %q", kind)
	}
	raw, err := c.conn.Call(ctx, ChannelMediaPreview, "prepare", []any{map[string]any{
		"path": path, "expectedKind": string(kind),
	}})
	if err != nil {
		return contracts.MediaPreviewPreparation{}, fmt.Errorf("准备媒体预览失败: %w", err)
	}
	var preparation contracts.MediaPreviewPreparation
	if err := json.Unmarshal(raw, &preparation); err != nil {
		return contracts.MediaPreviewPreparation{}, fmt.Errorf("解析媒体预览失败: %w", err)
	}
	if err := preparation.Validate(); err != nil {
		return contracts.MediaPreviewPreparation{}, err
	}
	return preparation, nil
}

// ReleaseMediaPreview 调用 media-preview.release；无 previewId 时为空操作。
func (c *MediaPreviewClient) ReleaseMediaPreview(ctx context.Context, previewID string) error {
	if strings.TrimSpace(previewID) == "" {
		return nil
	}
	if _, err := c.conn.Call(ctx, ChannelMediaPreview, "release", []any{map[string]any{
		"previewId": previewID,
	}}); err != nil {
		return fmt.Errorf("释放媒体预览失败: %w", err)
	}
	return nil
}

var _ ports.MediaPreviewSource = (*MediaPreviewClient)(nil)
