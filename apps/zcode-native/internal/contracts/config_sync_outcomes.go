package contracts

import (
	"fmt"
	"strings"
)

// ConfigSyncPlanEntry 是下载计划中的一个条目；name 是稳定身份，kind 表示变化类型。
type ConfigSyncPlanEntry struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// Validate 校验计划条目：名称非空，kind 属于枚举。
func (e ConfigSyncPlanEntry) Validate() error {
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("同步计划条目 name 不能为空")
	}
	switch e.Kind {
	case ConfigSyncPlanKindAdd, ConfigSyncPlanKindUpdate, ConfigSyncPlanKindSame, ConfigSyncPlanKindLocalOnly:
	default:
		return fmt.Errorf("同步计划条目 kind 无效: %s", e.Kind)
	}
	return nil
}

// ConfigSyncSkippedRemoteFile 是远端被跳过的文件；reason 属于枚举。
type ConfigSyncSkippedRemoteFile struct {
	FileName string `json:"fileName"`
	Reason   string `json:"reason"`
}

// Validate 校验远端跳过项：文件名非空，reason 属于枚举。
func (s ConfigSyncSkippedRemoteFile) Validate() error {
	if strings.TrimSpace(s.FileName) == "" {
		return fmt.Errorf("远端跳过文件 fileName 不能为空")
	}
	switch s.Reason {
	case ConfigSyncSkippedUnknownFile, ConfigSyncSkippedInvalid:
	default:
		return fmt.Errorf("远端跳过文件 reason 无效: %s", s.Reason)
	}
	return nil
}

// validateOutcomeError 统一处理错误信封：error 时只要求 Error 非空并自身合法。
func validateOutcomeError(status string, errValue *ConfigSyncError) (isError bool, err error) {
	if status == ConfigSyncOutcomeError {
		if errValue == nil {
			return true, fmt.Errorf("同步失败结果缺少 error")
		}
		if err := errValue.Validate(); err != nil {
			return true, err
		}
		return true, nil
	}
	if errValue != nil {
		return false, fmt.Errorf("同步成功结果不得携带 error")
	}
	return false, nil
}

// ConfigSyncUploadOutcome 是上传到 gist 的结果信封。
// status: ok / unchanged / error。
type ConfigSyncUploadOutcome struct {
	Status         string           `json:"status"`
	GistIDShort    string           `json:"gistIdShort"`
	GistURL        string           `json:"gistUrl"`
	RemoteRevision int              `json:"remoteRevision"`
	ItemCount      int              `json:"itemCount"`
	Error          *ConfigSyncError `json:"error"`
}

// Validate 校验上传结果：error 时只要求 Error；成功时状态与 gist 字段/计数合法。
func (o ConfigSyncUploadOutcome) Validate() error {
	isError, err := validateOutcomeError(o.Status, o.Error)
	if err != nil {
		return err
	}
	if isError {
		return nil
	}
	switch o.Status {
	case ConfigSyncOutcomeOK, ConfigSyncUploadUnchanged:
	default:
		return fmt.Errorf("上传结果状态无效: %s", o.Status)
	}
	if strings.TrimSpace(o.GistIDShort) == "" {
		return fmt.Errorf("上传结果缺少 gistIdShort")
	}
	if strings.TrimSpace(o.GistURL) == "" {
		return fmt.Errorf("上传结果缺少 gistUrl")
	}
	if o.RemoteRevision < 0 {
		return fmt.Errorf("上传结果 remoteRevision 不能为负")
	}
	if o.ItemCount < 0 {
		return fmt.Errorf("上传结果 itemCount 不能为负")
	}
	return nil
}

// ConfigSyncPreviewOutcome 是下载预览计划的结果信封；status: ok / error。
type ConfigSyncPreviewOutcome struct {
	Status                    string                        `json:"status"`
	RemoteRevision            int                           `json:"remoteRevision"`
	RemoteUpdatedAt           string                        `json:"remoteUpdatedAt"`
	GistIDShort               string                        `json:"gistIdShort"`
	GistURL                   string                        `json:"gistUrl"`
	Entries                   []ConfigSyncPlanEntry         `json:"entries"`
	LocalChangedSinceLastSync bool                          `json:"localChangedSinceLastSync"`
	RemoteSkipped             []ConfigSyncSkippedRemoteFile `json:"remoteSkipped"`
	Error                     *ConfigSyncError              `json:"error"`
}

// Validate 校验预览结果：error 时只要求 Error；成功时必须为 ok 且计划字段完整。
func (o ConfigSyncPreviewOutcome) Validate() error {
	isError, err := validateOutcomeError(o.Status, o.Error)
	if err != nil {
		return err
	}
	if isError {
		return nil
	}
	if o.Status != ConfigSyncOutcomeOK {
		return fmt.Errorf("预览结果状态无效: %s", o.Status)
	}
	if o.RemoteRevision < 0 {
		return fmt.Errorf("预览结果 remoteRevision 不能为负")
	}
	if strings.TrimSpace(o.RemoteUpdatedAt) == "" {
		return fmt.Errorf("预览结果缺少 remoteUpdatedAt")
	}
	if strings.TrimSpace(o.GistIDShort) == "" {
		return fmt.Errorf("预览结果缺少 gistIdShort")
	}
	if strings.TrimSpace(o.GistURL) == "" {
		return fmt.Errorf("预览结果缺少 gistUrl")
	}
	for index, entry := range o.Entries {
		if err := entry.Validate(); err != nil {
			return fmt.Errorf("预览结果第 %d 条计划: %w", index+1, err)
		}
	}
	for index, skipped := range o.RemoteSkipped {
		if err := skipped.Validate(); err != nil {
			return fmt.Errorf("预览结果第 %d 个远端跳过项: %w", index+1, err)
		}
	}
	return nil
}

// ConfigSyncApplied 是一次应用实际发生的条目变化计数。
type ConfigSyncApplied struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
	Removed int `json:"removed"`
	Kept    int `json:"kept"`
}

// Validate 校验应用计数：全部非负。
func (a ConfigSyncApplied) Validate() error {
	if a.Added < 0 || a.Updated < 0 || a.Removed < 0 || a.Kept < 0 {
		return fmt.Errorf("应用计数不能为负")
	}
	return nil
}

// ConfigSyncApplyOutcome 是应用下载结果；status: ok / up_to_date / error。
type ConfigSyncApplyOutcome struct {
	Status         string            `json:"status"`
	Applied        ConfigSyncApplied `json:"applied"`
	RemoteRevision int               `json:"remoteRevision"`
	// BackupDir 在 up_to_date 时不产生。
	BackupDir *string          `json:"backupDir"`
	Error     *ConfigSyncError `json:"error"`
}

// Validate 校验应用结果：error 时只要求 Error；ok 必须有备份目录，up_to_date 不得有。
func (o ConfigSyncApplyOutcome) Validate() error {
	isError, err := validateOutcomeError(o.Status, o.Error)
	if err != nil {
		return err
	}
	if isError {
		return nil
	}
	if err := o.Applied.Validate(); err != nil {
		return err
	}
	if o.RemoteRevision < 0 {
		return fmt.Errorf("应用结果 remoteRevision 不能为负")
	}
	switch o.Status {
	case ConfigSyncOutcomeOK:
		if o.BackupDir == nil || strings.TrimSpace(*o.BackupDir) == "" {
			return fmt.Errorf("应用结果 ok 必须携带 backupDir")
		}
	case ConfigSyncApplyUpToDate:
		if o.BackupDir != nil {
			return fmt.Errorf("应用结果 up_to_date 不得携带 backupDir")
		}
	default:
		return fmt.Errorf("应用结果状态无效: %s", o.Status)
	}
	return nil
}

// ConfigSyncRestoreOutcome 是从本地备份还原的结果；status: ok / error。
type ConfigSyncRestoreOutcome struct {
	Status string `json:"status"`
	// BackupDir 是已还原的备份目录；SafetyBackupDir 是还原前对当前状态做的安全备份。
	BackupDir       string           `json:"backupDir"`
	SafetyBackupDir string           `json:"safetyBackupDir"`
	ItemCount       *int             `json:"itemCount"`
	Error           *ConfigSyncError `json:"error"`
}

// Validate 校验还原结果：error 时只要求 Error；成功时目录非空、条目数非负（若给出）。
func (o ConfigSyncRestoreOutcome) Validate() error {
	isError, err := validateOutcomeError(o.Status, o.Error)
	if err != nil {
		return err
	}
	if isError {
		return nil
	}
	if o.Status != ConfigSyncOutcomeOK {
		return fmt.Errorf("还原结果状态无效: %s", o.Status)
	}
	if strings.TrimSpace(o.BackupDir) == "" {
		return fmt.Errorf("还原结果缺少 backupDir")
	}
	if strings.TrimSpace(o.SafetyBackupDir) == "" {
		return fmt.Errorf("还原结果缺少 safetyBackupDir")
	}
	if o.ItemCount != nil && *o.ItemCount < 0 {
		return fmt.Errorf("还原结果 itemCount 不能为负")
	}
	return nil
}
