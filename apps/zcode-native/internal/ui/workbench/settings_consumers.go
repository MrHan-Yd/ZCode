package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) codeSettings() contracts.CodePreviewSettings {
	if v.deps.Settings == nil {
		settings := contracts.DefaultClientPreferences().CodePreviewSettings
		settings.FontSizePx = int(tokens.CodeDefaultFontSize)
		return settings
	}
	return v.settingsSnapshot().Preferences.CodePreviewSettings
}
func (v *View) codePalette(uiPalette theme.Palette) theme.Palette {
	settings := v.codeSettings()
	name := settings.LightTheme
	if uiPalette.Mode() == theme.ModeDark {
		name = settings.DarkTheme
	}
	// native themes use existing semantic palettes, not CSS/web highlighter state.
	if strings.Contains(strings.ToLower(name), "dark") {
		return theme.ZaiDark()
	}
	return theme.ZaiLight()
}
func (v *View) settingsCodePreview(c *ui.Context, p theme.Palette) {
	v.settingsLabel(c, p, v.settingsText("只读代码预览", "Read-only code preview"), tokens.UIFontBase)
	v.settingsLabel(c, p, v.settingsText("代码主题使用原生语义色板近似，不保证 GitHub 高亮主题逐色保真。", "Code themes use native semantic palette approximations, not exact GitHub syntax-theme colors."), tokens.UIFontSM)
	v.renderSettingsCode(c, p, "go", []string{"package main", "func main() {", "    println(\"ZCode Native\")", "}"})
}
func (v *View) renderSettingsCode(c *ui.Context, p theme.Palette, language string, lines []string) {
	settings := v.codeSettings()
	p = v.codePalette(p)
	ui.Column(c).FillWidth().Padding(float32(tokens.Space2)).Background(p.MustColor(tokens.ColorSurface)).Children(func() {
		for index, line := range lines {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				if settings.ShowLineNumbers {
					ui.Text(c, fmt.Sprint(index+1)).FontSize(float32(settings.FontSizePx)).TextColor(p.MustColor(tokens.ColorForegroundSubtle))
				}
				text := ui.RichText(c, highlightCode(language, line, p)...).FontSize(float32(settings.FontSizePx)).TextColor(p.MustColor(tokens.ColorForeground))
				if !settings.WrapLongLines {
					text.NoWrap()
				}
			})
		}
	})
}
func (v *View) previewWrap(tabID string) bool {
	if wrap, ok := v.state.preview.wrap[tabID]; ok {
		return wrap
	}
	return v.codeSettings().WrapLongLines
}
func (v *View) messageSettings() contracts.AppSettings {
	if v.deps.Settings == nil {
		return contracts.DefaultAppSettings()
	}
	return v.settingsSnapshot().Settings
}
func (v *View) showSettingsWorkRow(row contracts.ConversationRow) bool {
	settings := v.messageSettings()
	if row.Kind == contracts.RowReasoning {
		return settings.MessageStreamShowReasoning
	}
	if row.Kind == contracts.RowToolCall && (strings.EqualFold(row.ToolName, "TodoWrite") || strings.EqualFold(row.ToolName, "TodoRead")) {
		return settings.MessageStreamShowTodos
	}
	return true
}
func (v *View) settingsToolGroup(row contracts.ConversationRow) string {
	if row.Kind != contracts.RowToolCall {
		return ""
	}
	settings := v.messageSettings()
	name := strings.ToLower(row.ToolName)
	switch name {
	case "read", "glob", "grep", "ls", "webfetch", "websearch":
		if settings.ToolGroupingExploreEnabled {
			return "explore"
		}
	case "bash", "taskoutput", "taskstop":
		if settings.ToolGroupingTerminalEnabled {
			return "terminal"
		}
	case "edit", "write", "multiedit", "applypatch":
		if settings.ToolGroupingChangesEnabled {
			return "changes"
		}
	}
	return ""
}
