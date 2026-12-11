package contracts

import (
	"fmt"
	"strings"
)

// Provider 配置 GitHub 私有 gist 同步的错误分类。
//
// 与 `packages/services/src/config-sync/types.ts` 的 ConfigSyncErrorCode 一致；
// UI 按 code 选本地化文案，message 只作技术细节，且不得含 token、文件内容或命中值。
const (
	ConfigSyncErrorNotAuthenticated  = "not_authenticated"
	ConfigSyncErrorUnauthorized      = "unauthorized"
	ConfigSyncErrorInsufficientScope = "insufficient_scope"
	ConfigSyncErrorNotFound          = "not_found"
	ConfigSyncErrorRateLimited       = "rate_limited"
	ConfigSyncErrorNetwork           = "network"
	ConfigSyncErrorTimeout           = "timeout"
	ConfigSyncErrorRemoteInvalid     = "remote_invalid"
	ConfigSyncErrorTooLarge          = "too_large"
	ConfigSyncErrorLocalInvalid      = "local_invalid"
	ConfigSyncErrorConflict          = "conflict"
	ConfigSyncErrorBusy              = "busy"
	ConfigSyncErrorSecretWarning     = "secret_warning"
	ConfigSyncErrorUnknown           = "unknown"
)

// 下载计划条目类型：add=远端新增，update=远端更新，same=一致，localOnly=仅本地存在。
const (
	ConfigSyncPlanKindAdd       = "add"
	ConfigSyncPlanKindUpdate    = "update"
	ConfigSyncPlanKindSame      = "same"
	ConfigSyncPlanKindLocalOnly = "localOnly"
)

// 远端跳过文件的原因：unknown_file=不认识的远端文件，invalid=内容非法。
const (
	ConfigSyncSkippedUnknownFile = "unknown_file"
	ConfigSyncSkippedInvalid     = "invalid"
)

// 下载应用策略：merge 保留本地独有项，replace 镜像远端（删除本地独有项）。
const (
	ConfigSyncStrategyMerge   = "merge"
	ConfigSyncStrategyReplace = "replace"
)

// 结果信封与若干固定状态；Host 成功对象自带 status，失败为 {status:"error", error}。
const (
	ConfigSyncOutcomeOK       = "ok"
	ConfigSyncOutcomeError    = "error"
	ConfigSyncUploadUnchanged = "unchanged"
	ConfigSyncApplyUpToDate   = "up_to_date"
)

// ConfigSyncSecretWarning 是疑似密钥命中位置；不包含命中值。
type ConfigSyncSecretWarning struct {
	FileName string `json:"fileName"`
	// Line 为 1 起的行号。
	Line    int    `json:"line"`
	Pattern string `json:"pattern"`
}

// Validate 校验疑似密钥命中：文件名/规则名非空，行号为正。
func (w ConfigSyncSecretWarning) Validate() error {
	if strings.TrimSpace(w.FileName) == "" {
		return fmt.Errorf("疑似密钥警告 fileName 不能为空")
	}
	if w.Line <= 0 {
		return fmt.Errorf("疑似密钥警告 line 必须为正数")
	}
	if strings.TrimSpace(w.Pattern) == "" {
		return fmt.Errorf("疑似密钥警告 pattern 不能为空")
	}
	return nil
}

// ConfigSyncError 是同步失败的技术细节；secretWarnings 仅在 secret_warning 时给出。
type ConfigSyncError struct {
	Code           string                    `json:"code"`
	Message        string                    `json:"message"`
	SecretWarnings []ConfigSyncSecretWarning `json:"secretWarnings"`
}

// Validate 校验错误信封：code 必须在枚举内；secret_warning 必须携带至少一条警告。
func (e ConfigSyncError) Validate() error {
	switch e.Code {
	case ConfigSyncErrorNotAuthenticated, ConfigSyncErrorUnauthorized,
		ConfigSyncErrorInsufficientScope, ConfigSyncErrorNotFound,
		ConfigSyncErrorRateLimited, ConfigSyncErrorNetwork,
		ConfigSyncErrorTimeout, ConfigSyncErrorRemoteInvalid,
		ConfigSyncErrorTooLarge, ConfigSyncErrorLocalInvalid,
		ConfigSyncErrorConflict, ConfigSyncErrorBusy,
		ConfigSyncErrorUnknown:
		// 这些分类不要求 secretWarnings。
	case ConfigSyncErrorSecretWarning:
		if len(e.SecretWarnings) == 0 {
			return fmt.Errorf("同步错误 secret_warning 必须携带 secretWarnings")
		}
		for index, warning := range e.SecretWarnings {
			if err := warning.Validate(); err != nil {
				return fmt.Errorf("同步错误 secret_warnings 第 %d 条: %w", index+1, err)
			}
		}
	default:
		return fmt.Errorf("同步错误 code 无效: %s", e.Code)
	}
	return nil
}

// ConfigSyncStatus 是 Provider 配置同步状态行投影。
//
// connected 只表示凭据库里存在 token，不代表 token 此刻有效；
// 未连接时不得携带 gist 标识。
type ConfigSyncStatus struct {
	Connected   bool    `json:"connected"`
	ScopeLabel  *string `json:"scopeLabel"`
	GistIDShort *string `json:"gistIdShort"`
	GistURL     *string `json:"gistUrl"`
	// LastRemoteRevision / LastSyncedAt 来自本机同步元数据。
	LastRemoteRevision        *int     `json:"lastRemoteRevision"`
	LastSyncedAt              *int64   `json:"lastSyncedAt"`
	LocalItemCount            int      `json:"localItemCount"`
	LocalFingerprint          string   `json:"localFingerprint"`
	LocalChangedSinceLastSync bool     `json:"localChangedSinceLastSync"`
	SkippedLocalFiles         []string `json:"skippedLocalFiles"`
	BackupCount               int      `json:"backupCount"`
}

// Validate 校验同步状态：计数非负；未连接时不得带 gistIdShort/gistUrl。
func (s ConfigSyncStatus) Validate() error {
	if s.LocalItemCount < 0 {
		return fmt.Errorf("同步状态 localItemCount 不能为负")
	}
	if s.BackupCount < 0 {
		return fmt.Errorf("同步状态 backupCount 不能为负")
	}
	if s.LastRemoteRevision != nil && *s.LastRemoteRevision < 0 {
		return fmt.Errorf("同步状态 lastRemoteRevision 不能为负")
	}
	if !s.Connected {
		if s.GistIDShort != nil {
			return fmt.Errorf("未连接时不得携带 gistIdShort")
		}
		if s.GistURL != nil {
			return fmt.Errorf("未连接时不得携带 gistUrl")
		}
	}
	return nil
}

// ConfigSyncBackupInfo 是一份本地备份的展示信息；itemCount 无法统计时为空。
type ConfigSyncBackupInfo struct {
	BackupDir string `json:"backupDir"`
	CreatedAt int64  `json:"createdAt"`
	ItemCount *int   `json:"itemCount"`
}

// Validate 校验备份信息：目录非空、创建时间有效、条目数非负（若给出）。
func (b ConfigSyncBackupInfo) Validate() error {
	if strings.TrimSpace(b.BackupDir) == "" {
		return fmt.Errorf("同步备份 backupDir 不能为空")
	}
	if b.CreatedAt <= 0 {
		return fmt.Errorf("同步备份 createdAt 必须为正数")
	}
	if b.ItemCount != nil && *b.ItemCount < 0 {
		return fmt.Errorf("同步备份 itemCount 不能为负")
	}
	return nil
}

// ConfigSyncBackupList 是备份列表；backups 新的在前。
type ConfigSyncBackupList struct {
	BackupRoot string                 `json:"backupRoot"`
	Backups    []ConfigSyncBackupInfo `json:"backups"`
}

// Validate 校验备份列表：根目录非空，每份备份合法。
func (l ConfigSyncBackupList) Validate() error {
	if strings.TrimSpace(l.BackupRoot) == "" {
		return fmt.Errorf("同步备份 backupRoot 不能为空")
	}
	for index, backup := range l.Backups {
		if err := backup.Validate(); err != nil {
			return fmt.Errorf("同步备份第 %d 项: %w", index+1, err)
		}
	}
	return nil
}
