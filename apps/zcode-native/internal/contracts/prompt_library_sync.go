package contracts

import (
	"fmt"
	"strings"
)

// 本文件镜像 packages/services/src/config-sync/types.ts 中提示词库同步需要的
// 结果形状。与 config_sync.go/config_sync_outcomes.go 共用错误码、状态与备份 DTO，
// 这里只补充 prompt-library 同步专用的下载计划/应用/上传/还原联合。

// SecretWarning / PlanEntry 复用既有同步 DTO 的字段形状。
type (
	SecretWarning = ConfigSyncSecretWarning
	PlanEntry     = ConfigSyncPlanEntry
)

// IsValidConfigSyncStrategy 判断下载应用策略是否合法。
func IsValidConfigSyncStrategy(strategy string) bool {
	return strategy == ConfigSyncStrategyMerge || strategy == ConfigSyncStrategyReplace
}

// ConfigSyncDownloadPlan 是 previewDownload 的结果信封：status=ok 或 error。
type ConfigSyncDownloadPlan struct {
	Status                    string                        `json:"status"`
	RemoteRevision            int                           `json:"remoteRevision"`
	RemoteUpdatedAt           string                        `json:"remoteUpdatedAt"`
	GistIDShort               string                        `json:"gistIdShort"`
	GistURL                   string                        `json:"gistUrl"`
	Entries                   []PlanEntry                   `json:"entries"`
	LocalChangedSinceLastSync bool                          `json:"localChangedSinceLastSync"`
	RemoteSkipped             []ConfigSyncSkippedRemoteFile `json:"remoteSkipped"`
	Error                     *ConfigSyncError              `json:"error"`
}

// Validate 校验下载计划：error 时只要求 Error；成功时必须为 ok 且计划字段完整。
func (p ConfigSyncDownloadPlan) Validate() error {
	isError, err := validateOutcomeError(p.Status, p.Error)
	if err != nil {
		return err
	}
	if isError {
		return nil
	}
	if p.Status != ConfigSyncOutcomeOK {
		return fmt.Errorf("下载计划状态无效: %s", p.Status)
	}
	if p.RemoteRevision < 0 {
		return fmt.Errorf("下载计划 remoteRevision 不能为负")
	}
	if strings.TrimSpace(p.RemoteUpdatedAt) == "" {
		return fmt.Errorf("下载计划缺少 remoteUpdatedAt")
	}
	if strings.TrimSpace(p.GistIDShort) == "" {
		return fmt.Errorf("下载计划缺少 gistIdShort")
	}
	if strings.TrimSpace(p.GistURL) == "" {
		return fmt.Errorf("下载计划缺少 gistUrl")
	}
	for index, entry := range p.Entries {
		if err := entry.Validate(); err != nil {
			return fmt.Errorf("下载计划第 %d 条: %w", index+1, err)
		}
	}
	for index, skipped := range p.RemoteSkipped {
		if err := skipped.Validate(); err != nil {
			return fmt.Errorf("下载计划第 %d 个远端跳过项: %w", index+1, err)
		}
	}
	return nil
}

// ConfigSyncUploadResult 是 uploadToGithub 的结果信封：ok / unchanged / error。
type ConfigSyncUploadResult struct {
	Status         string           `json:"status"`
	GistIDShort    string           `json:"gistIdShort"`
	GistURL        string           `json:"gistUrl"`
	RemoteRevision int              `json:"remoteRevision"`
	ItemCount      int              `json:"itemCount"`
	Error          *ConfigSyncError `json:"error"`
}

// Validate 校验上传结果：error 时只要求 Error；成功时状态与字段合法。
func (r ConfigSyncUploadResult) Validate() error {
	isError, err := validateOutcomeError(r.Status, r.Error)
	if err != nil {
		return err
	}
	if isError {
		return nil
	}
	switch r.Status {
	case ConfigSyncOutcomeOK, ConfigSyncUploadUnchanged:
	default:
		return fmt.Errorf("上传结果状态无效: %s", r.Status)
	}
	if strings.TrimSpace(r.GistIDShort) == "" {
		return fmt.Errorf("上传结果缺少 gistIdShort")
	}
	if strings.TrimSpace(r.GistURL) == "" {
		return fmt.Errorf("上传结果缺少 gistUrl")
	}
	if r.RemoteRevision < 0 {
		return fmt.Errorf("上传结果 remoteRevision 不能为负")
	}
	if r.ItemCount < 0 {
		return fmt.Errorf("上传结果 itemCount 不能为负")
	}
	return nil
}

// ConfigSyncDownloadResult 是 applyDownload 的结果信封：ok / up_to_date / error。
type ConfigSyncDownloadResult struct {
	Status         string            `json:"status"`
	Applied        ConfigSyncApplied `json:"applied"`
	RemoteRevision int               `json:"remoteRevision"`
	BackupDir      *string           `json:"backupDir"`
	Error          *ConfigSyncError  `json:"error"`
}

// Validate 校验应用结果：error 时只要求 Error；ok 必须有备份目录，up_to_date 不得有。
func (r ConfigSyncDownloadResult) Validate() error {
	isError, err := validateOutcomeError(r.Status, r.Error)
	if err != nil {
		return err
	}
	if isError {
		return nil
	}
	if err := r.Applied.Validate(); err != nil {
		return err
	}
	if r.RemoteRevision < 0 {
		return fmt.Errorf("应用结果 remoteRevision 不能为负")
	}
	switch r.Status {
	case ConfigSyncOutcomeOK:
		if r.BackupDir == nil || strings.TrimSpace(*r.BackupDir) == "" {
			return fmt.Errorf("应用结果 ok 必须携带 backupDir")
		}
	case ConfigSyncApplyUpToDate:
		if r.BackupDir != nil {
			return fmt.Errorf("应用结果 up_to_date 不得携带 backupDir")
		}
	default:
		return fmt.Errorf("应用结果状态无效: %s", r.Status)
	}
	return nil
}

// ConfigSyncRestoreResult 是 restoreSyncBackup 的结果信封：ok / error。
type ConfigSyncRestoreResult struct {
	Status          string           `json:"status"`
	BackupDir       string           `json:"backupDir"`
	SafetyBackupDir string           `json:"safetyBackupDir"`
	ItemCount       *int             `json:"itemCount"`
	Error           *ConfigSyncError `json:"error"`
}

// Validate 校验还原结果：error 时只要求 Error；成功时目录非空、条目数非负（若给出）。
func (r ConfigSyncRestoreResult) Validate() error {
	isError, err := validateOutcomeError(r.Status, r.Error)
	if err != nil {
		return err
	}
	if isError {
		return nil
	}
	if r.Status != ConfigSyncOutcomeOK {
		return fmt.Errorf("还原结果状态无效: %s", r.Status)
	}
	if strings.TrimSpace(r.BackupDir) == "" {
		return fmt.Errorf("还原结果缺少 backupDir")
	}
	if strings.TrimSpace(r.SafetyBackupDir) == "" {
		return fmt.Errorf("还原结果缺少 safetyBackupDir")
	}
	if r.ItemCount != nil && *r.ItemCount < 0 {
		return fmt.Errorf("还原结果 itemCount 不能为负")
	}
	return nil
}

// ConfigSyncErrorCodeText 按错误码返回中文解释；未知码回退为空串。
func ConfigSyncErrorCodeText(code string) string {
	switch code {
	case ConfigSyncErrorNotAuthenticated:
		return "尚未登录 GitHub，请先完成授权。"
	case ConfigSyncErrorUnauthorized:
		return "GitHub 授权已失效，请重新登录。"
	case ConfigSyncErrorInsufficientScope:
		return "GitHub 权限不足，需要 gist 写入权限。"
	case ConfigSyncErrorNotFound:
		return "远端 gist 不存在或已被删除。"
	case ConfigSyncErrorRateLimited:
		return "GitHub 请求过于频繁，请稍后重试。"
	case ConfigSyncErrorNetwork:
		return "网络连接失败，请检查网络后重试。"
	case ConfigSyncErrorTimeout:
		return "请求超时，请稍后重试。"
	case ConfigSyncErrorRemoteInvalid:
		return "远端数据格式无效，未做任何修改。"
	case ConfigSyncErrorTooLarge:
		return "内容超过 GitHub 大小限制。"
	case ConfigSyncErrorLocalInvalid:
		return "本地提示词库不可写（可能已损坏或版本过新）。"
	case ConfigSyncErrorConflict:
		return "远端已被其他窗口修改，请重新预览后再应用。"
	case ConfigSyncErrorBusy:
		return "已有同步操作进行中，请稍后再试。"
	case ConfigSyncErrorSecretWarning:
		return "检测到疑似密钥，已暂停上传；请确认后再继续。"
	case ConfigSyncErrorUnknown:
		return "同步失败，请稍后重试。"
	default:
		return ""
	}
}

// ConfigSyncErrorText 返回面向用户的中文解释；未知码优先回退技术 message。
func ConfigSyncErrorText(err ConfigSyncError) string {
	if text := ConfigSyncErrorCodeText(err.Code); text != "" {
		return text
	}
	if strings.TrimSpace(err.Message) != "" {
		return err.Message
	}
	return "同步失败，请稍后重试。"
}
