package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// FileClient 把 ND21 文件浏览映射到 Host 的 file channel。
//
// 只做编码与严格解码；目录缓存、请求序号与失效属于 app 层。
type FileClient struct {
	conn ports.ChannelConn
}

// NewFileClient 用已握手连接构造客户端。
func NewFileClient(conn ports.ChannelConn) (*FileClient, error) {
	if conn == nil {
		return nil, fmt.Errorf("file client 需要已握手的 channel")
	}
	return &FileClient{conn: conn}, nil
}

// ReadDir 调用 file.readdir。
func (c *FileClient) ReadDir(ctx context.Context, path string, includeHidden bool) ([]contracts.FileNode, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("读取目录需要路径")
	}
	raw, err := c.conn.Call(ctx, ChannelWorkspaceFile, "readdir", []any{map[string]any{
		"path": path, "includeHidden": includeHidden,
	}})
	if err != nil {
		return nil, fmt.Errorf("读取目录失败: %w", err)
	}
	var nodes []contracts.FileNode
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return nil, fmt.Errorf("解析目录条目失败: %w", err)
	}
	for _, node := range nodes {
		if err := node.Validate(); err != nil {
			return nil, err
		}
	}
	contracts.SortFileNodes(nodes)
	return nodes, nil
}

// StatFile 调用 file.stat。
func (c *FileClient) StatFile(ctx context.Context, path string) (contracts.FileStat, error) {
	if strings.TrimSpace(path) == "" {
		return contracts.FileStat{}, fmt.Errorf("文件状态需要路径")
	}
	raw, err := c.conn.Call(ctx, ChannelWorkspaceFile, "stat", []any{map[string]any{"path": path}})
	if err != nil {
		return contracts.FileStat{}, fmt.Errorf("读取文件状态失败: %w", err)
	}
	var stat contracts.FileStat
	if err := json.Unmarshal(raw, &stat); err != nil {
		return contracts.FileStat{}, fmt.Errorf("解析文件状态失败: %w", err)
	}
	if stat.Type != "file" && stat.Type != "directory" {
		return contracts.FileStat{}, fmt.Errorf("未知文件类型 %q", stat.Type)
	}
	return stat, nil
}

// ReadTextFile 调用 file.readTextFile；length<=0 使用 ND21 预览上限。
func (c *FileClient) ReadTextFile(ctx context.Context, path string, offset, length int) (contracts.FileTextSlice, error) {
	if strings.TrimSpace(path) == "" {
		return contracts.FileTextSlice{}, fmt.Errorf("读取文本需要路径")
	}
	if offset < 0 {
		offset = 0
	}
	if length <= 0 {
		length = contracts.FileViewerMaxTextBytes
	}
	params := map[string]any{"path": path, "offset": offset, "length": length}
	raw, err := c.conn.Call(ctx, ChannelWorkspaceFile, "readTextFile", []any{params})
	if err != nil {
		return contracts.FileTextSlice{}, fmt.Errorf("读取文本失败: %w", err)
	}
	var slice contracts.FileTextSlice
	if err := json.Unmarshal(raw, &slice); err != nil {
		return contracts.FileTextSlice{}, fmt.Errorf("解析文本切片失败: %w", err)
	}
	return slice, nil
}

// ReadFileRange 调用 file.readFileRange，返回原始字节。
//
// Host 对顶层 Uint8Array 走二进制帧；Channel 转成 JSON 后是 base64 字符串，
// 这里统一解码。length<=0 时使用 PDF 分片默认值。
func (c *FileClient) ReadFileRange(ctx context.Context, path string, offset int64, length int) ([]byte, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("读取文件范围需要路径")
	}
	if offset < 0 {
		offset = 0
	}
	if length <= 0 {
		length = contracts.PDFRangeChunkBytes
	}
	params := map[string]any{"path": path, "offset": offset, "length": length}
	raw, err := c.conn.Call(ctx, ChannelWorkspaceFile, "readFileRange", []any{params})
	if err != nil {
		return nil, fmt.Errorf("读取文件范围失败: %w", err)
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var data []byte
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("解析文件范围失败: %w", err)
	}
	return data, nil
}

// ReadMediaPreview 调用 file.readMediaPreview；maxBytes<=0 时使用 Host 默认上限。
func (c *FileClient) ReadMediaPreview(ctx context.Context, path string, maxBytes int) (contracts.FileMediaPreview, error) {
	if strings.TrimSpace(path) == "" {
		return contracts.FileMediaPreview{}, fmt.Errorf("读取图片预览需要路径")
	}
	params := map[string]any{"path": path}
	if maxBytes > 0 {
		params["maxBytes"] = maxBytes
	}
	raw, err := c.conn.Call(ctx, ChannelWorkspaceFile, "readMediaPreview", []any{params})
	if err != nil {
		return contracts.FileMediaPreview{}, fmt.Errorf("读取图片预览失败: %w", err)
	}
	var preview contracts.FileMediaPreview
	if err := json.Unmarshal(raw, &preview); err != nil {
		return contracts.FileMediaPreview{}, fmt.Errorf("解析图片预览失败: %w", err)
	}
	if err := preview.Validate(); err != nil {
		return contracts.FileMediaPreview{}, err
	}
	return preview, nil
}

// SearchWorkspaceFiles 调用 file.searchWorkspaceFiles。
func (c *FileClient) SearchWorkspaceFiles(ctx context.Context, rootPath, workspaceIdentity, query string, limit int) ([]contracts.FileEntry, error) {
	if limit <= 0 || limit > contracts.FileTreeSearchLimit {
		limit = contracts.FileTreeSearchLimit
	}
	params := map[string]any{"rootPath": rootPath, "query": query, "limit": limit}
	if identity := strings.TrimSpace(workspaceIdentity); identity != "" {
		params["workspaceIdentity"] = identity
	}
	raw, err := c.conn.Call(ctx, ChannelWorkspaceFile, "searchWorkspaceFiles", []any{params})
	if err != nil {
		return nil, fmt.Errorf("搜索 workspace 文件失败: %w", err)
	}
	var entries []contracts.FileEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("解析 workspace 文件结果失败: %w", err)
	}
	return entries, nil
}

var _ ports.FileBrowserSource = (*FileClient)(nil)
