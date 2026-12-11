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
	// ND33：先取消设备码轮询与在途同步并等待 worker 退出，再释放控制器。
	if r.syncConfig != nil {
		r.syncConfig.Close()
	}
	// ND34：取消在途插件生命周期 RPC 并等待 worker 退出。
	if r.plugins != nil {
		r.plugins.Close()
	}
	// ND35：取消四个 capability 分区的在途读取/写入并等待 worker 退出。
	if r.skills != nil {
		r.skills.Close()
	}
	if r.subagents != nil {
		r.subagents.Close()
	}
	if r.commandsConfig != nil {
		r.commandsConfig.Close()
	}
	if r.mcp != nil {
		r.mcp.Close()
	}
	// ND36：取消 Hooks 分区在途读取/写入/授权并等待 worker 退出。
	if r.hooks != nil {
		r.hooks.Close()
	}
	// ND37：在 ND36 之后释放记忆与提示词库控制器。
	if r.memory != nil {
		r.memory.Close()
	}
	if r.prompts != nil {
		r.prompts.Close()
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
