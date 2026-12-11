package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// providerConfigSyncCard 渲染 Provider 配置的 GitHub 私有 gist 同步入口。
//
// 规格要求该卡位于「模型供应商」页顶部，而不是「同步配置」分区；
// 因此本函数由下一步的模型供应商页调用，syncConfigSettings 不得渲染它。
// 状态、busy 与弹窗数据全部来自 SyncConfigController 的同一份投影，
// 这里只持有下载策略、还原选择等关闭即丢弃的局部状态。
func (v *View) providerConfigSyncCard(c *ui.Context, p theme.Palette) {
	if v.deps.SyncConfig == nil {
		v.settingsLabel(c, p, v.settingsText("Provider 配置同步不可用。", "Provider config sync is unavailable."), tokens.UIFontSM)
		return
	}
	snapshot := v.deps.SyncConfig.Snapshot().Provider
	s := &v.state.settings.sync
	v.reconcileProviderConfigSyncUI(s, snapshot)

	busy := snapshot.Busy != ""
	v.syncSettingsCard(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("Provider 配置同步", "Provider config sync"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText(
			"通过 GitHub 私有 Gist 同步个人 Provider 配置；API Key 不会上传。",
			"Sync personal provider configuration through a private GitHub Gist; API keys are never uploaded."), tokens.UIFontSM)
		if busy {
			v.settingsLabel(c, p, v.providerSyncBusyText(snapshot.Busy), tokens.UIFontSM)
		} else if snapshot.Loading && !snapshot.StatusLoaded {
			v.settingsLabel(c, p, v.settingsText("正在读取同步状态…", "Reading sync status…"), tokens.UIFontSM)
		}
		v.providerConfigSyncStatusRow(c, p, snapshot, busy)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			// 上传/下载需要已连接 GitHub；还原是本机操作，只要求存在备份。
			if v.settingsButton(c, p, v.settingsText("上传到 Gist", "Upload to Gist"), "", busy || !snapshot.Status.Connected) {
				v.deps.SyncConfig.Upload(false)
			}
			if v.settingsButton(c, p, v.settingsText("从 Gist 下载", "Download from Gist"), "", busy || !snapshot.Status.Connected) {
				v.deps.SyncConfig.Preview()
			}
			if v.settingsButton(c, p, v.settingsText("从备份还原", "Restore from backup"), "", busy || snapshot.Status.BackupCount <= 0) {
				v.deps.SyncConfig.ListConfigBackups()
			}
			if v.settingsButton(c, p, v.settingsText("刷新", "Refresh"), "", busy) {
				v.deps.SyncConfig.RefreshProviderStatus()
			}
		})
		if snapshot.ConfigError != nil {
			v.syncErrorText(c, p, v.providerConfigSyncErrorText(snapshot.ConfigError.Code))
			if message := strings.TrimSpace(snapshot.ConfigError.Message); message != "" {
				ui.Text(c, v.settingsText("技术细节：", "Details: ")+message).FontSize(float32(v.uiFontSize(tokens.UIFontXS))).
					TextColor(p.MustColor(tokens.ColorForegroundSubtle))
			}
		} else if snapshot.Error != "" {
			v.syncErrorText(c, p, snapshot.Error)
		}
		if snapshot.Notice != "" {
			v.settingsLabel(c, p, v.providerSyncNoticeText(snapshot.Notice), tokens.UIFontSM)
		}
	})
	v.providerConfigSyncDialogs(c, p, snapshot, s, busy)
}

func (v *View) providerConfigSyncStatusRow(c *ui.Context, p theme.Palette, snapshot app.ProviderConfigSyncSnapshot, busy bool) {
	status := snapshot.Status
	if !snapshot.StatusLoaded {
		// 尚未读到状态时不投影「未连接」，避免把加载中误报成未登录。
		return
	}
	if !status.Connected {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Column(c).Fill().Children(func() {
				v.settingsLabel(c, p, v.settingsText("尚未登录 GitHub 账号。", "You are not signed in to GitHub."), tokens.UIFontSM)
			})
			if v.settingsButton(c, p, v.settingsText("去登录", "Sign in"), "", busy) {
				// 同步配置分区与模型供应商页共享同一控制器；这里只切分区，不复制账号状态。
				v.selectSettingsSection("modelSmartConfig")
			}
		})
		return
	}
	if status.GistIDShort != nil && strings.TrimSpace(*status.GistIDShort) != "" {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Column(c).Fill().Children(func() {
				v.settingsLabel(c, p, v.settingsText("远端 Gist：", "Remote Gist: ")+strings.TrimSpace(*status.GistIDShort), tokens.UIFontSM)
			})
			if status.GistURL != nil && strings.TrimSpace(*status.GistURL) != "" {
				if v.settingsButton(c, p, v.settingsText("打开 Gist", "Open Gist"), "", false) {
					c.OpenURL(strings.TrimSpace(*status.GistURL))
				}
			}
		})
	} else {
		v.settingsLabel(c, p, v.settingsText("尚未上传过配置。", "No configuration has been uploaded yet."), tokens.UIFontSM)
	}
	if status.LastSyncedAt != nil {
		if text := syncConfigTimeText(*status.LastSyncedAt); text != "" {
			v.settingsLabel(c, p, v.settingsText("上次同步时间：", "Last synced: ")+text, tokens.UIFontSM)
		}
	}
	if status.LocalChangedSinceLastSync {
		v.settingsLabel(c, p, v.settingsText("本地有未上传的修改。", "Local changes have not been uploaded."), tokens.UIFontSM)
	}
	v.settingsLabel(c, p, fmt.Sprintf(v.settingsText("本地备份：%d 份。", "Local backups: %d."), status.BackupCount), tokens.UIFontSM)
	if len(status.SkippedLocalFiles) > 0 {
		v.settingsLabel(c, p, fmt.Sprintf(v.settingsText("未纳入同步的本地文件：%d。", "Local files not synced: %d."), len(status.SkippedLocalFiles)), tokens.UIFontSM)
	}
}

func (v *View) reconcileProviderConfigSyncUI(s *syncConfigUIState, snapshot app.ProviderConfigSyncSnapshot) {
	if len(snapshot.SecretWarnings) == 0 {
		s.providerPendingUploadConfirm = false
	}
	if snapshot.DownloadPlan == nil {
		s.downloadStrategy = contracts.ConfigSyncStrategyMerge
	} else if s.downloadStrategy != contracts.ConfigSyncStrategyMerge && s.downloadStrategy != contracts.ConfigSyncStrategyReplace {
		s.downloadStrategy = contracts.ConfigSyncStrategyMerge
	}
	if snapshot.Backups == nil {
		s.restoreTarget = ""
	}
}

func (v *View) providerSyncBusyText(busy string) string {
	switch busy {
	case "upload":
		return v.settingsText("正在上传到 Gist…", "Uploading to the Gist…")
	case "preview":
		return v.settingsText("正在读取远端配置…", "Reading remote configuration…")
	case "apply":
		return v.settingsText("正在应用下载结果…", "Applying the download…")
	case "restore":
		return v.settingsText("正在从备份还原…", "Restoring from backup…")
	case "backups":
		return v.settingsText("正在读取备份列表…", "Reading backups…")
	default:
		return v.settingsText("正在同步…", "Syncing…")
	}
}

func (v *View) providerSyncNoticeText(notice string) string {
	switch notice {
	case contracts.ConfigSyncUploadUnchanged:
		return v.settingsText("上传内容未变化，无需上传。", "Content is unchanged; nothing was uploaded.")
	case contracts.ConfigSyncApplyUpToDate:
		return v.settingsText("远端与本地已一致。", "The remote and local configuration already match.")
	default:
		return v.settingsText("同步操作已完成。", "The sync operation completed.")
	}
}

func (v *View) providerConfigSyncErrorText(code string) string {
	switch code {
	case contracts.ConfigSyncErrorNotAuthenticated:
		return v.settingsText("尚未登录 GitHub 账号。", "You are not signed in to GitHub.")
	case contracts.ConfigSyncErrorUnauthorized:
		return v.settingsText("GitHub 授权无效，请重新登录。", "GitHub authorization is invalid; sign in again.")
	case contracts.ConfigSyncErrorInsufficientScope:
		return v.settingsText("GitHub 授权缺少 Gist 权限，请重新授权。", "GitHub authorization lacks Gist scope; authorize again.")
	case contracts.ConfigSyncErrorNotFound:
		return v.settingsText("远端 Gist 不存在或已被删除。", "The remote Gist was not found or was deleted.")
	case contracts.ConfigSyncErrorRateLimited:
		return v.settingsText("GitHub 请求过于频繁，请稍后重试。", "GitHub rate limit reached; retry later.")
	case contracts.ConfigSyncErrorNetwork:
		return v.settingsText("网络连接失败，请检查网络后重试。", "The network request failed; check your connection and retry.")
	case contracts.ConfigSyncErrorTimeout:
		return v.settingsText("同步请求超时，请重试。", "The sync request timed out; retry.")
	case contracts.ConfigSyncErrorRemoteInvalid:
		return v.settingsText("远端配置内容无效，本地未写入。", "The remote configuration is invalid; nothing was written locally.")
	case contracts.ConfigSyncErrorTooLarge:
		return v.settingsText("远端配置过大，已拒绝同步。", "The remote configuration is too large; sync was rejected.")
	case contracts.ConfigSyncErrorLocalInvalid:
		return v.settingsText("本地配置无效，无法同步。", "The local configuration is invalid and cannot be synced.")
	case contracts.ConfigSyncErrorConflict:
		return v.settingsText("远端在预览后已变化，请重新预览。", "The remote changed after preview; preview again.")
	case contracts.ConfigSyncErrorBusy:
		return v.settingsText("已有同步操作正在进行。", "Another sync operation is in progress.")
	case contracts.ConfigSyncErrorSecretWarning:
		return v.settingsText("检测到疑似密钥，请确认后上传。", "Possible secrets were detected; confirm before uploading.")
	default:
		return v.settingsText("Provider 配置同步失败。", "Provider config sync failed.")
	}
}

// ---- 弹窗 ----

func (v *View) providerConfigSyncDialogs(c *ui.Context, p theme.Palette, snapshot app.ProviderConfigSyncSnapshot, s *syncConfigUIState, busy bool) {
	if len(snapshot.SecretWarnings) > 0 {
		v.providerSecretWarningsDialog(c, p, snapshot.SecretWarnings, s, busy)
	}
	if snapshot.DownloadPlan != nil {
		v.providerDownloadPlanDialog(c, p, *snapshot.DownloadPlan, s, busy)
	}
	if snapshot.Backups != nil {
		v.providerBackupsDialog(c, p, *snapshot.Backups, s, busy)
	}
}

func (v *View) providerSecretWarningsDialog(c *ui.Context, p theme.Palette, warnings []contracts.ConfigSyncSecretWarning, s *syncConfigUIState, busy bool) {
	open := true
	controls.Dialog(c, controls.DialogOptions{
		Open: &open, Title: v.settingsText("疑似密钥确认", "Possible secrets detected"), Palette: &p,
	}, func() {
		v.settingsLabel(c, p, v.settingsText(
			"以下位置看起来包含密钥。Gist 不是加密存储，请确认后再上传。",
			"These locations look like secrets. A Gist is not encrypted storage; confirm before uploading."), tokens.UIFontSM)
		for _, warning := range warnings {
			ui.Text(c, fmt.Sprintf("%s:%d %s", warning.FileName, warning.Line, warning.Pattern)).
				FontSize(float32(v.uiFontSize(tokens.UIFontXS))).TextColor(p.MustColor(tokens.ColorForegroundSubtle))
		}
		ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("仍要上传", "Upload anyway"), "", busy || s.providerPendingUploadConfirm) {
				// 只有控制器接受上传后才关闭确认弹窗；请求被 busy 拒绝时保留警告供重试。
				if v.deps.SyncConfig.Upload(true) {
					s.providerPendingUploadConfirm = true
					v.deps.SyncConfig.DismissSecretWarnings()
				}
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", busy) {
				v.deps.SyncConfig.DismissSecretWarnings()
			}
		})
	})
}

func (v *View) providerDownloadPlanDialog(c *ui.Context, p theme.Palette, plan contracts.ConfigSyncPreviewOutcome, s *syncConfigUIState, busy bool) {
	open := true
	counts := map[string]int{}
	for _, entry := range plan.Entries {
		counts[entry.Kind]++
	}
	controls.Dialog(c, controls.DialogOptions{
		Open: &open, Title: v.settingsText("从 Gist 下载", "Download from Gist"), Palette: &p,
	}, func() {
		v.settingsLabel(c, p, v.settingsText("远端修订：", "Remote revision: ")+fmt.Sprint(plan.RemoteRevision)+" · "+
			v.settingsText("Gist：", "Gist: ")+plan.GistIDShort, tokens.UIFontSM)
		countLine := fmt.Sprintf(v.settingsText(
			"新增 %d · 更新 %d · 一致 %d · 仅本地 %d",
			"Add %d · Update %d · Same %d · Local only %d"),
			counts[contracts.ConfigSyncPlanKindAdd], counts[contracts.ConfigSyncPlanKindUpdate],
			counts[contracts.ConfigSyncPlanKindSame], counts[contracts.ConfigSyncPlanKindLocalOnly])
		v.settingsLabel(c, p, countLine, tokens.UIFontSM)
		if plan.LocalChangedSinceLastSync {
			v.syncErrorText(c, p, v.settingsText(
				"本地配置自上次同步后已修改；下载可能覆盖这些修改。",
				"Local configuration changed since the last sync; downloading may overwrite those changes."))
		}
		for _, entry := range plan.Entries {
			ui.Text(c, v.providerPlanKindLabel(entry.Kind)+" · "+entry.Name).
				FontSize(float32(v.uiFontSize(tokens.UIFontXS))).TextColor(p.MustColor(tokens.ColorForegroundSubtle))
		}
		if len(plan.RemoteSkipped) > 0 {
			v.settingsLabel(c, p, v.settingsText("远端跳过文件：", "Skipped remote files: "), tokens.UIFontSM)
			for _, skipped := range plan.RemoteSkipped {
				ui.Text(c, skipped.FileName+" · "+v.providerSkippedReasonLabel(skipped.Reason)).
					FontSize(float32(v.uiFontSize(tokens.UIFontXS))).TextColor(p.MustColor(tokens.ColorForegroundSubtle))
			}
		}
		ui.Column(c).Width(420).Children(func() {
			v.settingsLabel(c, p, v.settingsText("应用策略", "Apply strategy"), tokens.UIFontSM)
			labels, byLabel := v.providerDownloadStrategyChoices()
			selectedLabel := labels[0]
			for _, label := range labels {
				if byLabel[label] == s.downloadStrategy {
					selectedLabel = label
					break
				}
			}
			controls.Select(c, &selectedLabel, labels, controls.SelectOptions{
				Label: "sync:downloadStrategy", Disabled: busy, ParentRadius: tokens.RadiusLG, Palette: &p,
			})
			if value := byLabel[selectedLabel]; value != "" {
				s.downloadStrategy = value
			}
		})
		ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
			label := v.settingsText("合并并下载", "Merge and download")
			if s.downloadStrategy == contracts.ConfigSyncStrategyReplace {
				label = v.settingsText("替换并下载", "Replace and download")
			}
			if v.settingsButton(c, p, label, "", busy) {
				v.deps.SyncConfig.Apply(s.downloadStrategy)
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", busy) {
				v.deps.SyncConfig.DismissDownloadPlan()
			}
		})
	})
}

func (v *View) providerDownloadStrategyChoices() ([]string, map[string]string) {
	labels := []string{
		v.settingsText("合并（保留本地独有项）", "Merge (keep local-only items)"),
		v.settingsText("替换（镜像远端）", "Replace (mirror remote)"),
	}
	return labels, map[string]string{
		labels[0]: contracts.ConfigSyncStrategyMerge,
		labels[1]: contracts.ConfigSyncStrategyReplace,
	}
}

func (v *View) providerBackupsDialog(c *ui.Context, p theme.Palette, list contracts.ConfigSyncBackupList, s *syncConfigUIState, busy bool) {
	open := true
	controls.Dialog(c, controls.DialogOptions{
		Open: &open, Title: v.settingsText("从备份还原", "Restore from backup"), Palette: &p,
	}, func() {
		if list.BackupRoot != "" {
			v.settingsLabel(c, p, v.settingsText("备份目录：", "Backup root: ")+list.BackupRoot, tokens.UIFontXS)
		}
		if len(list.Backups) == 0 {
			v.settingsLabel(c, p, v.settingsText("还没有可用的本地备份。", "There are no local backups yet."), tokens.UIFontSM)
			ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
				if v.settingsButton(c, p, v.settingsText("关闭", "Close"), "", false) {
					v.deps.SyncConfig.DismissBackups()
				}
			})
			return
		}
		for _, backup := range list.Backups {
			selected := s.restoreTarget == backup.BackupDir
			variant := controls.ButtonSecondary
			if selected {
				variant = controls.ButtonPrimary
			}
			label := syncConfigTimeText(backup.CreatedAt)
			if count := v.syncConfigBackupItemCount(backup.ItemCount); count != "" {
				label += " · " + count
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: label, Name: "sync-backup:" + backup.BackupDir, Variant: variant,
				Disabled: busy, ParentRadius: tokens.RadiusLG, Palette: &p,
			}) {
				s.restoreTarget = backup.BackupDir
			}
			ui.Text(c, backup.BackupDir).FontSize(float32(v.uiFontSize(tokens.UIFontXS))).
				TextColor(p.MustColor(tokens.ColorForegroundSubtle))
		}
		ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("还原本地配置", "Restore local configuration"), "", busy || s.restoreTarget == "") {
				target := s.restoreTarget
				v.deps.SyncConfig.Restore(target)
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", busy) {
				v.deps.SyncConfig.DismissBackups()
			}
		})
	})
}

func (v *View) syncConfigBackupItemCount(count *int) string {
	if count == nil {
		return v.settingsText("条目数未知", "unknown items")
	}
	return fmt.Sprintf(v.settingsText("%d 项", "%d items"), *count)
}

func (v *View) providerPlanKindLabel(kind string) string {
	switch kind {
	case contracts.ConfigSyncPlanKindAdd:
		return v.settingsText("新增", "add")
	case contracts.ConfigSyncPlanKindUpdate:
		return v.settingsText("更新", "update")
	case contracts.ConfigSyncPlanKindSame:
		return v.settingsText("一致", "same")
	case contracts.ConfigSyncPlanKindLocalOnly:
		return v.settingsText("仅本地", "localOnly")
	default:
		return kind
	}
}

func (v *View) providerSkippedReasonLabel(reason string) string {
	switch reason {
	case contracts.ConfigSyncSkippedUnknownFile:
		return v.settingsText("未知文件", "unknown_file")
	case contracts.ConfigSyncSkippedInvalid:
		return v.settingsText("内容非法", "invalid")
	default:
		return reason
	}
}
