package app

import (
	"zcode-native/internal/contracts"
)

// ReadFile 读取单个记忆文件的只读正文。
//
// 参数在本侧先校验路径段，避免空 id 或逃逸路径发到 Host；同一次只允许一个在途预览。
func (c *MemorySettingsController) ReadFile(workspaceID, fileName string) {
	if c == nil {
		return
	}
	if err := contracts.ValidateProjectMemoryPathSegment("workspaceId", workspaceID); err != nil {
		c.setPreviewError(err.Error())
		return
	}
	if err := contracts.ValidateProjectMemoryPathSegment("fileName", fileName); err != nil {
		c.setPreviewError(err.Error())
		return
	}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if !c.enabled {
		c.mu.Unlock()
		c.setPreviewError("记忆未启用，不会读取正文。")
		return
	}
	if c.snapshot.Previewing {
		c.mu.Unlock()
		return
	}
	if c.gateway == nil {
		c.mu.Unlock()
		c.setPreviewError(memoryUnavailableError().Error())
		return
	}
	c.previewSeq++
	seq := c.previewSeq
	c.previewWorkspaceID = workspaceID
	c.previewFileName = fileName
	c.snapshot.Previewing = true
	c.snapshot.PreviewError = ""
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()

	go func() {
		defer c.workers.Done()
		content, err := c.gateway.ReadProjectMemoryFile(c.ctx, workspaceID, fileName)
		c.mu.Lock()
		if c.closed || c.previewSeq != seq {
			c.mu.Unlock()
			return
		}
		c.previewWorkspaceID = ""
		c.previewFileName = ""
		c.snapshot.Previewing = false
		if err != nil {
			c.snapshot.PreviewError = projectMemoryPreviewErrorText(err)
			fileChanged := contracts.ProjectMemoryErrorCode(err) == contracts.ProjectMemoryFileChangedCode
			c.mu.Unlock()
			c.fire()
			// 读取期间文件被替换：正文不可信，刷新 catalog 而不是重试读取。
			if fileChanged {
				c.Refresh()
			}
			return
		}
		c.snapshot.Preview = &MemoryFilePreview{
			WorkspaceID: workspaceID,
			FileName:    fileName,
			Content:     content.Content,
			UpdatedAt:   content.UpdatedAt,
		}
		c.snapshot.PreviewError = ""
		c.mu.Unlock()
		c.fire()
	}()
}

// ClearPreview 关闭预览并丢弃在途正文；不触发 catalog 重读。
func (c *MemorySettingsController) ClearPreview() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.previewSeq++
	c.previewWorkspaceID = ""
	c.previewFileName = ""
	c.snapshot.Preview = nil
	c.snapshot.Previewing = false
	c.snapshot.PreviewError = ""
	c.mu.Unlock()
	c.fire()
}

// DeleteFile 删除单个记忆文件；只由 UI 二次确认后调用。
//
// 成功后清同文件预览并强制重读 catalog；失败保留列表，只写 DeleteError。
func (c *MemorySettingsController) DeleteFile(workspaceID, fileName string) {
	if c == nil {
		return
	}
	if err := contracts.ValidateProjectMemoryPathSegment("workspaceId", workspaceID); err != nil {
		c.setDeleteError(err.Error())
		return
	}
	if err := contracts.ValidateProjectMemoryPathSegment("fileName", fileName); err != nil {
		c.setDeleteError(err.Error())
		return
	}

	busyKey := "delete:" + workspaceID + "/" + fileName
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if !c.enabled {
		c.mu.Unlock()
		c.setDeleteError("记忆未启用，不会删除文件。")
		return
	}
	if c.snapshot.DeleteBusy != "" {
		c.mu.Unlock()
		return
	}
	if c.gateway == nil {
		c.mu.Unlock()
		c.setDeleteError(memoryUnavailableError().Error())
		return
	}
	c.snapshot.DeleteBusy = busyKey
	c.snapshot.DeleteError = ""
	c.snapshot.Notice = ""
	// 写操作开始即换代：在途 list/roots 的迟到结果不得覆盖删除后的重读。
	c.generation++
	generation := c.generation
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()

	go func() {
		defer c.workers.Done()
		err := c.gateway.DeleteProjectMemoryFile(c.ctx, workspaceID, fileName)

		c.mu.Lock()
		if c.closed || c.snapshot.DeleteBusy != busyKey {
			c.mu.Unlock()
			return
		}
		c.snapshot.DeleteBusy = ""
		if err != nil {
			if c.generation == generation {
				c.snapshot.DeleteError = capabilityErrorText(err)
			}
			c.mu.Unlock()
			c.fire()
			return
		}
		c.snapshot.Notice = "已删除记忆文件。"
		if c.snapshot.Preview != nil &&
			c.snapshot.Preview.WorkspaceID == workspaceID &&
			c.snapshot.Preview.FileName == fileName {
			c.snapshot.Preview = nil
			c.snapshot.PreviewError = ""
			c.previewSeq++
		}
		// 同文件预览可能仍在途：只失效目标匹配的那一次，不影响其它文件的预览。
		if c.snapshot.Previewing && c.previewWorkspaceID == workspaceID && c.previewFileName == fileName {
			c.previewWorkspaceID = ""
			c.previewFileName = ""
			c.snapshot.Previewing = false
			c.previewSeq++
		}
		c.mu.Unlock()
		c.fire()
		// 删除已成功，即使期间发生了其它加载也必须重读；不以本地剔除拼第二份列表。
		c.startLoad(true)
	}()
}

// SetEnabled 是 Memory 总开关的唯一写入口。
//
// 顺序固定：设置写入成功 → 权威快照监听 → onboarding best-effort 镜像。
// 设置写入被拒时清 pending、写 OperationError，且绝不写 onboarding。
func (c *MemorySettingsController) SetEnabled(enabled bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.pendingEnabled != nil {
		c.mu.Unlock()
		return
	}
	settings := c.settings
	if settings == nil {
		c.snapshot.OperationError = "设置服务不可用。"
		c.snapshot.Notice = ""
		c.mu.Unlock()
		c.fire()
		return
	}
	next := enabled
	// 先记录 pending 再发起写入：成功快照可能先于 Update 返回而到达。
	c.pendingEnabled = &next
	c.snapshot.OperationError = ""
	c.snapshot.Notice = ""
	c.mu.Unlock()
	c.fire()

	if !settings.Update(contracts.SettingsPatch{"memoryEnabled": enabled}) {
		c.mu.Lock()
		if !c.closed && c.pendingEnabled != nil && *c.pendingEnabled == enabled {
			c.pendingEnabled = nil
			c.snapshot.OperationError = "设置保存失败，请稍后重试。"
		}
		c.mu.Unlock()
		c.fire()
	}
}

// settingsApplied 消费 SettingsController 成功重读的权威快照。
//
// 只有 pending 与新快照一致才应用：启用触发 catalog 加载，关闭立即清空；
// 随后异步镜像 onboarding record，失败只写 Notice，不阻塞/回滚开关。
func (c *MemorySettingsController) settingsApplied(value contracts.AppSettings) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	pending := c.pendingEnabled
	if pending == nil || value.MemoryEnabled != *pending {
		c.mu.Unlock()
		return
	}
	next := *pending
	c.snapshot.OperationError = ""
	onboarding := c.onboarding
	mirror := onboarding != nil && !c.mirrorUnavailable
	c.mu.Unlock()

	// 设置已由 Host 确认：先应用投影（true 加载 / false 清空并换代）。
	c.EnsureLoaded(next)

	if mirror {
		c.workers.Add(1)
		go func() {
			defer c.workers.Done()
			err := onboarding.UpdateRecordPreferences(c.ctx, next)
			c.mu.Lock()
			if c.closed {
				c.mu.Unlock()
				return
			}
			if err != nil {
				if contracts.IsServiceMethodUnavailable(err) {
					c.mirrorUnavailable = true
				}
				c.snapshot.Notice = "已保存记忆开关；偏好镜像未同步。"
			}
			c.mu.Unlock()
			c.fire()
		}()
	}

	// 最后清 pending；镜像异步完成不阻塞开关。
	c.mu.Lock()
	if !c.closed && c.pendingEnabled != nil && *c.pendingEnabled == next {
		c.pendingEnabled = nil
	}
	c.mu.Unlock()
	c.fire()
}

// settingsWriteSettled 处理写入落定但权威快照未确认目标值的情况。
//
// 成功路径已由 settingsApplied 清 pending；这里只覆盖 Host 拒绝或写后重读失败：
// 保持旧 Enabled、清 pending 并写可见错误，不镜像 onboarding、不改 catalog。
func (c *MemorySettingsController) settingsWriteSettled(value contracts.AppSettings, _ error) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.pendingEnabled == nil {
		c.mu.Unlock()
		return
	}
	pending := *c.pendingEnabled
	if value.MemoryEnabled == pending {
		// 权威快照已含目标值：交给 settingsApplied 清理 pending，避免两条成功路径竞争。
		c.mu.Unlock()
		return
	}
	c.pendingEnabled = nil
	c.snapshot.OperationError = "设置保存失败，请稍后重试。"
	c.snapshot.Notice = ""
	c.mu.Unlock()
	c.fire()
}

func (c *MemorySettingsController) setPreviewError(message string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.snapshot.PreviewError = message
	c.mu.Unlock()
	c.fire()
}

func (c *MemorySettingsController) setDeleteError(message string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.snapshot.DeleteError = message
	c.snapshot.Notice = ""
	c.mu.Unlock()
	c.fire()
}

func projectMemoryPreviewErrorText(err error) string {
	switch contracts.ProjectMemoryErrorCode(err) {
	case contracts.ProjectMemoryPreviewLimitExceededCode:
		return "记忆文件超过只读预览上限，未读取正文。"
	case contracts.ProjectMemoryFileChangedCode:
		return "记忆文件在读取期间已变更，已重新加载列表。"
	default:
		return capabilityErrorText(err)
	}
}
