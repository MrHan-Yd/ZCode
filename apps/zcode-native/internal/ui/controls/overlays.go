package controls

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// MenuItem 描述窗口内绘制菜单的一项。
type MenuItem struct {
	Label        string
	Separator    bool
	Disabled     bool
	Checked      bool
	Radio        bool
	ShortcutMods ui.Modifiers
	ShortcutKey  ui.Key
	Submenu      []MenuItem
	OnSelect     func()
}

// MenuOptions 描述菜单按钮的标签与条目。
type MenuOptions struct {
	Label string
	Items []MenuItem
	// Palette 非空时按语义色板绑定菜单面板背景与边框。
	Palette *theme.Palette
}

// Menu 构建窗口内绘制的菜单按钮，面板与条目绑定菜单圆角。
func Menu(c *ui.Context, opts MenuOptions) ui.Element {
	return ui.PopoverMenuButton(c, opts.Label, func(m *ui.Menu) {
		addMenuItems(m, opts.Items)
	}, menuButtonOptions(paletteFor(c, opts.Palette)))
}

func menuButtonOptions(palette *theme.Palette) ui.PopoverMenuButtonOptions {
	return ui.PopoverMenuButtonOptions{
		Panel: func(panel ui.Element) {
			panel.Radius(float32(tokens.RadiusLG))
			applySurface(panel, palette, tokens.ColorMenu, "", tokens.ColorBorder)
		},
		Item: func(item ui.Element) { item.Radius(float32(tokens.RadiusMD)) },
	}
}

func addMenuItems(m *ui.Menu, items []MenuItem) {
	for _, item := range items {
		if item.Separator {
			m.Separator()
			continue
		}
		if len(item.Submenu) > 0 {
			m.Submenu(item.Label, func(sub *ui.Menu) { addMenuItems(sub, item.Submenu) })
			continue
		}
		entry := m.Item(item.Label).Disabled(item.Disabled)
		if item.Checked {
			entry.Checked(true)
		}
		if item.Radio {
			entry.Radio(item.Checked)
		}
		if item.ShortcutKey != 0 {
			entry.Shortcut(item.ShortcutMods, item.ShortcutKey)
		}
		if item.OnSelect != nil && entry.Chosen() {
			item.OnSelect()
		}
	}
}

// Popover 在锚点下方显示由 build 构建的内容，open 控制开关。
func Popover(c *ui.Context, anchor ui.Element, open *bool, build func()) ui.Element {
	return ui.Popover(c, anchor, open, build)
}

// DialogOptions 描述模态对话框的开关、标题与色板。
type DialogOptions struct {
	Open  *bool
	Title string
	// Palette 非空时给对话框面板绑定背景色；空时沿用 MyGo 主题。
	Palette *theme.Palette
}

// Dialog 构建模态对话框；标题使用二级标题语义字号。
func Dialog(c *ui.Context, opts DialogOptions, build func()) ui.Element {
	title := func() {
		if opts.Title != "" {
			ui.Text(c, opts.Title).
				Role(ui.RoleHeading).
				Level(2).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontLG, tokens.DefaultUIFontSize)))
		}
	}
	palette := paletteFor(c, opts.Palette)
	if palette == nil {
		return ui.Modal(c, opts.Open, func() {
			title()
			build()
		})
	}
	width, height := c.Size()
	margin := float32(tokens.Space5 * 2)
	background := palette.MustColor(tokens.ColorBackground)
	return ui.DialogBase(c, opts.Open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.4))
		panel.
			Padding(float32(tokens.Space5)).
			Gap(float32(tokens.Space3)).
			Radius(float32(tokens.Radius2XL)).
			Background(background).
			MaxWidth(width-margin).
			MaxHeight(height-margin).
			Shadow(0, 10, 30, 0, ui.RGBA(0, 0, 0, 0.3))
		title()
		build()
	})
}

// Alert 构建议题与按钮的警告对话框，返回被点击按钮的索引。
func Alert(c *ui.Context, open *bool, title, message string, buttons ...string) int {
	return ui.AlertDialog(c, open, title, message, buttons...)
}

// Notify 在窗口底部显示一条短暂消息。
func Notify(c *ui.Context, message string) {
	c.Toast(message)
}

// NotifyAction 显示带操作按钮的消息，按钮关闭通知并执行 action。
func NotifyAction(c *ui.Context, message, actionLabel string, action func()) {
	c.ToastAction(message, actionLabel, action)
}

// Describe 为元素附加供辅助技术朗读的说明（悬停提示）。
func Describe(el ui.Element, text string) ui.Element {
	return el.Tooltip(text)
}
