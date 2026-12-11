package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/promptsearch"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// promptLibraryUIState 是 ND37 提示词库分区的局部状态：搜索、删除/重建确认、
// 编辑器草稿与同步对话框。关闭设置或切换分区即丢弃，不删除服务端数据。
type promptLibraryUIState struct {
	query          string
	deleteID       string
	resetConfirm   bool
	discardConfirm bool
	fetchNotice    string
	form           promptFormState

	secretOpen      bool
	secretDismissed bool
	planOpen        bool
	replaceConfirm  bool
	restoreOpen     bool
	restoreDir      string
}

func newPromptLibraryUIState() promptLibraryUIState { return promptLibraryUIState{} }

func (s *promptLibraryUIState) reset() { *s = newPromptLibraryUIState() }

// promptSortMode 读取客户端偏好中的排序；控制器 Snapshot 已按同一偏好排序。
func (v *View) promptSortMode() string {
	return contracts.ResolvePromptLibrarySortMode(v.settingsSnapshot().Preferences.PromptLibrarySortMode)
}

// setPromptSortMode 只通过 SettingsController 单写偏好，不请求提示词服务。
func (v *View) setPromptSortMode(mode string) {
	if v.deps.Settings == nil {
		return
	}
	preferences := v.settingsSnapshot().Preferences
	preferences.PromptLibrarySortMode = mode
	v.deps.Settings.UpdatePreferences(preferences)
}

// promptLibrarySettings 渲染 ND37 提示词库分区；列表与编辑器互斥。
func (v *View) promptLibrarySettings(c *ui.Context, p theme.Palette) {
	if v.deps.Prompts == nil {
		v.settingsLabel(c, p, v.settingsText("提示词库服务不可用。", "Prompt library service is unavailable."), tokens.UIFontBase)
		return
	}
	s := &v.state.settings.promptLibrary
	if s.form.open {
		v.promptFormView(c, p)
		return
	}
	v.deps.Prompts.EnsureLoaded(false)
	snapshot := v.deps.Prompts.Snapshot()

	v.capabilitySectionHeader(c, p,
		v.settingsText("提示词库", "Prompt library"),
		v.settingsText("管理本机提示词，并用 composer 的 ; 插入正文。",
			"Manage local prompts and insert their content with ; in the composer."),
		snapshot.Loading,
		func() { v.deps.Prompts.EnsureLoaded(true) },
		func() {
			if v.settingsButton(c, p, v.settingsText("新建", "New"), "", snapshot.ReadOnly || snapshot.Busy != "") {
				s.fetchNotice = ""
				s.form.openNew()
			}
		})
	v.promptSortButtons(c, p, snapshot)
	controls.TextInput(c, &s.query, controls.InputOptions{
		Label:       v.settingsText("搜索提示词", "Search prompts"),
		Placeholder: v.settingsText("标题、别名、标签或正文", "Title, alias, tags or content"),
		Palette:     &p,
	})
	v.capabilityErrors(c, p, snapshot.Error, snapshot.OperationError)
	v.capabilityNotice(c, p, snapshot.Notice)
	v.capabilityNotice(c, p, s.fetchNotice)
	if snapshot.Error != "" && !snapshot.Loading {
		if v.settingsButton(c, p, v.settingsText("重试", "Retry"), "", false) {
			v.deps.Prompts.EnsureLoaded(true)
		}
	}
	v.promptWarning(c, p, snapshot)
	v.promptSyncSection(c, p, snapshot)
	v.promptList(c, p, snapshot)
	if s.deleteID != "" {
		v.promptDeleteDialog(c, p, snapshot)
	}
	if s.resetConfirm {
		v.promptResetDialog(c, p, snapshot)
	}
}

func (v *View) promptSortButtons(c *ui.Context, p theme.Palette, snapshot app.PromptLibrarySnapshot) {
	current := v.promptSortMode()
	// 未加载完成前不写偏好，避免把空列表的“排序”当成用户选择。
	disabled := !snapshot.Loaded || snapshot.Busy != ""
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		v.settingsLabel(c, p, v.settingsText("排序", "Sort"), tokens.UIFontSM)
		for _, mode := range []struct{ id, zh, en string }{
			{"recentUsed", "最近使用", "Recently used"},
			{"recentUpdated", "最近更新", "Recently updated"},
			{"name", "名称", "Name"},
		} {
			label := v.settingsText(mode.zh, mode.en)
			if current == mode.id {
				label = "· " + label
			}
			if v.settingsButton(c, p, label, "排序："+v.settingsText(mode.zh, mode.en), disabled || current == mode.id) {
				v.setPromptSortMode(mode.id)
			}
		}
	})
}

func (v *View) promptWarning(c *ui.Context, p theme.Palette, snapshot app.PromptLibrarySnapshot) {
	warning := snapshot.Warning
	if warning == nil {
		return
	}
	v.capabilityCard(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("提示词库降级", "Prompt library degraded"), tokens.UIFontSM)
		v.settingsLabel(c, p, warning.Message, tokens.UIFontSM)
		if warning.QuarantinePath != nil && strings.TrimSpace(*warning.QuarantinePath) != "" {
			v.settingsLabel(c, p, v.settingsText("隔离文件：", "Quarantined file: ")+*warning.QuarantinePath, tokens.UIFontXS)
		}
		if warning.Code == contracts.PromptWarningUnsupportedVersion {
			v.settingsLabel(c, p, v.settingsText("文件版本高于当前版本，无法重建。",
				"The file version is newer than supported; rebuild is unavailable."), tokens.UIFontXS)
			return
		}
		// corrupt-recovered / corrupt-quarantined：reset 是唯一允许的写操作。
		if v.settingsButton(c, p, v.settingsText("重建提示词库", "Rebuild library"), "重建提示词库", snapshot.Busy != "") {
			v.state.settings.promptLibrary.resetConfirm = true
		}
	})
	if snapshot.ReadOnly {
		v.settingsLabel(c, p, v.settingsText("提示词库当前只读，无法修改；可先重建以恢复可写。",
			"The prompt library is read-only; rebuild it to restore writes."), tokens.UIFontSM)
	}
}

func (v *View) promptList(c *ui.Context, p theme.Palette, snapshot app.PromptLibrarySnapshot) {
	s := &v.state.settings.promptLibrary
	items := promptsearch.FilterPromptTemplates(snapshot.Items, s.query)
	if len(items) == 0 {
		label := v.settingsText("没有提示词。", "No prompts.")
		if strings.TrimSpace(s.query) != "" {
			label = v.settingsText("没有匹配的提示词。", "No matching prompts.")
		}
		if snapshot.Loading {
			label = v.settingsText("正在加载提示词…", "Loading prompts…")
		}
		v.settingsLabel(c, p, label, tokens.UIFontSM)
		return
	}
	if strings.TrimSpace(s.query) != "" {
		v.promptGroup(c, p, snapshot, "搜索结果", "Search results", items)
		return
	}
	pinned := make([]contracts.PromptTemplateSummary, 0, len(items))
	others := make([]contracts.PromptTemplateSummary, 0, len(items))
	for _, item := range items {
		if item.Pinned {
			pinned = append(pinned, item)
		} else {
			others = append(others, item)
		}
	}
	v.promptGroup(c, p, snapshot, "置顶", "Pinned", pinned)
	v.promptGroup(c, p, snapshot, "全部", "All", others)
}

func (v *View) promptGroup(c *ui.Context, p theme.Palette, snapshot app.PromptLibrarySnapshot,
	zh, en string, items []contracts.PromptTemplateSummary) {
	if len(items) == 0 {
		return
	}
	v.settingsLabel(c, p, fmt.Sprintf("%s（%d）", v.settingsText(zh, en), len(items)), tokens.UIFontSM)
	for _, item := range items {
		item := item
		v.promptRow(c, p, snapshot, item)
	}
}

func (v *View) promptRow(c *ui.Context, p theme.Palette, snapshot app.PromptLibrarySnapshot, item contracts.PromptTemplateSummary) {
	busy := snapshot.Busy != ""
	readOnly := snapshot.ReadOnly
	v.capabilityCard(c, p, func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			pinLabel := v.settingsText("置顶", "Pin")
			if item.Pinned {
				pinLabel = v.settingsText("取消置顶", "Unpin")
			}
			if v.settingsNamedButton(c, p, pinLabel, "置顶提示词 "+item.Title, readOnly || busy) {
				v.deps.Prompts.SetPinned(item.ID, !item.Pinned)
			}
			ui.Column(c).Fill().Gap(float32(tokens.Space1)).Children(func() {
				title := item.Title
				if item.Alias != nil && strings.TrimSpace(*item.Alias) != "" {
					title += "  ;" + strings.TrimSpace(*item.Alias)
				}
				v.settingsLabel(c, p, title, tokens.UIFontBase)
				if strings.TrimSpace(item.ContentPreview) != "" {
					v.settingsLabel(c, p, item.ContentPreview, tokens.UIFontSM)
				}
				if tags := promptTagsText(item.Tags); tags != "" {
					v.settingsLabel(c, p, tags, tokens.UIFontXS)
				}
				v.settingsLabel(c, p, v.promptLastUsedText(item), tokens.UIFontXS)
			})
			if v.settingsNamedButton(c, p, v.settingsText("编辑", "Edit"), "编辑提示词 "+item.Title, readOnly || busy) {
				v.beginPromptEdit(item)
			}
			if v.settingsNamedButton(c, p, v.settingsText("删除", "Delete"), "删除提示词 "+item.Title, readOnly || busy) {
				v.state.settings.promptLibrary.deleteID = item.ID
			}
		})
	})
}

func (v *View) beginPromptEdit(item contracts.PromptTemplateSummary) {
	s := &v.state.settings.promptLibrary
	s.fetchNotice = ""
	s.form.openForSummary(&item)
	// 编辑器打开前必须取正文；Fetched/FetchError 在 form 视图中落地。
	v.deps.Prompts.Fetch(item.ID, contracts.PromptFetchDetail)
}

// promptTagsText 最多显示 3 个标签，其余折叠为 +n。
func promptTagsText(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	visible := tags
	suffix := ""
	if len(visible) > 3 {
		suffix = fmt.Sprintf(" +%d", len(visible)-3)
		visible = visible[:3]
	}
	return "#" + strings.Join(visible, " #") + suffix
}

func (v *View) promptLastUsedText(item contracts.PromptTemplateSummary) string {
	if item.LastUsedAt == nil {
		return v.settingsText("从未使用", "Never used")
	}
	text := syncConfigTimeText(int64(*item.LastUsedAt))
	if text == "" {
		return v.settingsText("从未使用", "Never used")
	}
	return v.settingsText("最近使用：", "Last used: ") + text
}

func (v *View) promptDeleteDialog(c *ui.Context, p theme.Palette, snapshot app.PromptLibrarySnapshot) {
	s := &v.state.settings.promptLibrary
	var target *contracts.PromptTemplateSummary
	for index := range snapshot.Items {
		if snapshot.Items[index].ID == s.deleteID {
			item := snapshot.Items[index]
			target = &item
			break
		}
	}
	v.capabilityDialog(c, p, func() {
		if target == nil {
			v.settingsLabel(c, p, v.settingsText("提示词已不存在。", "The prompt no longer exists."), tokens.UIFontSM)
			if v.settingsButton(c, p, v.settingsText("关闭", "Close"), "", false) {
				s.deleteID = ""
			}
			return
		}
		v.settingsLabel(c, p, v.settingsText("删除提示词", "Delete prompt"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText("确定删除 ", "Delete ")+target.Title+"？", tokens.UIFontSM)
		v.settingsLabel(c, p, v.settingsText("删除后不可恢复。", "This cannot be undone."), tokens.UIFontXS)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("确认删除", "Delete"), "", snapshot.Busy != "") {
				v.deps.Prompts.Remove(target.ID)
				s.deleteID = ""
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				s.deleteID = ""
			}
		})
	})
}

func (v *View) promptResetDialog(c *ui.Context, p theme.Palette, snapshot app.PromptLibrarySnapshot) {
	s := &v.state.settings.promptLibrary
	v.capabilityDialog(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("重建提示词库", "Rebuild prompt library"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText(
			"会先备份当前文件，然后写入空 v1 库。仅用于从损坏/只读状态恢复。",
			"The current file is backed up, then an empty v1 library is written. Use only to recover from corruption."), tokens.UIFontSM)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("确认重建", "Rebuild"), "", snapshot.Busy != "") {
				v.deps.Prompts.Reset()
				s.resetConfirm = false
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				s.resetConfirm = false
			}
		})
	})
}

// promptFormView 渲染编辑器；取正文、保存结果与冲突都由控制器投影判定。
