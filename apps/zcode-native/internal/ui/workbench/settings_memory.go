package workbench

import (
	"errors"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// memoryUIState 是 ND37 记忆分区的局部状态；关闭设置或切换分区即丢弃。
//
// workspace 选择、预览对话框与删除确认都只是 UI 草稿；catalog/正文/删除结果
// 仍只来自 MemorySettingsController 投影。
type memoryUIState struct {
	workspaceID string
	previewWS   string
	previewName string
	deleteWS    string
	deleteName  string
}

func newMemoryUIState() memoryUIState { return memoryUIState{} }

func (s *memoryUIState) reset() { *s = memoryUIState{} }

// memorySettings 渲染 ND37 记忆分区：总开关、catalog、只读预览、删除确认与
// inactive 旧根提示。分区不可用时显示明确说明，不伪造空列表。
func (v *View) memorySettings(c *ui.Context, p theme.Palette) {
	if v.deps.Memory == nil {
		v.settingsLabel(c, p, v.settingsText("记忆服务不可用。", "Memory service is unavailable."), tokens.UIFontBase)
		return
	}
	settings := v.settingsSnapshot()
	enabled := settings.Settings.MemoryEnabled
	saving := settings.Saving
	// 只在权威快照已加载且没有在途保存时允许切换，避免本地先翻转再写服务。
	canToggle := settings.Loaded && !saving
	s := &v.state.settings.memory

	var refresh func()
	if enabled {
		refresh = v.deps.Memory.Refresh
	}
	snapshot := v.deps.Memory.Snapshot()
	v.capabilitySectionHeader(c, p,
		v.settingsText("记忆", "Memory"),
		v.settingsText("项目记忆只读管理；开启后才会参与上下文注入。",
			"Project memory is read-only here; it participates in context only when enabled."),
		snapshot.Loading, refresh,
		func() {
			label := v.settingsText("开启记忆", "Enable memory")
			if enabled {
				label = v.settingsText("关闭记忆", "Disable memory")
			}
			if v.settingsButton(c, p, label, "切换记忆开关", !canToggle) {
				v.deps.Memory.SetEnabled(!enabled)
			}
		})
	if saving {
		v.settingsLabel(c, p, v.settingsText("正在保存…", "Saving…"), tokens.UIFontSM)
	}
	if enabled {
		v.settingsLabel(c, p, v.settingsText("记忆已启用，会参与上下文注入。",
			"Memory is enabled and will participate in context."), tokens.UIFontSM)
	} else {
		// 关闭时只陈述事实，不显示任何“已生效/已参与注入”措辞，也不加载 catalog。
		v.settingsLabel(c, p, v.settingsText("记忆未启用，项目记忆不会参与上下文注入。",
			"Memory is disabled; project memory will not be injected into context."), tokens.UIFontSM)
	}
	v.capabilityErrors(c, p, snapshot.OperationError)
	if !enabled {
		return
	}

	// 开启后按控制器缓存加载；重复调用由控制器单飞。
	v.deps.Memory.EnsureLoaded(true)
	snapshot = v.deps.Memory.Snapshot()
	if snapshot.Loading && !snapshot.Loaded {
		v.settingsLabel(c, p, v.settingsText("正在加载记忆目录…", "Loading memory catalog…"), tokens.UIFontSM)
	}
	if snapshot.Error != "" && contracts.IsServiceMethodUnavailable(errors.New(snapshot.Error)) {
		// Host 缺少 memory 服务：显示分区级不可用，不把失败伪装成空列表。
		v.settingsLabel(c, p, v.settingsText("记忆服务不可用。", "Memory service is unavailable."), tokens.UIFontBase)
		return
	}
	v.capabilityErrors(c, p, snapshot.Error)
	if snapshot.RootsError != "" {
		v.settingsLabel(c, p, v.settingsText("记忆根探测失败：", "Root detection failed: ")+snapshot.RootsError, tokens.UIFontSM)
	}
	v.capabilityErrors(c, p, snapshot.DeleteError)

	workspace := v.memoryWorkspace(snapshot, s)
	v.memoryWorkspaceButtons(c, p, snapshot)
	if workspace != nil {
		v.memoryFileList(c, p, snapshot, *workspace)
	} else if snapshot.Loaded {
		v.settingsLabel(c, p, v.settingsText("没有项目记忆文件。", "No project memory files."), tokens.UIFontSM)
	}
	v.memoryRootsNotice(c, p, snapshot)
	if s.previewName != "" {
		v.memoryPreviewDialog(c, p, snapshot)
	}
	if s.deleteName != "" {
		v.memoryDeleteDialog(c, p, snapshot)
	}
}

// memoryWorkspace 返回当前选中的 workspace；选择失效时回落到第一个。
func (v *View) memoryWorkspace(snapshot app.MemorySettingsSnapshot, s *memoryUIState) *contracts.ProjectMemoryWorkspaceSummary {
	for index := range snapshot.Workspaces {
		if snapshot.Workspaces[index].ID == s.workspaceID {
			return &snapshot.Workspaces[index]
		}
	}
	if len(snapshot.Workspaces) == 0 {
		s.workspaceID = ""
		return nil
	}
	s.workspaceID = snapshot.Workspaces[0].ID
	return &snapshot.Workspaces[0]
}

func (v *View) memoryWorkspaceButtons(c *ui.Context, p theme.Palette, snapshot app.MemorySettingsSnapshot) {
	if len(snapshot.Workspaces) == 0 {
		return
	}
	s := &v.state.settings.memory
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		for _, workspace := range snapshot.Workspaces {
			label := workspace.Label
			if s.workspaceID == workspace.ID {
				label = "· " + label
			}
			if v.settingsNamedButton(c, p, label, "选择记忆工作区 "+workspace.Label, false) {
				if s.workspaceID != workspace.ID {
					// 切换 workspace 只改 UI 局部状态并清预览，不发起写盘。
					s.workspaceID = workspace.ID
					s.previewName = ""
					s.previewWS = ""
					v.deps.Memory.ClearPreview()
				}
			}
		}
	})
}

func (v *View) memoryFileList(c *ui.Context, p theme.Palette, snapshot app.MemorySettingsSnapshot, workspace contracts.ProjectMemoryWorkspaceSummary) {
	if len(workspace.Files) == 0 {
		v.settingsLabel(c, p, v.settingsText("该工作区没有记忆文件。", "This workspace has no memory files."), tokens.UIFontSM)
		return
	}
	for _, file := range workspace.Files {
		file := file
		v.capabilityCard(c, p, func() {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				ui.Column(c).Fill().Gap(float32(tokens.Space1)).Children(func() {
					v.settingsLabel(c, p, file.Name, tokens.UIFontBase)
					v.settingsLabel(c, p, v.memoryFileMeta(file), tokens.UIFontXS)
				})
				if v.settingsNamedButton(c, p, v.settingsText("查看", "View"), "查看记忆文件 "+file.Name, false) {
					// 预览只读；正文由 Host memory 服务返回。
					v.state.settings.memory.previewWS = workspace.ID
					v.state.settings.memory.previewName = file.Name
					v.deps.Memory.ReadFile(workspace.ID, file.Name)
				}
				if v.settingsNamedButton(c, p, v.settingsText("删除", "Delete"), "删除记忆文件 "+file.Name, snapshot.DeleteBusy != "") {
					v.state.settings.memory.deleteWS = workspace.ID
					v.state.settings.memory.deleteName = file.Name
				}
			})
		})
	}
}

func (v *View) memoryFileMeta(file contracts.ProjectMemoryFileSummary) string {
	kind := file.Kind
	switch kind {
	case contracts.ProjectMemoryKindIndex:
		kind = v.settingsText("索引", "index")
	case contracts.ProjectMemoryKindItem:
		kind = v.settingsText("记忆", "memory")
	}
	parts := []string{kind, strconv.FormatInt(file.Size, 10) + " B"}
	if text := syncConfigTimeText(int64(file.UpdatedAt)); text != "" {
		parts = append(parts, text)
	}
	return strings.Join(parts, " · ")
}

// memoryPreviewDialog 显示只读正文；错误保留对话框并说明原因，不把失败当空正文。
func (v *View) memoryPreviewDialog(c *ui.Context, p theme.Palette, snapshot app.MemorySettingsSnapshot) {
	s := &v.state.settings.memory
	preview := snapshot.Preview
	matches := preview != nil && preview.WorkspaceID == s.previewWS && preview.FileName == s.previewName
	v.capabilityDialog(c, p, func() {
		v.settingsLabel(c, p, s.previewName, tokens.UIFontBase)
		switch {
		case matches:
			if text := syncConfigTimeText(int64(preview.UpdatedAt)); text != "" {
				v.settingsLabel(c, p, v.settingsText("更新时间：", "Updated: ")+text, tokens.UIFontXS)
			}
			v.settingsLabel(c, p, v.settingsText("只读正文", "Read-only content"), tokens.UIFontSM)
			ui.Scroll(c).FillWidth().MaxHeight(320).Children(func() {
				ui.Text(c, preview.Content).FontSize(float32(v.uiFontSize(tokens.UIFontXS))).
					TextColor(p.MustColor(tokens.ColorForeground))
			})
		case snapshot.Previewing:
			v.settingsLabel(c, p, v.settingsText("正在读取正文…", "Loading content…"), tokens.UIFontSM)
		}
		if snapshot.PreviewError != "" {
			v.capabilityErrors(c, p, snapshot.PreviewError)
		}
		if v.settingsButton(c, p, v.settingsText("关闭", "Close"), "", false) {
			s.previewName = ""
			s.previewWS = ""
			v.deps.Memory.ClearPreview()
		}
	})
}

// memoryDeleteDialog 是删除单文件的二次确认；文案包含文件名与不可恢复说明。
func (v *View) memoryDeleteDialog(c *ui.Context, p theme.Palette, snapshot app.MemorySettingsSnapshot) {
	s := &v.state.settings.memory
	busy := snapshot.DeleteBusy != ""
	v.capabilityDialog(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("删除记忆文件", "Delete memory file"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText("确定删除 ", "Delete ")+s.deleteName+"？", tokens.UIFontSM)
		v.settingsLabel(c, p, v.settingsText("删除后不可恢复，且不会自动重建索引。",
			"This cannot be undone and does not rebuild the index."), tokens.UIFontSM)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("确认删除", "Delete"), "", busy) {
				if s.deleteWS != "" && s.deleteName != "" {
					v.deps.Memory.DeleteFile(s.deleteWS, s.deleteName)
				}
				s.deleteName = ""
				s.deleteWS = ""
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				s.deleteName = ""
				s.deleteWS = ""
			}
		})
	})
}

// memoryRootsNotice 只提示 inactive 旧根，不提供迁移/复制按钮，也不合并进列表。
func (v *View) memoryRootsNotice(c *ui.Context, p theme.Palette, snapshot app.MemorySettingsSnapshot) {
	roots := snapshot.Roots
	if roots == nil || (roots.ActiveRootPath == "" && len(roots.InactiveRoots) == 0) {
		return
	}
	v.capabilityCard(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("记忆数据根", "Memory data roots"), tokens.UIFontSM)
		if roots.ActiveRootPath != "" {
			v.settingsLabel(c, p, v.settingsText("当前生效根：", "Active root: ")+roots.ActiveRootPath, tokens.UIFontXS)
		}
		if len(roots.InactiveRoots) == 0 {
			return
		}
		v.settingsLabel(c, p, v.settingsText("检测到其他数据根仍有项目记忆（仅提示，不会合并或迁移）：",
			"Project memory also exists in other data roots (informational only; never merged or migrated):"), tokens.UIFontXS)
		for _, root := range roots.InactiveRoots {
			line := root.Path
			if root.RootID != "" {
				line = root.RootID + " · " + line
			}
			line += " · " + strconv.Itoa(root.WorkspaceCount) + v.settingsText(" 个 workspace", " workspace(s)")
			line += " · " + strconv.Itoa(root.FileCount) + v.settingsText(" 个文件", " file(s)")
			v.settingsLabel(c, p, line, tokens.UIFontXS)
		}
		v.settingsLabel(c, p, v.settingsText(
			"如需继续使用旧根记忆，请自行把文件复制到当前生效根；此页不会自动复制。",
			"To keep using old-root memory, copy the files into the active root yourself; this page never copies them."), tokens.UIFontXS)
	})
}
