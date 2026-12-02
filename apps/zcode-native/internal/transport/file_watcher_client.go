package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/ports"
)

// FileWatcherClient 把 ND21 目录监听映射到 Host 的 file-watcher channel。
//
// 服务端已做 150ms 防抖；客户端只负责 watch/unwatch 与订阅，
// 事件失效后的重读由 app.FileTreeController 负责。
type FileWatcherClient struct {
	conn ports.ChannelConn
}

// NewFileWatcherClient 用已握手连接构造客户端。
func NewFileWatcherClient(conn ports.ChannelConn) (*FileWatcherClient, error) {
	if conn == nil {
		return nil, fmt.Errorf("file-watcher client 需要已握手的 channel")
	}
	return &FileWatcherClient{conn: conn}, nil
}

// Watch 调用 file-watcher.watch。
func (c *FileWatcherClient) Watch(ctx context.Context, path string, recursive bool) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("监听目录需要路径")
	}
	raw, err := c.conn.Call(ctx, ChannelFileWatcher, "watch", []any{map[string]any{
		"path": path, "recursive": recursive,
	}})
	if err != nil {
		return "", fmt.Errorf("监听目录失败: %w", err)
	}
	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("解析 watcher id 失败: %w", err)
	}
	if strings.TrimSpace(result.ID) == "" {
		return "", fmt.Errorf("文件监听未返回 id")
	}
	return result.ID, nil
}

// Unwatch 调用 file-watcher.unwatch；已失效的 id 视为成功。
func (c *FileWatcherClient) Unwatch(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	if _, err := c.conn.Call(ctx, ChannelFileWatcher, "unwatch", []any{map[string]any{"id": id}}); err != nil {
		// Host 重启或 watcher 已自然退出时不再重试；调用方会随 workspace 关闭清理。
		return fmt.Errorf("停止监听失败: %w", err)
	}
	return nil
}

// WatchEvents 订阅 watcher 的 onDynamicChange 事件。
func (c *FileWatcherClient) WatchEvents(ctx context.Context, id string) (ports.EventStream, error) {
	if strings.TrimSpace(id) == "" {
		return nil, fmt.Errorf("订阅监听事件需要 watcher id")
	}
	return c.conn.Listen(ctx, ChannelFileWatcher, "onDynamicChange", id)
}

var _ ports.FileTreeWatcher = (*FileWatcherClient)(nil)
