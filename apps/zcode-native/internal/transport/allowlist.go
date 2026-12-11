package transport

import "zcode-native/internal/contracts"

// 第一批公开端口；未列入的 channel 一律拒绝，不透出 Repo/凭据/任意求值。
const (
	ChannelSystem         = "system"
	ChannelFileWatcher    = "file-watcher"
	ChannelSession        = "zcode-session"
	ChannelAgent          = "zcode-agent"
	ChannelTask           = "zcode-task"
	ChannelWorkspaceFile  = "file"
	ChannelSetting        = "setting"
	ChannelGit            = "git"
	ChannelModelSelection = "model-selection"
	// ChannelConversationShare 是会话分享发布/预览/导入服务。
	ChannelConversationShare = "conversation-share"
	// ChannelTerminal 是 Node terminal 服务：PTY 由服务拥有，原生端只渲染与转发输入。
	ChannelTerminal = "terminal"
	// ChannelMediaPreview 是媒体预览授权服务：本地路径/远端 URL/内联字节由 Host 决定。
	ChannelMediaPreview = "media-preview"
	// ChannelProviderSettings 是本地 base Host 的模型供应商设置服务。
	ChannelProviderSettings = "provider-settings"
	// ChannelGithubAuth 是 GitHub Device Flow 授权与账号态服务。
	// token 的唯一所有者是 Host 凭据服务；该 channel 只传设备码与状态投影，不经过 native 持久化。
	ChannelGithubAuth = "github-auth"
	// ChannelModelSmartConfig 是模型智能配置的本地读取与手动远端同步服务。
	ChannelModelSmartConfig = "model-smart-config"
	// ChannelPluginManagement 是插件商店/安装/启停/配置的 Host 服务。
	// 插件目录与运行时事实归 Host；原生只读取概览并发送生命周期命令。
	ChannelPluginManagement = "plugin-management"
	// ND35 capability 设置服务：skills / subagents / commands 与 MCP 目录同步。
	ChannelSkills    = "skills"
	ChannelSubagents = "subagents"
	ChannelCommands  = "commands"
	ChannelMcpSync   = "mcp-sync"
	// ND36 Hooks 设置与 workspace 信任服务：文件事实在 Host，信任由 Agent authority 写入。
	ChannelHooks = "hooks"
	// ChannelMemory 是 ND37 项目记忆目录/正文/根探测服务；文件事实归 Host。
	ChannelMemory = "memory"
	// ChannelPromptLibrary 是 ND37 提示词库 JSON、损坏恢复与同步服务。
	ChannelPromptLibrary = "prompt-library"
	// ChannelOnboardingRecord 是 ND37 偏好 best-effort 镜像服务。
	ChannelOnboardingRecord = "onboarding-record"
)

// Allowlist 是原生桥允许调用的服务 channel 集合。
type Allowlist struct {
	channels map[string]struct{}
}

// NewAllowlist 用给定 channel 名构造允许清单。
func NewAllowlist(channels ...string) *Allowlist {
	set := make(map[string]struct{}, len(channels))
	for _, channel := range channels {
		set[channel] = struct{}{}
	}
	return &Allowlist{channels: set}
}

// DefaultAllowlist 返回原生竖切使用的公开端口。
func DefaultAllowlist() *Allowlist {
	return NewAllowlist(
		ChannelSystem,
		ChannelFileWatcher,
		ChannelSession,
		ChannelAgent,
		ChannelTask,
		ChannelWorkspaceFile,
		ChannelSetting,
		ChannelGit,
		ChannelModelSelection,
		ChannelConversationShare,
		ChannelTerminal,
		ChannelMediaPreview,
		ChannelProviderSettings,
		ChannelGithubAuth,
		ChannelModelSmartConfig,
		ChannelPluginManagement,
		ChannelSkills,
		ChannelSubagents,
		ChannelCommands,
		ChannelMcpSync,
		ChannelHooks,
		ChannelMemory,
		ChannelPromptLibrary,
		ChannelOnboardingRecord,
	)
}

// Allows 判断 channel 是否在允许清单内。
func (a *Allowlist) Allows(channel string) bool {
	if a == nil {
		return false
	}
	_, ok := a.channels[channel]
	return ok
}

func deniedError(channel string) error {
	return contracts.NewDeniedError("channel not allowed: " + channel)
}
