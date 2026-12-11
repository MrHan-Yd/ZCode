package app

import (
	"strings"

	"zcode-native/internal/contracts"
)

// ListSyncBackups 读取本地备份列表；为空时提示且不打开对话框。
func (c *PromptLibraryController) ListSyncBackups() {
	if c == nil {
		return
	}
	if !c.beginSync("backups", "") {
		return
	}
	c.fire()
	go func() {
		defer c.workers.Done()
		var (
			list contracts.ConfigSyncBackupList
			err  error
		)
		gateway := c.gateway
		if gateway == nil {
			err = errPromptLibraryUnavailable
		} else {
			list, err = gateway.ListSyncBackups(c.ctx)
		}
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return
		}
		c.snapshot.Busy = ""
		switch {
		case err != nil:
			c.snapshot.Sync.Error = err.Error()
		default:
			if validation := list.Validate(); validation != nil {
				c.snapshot.Sync.Error = validation.Error()
			} else if len(list.Backups) == 0 {
				c.snapshot.Sync.RestoreBackups = nil
				c.snapshot.Sync.Error = ""
				c.snapshot.Notice = "没有可用备份。"
			} else {
				c.snapshot.Sync.RestoreBackups = clonePromptBackupList(&list)
				c.snapshot.Sync.Error = ""
				c.snapshot.Notice = ""
			}
		}
		c.mu.Unlock()
		c.fire()
	}()
}

// RestoreSyncBackup 只接受列表中的已知备份目录；还原前 Host 自动安全备份。
func (c *PromptLibraryController) RestoreSyncBackup(backupDir string) {
	if c == nil {
		return
	}
	trimmed := strings.TrimSpace(backupDir)
	if trimmed == "" {
		c.setSyncError("备份目录不能为空。")
		return
	}
	if c.refuseSyncWrite() {
		return
	}
	c.mu.Lock()
	if c.closed || c.snapshot.Busy != "" {
		c.mu.Unlock()
		return
	}
	known := false
	if c.snapshot.Sync.RestoreBackups != nil {
		for _, backup := range c.snapshot.Sync.RestoreBackups.Backups {
			if backup.BackupDir == trimmed {
				known = true
				break
			}
		}
	}
	c.mu.Unlock()
	if !known {
		c.setSyncError("只能还原列表中的备份。")
		return
	}
	if !c.beginSync("restore", promptSyncRestoring) {
		return
	}
	c.fire()
	go func() {
		defer c.workers.Done()
		var (
			result contracts.ConfigSyncRestoreResult
			err    error
		)
		gateway := c.gateway
		if gateway == nil {
			err = errPromptLibraryUnavailable
		} else {
			result, err = gateway.RestoreSyncBackup(c.ctx, trimmed)
		}
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return
		}
		c.snapshot.Busy = ""
		c.snapshot.Sync.Phase = promptSyncIdle
		reload := false
		refreshStatus := false
		switch {
		case err != nil:
			c.snapshot.Sync.Error = err.Error()
		case result.Status == contracts.ConfigSyncOutcomeError:
			if result.Error == nil {
				c.snapshot.Sync.Error = "同步失败，请稍后重试。"
			} else {
				c.snapshot.Sync.Error = contracts.ConfigSyncErrorText(*result.Error)
			}
		default:
			if validation := result.Validate(); validation != nil {
				c.snapshot.Sync.Error = validation.Error()
			} else {
				c.snapshot.Sync.RestoreBackups = nil
				c.snapshot.Sync.Error = ""
				c.snapshot.Notice = "已从备份还原。"
				reload = true
				refreshStatus = true
			}
		}
		c.mu.Unlock()
		c.fire()
		if reload {
			c.EnsureLoaded(true)
		}
		if refreshStatus {
			c.CheckSync()
		}
	}()
}
