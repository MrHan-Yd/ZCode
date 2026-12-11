package app

import (
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

// Provider 配置同步的 busy 取值；与 UI 入口一一对应。
const (
	providerBusyUpload  = "upload"
	providerBusyPreview = "preview"
	providerBusyApply   = "apply"
	providerBusyRestore = "restore"
	providerBusyBackups = "backups"
)

// loadProviderStatus 读取同步状态行；不占 Busy，失败不清空旧状态。
func (c *SyncConfigController) loadProviderStatus(generation uint64) {
	status, err := c.provider.ConfigSyncStatus(c.ctx)
	c.finishProviderStatus(generation, status, err)
}

func (c *SyncConfigController) finishProviderStatus(generation uint64, status contracts.ConfigSyncStatus, err error) {
	c.mu.Lock()
	if c.closed || c.statusGeneration != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Provider.Loading = false
	if err != nil {
		c.snapshot.Provider.Error = trimErrorText(err)
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	c.snapshot.Provider.Status = cloneConfigSyncStatus(status)
	c.snapshot.Provider.StatusLoaded = true
	c.mu.Unlock()
	c.fireNotify()
}

// refreshProviderStatus 由写操作成功后触发；状态读取失败不得改写已成功的远端结果。
func (c *SyncConfigController) refreshProviderStatus() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.provider == nil {
		c.mu.Unlock()
		return
	}
	c.statusGeneration++
	generation := c.statusGeneration
	c.snapshot.Provider.Loading = true
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireNotify()
	go func() {
		defer c.workers.Done()
		c.loadProviderStatus(generation)
	}()
}

// RefreshProviderStatus 手动重新读取状态行；busy 期间拒绝，避免与写入冲突。
func (c *SyncConfigController) RefreshProviderStatus() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if c.closed || c.provider == nil || c.snapshot.Provider.Busy != "" {
		c.mu.Unlock()
		return false
	}
	c.statusGeneration++
	generation := c.statusGeneration
	c.snapshot.Provider.Loading = true
	c.snapshot.Provider.Error = ""
	c.snapshot.Provider.ConfigError = nil
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireNotify()
	go func() {
		defer c.workers.Done()
		c.loadProviderStatus(generation)
	}()
	return true
}

// beginProviderOperation 是所有 Provider 同步写操作的统一单飞门禁。
func (c *SyncConfigController) beginProviderOperation(busy string) (uint64, bool) {
	if c == nil {
		return 0, false
	}
	c.mu.Lock()
	if c.closed || c.provider == nil || c.snapshot.Provider.Busy != "" {
		c.mu.Unlock()
		return 0, false
	}
	c.providerGeneration++
	generation := c.providerGeneration
	c.snapshot.Provider.Busy = busy
	c.snapshot.Provider.Error = ""
	c.snapshot.Provider.ConfigError = nil
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireNotify()
	return generation, true
}

// Upload 上传个人 Provider 配置到私有 gist。
//
// confirmSecretUpload=false 时 Host 可能在命中疑似密钥后返回 secret_warning（零网络）；
// 此时只投影 warnings，用户显式确认后才以 true 重发。
func (c *SyncConfigController) Upload(confirmSecretUpload bool) bool {
	generation, ok := c.beginProviderOperation(providerBusyUpload)
	if !ok {
		return false
	}
	go func() {
		defer c.workers.Done()
		outcome, err := c.provider.SyncConfigToGist(c.ctx, confirmSecretUpload)
		c.finishUpload(generation, outcome, err)
	}()
	return true
}

func (c *SyncConfigController) finishUpload(generation uint64, outcome contracts.ConfigSyncUploadOutcome, err error) {
	c.mu.Lock()
	if c.closed || c.providerGeneration != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Provider.Busy = ""
	if err != nil {
		c.snapshot.Provider.Error = trimErrorText(err)
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	if outcome.Status == contracts.ConfigSyncOutcomeError {
		if isSecretWarning(outcome.Error) {
			c.snapshot.Provider.SecretWarnings = cloneSecretWarnings(outcome.Error.SecretWarnings)
			c.snapshot.Provider.ConfigError = nil
			c.snapshot.Provider.Error = ""
		} else {
			c.snapshot.Provider.ConfigError = cloneConfigSyncError(outcome.Error)
			c.snapshot.Provider.Error = configSyncErrorMessage(outcome.Error)
		}
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	c.snapshot.Provider.SecretWarnings = nil
	c.snapshot.Provider.ConfigError = nil
	c.snapshot.Provider.Error = ""
	c.snapshot.Provider.Notice = outcome.Status
	c.mu.Unlock()
	c.fireNotify()
	c.refreshProviderStatus()
}

// Preview 生成下载计划；不写盘，成功后替换 DownloadPlan。
func (c *SyncConfigController) Preview() bool {
	generation, ok := c.beginProviderOperation(providerBusyPreview)
	if !ok {
		return false
	}
	go func() {
		defer c.workers.Done()
		outcome, err := c.provider.PreviewConfigFromGist(c.ctx)
		c.finishPreview(generation, outcome, err)
	}()
	return true
}

func (c *SyncConfigController) finishPreview(generation uint64, outcome contracts.ConfigSyncPreviewOutcome, err error) {
	c.mu.Lock()
	if c.closed || c.providerGeneration != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Provider.Busy = ""
	if err != nil {
		c.snapshot.Provider.Error = trimErrorText(err)
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	if outcome.Status == contracts.ConfigSyncOutcomeError {
		c.snapshot.Provider.ConfigError = cloneConfigSyncError(outcome.Error)
		c.snapshot.Provider.Error = configSyncErrorMessage(outcome.Error)
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	c.snapshot.Provider.DownloadPlan = cloneConfigSyncPreviewOutcome(&outcome)
	c.snapshot.Provider.ConfigError = nil
	c.snapshot.Provider.Error = ""
	c.mu.Unlock()
	c.fireNotify()
}

// Apply 应用当前下载计划。
//
// expectedRemoteRevision 必须来自当前 DownloadPlan；revision 变化时 Host 返回 conflict，
// 控制器保留计划并要求重新预览，不自动覆盖。
func (c *SyncConfigController) Apply(strategy string) bool {
	if c == nil {
		return false
	}
	strategy = strings.TrimSpace(strategy)
	if strategy != contracts.ConfigSyncStrategyMerge && strategy != contracts.ConfigSyncStrategyReplace {
		c.setProviderOperationError(fmt.Errorf("下载应用策略无效: %s", strategy))
		return false
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	if c.provider == nil || c.snapshot.Provider.Busy != "" {
		c.mu.Unlock()
		return false
	}
	plan := c.snapshot.Provider.DownloadPlan
	if plan == nil {
		c.snapshot.Provider.Error = "尚未预览下载计划"
		c.snapshot.Provider.ConfigError = nil
		c.mu.Unlock()
		c.fireNotify()
		return false
	}
	expectedRemoteRevision := plan.RemoteRevision
	c.providerGeneration++
	generation := c.providerGeneration
	c.snapshot.Provider.Busy = providerBusyApply
	c.snapshot.Provider.Error = ""
	c.snapshot.Provider.ConfigError = nil
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireNotify()
	confirmReplace := strategy == contracts.ConfigSyncStrategyReplace
	go func() {
		defer c.workers.Done()
		outcome, err := c.provider.ApplyConfigFromGist(c.ctx, strategy, expectedRemoteRevision, confirmReplace)
		c.finishApply(generation, outcome, err)
	}()
	return true
}

func (c *SyncConfigController) finishApply(generation uint64, outcome contracts.ConfigSyncApplyOutcome, err error) {
	c.mu.Lock()
	if c.closed || c.providerGeneration != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Provider.Busy = ""
	if err != nil {
		// 失败/冲突保留计划，用户必须重新预览或重试。
		c.snapshot.Provider.Error = trimErrorText(err)
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	if outcome.Status == contracts.ConfigSyncOutcomeError {
		c.snapshot.Provider.ConfigError = cloneConfigSyncError(outcome.Error)
		c.snapshot.Provider.Error = configSyncErrorMessage(outcome.Error)
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	c.snapshot.Provider.DownloadPlan = nil
	c.snapshot.Provider.ConfigError = nil
	c.snapshot.Provider.Error = ""
	c.snapshot.Provider.Notice = outcome.Status
	hook := c.providerRefreshHook
	c.mu.Unlock()
	c.fireNotify()
	c.refreshProviderStatus()
	if hook != nil {
		hook()
	}
}

// ListConfigBackups 读取本地备份列表；成功后替换 Backups。
func (c *SyncConfigController) ListConfigBackups() bool {
	generation, ok := c.beginProviderOperation(providerBusyBackups)
	if !ok {
		return false
	}
	go func() {
		defer c.workers.Done()
		list, err := c.provider.ListConfigSyncBackups(c.ctx)
		c.finishListBackups(generation, list, err)
	}()
	return true
}

func (c *SyncConfigController) finishListBackups(generation uint64, list contracts.ConfigSyncBackupList, err error) {
	c.mu.Lock()
	if c.closed || c.providerGeneration != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Provider.Busy = ""
	if err != nil {
		c.snapshot.Provider.Error = trimErrorText(err)
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	c.snapshot.Provider.Backups = cloneConfigSyncBackupList(&list)
	c.snapshot.Provider.Error = ""
	c.mu.Unlock()
	c.fireNotify()
}

// Restore 从本地备份整份还原；成功后清空备份列表并刷新 Provider View。
func (c *SyncConfigController) Restore(backupDir string) bool {
	if c == nil {
		return false
	}
	backupDir = strings.TrimSpace(backupDir)
	if backupDir == "" {
		c.setProviderOperationError(fmt.Errorf("同步备份目录不能为空"))
		return false
	}
	generation, ok := c.beginProviderOperation(providerBusyRestore)
	if !ok {
		return false
	}
	go func() {
		defer c.workers.Done()
		outcome, err := c.provider.RestoreConfigSyncBackup(c.ctx, backupDir)
		c.finishRestore(generation, outcome, err)
	}()
	return true
}

func (c *SyncConfigController) finishRestore(generation uint64, outcome contracts.ConfigSyncRestoreOutcome, err error) {
	c.mu.Lock()
	if c.closed || c.providerGeneration != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Provider.Busy = ""
	if err != nil {
		c.snapshot.Provider.Error = trimErrorText(err)
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	if outcome.Status == contracts.ConfigSyncOutcomeError {
		c.snapshot.Provider.ConfigError = cloneConfigSyncError(outcome.Error)
		c.snapshot.Provider.Error = configSyncErrorMessage(outcome.Error)
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	c.snapshot.Provider.Backups = nil
	c.snapshot.Provider.ConfigError = nil
	c.snapshot.Provider.Error = ""
	c.snapshot.Provider.Notice = outcome.Status
	hook := c.providerRefreshHook
	c.mu.Unlock()
	c.fireNotify()
	c.refreshProviderStatus()
	if hook != nil {
		hook()
	}
}
