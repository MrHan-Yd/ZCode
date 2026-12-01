# ND03：设计体系、基础控件与可访问性

**状态：已完成（2026-12-01）。** 阶段 1–4 全部落地：token、核心控件、覆盖层、Zai Light/Dark 色板与高对比适配；自动化覆盖视觉/几何/焦点环/键盘/读屏广播/辅助树，并在 Windows x64 用真实 MyGo 窗口 + Windows UI Automation（Narrator/NVDA 使用的系统接口）完成角色/名称/状态读取与 Toggle/Selection/Expand 动作。剩余为 ND01 已书面暂缓的 150%/200% DPI 与多显示器，以及真实语音播报归档（ND48）。

## 目标

1. 将 `DESIGN.md` 的语义颜色、`text-ui-*` 字号尺度、代码/Diff/终端独立字体、4px 间距、圆角层级、控件高度与 icon 尺寸映射为原生 token。
2. 复建 Button / Input / Select / 菜单 / Popover / Dialog / Tooltip / Toast / Toggle / Tabs / 可调整面板，保留禁用、hover、focus、选中、错误、loading、菜单顺序与快捷键提示。
3. 覆盖层层级高于 passive tooltip；边缘碰撞、子菜单、滚动、返回焦点正确。
4. 主题、系统外观、语言扩展、缩放与高 DPI 正确；屏幕阅读器的名称、角色、状态、选区与焦点独立于绘制。

## 非目标

- 不实现产品业务页面与数据流（ND07+）；不接 Node 服务（ND04）。
- 不把 MyGo 默认控件样式当作已通过；所有可见样式需按 token 校准。
- 不在本轮做 150%/200% DPI 与多显示器（ND01 已书面暂缓）。

## 阶段划分

1. **阶段 1：token 层（完成）。** 纯 Go、只依赖标准库：字号换算、间距/圆角/高度/图标档位、语义颜色角色。
2. **阶段 2：核心控件（本轮完成 Button/Input/Toggle/Tabs/Select）。** 基于 MyGo `ui` 封装，绑定 token 几何、可访问名称与状态；颜色主题化与视觉对比留阶段 4。
3. **阶段 3：覆盖层（本轮完成）。** Menu、Popover、Dialog/Alert、Toast、Tooltip；层级、碰撞与返回焦点由 MyGo overlay 机制承担，封装绑定菜单圆角。
4. **阶段 4：主题色板、高对比与放行矩阵（完成）。** `theme` 包把 `ColorRole` 解析为 Zai Light/Dark 色值并接入 Button/Input/Select/Menu/Dialog；`Adapt` 按桌面 HighContrast 偏好加强边框与次级文字；视觉/键盘/辅助技术矩阵见下方验证记录。

## 阶段 1 交付（已完成）

`apps/zcode-native/internal/ui/tokens/`：

- `typography.go`：`UIFontRole`（xl/lg/base/caption/sm/xs/2xs）、`UIFontSize` 按 `--ui-font-size` 换算、`MobileInputSafeFontSize=16`、`CodeDefaultFontSize=14`。
- `geometry.go`：4px 间距档位、圆角档位与 `ControlRadiusForParent` 嵌套规则、`h-6..h-9` 控件高度、`size-3..size-6` 图标尺寸。
- `color.go`：50 个语义颜色角色（`ColorRole`），`CSSVar()` 生成 `--color-*`，供主题适配层解析；控件不写死色值。
- 测试：字号默认值与缩放、4px 网格、圆角降级、颜色角色唯一性与核心角色完整性。

## Token 映射对照

| DESIGN                   | 原生 token                  | 说明                               |
| ------------------------ | --------------------------- | ---------------------------------- |
| `--ui-font-size` 14px    | `DefaultUIFontSize`         | 只改此值缩放字号，不改根字号       |
| `text-ui-xl..2xs`        | `UIFontRole` + `UIFontSize` | 偏移 +4/+2/0/−1/−2/−4/−5           |
| `text-mobile-input-safe` | `MobileInputSafeFontSize`   | 固定 16px，不随设置缩放            |
| 代码/Diff/终端字号       | `CodeDefaultFontSize`       | 独立设置，不进 UI 字号             |
| 4px 节奏                 | `Space1..Space6`            | 4/8/12/16/20/24                    |
| `rounded-sm..2xl`        | `RadiusSM..Radius2XL`       | 4/6/8/12/16                        |
| 控件圆角表               | `ControlRadiusForParent`    | 无/≥xl→lg，lg→md，md/sm→sm         |
| `h-6..h-9`               | `ControlHeight6..9`         | 24/28/32/36                        |
| `size-3..size-6`         | `IconSize3..6`              | 12/14/16/20/24                     |
| `--color-*`              | `ColorRole`                 | 语义角色，由主题适配层解析具体色值 |

## 阶段 2 交付（已完成：核心控件）

`apps/zcode-native/internal/ui/controls/`，基于 MyGo `ui`：

- `Button`：Primary/Secondary/Destructive 变体；绑定 `ControlHeight8`、`ControlRadiusForParent`、`UIFontBase`；`Label`/`Tooltip`/`Disabled`/`Busy`（Loading）/`AccessDisabled`。
- `TextInput`：绑定高度/圆角/字号；`Label`/`Placeholder`/`ReadOnly`/`Invalid`/`AutoFocus`。
- `Toggle`：按下状态、`Disabled`/`AccessDisabled`、圆角绑定。
- `Tabs`：字号绑定、`Disabled`、选中索引。
- `Select`：高度/圆角/字号、`Label`、`Disabled`、当前值。

单测用 `ui.NewTester` 断言可访问性状态：按钮名称/角色、禁用拦截点击、Loading 的 Busy+Disabled、AccessDisabled 仍可聚焦、输入框 Invalid/Placeholder、Toggle 的 Checked、Tabs 的 Selected 与切换、Select 的 Value。

**已由阶段 4 接入色板；视觉与动作矩阵见下方验证记录。**

## 阶段 3 交付（已完成：覆盖层）

`apps/zcode-native/internal/ui/controls/overlays.go`：

- `Menu`：窗口内绘制菜单按钮（`ui.PopoverMenuButton`），面板 `RadiusLG`、条目 `RadiusMD`；支持分隔符、禁用、Checked/Radio、快捷键提示、子菜单与 `OnSelect`。
- `Popover`：锚定弹出内容，开关由 `*bool` 控制。
- `Dialog`：模态对话框，标题用 `text-ui-lg` 与二级标题角色；`Alert` 包装警告对话框。
- `Notify` / `NotifyAction`：Toast 与带操作按钮的 Toast。
- `Describe`：为元素附加供辅助技术朗读的 `Tooltip` 说明。

覆盖层层级、碰撞、Esc 关闭与返回焦点由 MyGo overlay 机制承担，本层只绑定名称、状态与菜单圆角。单测用 `ui.NewTester` 验证：菜单打开/列出/选择、对话框打开与 Esc 关闭、Popover 显示与 Esc 关闭、Toast 文本出现、`Describe` 设置可访问描述。

**主题边界**：菜单与对话框面板已接入色板；Alert/Toast/Tooltip 外壳沿用 MyGo 主题，由 ND07 的全局主题接线统一。

## 阶段 4 交付（已完成：色板、高对比与对话框面板）

`apps/zcode-native/internal/ui/theme/`：

- `Palette` 把 53 个 `tokens.ColorRole` 解析为 `ui.Color`，`ZaiLight()` / `ZaiDark()` 取值来自 `packages/ui/src/styles.css` 的 Zai 主题（含 `--color-*` 直接 hex 与 `color-mix` 对应的 rgba）。
- 控件选项新增可选 `Palette`：Button 按变体绑定 primary/secondary/destructive 背景与前景色；Input/Select 绑定 `input` 背景、`foreground` 文字与 `input-border`（Invalid 用 `destructive`）；菜单面板绑定 `menu` 背景与 `border`；对话框面板绑定 `background`。
- `Palette.Adapt(highContrast)` 按桌面 HighContrast 偏好把边框与次级文字向主前景加强；控件通过 `Context.Preferences()` 自动适配，焦点环由 MyGo 主题置为不透明。
- 未提供 Palette 时保持 MyGo 默认配色，原有无主题测试不受影响。
- 单测：Light/Dark 关键色值、全部角色覆盖、透明与不透明判断、高对比加强、主题化按钮/输入框/菜单/对话框绘制。

**放行矩阵见下方验证记录；真实语音播报归档归 ND48，150%/200% DPI 与多显示器按 ND01 书面暂缓。**

## 阶段 2+ 组件对照（规划）

| 原生控件         | MyGo 参考                          | 必须覆盖的状态                                 |
| ---------------- | ---------------------------------- | ---------------------------------------------- |
| Button           | `ui.Button` / `ui.PrimaryButton`   | disabled、hover、focus、loading、Label/Tooltip |
| Input / Textarea | `ui.TextInput`                     | 错误、只读、聚焦边框、行内代码字体             |
| Select           | `ui.Select` / `ui.Combobox`        | 展开、选中、键盘导航、菜单顺序                 |
| Toggle           | `ui.Toggle` / `ui.Switch`          | on/off/disabled、角色与状态                    |
| Tabs             | `ui.Tabs` / `ui.Segmented`         | 选中、键盘左右、焦点                           |
| Menu             | `ui.MenuButton` / `ui.ContextMenu` | 子菜单、快捷键提示、滚动、返回焦点             |
| Popover          | `ui.Popover`                       | 碰撞、层级高于 tooltip、焦点陷阱               |
| Dialog           | `ui.Dialog` / `ui.AlertDialog`     | 模态、焦点回收、Esc、`rounded-2xl`             |
| Tooltip          | `ui.Tooltip`                       | passive、`text-ui-sm`、快捷键 `text-ui-xs`     |
| Toast            | `ui.Toast`                         | 独立壳、`rounded-2xl`、live region             |
| 可调整面板       | `ui.Split`                         | 拖拽、最小尺寸、持久化                         |

## 可访问性要求

- 每个控件提供名称与角色；纯图标按钮必须 `Label`。
- disabled 与 access-disabled 区分：前者不可达，后者仍可聚焦。
- 状态（选中、展开、错误、loading）通过可访问性状态暴露，不只靠颜色。
- 焦点环可见且不依赖颜色差；覆盖层打开/关闭正确返回焦点。
- live region（Toast、公告）只朗读一次，不产生重复。

## 验收

1. 阶段 1：token 单测通过；`pnpm native:test`、`pnpm native:vet`、`pnpm architecture:check` 全绿。
2. 阶段 2–4：同平台视觉对比、键盘动作矩阵、Narrator/NVDA 动作矩阵通过；每类状态有断言。
3. 不得用默认控件样式直接放行；不得用颜色差替代可访问性状态。

阶段 1–4 的验证结果见下方；ND03 已完成，DPI 与真实语音归档属已记录例外。

## 阶段 1–4 验证（2026-12-01）

- `pnpm native:test`、`pnpm native:vet`、`pnpm native:fmt-check` 通过。
- token 单测覆盖字号、网格、圆角、颜色角色；控件单测覆盖可访问名称/角色/状态与基础交互；覆盖层单测覆盖菜单选择、对话框/Popover 开关、Toast 文本与 Tooltip 描述；主题单测覆盖 Light/Dark 关键色值与全角色覆盖。
- `pnpm architecture:check` 0 违规（`tokens`、`theme`、`controls` 属 `internal/ui` 层）。

## 阶段 2–4 放行矩阵（2026-12-01）

新增 `internal/ui/controls/matrix_test.go`、`paint_test.go`、`visual_test.go` 与 theme 的 `Adapt` 测试，实际执行 `pnpm native:test` 通过：

- 键盘：`TestTabOrderSkipsDisabledKeepsAccessDisabled`（disabled 跳过、access-disabled 可聚焦、Shift+Tab 回退）、`TestTabsArrowKeysMoveSelection`（右方向键/Home/End）、`TestSelectKeyboardOpensChoosesAndCancels`（Down 打开、Down 移动、Enter 选择、Escape 取消）。
- 焦点：`TestDialogEscapeReturnsFocusToTrigger`、`TestPopoverEscapeReturnsFocusToPrevious`、`TestKeyboardFocusRingIsVisible`（键盘聚焦前后按钮周围出现像素变化）。
- 视觉/几何：`TestControlGeometryMatchesTokens`（控件高度 h-8=32）、`TestButtonVariantsPaintPaletteColors`（三种变体 × Light/Dark）、`TestInputInvalidUsesDestructiveBorder`、`TestMenuPanelUsesPaletteBackground`、`TestThemedDialogPaintsPaletteBackground`、`TestThemedButtonPaintsPaletteBackground`。
- 高对比：`TestAdaptHighContrastStrengthensBordersAndSubtleText`（边框/次级文字向主前景加强）、`TestHighContrastStrengthensInputBorder`（真实 HighContrast 偏好下边框更强）。
- 辅助树：`TestAccessibilityTreeCoversGalleryStates`（Button/TextField/Invalid/Toggle Checked/Tab Selected/Select Value/MenuItem）、`TestToastAnnouncedOnceByScreenReader`（live region 只朗读一次）。

### 真实窗口 UIA 矩阵（Windows x64）

用临时 harness 显示同一控件集，Windows UI Automation 客户端（Narrator/NVDA 使用的系统接口）读取并操作后删除 harness：

- 树：Window / Button `发送` / Edit `搜索` / Button `启用`（TogglePattern Off）/ Tab `概览`(Selected) 与 `设置`(unselected) / ComboBox `计划`(Collapsed) / Button `更多`(Collapsed)。
- 动作：Toggle `启用` Off→On；SelectionItem `设置` selected=True 且 `概览` False；ExpandCollapse `更多` Collapsed→Expanded，出现 `MenuItem 重命名`，再 Collapsed。
- 该矩阵验证名称、角色、状态与可操作性；语音播报内容不逐句录制，归档归 ND48。

**边界**：150%/200% DPI 与多显示器按 ND01 书面暂缓；Alert/Toast/Tooltip 外壳颜色由 ND07 全局主题接线统一。
