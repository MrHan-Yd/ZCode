package workbench

import (
	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
)

// Deps 是视图依赖的控制器与平台动作。
type Deps struct {
	Workspaces *app.WorkspaceController
	Tasks      *app.TaskListController
	Navigation *app.NavigationController
	Center     *app.CommandCenterController
	Layout     *app.LayoutController
	Drafts     *app.DraftController
	Shortcuts  *app.ShortcutController
	// Settings 是 ND31 设置/客户端偏好的唯一提交与投影 owner。
	Settings *app.SettingsController
	// ModelProvider 是 ND32 模型供应商设置投影与单写 owner；nil 时分区显示不可用。
	ModelProvider *app.ProviderSettingsController
	// SyncConfig 是 ND33 同步配置（GitHub 账号、模型智能配置、Provider 配置同步）
	// 的唯一投影 owner；nil 时同步配置分区显示不可用。
	SyncConfig *app.SyncConfigController
	// Plugins 是 ND34 插件商店概览与生命周期的唯一投影 owner；nil 时插件分区显示不可用。
	Plugins *app.PluginStoreController
	// ND35：Skills/Subagents/Commands/MCP 四个设置分区的投影 owner；nil 时显示不可用。
	Skills           *app.SkillsSettingsController
	Subagents        *app.SubagentsSettingsController
	CommandsSettings *app.CommandsSettingsController
	MCPSettings      *app.MCPSettingsController
	// Hooks 是 ND36 Hooks 设置与 workspace 信任的唯一投影 owner；nil 时显示不可用。
	Hooks *app.HooksSettingsController
	// Memory 是 ND37 记忆分区 catalog/roots/预览/删除的唯一投影 owner；nil 时分区显示不可用。
	Memory *app.MemorySettingsController
	// Prompts 是 ND37 提示词库与同步的唯一投影 owner；nil 时分区显示不可用。
	Prompts *app.PromptLibraryController
	// SystemLocale 返回宿主原始语言，不使用已被应用覆盖后的窗口 Locale。
	SystemLocale func() string
	// OpenSettingsFolder 复用原生目录选择器，仅产生设置页草稿。
	OpenSettingsFolder func() (string, bool)
	// SetShortcutRecordingActive 在录制/按键搜索独占状态变化时摘装菜单 accelerator。
	SetShortcutRecordingActive func(bool)
	Mentions                   *app.MentionController
	// Attachments 是 composer 附件唯一所有者；nil 时隐藏附件入口。
	Attachments *app.AttachmentController
	// Commands 是 ND15 命令提交与待对账账本的唯一 owner；nil 时发送降级为只读提示。
	Commands *app.SessionCommandController
	// Shares 是 ND19 分享发布/导入的唯一 owner；nil 时隐藏分享入口。
	Shares *app.ShareController
	// SideChat 是 ND19 选区侧聊的创建 owner；nil 时隐藏侧聊动作。
	SideChat *app.SideChatController
	// Files 是 ND21 文件树的唯一 owner；nil 时隐藏文件视图。
	Files *app.FileTreeController
	// Preview 是 ND21/ND24 只读预览、行评论与媒体播放的 owner；nil 时隐藏预览正文。
	Preview *app.FilePreviewController
	Git     *app.GitController // ND22 唯一 Git 查询/提交 owner；nil 时只读不可用。
	// Terminal 是 ND23 底部/侧栏终端会话 owner；nil 时隐藏终端入口。
	Terminal *app.TerminalController
	// BackgroundBash 是 ND23 后台输出轮询 owner；nil 时后台标签显示不可用。
	BackgroundBash *app.BackgroundBashController
	// Browser 是 ND28 浏览器标签、人类偏好与 Agent 命令 owner；nil 时浏览器不可用。
	Browser *app.BrowserController
	// Workflow 是 ND30 工作流 journal 查询 owner；nil 时工作流视图只显示实时投影。
	Workflow *app.WorkflowController
	// NewMediaPlayer 创建 ND24 预览播放器；nil 时使用 MyGo/audio 默认实现。
	NewMediaPlayer MediaPlayerFactory
	// ToggleFullscreen 切换窗口全屏；nil 时媒体全屏只使用沉浸布局。
	ToggleFullscreen func()
	// SubmitDraft 是仅测试/嵌入注入的同步发送缝；生产装配只使用 Commands。
	SubmitDraft func(contracts.ComposerDraft) error
	// OpenFolder 打开原生目录选择器；返回空表示取消。
	OpenFolder func() (string, bool)
	// OpenFiles 打开原生多选文件框；返回空表示取消。
	OpenFiles func() ([]string, bool)
	// ReadClipboard 读取剪贴板附件；纯文本返回空载荷。
	ReadClipboard func() ClipboardPayload
	// Palette 可覆盖主题解析，供测试注入固定色板。
	Palette func() theme.Palette
	// Redraw 请求窗口重绘；异步动作完成后由视图显式调用。
	Redraw func()
}
