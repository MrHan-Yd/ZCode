package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// skillsUIState 是 ND35 Skills 分区的局部状态；关闭设置或切换分区即丢弃。
type skillsUIState struct {
	query     string
	scope     string
	detailID  string
	deleteID  string
	targetKey string
}

func newSkillsUIState() skillsUIState { return skillsUIState{scope: "all"} }

func (s *skillsUIState) reset() { *s = newSkillsUIState() }

func (v *View) skillsSettings(c *ui.Context, p theme.Palette) {
	if v.deps.Skills == nil {
		v.settingsLabel(c, p, v.settingsText("Skills 服务不可用。", "Skills service is unavailable."), tokens.UIFontBase)
		return
	}
	target, ok := v.capabilityTarget(false)
	if !ok {
		target, _ = v.capabilityTarget(true)
	}
	s := &v.state.settings.skills
	if s.targetKey != target.Key() {
		s.reset()
		s.targetKey = target.Key()
	}
	v.deps.Skills.EnsureLoaded(target)
	snapshot := v.deps.Skills.Snapshot()
	busy := snapshot.Busy != "" || snapshot.Loading
	v.capabilitySectionHeader(c, p,
		v.settingsText("Skills", "Skills"),
		v.settingsText("管理工作区、用户与插件提供的技能。", "Manage workspace, user and plugin skills."),
		busy, v.deps.Skills.Refresh, nil)
	controls.TextInput(c, &s.query, controls.InputOptions{
		Label:       v.settingsText("搜索技能", "Search skills"),
		Placeholder: v.settingsText("名称、描述或路径", "Name, description or path"),
		Palette:     &p,
	})
	v.capabilityScopeButtons(c, p, s)
	v.capabilityErrors(c, p, snapshot.Error, snapshot.OperationError)
	v.capabilityNotice(c, p, snapshot.Notice)
	if !snapshot.Capability.UserScopeAvailable {
		v.settingsLabel(c, p, v.settingsText("用户级技能不可用。", "User-level skills are unavailable."), tokens.UIFontSM)
	}
	if s.deleteID != "" {
		v.skillDeleteDialog(c, p, snapshot)
	}
	if s.detailID != "" {
		for _, skill := range snapshot.Skills {
			if skill.ID == s.detailID {
				v.skillDetailView(c, p, snapshot, skill)
				return
			}
		}
		s.detailID = ""
	}
	v.skillListView(c, p, snapshot)
}

func (v *View) capabilityScopeButtons(c *ui.Context, p theme.Palette, s *skillsUIState) {
	scopes := []struct{ id, zh, en string }{
		{"all", "全部", "All"},
		{"workspace", "工作区", "Workspace"},
		{"user", "用户", "User"},
		{"plugin", "插件", "Plugin"},
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		for _, scope := range scopes {
			label := v.settingsText(scope.zh, scope.en)
			if s.scope == scope.id {
				label = "· " + label
			}
			if v.settingsButton(c, p, label, "", false) {
				s.scope = scope.id
			}
		}
	})
}

func (v *View) skillListView(c *ui.Context, p theme.Palette, snapshot app.SkillsSettingsSnapshot) {
	s := &v.state.settings.skills
	skills := contracts.FilterSkills(snapshot.Skills, s.query, s.scope)
	if len(skills) == 0 {
		v.settingsLabel(c, p, v.settingsText("没有匹配的技能。", "No matching skills."), tokens.UIFontSM)
		return
	}
	lastScope := ""
	for _, skill := range skills {
		if skill.Scope != lastScope {
			lastScope = skill.Scope
			v.settingsLabel(c, p, contracts.SkillScopeLabel(skill.Scope), tokens.UIFontSM)
		}
		v.skillRow(c, p, snapshot, skill)
	}
	for _, diagnostic := range snapshot.Diagnostics {
		v.settingsLabel(c, p, v.skillDiagnosticText(diagnostic), tokens.UIFontXS)
	}
}

func (v *View) skillRow(c *ui.Context, p theme.Palette, snapshot app.SkillsSettingsSnapshot, skill contracts.SkillView) {
	busy := snapshot.Busy != ""
	v.capabilityCard(c, p, func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsNamedButton(c, p, skill.Name, "查看技能 "+skill.Name, false) {
				v.state.settings.skills.detailID = skill.ID
			}
			meta := contracts.SkillScopeLabel(skill.Scope)
			if skill.PluginName != "" {
				meta += " · " + skill.PluginName
			}
			v.settingsLabel(c, p, meta, tokens.UIFontXS)
			ui.Column(c).Fill()
			if v.settingsNamedButton(c, p, v.skillToggleLabel(skill.Enabled), "启停技能 "+skill.Name, busy) {
				v.deps.Skills.SetEnabled(skill.ID, skill.Scope, !skill.Enabled)
			}
			if !skill.IsPluginSkill() {
				if v.settingsNamedButton(c, p, v.settingsText("删除", "Delete"), "删除技能 "+skill.Name, busy) {
					v.state.settings.skills.deleteID = skill.ID
				}
			}
		})
		if skill.Description != "" {
			v.settingsLabel(c, p, skill.Description, tokens.UIFontSM)
		}
		if skill.Path != "" {
			v.settingsLabel(c, p, skill.Path, tokens.UIFontXS)
		}
	})
}

func (v *View) skillToggleLabel(enabled bool) string {
	if enabled {
		return v.settingsText("停用", "Disable")
	}
	return v.settingsText("启用", "Enable")
}

func (v *View) skillDetailView(c *ui.Context, p theme.Palette, snapshot app.SkillsSettingsSnapshot, skill contracts.SkillView) {
	s := &v.state.settings.skills
	if v.settingsButton(c, p, v.settingsText("返回列表", "Back to list"), "", false) {
		s.detailID = ""
		return
	}
	v.capabilityCard(c, p, func() {
		v.settingsLabel(c, p, skill.Name, tokens.UIFontBase)
		v.settingsLabel(c, p, contracts.SkillScopeLabel(skill.Scope), tokens.UIFontSM)
		if skill.Description != "" {
			v.settingsLabel(c, p, skill.Description, tokens.UIFontSM)
		}
		if skill.Path != "" {
			v.settingsLabel(c, p, v.settingsText("路径：", "Path: ")+skill.Path, tokens.UIFontXS)
		}
		if skill.SourcePath != "" && skill.SourcePath != skill.Path {
			v.settingsLabel(c, p, v.settingsText("源路径：", "Source: ")+skill.SourcePath, tokens.UIFontXS)
		}
		if skill.Metadata != nil {
			meta := []string{}
			for _, value := range []string{skill.Metadata.Slug, skill.Metadata.Version, skill.Metadata.OwnerID} {
				if strings.TrimSpace(value) != "" {
					meta = append(meta, value)
				}
			}
			if len(meta) > 0 {
				v.settingsLabel(c, p, strings.Join(meta, " · "), tokens.UIFontXS)
			}
		}
		busy := snapshot.Busy != ""
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsNamedButton(c, p, v.skillToggleLabel(skill.Enabled), "启用或停用 "+skill.Name, busy) {
				v.deps.Skills.SetEnabled(skill.ID, skill.Scope, !skill.Enabled)
			}
			if !skill.IsPluginSkill() {
				if isCommonSkillPath(skill.Path) {
					if v.settingsNamedButton(c, p, v.settingsText("移出通用目录", "Remove from common"), "移出通用 "+skill.Name, busy) {
						v.deps.Skills.RemoveFromCommon(skill.ID)
					}
				} else {
					if v.settingsNamedButton(c, p, v.settingsText("复制到通用目录", "Copy to common"), "复制到通用 "+skill.Name, busy) {
						v.deps.Skills.CopyToCommon(skill.ID)
					}
				}
				if v.settingsNamedButton(c, p, v.settingsText("删除", "Delete"), "删除技能 "+skill.Name, busy) {
					s.deleteID = skill.ID
				}
			}
		})
	})
	if strings.TrimSpace(skill.Body) != "" {
		body := skill.Body
		if len(body) > 4000 {
			body = body[:4000] + "\n…"
		}
		v.capabilityCard(c, p, func() {
			v.settingsLabel(c, p, v.settingsText("正文", "Body"), tokens.UIFontSM)
			v.settingsLabel(c, p, body, tokens.UIFontXS)
		})
	}
}

func isCommonSkillPath(path string) bool {
	normalized := strings.ReplaceAll(path, "\\", "/")
	return strings.Contains(normalized, "/.zcode/skills/")
}

func (v *View) skillDiagnosticText(diagnostic contracts.SkillDiagnostic) string {
	label := diagnostic.Severity
	if label == "error" {
		label = "错误"
	}
	return label + ": " + diagnostic.Message
}

func (v *View) skillDeleteDialog(c *ui.Context, p theme.Palette, snapshot app.SkillsSettingsSnapshot) {
	s := &v.state.settings.skills
	var target *contracts.SkillView
	for index := range snapshot.Skills {
		if snapshot.Skills[index].ID == s.deleteID {
			skill := snapshot.Skills[index]
			target = &skill
			break
		}
	}
	v.capabilityDialog(c, p, func() {
		if target == nil {
			v.settingsLabel(c, p, v.settingsText("技能已不存在。", "The skill no longer exists."), tokens.UIFontSM)
			if v.settingsButton(c, p, v.settingsText("关闭", "Close"), "", false) {
				s.deleteID = ""
			}
			return
		}
		v.settingsLabel(c, p, v.settingsText("删除技能", "Delete skill"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText("确定删除 ", "Delete ")+target.Name+"？", tokens.UIFontSM)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("确认删除", "Delete"), "", snapshot.Busy != "") {
				v.deps.Skills.Delete(target.ID)
				s.deleteID = ""
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				s.deleteID = ""
			}
		})
	})
}
