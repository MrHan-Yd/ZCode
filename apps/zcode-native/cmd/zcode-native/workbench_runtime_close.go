package main

import "log"

// Close 取消工作台控制器持有的在途操作；退出前调用。
func (r *workbenchRuntime) Close() {
	if r == nil {
		return
	}
	if r.settingsCancel != nil {
		r.settingsCancel()
	}
	if r.settings != nil {
		r.settings.Close()
	}
	if r.modelProvider != nil {
		r.modelProvider.Close()
	}
	if r.power != nil {
		if err := r.power.Close(); err != nil {
			log.Printf("释放防休眠资源失败: %v", err)
		}
	}
	if r.background != nil {
		r.background.CloseAll()
	}
	if r.terminal != nil {
		r.terminal.Close()
	}
	if r.git != nil {
		r.git.Close()
	}
	if r.preview != nil {
		r.preview.Close()
	}
	if r.office != nil {
		r.office.Close()
	}
	if r.browser != nil {
		r.browser.Close()
	}
	if r.workflow != nil {
		r.workflow.Close()
	}
	if r.browserBridge != nil {
		r.browserBridge.Close()
	}
	if r.files != nil {
		r.files.Close()
	}
	if r.commands != nil {
		r.commands.Close()
	}
	if r.shares != nil {
		r.shares.Close()
	}
	if r.attachments != nil {
		r.attachments.Close()
	}
	if r.mentions != nil {
		r.mentions.Close()
	}
}
