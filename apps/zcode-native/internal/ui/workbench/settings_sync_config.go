package workbench

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// syncConfigSettings 渲染 ND33「同步配置」分区。
//
// 规格确认该分区只有「模型智能配置」与「GitHub 账号」两张卡；
// Provider 配置同步卡属于模型供应商页（见 providerConfigSyncCard），
// 这里只复用同一控制器的投影，不复制第二份状态 owner。
func (v *View) syncConfigSettings(c *ui.Context, p theme.Palette) {
	if v.deps.SyncConfig == nil {
		v.settingsLabel(c, p, v.settingsText("同步配置服务不可用。", "Sync configuration is unavailable."), tokens.UIFontBase)
		return
	}
	snapshot := v.deps.SyncConfig.Snapshot()
	v.settingsLabel(c, p, v.settingsText("同步配置", "Sync configuration"), tokens.UIFontBase)
	v.settingsLabel(c, p, v.settingsText(
		"管理 GitHub 账号，并从远端同步模型智能配置。",
		"Manage your GitHub account and sync model smart configuration from the remote repository."), tokens.UIFontSM)
	v.syncSmartConfigCard(c, p, snapshot.Smart)
	v.syncGithubAccountCard(c, p, snapshot.Github)
}

func (v *View) syncSettingsCard(c *ui.Context, p theme.Palette, build func()) {
	ui.Column(c).FillWidth().Padding(float32(tokens.Space4)).Gap(float32(tokens.Space2)).
		Radius(float32(tokens.RadiusXL)).Background(p.MustColor(tokens.ColorCard)).Children(build)
}

// ---- 模型智能配置卡 ----

func (v *View) syncSmartConfigCard(c *ui.Context, p theme.Palette, smart app.ModelSmartConfigSnapshot) {
	s := &v.state.settings.sync
	view := smart.View
	busy := smart.Loading || smart.Syncing
	v.syncSettingsCard(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("模型智能配置", "Model smart configuration"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText(
			"只读展示本地 model-smart-config.json；仅在手动同步时访问远端。",
			"Read-only view of the local model-smart-config.json; the remote is accessed only on manual sync."), tokens.UIFontSM)
		if smart.Loading {
			v.settingsLabel(c, p, v.settingsText("正在读取本地配置…", "Reading local configuration…"), tokens.UIFontSM)
		}
		if smart.Syncing {
			v.settingsLabel(c, p, v.settingsText("正在从远端同步…", "Syncing from the remote…"), tokens.UIFontSM)
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("从远端同步", "Sync from remote"), "", busy) {
				v.deps.SyncConfig.SyncSmartConfig()
			}
			if v.settingsButton(c, p, v.settingsText("重新加载", "Reload"), "", busy) {
				v.deps.SyncConfig.ReloadSmartConfig()
			}
		})
		if smart.Error != "" {
			v.syncErrorText(c, p, v.settingsText("读取或同步失败：", "Read or sync failed: ")+smart.Error)
		}
		if view.FilePath != "" {
			v.settingsLabel(c, p, v.settingsText("本地文件：", "Local file: ")+view.FilePath, tokens.UIFontSM)
		}
		if view.RemoteURL != "" {
			v.settingsLabel(c, p, v.settingsText("远端地址：", "Remote URL: ")+view.RemoteURL, tokens.UIFontSM)
		}
		if smart.Loaded {
			present := v.settingsText("本地文件不存在", "Local file is absent")
			if view.Present {
				present = v.settingsText("本地文件存在", "Local file exists")
			}
			v.settingsLabel(c, p, v.settingsText("本地内容指纹：", "Local revision: ")+view.Revision+" · "+present, tokens.UIFontSM)
		}
		if view.Error != nil && strings.TrimSpace(*view.Error) != "" {
			// 本地解析失败直接可见且不提供折叠，避免用假规则列表掩盖损坏文件。
			v.syncErrorText(c, p, v.settingsText("本地配置解析失败：", "Local configuration is invalid: ")+strings.TrimSpace(*view.Error))
			return
		}
		if len(view.Entries) == 0 {
			if smart.Loaded && !smart.Loading {
				v.settingsLabel(c, p, v.settingsText("尚未配置任何智能规则。", "No smart rules are configured yet."), tokens.UIFontSM)
			}
			return
		}
		header := fmt.Sprintf(v.settingsText("已配置规则（%d）", "Configured rules (%d)"), len(view.Entries))
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Column(c).Fill().Children(func() {
				v.settingsLabel(c, p, header, tokens.UIFontBase)
			})
			label := v.settingsText("展开", "Expand")
			if s.entriesExpanded {
				label = v.settingsText("收起", "Collapse")
			}
			if v.settingsButton(c, p, label, "", false) {
				s.entriesExpanded = !s.entriesExpanded
			}
		})
		if !s.entriesExpanded {
			return
		}
		for _, entry := range view.Entries {
			v.syncSmartEntryRow(c, p, entry)
		}
	})
}

func (v *View) syncSmartEntryRow(c *ui.Context, p theme.Palette, entry contracts.ModelSmartConfigEntry) {
	ui.Column(c).FillWidth().Padding(float32(tokens.Space2)).Gap(float32(tokens.Space1)).
		Radius(float32(tokens.RadiusMD)).Background(p.MustColor(tokens.ColorSurface)).Children(func() {
		v.settingsLabel(c, p, syncSmartSelector(entry), tokens.UIFontSM)
		if details := v.syncSmartEntryDetails(entry); details != "" {
			ui.Text(c, details).FontSize(float32(v.uiFontSize(tokens.UIFontXS))).TextColor(p.MustColor(tokens.ColorForegroundSubtle))
		}
	})
}

func syncSmartSelector(entry contracts.ModelSmartConfigEntry) string {
	if entry.ModelMatch != nil {
		return "modelMatch: " + *entry.ModelMatch
	}
	modelID := ""
	if entry.ModelID != nil {
		modelID = *entry.ModelID
	}
	if entry.ProviderID != nil {
		return "providerId=" + *entry.ProviderID + " · modelId=" + modelID
	}
	if entry.TemplateID != nil {
		return "templateId=" + *entry.TemplateID + " · modelId=" + modelID
	}
	return syncSmartSelectorFallback
}

// syncSmartSelectorFallback 只在协议层已拒绝的非法条目上出现；不使用本地化文案冒充选择器。
const syncSmartSelectorFallback = "?"

// syncSmartEntryDetails 按固定顺序输出已提供字段；空字段不显示。
func (v *View) syncSmartEntryDetails(entry contracts.ModelSmartConfigEntry) string {
	items := make([]string, 0, 18)
	addBool := func(zh, en string, value *bool) {
		if value != nil {
			items = append(items, fmt.Sprintf("%s=%t", v.settingsText(zh, en), *value))
		}
	}
	addInt := func(zh, en string, value *int) {
		if value != nil {
			items = append(items, fmt.Sprintf("%s=%d", v.settingsText(zh, en), *value))
		}
	}
	addString := func(zh, en string, value *string) {
		if value != nil && strings.TrimSpace(*value) != "" {
			items = append(items, v.settingsText(zh, en)+"="+*value)
		}
	}
	addBool("启用", "enabled", entry.Enabled)
	addInt("上下文", "context", entry.ContextWindow)
	addInt("最大输出", "maxOutput", entry.MaxOutputTokens)
	if len(entry.ReasoningLevels) > 0 {
		items = append(items, v.settingsText("推理等级", "reasoningLevels")+"="+strings.Join(entry.ReasoningLevels, ", "))
	}
	addString("推理映射", "reasoningLevelMap", entry.ReasoningLevelMap)
	addString("输出映射", "maxOutputTokensMap", entry.MaxOutputTokensMap)
	addBool("文本", "text", entry.SupportsText)
	addBool("图像", "image", entry.SupportsImage)
	addBool("视频", "video", entry.SupportsVideo)
	addBool("音频", "audio", entry.SupportsAudio)
	addBool("PDF", "pdf", entry.SupportsPDF)
	addBool("工具调用", "toolCall", entry.SupportsToolCall)
	addBool("结构化输出", "jsonSchema", entry.SupportsJSONSchemaOutput)
	addBool("联网搜索", "nativeWebSearch", entry.SupportsNativeWebSearch)
	addBool("对话中系统消息", "midConversationSystem", entry.SupportsMidConversationSystem)
	addString("API 格式", "apiTypeMatch", entry.APITypeMatch)
	addString("Base URL", "baseUrlMatch", entry.BaseURLMatch)
	return strings.Join(items, " · ")
}

// ---- GitHub 账号卡 ----

func (v *View) syncGithubAccountCard(c *ui.Context, p theme.Palette, github app.GithubAuthSnapshot) {
	phase := github.Phase
	if phase == "" {
		phase = contracts.GithubAuthPhaseIdle
	}
	v.syncSettingsCard(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("GitHub 账号", "GitHub account"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText(
			"GitHub 登录用于同步 Provider 配置；凭据只保存在本机 Host。",
			"GitHub sign-in is used to sync provider configuration; credentials stay in the local host."), tokens.UIFontSM)
		if github.Loading {
			v.settingsLabel(c, p, v.settingsText("正在读取账号状态…", "Reading account status…"), tokens.UIFontSM)
		}
		switch phase {
		case contracts.GithubAuthPhaseAuthorizing:
			v.syncGithubAuthorizing(c, p, github)
		case contracts.GithubAuthPhaseConnected:
			v.syncGithubConnected(c, p, github)
		case "reauth_required":
			v.settingsLabel(c, p, v.settingsText("GitHub 授权已过期，请重新登录。", "GitHub authorization expired; sign in again."), tokens.UIFontSM)
			v.syncGithubLoginButton(c, p, github.Loading)
		case "denied":
			v.settingsLabel(c, p, v.settingsText("GitHub 授权被取消，可重新登录。", "GitHub authorization was cancelled; you can sign in again."), tokens.UIFontSM)
			v.syncGithubLoginButton(c, p, github.Loading)
		case "expired":
			v.settingsLabel(c, p, v.settingsText("设备码已过期，请重新登录。", "The device code expired; sign in again."), tokens.UIFontSM)
			v.syncGithubLoginButton(c, p, github.Loading)
		case "not_configured":
			v.settingsLabel(c, p, v.settingsText(
				"当前环境未配置 GitHub OAuth App，无法登录。",
				"The GitHub OAuth App is not configured in this environment; sign-in is unavailable."), tokens.UIFontSM)
		case "device_flow_disabled":
			v.settingsLabel(c, p, v.settingsText(
				"GitHub OAuth App 未启用 Device Flow；请在 GitHub 设置中启用后重新进入本页。",
				"Device Flow is disabled for the GitHub OAuth App; enable it in GitHub settings and reopen this page."), tokens.UIFontSM)
		case "error":
			v.settingsLabel(c, p, v.settingsText("GitHub 授权失败，请重试。", "GitHub authorization failed; retry."), tokens.UIFontSM)
			v.syncGithubLoginButton(c, p, github.Loading)
		default:
			v.syncGithubLoginButton(c, p, github.Loading)
		}
		// authorizing/connected 已在各自分支内展示具体失败，避免重复。
		if github.Error != "" && phase != contracts.GithubAuthPhaseAuthorizing && phase != contracts.GithubAuthPhaseConnected {
			v.syncErrorText(c, p, v.settingsText("最近错误：", "Last error: ")+github.Error)
		}
	})
}

func (v *View) syncGithubLoginButton(c *ui.Context, p theme.Palette, disabled bool) {
	if v.settingsButton(c, p, v.settingsText("登录 GitHub", "Sign in to GitHub"), "", disabled) {
		v.deps.SyncConfig.BeginDeviceAuth()
	}
}

func (v *View) syncGithubAuthorizing(c *ui.Context, p theme.Palette, github app.GithubAuthSnapshot) {
	v.settingsLabel(c, p, v.settingsText("已在浏览器中打开 GitHub，请输入以下设备码：", "GitHub is open in your browser; enter this device code:"), tokens.UIFontSM)
	ui.Text(c, github.UserCode).Font("monospace").FontSize(float32(v.uiFontSize(tokens.UIFontLG))).
		TextColor(p.MustColor(tokens.ColorForeground))
	if github.VerificationURI != "" {
		v.settingsLabel(c, p, v.settingsText("授权地址：", "Verification URL: ")+github.VerificationURI, tokens.UIFontSM)
	}
	if expires := syncConfigTimeText(github.ExpiresAt); expires != "" {
		v.settingsLabel(c, p, v.settingsText("有效期至：", "Expires at: ")+expires, tokens.UIFontSM)
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		if v.settingsButton(c, p, v.settingsText("打开授权页面", "Open authorization page"), "", github.VerificationURI == "") {
			c.OpenURL(github.VerificationURI)
		}
		if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
			v.deps.SyncConfig.CancelAuthorization()
		}
	})
	if github.Error != "" {
		v.syncErrorText(c, p, github.Error)
	}
}

func (v *View) syncGithubConnected(c *ui.Context, p theme.Palette, github app.GithubAuthSnapshot) {
	label := v.settingsText("已连接", "Connected")
	avatar := ""
	if github.Account != nil {
		name := github.Account.Login
		if github.Account.Name != nil && strings.TrimSpace(*github.Account.Name) != "" {
			name = strings.TrimSpace(*github.Account.Name)
		}
		if name != "" {
			label = v.settingsText("已登录：", "Signed in as ") + name
		}
		if github.Account.AvatarURL != nil && strings.TrimSpace(*github.Account.AvatarURL) != "" {
			avatar = strings.TrimSpace(*github.Account.AvatarURL)
		}
	}
	v.settingsLabel(c, p, label, tokens.UIFontSM)
	if avatar != "" {
		v.settingsLabel(c, p, v.settingsText("头像地址：", "Avatar URL: ")+avatar, tokens.UIFontXS)
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		if v.settingsButton(c, p, v.settingsText("退出登录", "Sign out"), "", github.Loading) {
			v.deps.SyncConfig.SignOut()
		}
	})
	if github.Error != "" {
		v.syncErrorText(c, p, v.settingsText("退出登录失败：", "Sign-out failed: ")+github.Error)
	}
}

// ---- 共用展示辅助 ----

func (v *View) syncErrorText(c *ui.Context, p theme.Palette, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	ui.Text(c, text).FontSize(float32(v.uiFontSize(tokens.UIFontSM))).TextColor(p.MustColor(tokens.ColorDestructive))
}

// syncConfigTimeText 将 Host 的 epoch ms 按本机时区格式化；0 表示无时间。
func syncConfigTimeText(milliseconds int64) string {
	if milliseconds <= 0 {
		return ""
	}
	return time.UnixMilli(milliseconds).Format("2006-01-02 15:04:05")
}
