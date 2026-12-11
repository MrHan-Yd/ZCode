package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// MemoryClient 把原生 Memory 分区映射到窗口 base Host 的 `memory` 服务。
//
// catalog、roots 与正文都只读；删除只发一次命令，索引清理由 Host 完成。
// 所有方法都不携带 workspace/remote 目标参数。
type MemoryClient struct{ source ports.ChannelSource }

// NewMemoryClientFrom 按需解析窗口 Host 连接，Host 重启后自动拿到新连接。
func NewMemoryClientFrom(source ports.ChannelSource) (*MemoryClient, error) {
	if source == nil {
		return nil, fmt.Errorf("memory client 需要原生 Host 连接来源")
	}
	return &MemoryClient{source: source}, nil
}

func (c *MemoryClient) call(ctx context.Context, method string, args []any) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || c.source == nil {
		return nil, fmt.Errorf("memory client 未初始化")
	}
	conn, err := c.source.Channel()
	if err != nil {
		return nil, fmt.Errorf("memory Host 连接不可用: %w", err)
	}
	if conn == nil {
		return nil, fmt.Errorf("memory Host 尚未连接")
	}
	raw, err := conn.Call(ctx, ChannelMemory, method, args)
	if err != nil {
		return nil, fmt.Errorf("%s.%s 失败: %w", ChannelMemory, method, err)
	}
	return raw, nil
}

func memoryProtocolError(method string, err error) error {
	return fmt.Errorf("%w: %s.%s 结果无效: %v", contracts.ErrProtocol, ChannelMemory, method, err)
}

// ListProjectMemories 读取当前生效根的 workspace/文件目录。
func (c *MemoryClient) ListProjectMemories(ctx context.Context) ([]contracts.ProjectMemoryWorkspaceSummary, error) {
	raw, err := c.call(ctx, "listProjectMemories", []any{})
	if err != nil {
		return nil, err
	}
	var workspaces []contracts.ProjectMemoryWorkspaceSummary
	if err := json.Unmarshal(raw, &workspaces); err != nil {
		return nil, memoryProtocolError("listProjectMemories", err)
	}
	for _, workspace := range workspaces {
		if err := workspace.Validate(); err != nil {
			return nil, memoryProtocolError("listProjectMemories", err)
		}
	}
	if workspaces == nil {
		workspaces = []contracts.ProjectMemoryWorkspaceSummary{}
	}
	return workspaces, nil
}

// DescribeProjectMemoryRoots 读取生效根与 inactive 根提示。
func (c *MemoryClient) DescribeProjectMemoryRoots(ctx context.Context) (contracts.ProjectMemoryRootsDescription, error) {
	raw, err := c.call(ctx, "describeProjectMemoryRoots", []any{})
	if err != nil {
		return contracts.ProjectMemoryRootsDescription{}, err
	}
	var result contracts.ProjectMemoryRootsDescription
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.ProjectMemoryRootsDescription{}, memoryProtocolError("describeProjectMemoryRoots", err)
	}
	if err := result.Validate(); err != nil {
		return contracts.ProjectMemoryRootsDescription{}, memoryProtocolError("describeProjectMemoryRoots", err)
	}
	if result.InactiveRoots == nil {
		result.InactiveRoots = []contracts.ProjectMemoryInactiveRootSummary{}
	}
	return result, nil
}

// ReadProjectMemoryFile 原样读取一个 Markdown 文件；路径守卫由 Host 最终裁决。
func (c *MemoryClient) ReadProjectMemoryFile(ctx context.Context, workspaceID, fileName string) (contracts.ProjectMemoryFileContent, error) {
	if err := contracts.ValidateProjectMemoryPathSegment("workspaceId", workspaceID); err != nil {
		return contracts.ProjectMemoryFileContent{}, err
	}
	if err := contracts.ValidateProjectMemoryPathSegment("fileName", fileName); err != nil {
		return contracts.ProjectMemoryFileContent{}, err
	}
	raw, err := c.call(ctx, "readProjectMemoryFile", []any{map[string]any{
		"workspaceId": workspaceID,
		"fileName":    fileName,
	}})
	if err != nil {
		return contracts.ProjectMemoryFileContent{}, err
	}
	var content contracts.ProjectMemoryFileContent
	if err := json.Unmarshal(raw, &content); err != nil {
		return contracts.ProjectMemoryFileContent{}, memoryProtocolError("readProjectMemoryFile", err)
	}
	if err := content.Validate(); err != nil {
		return contracts.ProjectMemoryFileContent{}, memoryProtocolError("readProjectMemoryFile", err)
	}
	return content, nil
}

// DeleteProjectMemoryFile 删除单个记忆文件；Host 负责同步清理 MEMORY.md 索引行。
func (c *MemoryClient) DeleteProjectMemoryFile(ctx context.Context, workspaceID, fileName string) error {
	if err := contracts.ValidateProjectMemoryPathSegment("workspaceId", workspaceID); err != nil {
		return err
	}
	if err := contracts.ValidateProjectMemoryPathSegment("fileName", fileName); err != nil {
		return err
	}
	raw, err := c.call(ctx, "deleteProjectMemoryFile", []any{map[string]any{
		"workspaceId": workspaceID,
		"fileName":    fileName,
	}})
	if err != nil {
		return err
	}
	// Host 的写方法以 JSON null 表示 void ACK；其它形状不能当成删除成功。
	if !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("%w: memory.deleteProjectMemoryFile 写入未返回 void ACK", contracts.ErrProtocol)
	}
	return nil
}

var _ ports.MemoryGateway = (*MemoryClient)(nil)
