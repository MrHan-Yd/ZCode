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
