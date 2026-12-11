package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// PromptLibraryClient 把原生提示词库映射到 Host 的 prompt-library 服务。
//
// 只做参数形状、结果解码与错误包装；30s 缓存、单飞 busy、同步 phase 属于 app 层。
type PromptLibraryClient struct{ source ports.ChannelSource }

// NewPromptLibraryClientFrom 按需解析窗口 Host 连接；Host 重启后自动使用新连接。
func NewPromptLibraryClientFrom(source ports.ChannelSource) (*PromptLibraryClient, error) {
	if source == nil {
		return nil, fmt.Errorf("提示词库 client 需要原生 Host 连接来源")
	}
	return &PromptLibraryClient{source: source}, nil
}

func (c *PromptLibraryClient) call(ctx context.Context, method string, args []any) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || c.source == nil {
		return nil, fmt.Errorf("提示词库 client 未初始化")
	}
	conn, err := c.source.Channel()
	if err != nil {
		return nil, fmt.Errorf("提示词 Host 连接不可用: %w", err)
	}
	if conn == nil {
		return nil, fmt.Errorf("提示词 Host 尚未连接")
	}
	raw, err := conn.Call(ctx, ChannelPromptLibrary, method, args)
	if err != nil {
		return nil, fmt.Errorf("%s.%s 失败: %w", ChannelPromptLibrary, method, err)
	}
	return raw, nil
}

func promptLibraryProtocolError(method string, err error) error {
	return fmt.Errorf("%w: prompt-library.%s 结果无效: %v", contracts.ErrProtocol, method, err)
}

func promptLibraryID(id string) (string, error) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return "", fmt.Errorf("提示词 id 不能为空")
	}
	return trimmed, nil
}

// promptLibraryInputArgs 归一表单值后构造 Host 参数；alias 空串表示清除。
func promptLibraryInputArgs(input contracts.PromptTemplateInput) (map[string]any, error) {
	normalized, err := contracts.NormalizePromptTemplateInput(input)
	if err != nil {
		return nil, err
	}
	tags := normalized.Tags
	if tags == nil {
		tags = []string{}
	}
	return map[string]any{
		"title":   normalized.Title,
		"content": normalized.Content,
		"tags":    tags,
		"alias":   normalized.Alias,
	}, nil
}

func (c *PromptLibraryClient) decodeMutation(ctx context.Context, method string, args []any, requireItem bool) (contracts.PromptLibraryMutationResult, error) {
	raw, err := c.call(ctx, method, args)
	if err != nil {
		return contracts.PromptLibraryMutationResult{}, err
	}
	var result contracts.PromptLibraryMutationResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.PromptLibraryMutationResult{}, promptLibraryProtocolError(method, err)
	}
	validate := result.Validate
	if !requireItem {
		validate = result.ValidateWithoutItem
	}
	if err = validate(); err != nil {
		return contracts.PromptLibraryMutationResult{}, promptLibraryProtocolError(method, err)
	}
	return result, nil
}

// List 读取全部摘要；readOnly/warning 由 Host 决定。
func (c *PromptLibraryClient) List(ctx context.Context) (contracts.PromptLibraryListResult, error) {
	raw, err := c.call(ctx, "list", []any{})
	if err != nil {
		return contracts.PromptLibraryListResult{}, err
	}
	var result contracts.PromptLibraryListResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.PromptLibraryListResult{}, promptLibraryProtocolError("list", err)
	}
	if err = result.Validate(); err != nil {
		return contracts.PromptLibraryListResult{}, promptLibraryProtocolError("list", err)
	}
	return result, nil
}

// Get 读取单条正文；not-found 以 ok:false 返回。
func (c *PromptLibraryClient) Get(ctx context.Context, id string) (contracts.PromptLibraryMutationResult, error) {
	trimmed, err := promptLibraryID(id)
	if err != nil {
		return contracts.PromptLibraryMutationResult{}, err
	}
	return c.decodeMutation(ctx, "get", []any{map[string]any{"id": trimmed}}, true)
}

// Create 新建提示词；客户端 id 一律不发送。
func (c *PromptLibraryClient) Create(ctx context.Context, input contracts.PromptTemplateInput) (contracts.PromptLibraryMutationResult, error) {
	args, err := promptLibraryInputArgs(input)
	if err != nil {
		return contracts.PromptLibraryMutationResult{}, err
	}
	return c.decodeMutation(ctx, "create", []any{args}, true)
}

// Update 更新提示词；expectedUpdatedAt 非空时用于冲突检测。
func (c *PromptLibraryClient) Update(ctx context.Context, id string, input contracts.PromptTemplateInput, expectedUpdatedAt *float64) (contracts.PromptLibraryMutationResult, error) {
	trimmed, err := promptLibraryID(id)
	if err != nil {
		return contracts.PromptLibraryMutationResult{}, err
	}
	args, err := promptLibraryInputArgs(input)
	if err != nil {
		return contracts.PromptLibraryMutationResult{}, err
	}
	args["id"] = trimmed
	if expectedUpdatedAt != nil {
		args["expectedUpdatedAt"] = *expectedUpdatedAt
	}
	return c.decodeMutation(ctx, "update", []any{args}, true)
}

// Remove 删除提示词；Host 幂等，未知 id 也返回 ok:true。
func (c *PromptLibraryClient) Remove(ctx context.Context, id string) (contracts.PromptLibraryMutationResult, error) {
	trimmed, err := promptLibraryID(id)
	if err != nil {
		return contracts.PromptLibraryMutationResult{}, err
	}
	return c.decodeMutation(ctx, "remove", []any{map[string]any{"id": trimmed}}, false)
}

// SetPinned 设置置顶；成功才返回新的正文项。
func (c *PromptLibraryClient) SetPinned(ctx context.Context, id string, pinned bool) (contracts.PromptLibraryMutationResult, error) {
	trimmed, err := promptLibraryID(id)
	if err != nil {
		return contracts.PromptLibraryMutationResult{}, err
	}
	return c.decodeMutation(ctx, "setPinned", []any{map[string]any{"id": trimmed, "pinned": pinned}}, true)
}

// RecordUsage 记录一次使用；Host 返回 void，失败由调用方忽略。
func (c *PromptLibraryClient) RecordUsage(ctx context.Context, id string) error {
	trimmed, err := promptLibraryID(id)
	if err != nil {
		return err
	}
	raw, err := c.call(ctx, "recordUsage", []any{map[string]any{"id": trimmed}})
	if err != nil {
		return err
	}
	trimmedRaw := strings.TrimSpace(string(raw))
	if trimmedRaw != "" && trimmedRaw != "null" && trimmedRaw != "{}" {
		return promptLibraryProtocolError("recordUsage", fmt.Errorf("期望空返回"))
	}
	return nil
}

// Reset 先备份当前文件再写入空 v1；损坏隔离时仍可执行。
func (c *PromptLibraryClient) Reset(ctx context.Context) (contracts.PromptLibraryMutationResult, error) {
	return c.decodeMutation(ctx, "reset", []any{}, false)
}

// SyncStatus 读取同步状态；方法缺失时调用方降级隐藏同步入口。
func (c *PromptLibraryClient) SyncStatus(ctx context.Context) (contracts.ConfigSyncStatus, error) {
	raw, err := c.call(ctx, "getSyncStatus", []any{})
	if err != nil {
		return contracts.ConfigSyncStatus{}, err
	}
	var status contracts.ConfigSyncStatus
	if err = json.Unmarshal(raw, &status); err != nil {
		return contracts.ConfigSyncStatus{}, promptLibraryProtocolError("getSyncStatus", err)
	}
	if err = status.Validate(); err != nil {
		return contracts.ConfigSyncStatus{}, promptLibraryProtocolError("getSyncStatus", err)
	}
	return status, nil
}

// Upload 上传到 GitHub；confirmSecretUpload 仅在用户确认疑似密钥后为 true。
func (c *PromptLibraryClient) Upload(ctx context.Context, confirmSecretUpload bool) (contracts.ConfigSyncUploadResult, error) {
	raw, err := c.call(ctx, "uploadToGithub", []any{map[string]any{"confirmSecretUpload": confirmSecretUpload}})
	if err != nil {
		return contracts.ConfigSyncUploadResult{}, err
	}
	var result contracts.ConfigSyncUploadResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.ConfigSyncUploadResult{}, promptLibraryProtocolError("uploadToGithub", err)
	}
	if err = result.Validate(); err != nil {
		return contracts.ConfigSyncUploadResult{}, promptLibraryProtocolError("uploadToGithub", err)
	}
	return result, nil
}

// PreviewDownload 只读取远端并生成计划，不写盘。
func (c *PromptLibraryClient) PreviewDownload(ctx context.Context) (contracts.ConfigSyncDownloadPlan, error) {
	raw, err := c.call(ctx, "previewDownload", []any{})
	if err != nil {
		return contracts.ConfigSyncDownloadPlan{}, err
	}
	var plan contracts.ConfigSyncDownloadPlan
	if err = json.Unmarshal(raw, &plan); err != nil {
		return contracts.ConfigSyncDownloadPlan{}, promptLibraryProtocolError("previewDownload", err)
	}
	if err = plan.Validate(); err != nil {
		return contracts.ConfigSyncDownloadPlan{}, promptLibraryProtocolError("previewDownload", err)
	}
	return plan, nil
}

// ApplyDownload 按预期 revision 应用下载计划；replace 需要显式确认。
func (c *PromptLibraryClient) ApplyDownload(ctx context.Context, strategy string, expectedRemoteRevision int, confirmReplace bool) (contracts.ConfigSyncDownloadResult, error) {
	if !contracts.IsValidConfigSyncStrategy(strategy) {
		return contracts.ConfigSyncDownloadResult{}, fmt.Errorf("下载策略无效: %s", strategy)
	}
	if expectedRemoteRevision < 0 {
		return contracts.ConfigSyncDownloadResult{}, fmt.Errorf("expectedRemoteRevision 不能为负")
	}
	raw, err := c.call(ctx, "applyDownload", []any{map[string]any{
		"strategy":               strategy,
		"expectedRemoteRevision": expectedRemoteRevision,
		"confirmReplace":         confirmReplace,
	}})
	if err != nil {
		return contracts.ConfigSyncDownloadResult{}, err
	}
	var result contracts.ConfigSyncDownloadResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.ConfigSyncDownloadResult{}, promptLibraryProtocolError("applyDownload", err)
	}
	if err = result.Validate(); err != nil {
		return contracts.ConfigSyncDownloadResult{}, promptLibraryProtocolError("applyDownload", err)
	}
	return result, nil
}

// ListSyncBackups 读取本地备份列表；新的在前。
func (c *PromptLibraryClient) ListSyncBackups(ctx context.Context) (contracts.ConfigSyncBackupList, error) {
	raw, err := c.call(ctx, "listSyncBackups", []any{})
	if err != nil {
		return contracts.ConfigSyncBackupList{}, err
	}
	var list contracts.ConfigSyncBackupList
	if err = json.Unmarshal(raw, &list); err != nil {
		return contracts.ConfigSyncBackupList{}, promptLibraryProtocolError("listSyncBackups", err)
	}
	if err = list.Validate(); err != nil {
		return contracts.ConfigSyncBackupList{}, promptLibraryProtocolError("listSyncBackups", err)
	}
	return list, nil
}

// RestoreSyncBackup 从已知本地备份还原；还原前 Host 自动安全备份。
func (c *PromptLibraryClient) RestoreSyncBackup(ctx context.Context, backupDir string) (contracts.ConfigSyncRestoreResult, error) {
	trimmed := strings.TrimSpace(backupDir)
	if trimmed == "" {
		return contracts.ConfigSyncRestoreResult{}, fmt.Errorf("备份目录不能为空")
	}
	raw, err := c.call(ctx, "restoreSyncBackup", []any{map[string]any{"backupDir": trimmed}})
	if err != nil {
		return contracts.ConfigSyncRestoreResult{}, err
	}
	var result contracts.ConfigSyncRestoreResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.ConfigSyncRestoreResult{}, promptLibraryProtocolError("restoreSyncBackup", err)
	}
	if err = result.Validate(); err != nil {
		return contracts.ConfigSyncRestoreResult{}, promptLibraryProtocolError("restoreSyncBackup", err)
	}
	return result, nil
}

var _ ports.PromptLibraryGateway = (*PromptLibraryClient)(nil)
