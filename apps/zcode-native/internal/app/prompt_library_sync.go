package app

import (
	"zcode-native/internal/contracts"
)

// 同步 phase；Busy 与 Phase 都由 beginSync/finishSync 维护，保证单飞。
const (
	promptSyncIdle      = "idle"
	promptSyncUploading = "uploading"
	promptSyncPreview   = "previewing"
	promptSyncApplying  = "applying"
	promptSyncRestoring = "restoring"
)

// CheckSync 探测同步能力并刷新状态；方法缺失时隐藏全部同步入口。
func (c *PromptLibraryController) CheckSync() {
	if c == nil {
		return
	}
	if !c.beginSync("status", "") {
		return
	}
	c.fire()
	go func() {
		defer c.workers.Done()
		var (
			status contracts.ConfigSyncStatus
			err    error
		)
		gateway := c.gateway
		if gateway == nil {
			c.mu.Lock()
			if !c.closed {
				c.snapshot.Busy = ""
				c.snapshot.Sync.Available = false
				c.snapshot.Sync.StatusError = ""
			}
			c.mu.Unlock()
			c.fire()
			return
		}
		status, err = gateway.SyncStatus(c.ctx)
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return
		}
		c.snapshot.Busy = ""
		switch {
		case err == nil:
			c.snapshot.Sync.Available = true
			if validation := status.Validate(); validation != nil {
				c.snapshot.Sync.StatusError = validation.Error()
			} else {
				c.snapshot.Sync.Status = status
				c.snapshot.Sync.StatusError = ""
			}
		case contracts.IsServiceMethodUnavailable(err):
			c.snapshot.Sync.Available = false
			c.snapshot.Sync.StatusError = ""
		default:
			c.snapshot.Sync.Available = true
			c.snapshot.Sync.StatusError = err.Error()
		}
		c.mu.Unlock()
		c.fire()
	}()
}

// Upload 上传到 GitHub；secret_warning 只记录警告并停止，确认后才再次上传。
func (c *PromptLibraryController) Upload(confirmSecretUpload bool) {
	if c == nil {
		return
	}
	if c.refuseSyncWrite() {
		return
	}
	if !c.beginSync("upload", promptSyncUploading) {
		return
	}
	c.fire()
	go func() {
		defer c.workers.Done()
		var (
			result contracts.ConfigSyncUploadResult
			err    error
		)
		gateway := c.gateway
		if gateway == nil {
			err = errPromptLibraryUnavailable
		} else {
			result, err = gateway.Upload(c.ctx, confirmSecretUpload)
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
			} else if result.Error.Code == contracts.ConfigSyncErrorSecretWarning {
				c.snapshot.Sync.SecretWarnings = append([]contracts.SecretWarning(nil), result.Error.SecretWarnings...)
				c.snapshot.Sync.Error = ""
			} else {
				c.snapshot.Sync.Error = contracts.ConfigSyncErrorText(*result.Error)
			}
		default:
			if validation := result.Validate(); validation != nil {
				c.snapshot.Sync.Error = validation.Error()
			} else {
				c.snapshot.Sync.SecretWarnings = nil
				c.snapshot.Sync.Error = ""
				if result.Status == contracts.ConfigSyncUploadUnchanged {
					c.snapshot.Notice = "没有变化。"
				} else {
					c.snapshot.Notice = "已上传到 GitHub。"
				}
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

// PreviewDownload 只读取远端计划，不写盘、不重读 items。
func (c *PromptLibraryController) PreviewDownload() {
	if c == nil {
		return
	}
	if !c.beginSync("preview", promptSyncPreview) {
		return
	}
	c.mu.Lock()
	c.snapshot.Sync.Plan = nil
	c.mu.Unlock()
	c.fire()
	go func() {
		defer c.workers.Done()
		var (
			plan contracts.ConfigSyncDownloadPlan
			err  error
		)
		gateway := c.gateway
		if gateway == nil {
			err = errPromptLibraryUnavailable
		} else {
			plan, err = gateway.PreviewDownload(c.ctx)
		}
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return
		}
		c.snapshot.Busy = ""
		c.snapshot.Sync.Phase = promptSyncIdle
		switch {
		case err != nil:
			c.snapshot.Sync.Error = err.Error()
		case plan.Status == contracts.ConfigSyncOutcomeError:
			if plan.Error == nil {
				c.snapshot.Sync.Error = "同步失败，请稍后重试。"
			} else {
				c.snapshot.Sync.Error = contracts.ConfigSyncErrorText(*plan.Error)
			}
		default:
			if validation := plan.Validate(); validation != nil {
				c.snapshot.Sync.Error = validation.Error()
			} else {
				c.snapshot.Sync.Error = ""
				c.snapshot.Sync.Plan = clonePromptPlan(&plan)
			}
		}
		c.mu.Unlock()
		c.fire()
	}()
}

// ApplyDownload 以预览计划的 revision 应用下载；replace 需要显式确认。
func (c *PromptLibraryController) ApplyDownload(strategy string) {
	if c == nil {
		return
	}
	if !contracts.IsValidConfigSyncStrategy(strategy) {
		c.setSyncError("未知的下载策略。")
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
	plan := c.snapshot.Sync.Plan
	if plan == nil {
		c.mu.Unlock()
		c.setSyncError("请先预览下载内容。")
		return
	}
	expectedRevision := plan.RemoteRevision
	c.mu.Unlock()
	if !c.beginSync("apply", promptSyncApplying) {
		return
	}
	c.fire()
	go func() {
		defer c.workers.Done()
		var (
			result contracts.ConfigSyncDownloadResult
			err    error
		)
		gateway := c.gateway
		if gateway == nil {
			err = errPromptLibraryUnavailable
		} else {
			result, err = gateway.ApplyDownload(c.ctx, strategy, expectedRevision, strategy == contracts.ConfigSyncStrategyReplace)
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
				if result.Error.Code == contracts.ConfigSyncErrorConflict {
					// 远端已变：旧计划失效，必须重新预览。
					c.snapshot.Sync.Plan = nil
				}
			}
		default:
			if validation := result.Validate(); validation != nil {
				c.snapshot.Sync.Error = validation.Error()
			} else {
				c.snapshot.Sync.Plan = nil
				c.snapshot.Sync.Error = ""
				if result.Status == contracts.ConfigSyncApplyUpToDate {
					c.snapshot.Notice = "已是最新。"
				} else {
					c.snapshot.Notice = "已应用下载内容。"
				}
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

// beginSync 占用单飞 busy；phase 为空时保持 idle。
func (c *PromptLibraryController) beginSync(busy, phase string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.snapshot.Busy != "" {
		return false
	}
	c.snapshot.Busy = "sync:" + busy
	if phase != "" {
		c.snapshot.Sync.Phase = phase
	}
	c.snapshot.Sync.Error = ""
	c.workers.Add(1)
	return true
}

// refuseSyncWrite 在只读库上本地拒绝同步写；返回 true 表示已拒绝并已通知 UI。
func (c *PromptLibraryController) refuseSyncWrite() bool {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return true
	}
	if !c.snapshot.ReadOnly {
		c.mu.Unlock()
		return false
	}
	c.snapshot.Sync.Error = "提示词库当前只读，无法同步修改。"
	c.mu.Unlock()
	c.fire()
	return true
}

func (c *PromptLibraryController) setSyncError(message string) {
	c.mu.Lock()
	c.snapshot.Sync.Error = message
	c.mu.Unlock()
	c.fire()
}
