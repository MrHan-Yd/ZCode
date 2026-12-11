package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// pluginHookRow 是 ND34 插件概览中的只读 Hook 行。
type pluginHookRow struct {
	PluginID      string
	PluginName    string
	PluginEnabled bool
	Scope         string
	Detail        contracts.PluginHookDetail
}

// pluginHookRows 读取插件概览中的 Hook 明细；插件事实仍归 PluginStoreController。
func (v *View) pluginHookRows(scope, query string) []pluginHookRow {
	if v.deps.Plugins == nil {
		return nil
	}
	target, ok := v.capabilityTarget(false)
	if !ok {
		return nil
	}
	v.deps.Plugins.EnsureLoaded(contracts.PluginStoreTarget{
		WorkspacePath:     target.WorkspacePath,
		WorkspaceIdentity: target.WorkspaceIdentity,
	})
	snapshot := v.deps.Plugins.Snapshot()
	expected := "user"
	if scope == "project" {
		expected = "workspace"
	}
	rows := make([]pluginHookRow, 0)
	for _, info := range snapshot.Overview.RuntimeInfos {
		if len(info.HookDetails) == 0 {
			continue
		}
		pluginScope := string(info.EnabledSource)
		if pluginScope == "" {
			pluginScope = string(info.RootSource)
		}
		if pluginScope != "" && pluginScope != expected {
			continue
		}
		for _, detail := range info.HookDetails {
			row := pluginHookRow{
				PluginID: info.ID, PluginName: info.Name, PluginEnabled: info.Enabled,
				Scope: pluginScope, Detail: detail,
			}
			if !pluginHookMatchesQuery(row, query) {
				continue
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func pluginHookMatchesQuery(row pluginHookRow, query string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	fields := []string{
		row.PluginName, row.Detail.Event, row.Detail.Type, row.Detail.Matcher,
		row.Detail.Command, strings.Join(row.Detail.Args, " "), row.Detail.SourcePath,
	}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

func (v *View) pluginHookRow(c *ui.Context, p theme.Palette, row pluginHookRow) {
	v.capabilityCard(c, p, func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Column(c).Fill().Gap(float32(tokens.Space1)).Children(func() {
				line := row.PluginName + " · " + row.Detail.Event + " · " + row.Detail.Type
				if !row.PluginEnabled {
					line += " · " + v.settingsText("插件已停用", "plugin disabled")
				}
				v.settingsLabel(c, p, line, tokens.UIFontBase)
				v.settingsLabel(c, p, strings.TrimSpace(row.Detail.Command+" "+strings.Join(row.Detail.Args, " ")), tokens.UIFontSM)
				if row.Detail.SourcePath != "" {
					v.settingsLabel(c, p, row.Detail.SourcePath, tokens.UIFontXS)
				}
				if !row.Detail.Runnable {
					v.settingsLabel(c, p, v.settingsText("当前不可执行", "not runnable"), tokens.UIFontXS)
				}
			})
			v.settingsLabel(c, p, v.settingsText("只读", "Read-only"), tokens.UIFontXS)
		})
	})
}
