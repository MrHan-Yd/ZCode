package workbench

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// promptSyncSection 渲染可选 GitHub 同步状态与三个对话框。
//
// 原生不保存 token/revision，也不写本地 JSON；只发命令并消费控制器投影。
func (v *View) promptSyncSection(c *ui.Context, p theme.Palette, snapshot app.PromptLibrarySnapshot) {
	sync := snapshot.Sync
	if !sync.Available {
		// 方法缺失（旧 Host）时隐藏全部同步入口，而不是逐次报错。
		return
	}
	s := &v.state.settings.promptLibrary
	busy := snapshot.Busy != ""
	readOnly := snapshot.ReadOnly
	// secret_warning 出现时自动打开确认框；用户取消后本次不再自动弹出。
	if len(sync.SecretWarnings) == 0 {
		s.secretOpen = false
	} else if !s.secretDismissed && !s.secretOpen {
		s.secretOpen = true
	}

	v.capabilityCard(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("GitHub 同步", "GitHub sync"), tokens.UIFontSM)
		switch {
		case sync.StatusError != "":
			v.capabilityErrors(c, p, sync.StatusError)
			if v.settingsButton(c, p, v.settingsText("重试状态", "Retry status"), "", busy) {
				v.deps.Prompts.CheckSync()
			}
		case !sync.Status.Connected:
			v.settingsLabel(c, p, v.settingsText("未连接 GitHub，同步不可用。",
				"GitHub is not connected; sync is unavailable."), tokens.UIFontSM)
			if v.settingsButton(c, p, v.settingsText("前往同步配置", "Open sync settings"), "", false) {
				v.selectSettingsSection("modelSmartConfig")
			}
		default:
			var parts []string
			if sync.Status.GistIDShort != nil && strings.TrimSpace(*sync.Status.GistIDShort) != "" {
				parts = append(parts, "gist "+*sync.Status.GistIDShort)
			}
			if sync.Status.GistURL != nil && strings.TrimSpace(*sync.Status.GistURL) != "" {
				parts = append(parts, *sync.Status.GistURL)
			}
			if text := syncLastSyncedText(sync.Status); text != "" {
				parts = append(parts, v.settingsText("上次同步：", "Last synced: ")+text)
			}
			parts = append(parts, v.settingsText("本地 ", "Local ")+itr(sync.Status.LocalItemCount)+
				v.settingsText(" 条", " item(s)"))
			parts = append(parts, v.settingsText("备份 ", "Backups ")+itr(sync.Status.BackupCount))
			v.settingsLabel(c, p, strings.Join(parts, " · "), tokens.UIFontXS)
		}
		if readOnly {
			v.settingsLabel(c, p, v.settingsText("提示词库当前只读，同步写操作已禁用。",
				"The prompt library is read-only; sync writes are disabled."), tokens.UIFontXS)
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("上传", "Upload"), "", busy || readOnly) {
				s.secretOpen = false
				s.secretDismissed = false
				v.deps.Prompts.Upload(false)
			}
			if v.settingsButton(c, p, v.settingsText("下载预览", "Preview download"), "", busy || readOnly) {
				s.planOpen = true
				s.replaceConfirm = false
				v.deps.Prompts.PreviewDownload()
			}
			if v.settingsButton(c, p, v.settingsText("还原备份", "Restore backup"), "", busy || readOnly) {
				s.restoreOpen = true
				s.restoreDir = ""
				v.deps.Prompts.ListSyncBackups()
			}
		})
		if sync.Error != "" {
			v.capabilityErrors(c, p, sync.Error)
		}
	})

	if s.secretOpen {
		v.promptSecretDialog(c, p, snapshot)
	}
	if s.planOpen {
		v.promptPlanDialog(c, p, snapshot)
	}
	if s.restoreOpen {
		v.promptRestoreDialog(c, p, snapshot)
	}
}

func syncLastSyncedText(status contracts.ConfigSyncStatus) string {
	if status.LastSyncedAt == nil {
		return ""
	}
	return syncConfigTimeText(*status.LastSyncedAt)
}

func itr(value int) string { return strconv.Itoa(value) }

// promptSecretDialog 只显示文件名/行号/规则名，绝不显示命中值。
func (v *View) promptSecretDialog(c *ui.Context, p theme.Palette, snapshot app.PromptLibrarySnapshot) {
	s := &v.state.settings.promptLibrary
	sync := snapshot.Sync
	v.capabilityDialog(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("检测到疑似密钥", "Suspected secret detected"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText("上传已暂停。以下位置疑似包含密钥，请确认后再继续：",
			"Upload paused. These locations may contain secrets; confirm before continuing:"), tokens.UIFontSM)
		for _, warning := range sync.SecretWarnings {
			line := warning.FileName + " · " + v.settingsText("第 ", "line ") + itr(warning.Line) +
				v.settingsText(" 行", "") + " · " + warning.Pattern
			v.settingsLabel(c, p, line, tokens.UIFontXS)
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("确认并上传", "Upload anyway"), "", snapshot.Busy != "") {
				s.secretOpen = false
				v.deps.Prompts.Upload(true)
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				// 取消 = 不上传；本次警告不再自动弹出，也不发第二次请求。
				s.secretOpen = false
				s.secretDismissed = true
			}
		})
	})
}

// promptPlanDialog 展示下载计划；replace 需要显式二次确认。
func (v *View) promptPlanDialog(c *ui.Context, p theme.Palette, snapshot app.PromptLibrarySnapshot) {
	s := &v.state.settings.promptLibrary
	sync := snapshot.Sync
	plan := sync.Plan
	v.capabilityDialog(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("下载预览", "Download preview"), tokens.UIFontBase)
		if plan == nil {
			if sync.Phase == "previewing" {
				v.settingsLabel(c, p, v.settingsText("正在读取远端…", "Reading remote…"), tokens.UIFontSM)
			} else if sync.Error != "" {
				v.capabilityErrors(c, p, sync.Error)
			} else {
				v.settingsLabel(c, p, v.settingsText("尚无下载计划。", "No download plan yet."), tokens.UIFontSM)
			}
		} else {
			v.settingsLabel(c, p, v.settingsText("远端版本：", "Remote revision: ")+itr(plan.RemoteRevision), tokens.UIFontXS)
			if strings.TrimSpace(plan.RemoteUpdatedAt) != "" {
				v.settingsLabel(c, p, v.settingsText("远端更新：", "Remote updated: ")+plan.RemoteUpdatedAt, tokens.UIFontXS)
			}
			if plan.LocalChangedSinceLastSync {
				v.settingsLabel(c, p, v.settingsText("本地在上次同步后已有修改，合并前请确认。",
					"Local changes exist since the last sync; review before merging."), tokens.UIFontSM)
			}
			for _, entry := range plan.Entries {
				v.settingsLabel(c, p, syncPlanKindLabel(entry.Kind, v.settingsText)+" · "+entry.Name, tokens.UIFontXS)
			}
			if len(plan.RemoteSkipped) > 0 {
				v.settingsLabel(c, p, v.settingsText("远端跳过 ", "Remote skipped ")+itr(len(plan.RemoteSkipped))+
					v.settingsText(" 个文件", " file(s)"), tokens.UIFontXS)
			}
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				if v.settingsButton(c, p, v.settingsText("合并下载", "Apply merge"), "", snapshot.Busy != "") {
					s.planOpen = false
					v.deps.Prompts.ApplyDownload(contracts.ConfigSyncStrategyMerge)
				}
				replaceLabel := v.settingsText("替换下载", "Apply replace")
				if s.replaceConfirm {
					replaceLabel = v.settingsText("确认替换", "Confirm replace")
				}
				if v.settingsButton(c, p, replaceLabel, "", snapshot.Busy != "") {
					if s.replaceConfirm {
						s.planOpen = false
						s.replaceConfirm = false
						v.deps.Prompts.ApplyDownload(contracts.ConfigSyncStrategyReplace)
					} else {
						s.replaceConfirm = true
					}
				}
			})
			if s.replaceConfirm {
				v.settingsLabel(c, p, v.settingsText("替换会删除本地独有提示词；请再次确认。",
					"Replace removes prompts that exist only locally; confirm again."), tokens.UIFontSM)
			}
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("重新预览", "Preview again"), "", snapshot.Busy != "") {
				s.replaceConfirm = false
				v.deps.Prompts.PreviewDownload()
			}
			if v.settingsButton(c, p, v.settingsText("关闭", "Close"), "", false) {
				s.planOpen = false
				s.replaceConfirm = false
			}
		})
	})
}

func syncPlanKindLabel(kind string, tr func(string, string) string) string {
	switch kind {
	case contracts.ConfigSyncPlanKindAdd:
		return tr("新增", "add")
	case contracts.ConfigSyncPlanKindUpdate:
		return tr("更新", "update")
	case contracts.ConfigSyncPlanKindSame:
		return tr("一致", "same")
	case contracts.ConfigSyncPlanKindLocalOnly:
		return tr("仅本地", "local-only")
	default:
		return kind
	}
}

// promptRestoreDialog 列出已知备份；只提交列表中的 backupDir。
func (v *View) promptRestoreDialog(c *ui.Context, p theme.Palette, snapshot app.PromptLibrarySnapshot) {
	s := &v.state.settings.promptLibrary
	list := snapshot.Sync.RestoreBackups
	v.capabilityDialog(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("从备份还原", "Restore from backup"), tokens.UIFontBase)
		if list == nil {
			if snapshot.Sync.Error != "" {
				v.capabilityErrors(c, p, snapshot.Sync.Error)
			} else {
				v.settingsLabel(c, p, v.settingsText("正在读取备份…", "Loading backups…"), tokens.UIFontSM)
			}
		} else {
			if strings.TrimSpace(list.BackupRoot) != "" {
				v.settingsLabel(c, p, v.settingsText("备份目录：", "Backup root: ")+list.BackupRoot, tokens.UIFontXS)
			}
			if len(list.Backups) == 0 {
				v.settingsLabel(c, p, v.settingsText("没有可用备份。", "No backups available."), tokens.UIFontSM)
			}
			for _, backup := range list.Backups {
				line := backup.BackupDir + " · " + syncConfigTimeText(backup.CreatedAt)
				if backup.ItemCount != nil {
					line += " · " + itr(*backup.ItemCount) + v.settingsText(" 条", " item(s)")
				}
				if v.settingsButton(c, p, line, "选择备份 "+backup.BackupDir, snapshot.Busy != "") {
					s.restoreDir = backup.BackupDir
				}
			}
			if s.restoreDir != "" {
				v.settingsLabel(c, p, v.settingsText("将还原：", "Will restore: ")+s.restoreDir, tokens.UIFontSM)
				if v.settingsButton(c, p, v.settingsText("确认还原", "Confirm restore"), "", snapshot.Busy != "") {
					v.deps.Prompts.RestoreSyncBackup(s.restoreDir)
					s.restoreDir = ""
					s.restoreOpen = false
				}
			}
		}
		if v.settingsButton(c, p, v.settingsText("关闭", "Close"), "", false) {
			s.restoreOpen = false
			s.restoreDir = ""
		}
	})
}
