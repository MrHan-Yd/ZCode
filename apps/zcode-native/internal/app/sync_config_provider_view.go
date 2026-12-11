package app

import (
	"strings"

	"zcode-native/internal/contracts"
)

// ---- 只清理 UI 视图字段的 Dismiss* ----

// DismissSecretWarnings 关闭疑似密钥确认弹窗。
func (c *SyncConfigController) DismissSecretWarnings() {
	c.dismissProviderView(func(provider *ProviderConfigSyncSnapshot) {
		provider.SecretWarnings = nil
	})
}

// DismissDownloadPlan 关闭下载预览弹窗；不向 Host 发取消命令。
func (c *SyncConfigController) DismissDownloadPlan() {
	c.dismissProviderView(func(provider *ProviderConfigSyncSnapshot) {
		provider.DownloadPlan = nil
	})
}

// DismissBackups 关闭备份还原弹窗；不删除任何备份。
func (c *SyncConfigController) DismissBackups() {
	c.dismissProviderView(func(provider *ProviderConfigSyncSnapshot) {
		provider.Backups = nil
	})
}

// DismissProviderError 清除同步错误提示。
func (c *SyncConfigController) DismissProviderError() {
	c.dismissProviderView(func(provider *ProviderConfigSyncSnapshot) {
		provider.Error = ""
		provider.ConfigError = nil
	})
}

// DismissNotice 清除成功提示。
func (c *SyncConfigController) DismissNotice() {
	c.dismissProviderView(func(provider *ProviderConfigSyncSnapshot) {
		provider.Notice = ""
	})
}

func (c *SyncConfigController) dismissProviderView(apply func(*ProviderConfigSyncSnapshot)) {
	if c == nil || apply == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	apply(&c.snapshot.Provider)
	c.mu.Unlock()
	c.fireNotify()
}

func (c *SyncConfigController) setProviderOperationError(err error) {
	if c == nil || err == nil {
		return
	}
	c.mu.Lock()
	if !c.closed {
		c.snapshot.Provider.Error = trimErrorText(err)
		c.snapshot.Provider.ConfigError = nil
	}
	c.mu.Unlock()
	c.fireNotify()
}

func isSecretWarning(errValue *contracts.ConfigSyncError) bool {
	return errValue != nil && errValue.Code == contracts.ConfigSyncErrorSecretWarning
}

func configSyncErrorMessage(errValue *contracts.ConfigSyncError) string {
	if errValue == nil {
		return "Provider 配置同步失败"
	}
	if message := strings.TrimSpace(errValue.Message); message != "" {
		return message
	}
	return "Provider 配置同步失败"
}

func cloneSecretWarnings(warnings []contracts.ConfigSyncSecretWarning) []contracts.ConfigSyncSecretWarning {
	if warnings == nil {
		return nil
	}
	return append([]contracts.ConfigSyncSecretWarning(nil), warnings...)
}
