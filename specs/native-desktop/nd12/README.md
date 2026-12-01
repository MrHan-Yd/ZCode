# ND12 富文本输入、输入法和快捷键全集

**状态：已完成（2026-12-01，编辑器基座/快捷键合同/composer 键位竖切；mention、发送链路与菜单加速键见延期）。**

本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND12。目标是把 ND11 的最小草稿
输入升级为可替换 Lexical 的原生编辑器基座，并建立全局 / 窗口 / pane / composer / 菜单作用域的
快捷键合同与 composer 键位解析，使 IME、改绑与多 pane 场景不会误发送、误触全局键或重复动作。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| composer 键位由生效表决定：`composerInsertNewline` 先于 `composerSend` 匹配，且不限定 Enter 族；未命中走主链 | `packages/ui/src/shortcuts/composerShortcuts.ts` |
| `composerSend` 生效绑定不再包含裸 `Enter` 时，裸 Enter 回落为换行 | 同上 `shouldBareEnterFallThroughToNewline` |
| 噪声过滤：长按 `repeat`、`isComposing`、`Process`、`Dead`、`keyCode 229` 一律不匹配、不录制 | `packages/ui/src/shortcuts/bindings.ts` `isShortcutEventNoise` |
| 修饰键精确匹配：CmdOrCtrl 按平台归一，Ctrl 在 macOS 是显式 Ctrl、在 Windows/Linux 与 CmdOrCtrl 同义，AltGr 等同 Ctrl+Alt；裸键绑定要求主修饰键抬起 | 同上 `modifiersMatch` |
| 生效表 = 命令默认绑定 + 用户覆盖整组替换；显式空数组表示未设置；覆盖全部非法时回退默认，部分非法只丢非法项 | 同上 `resolveEffectiveShortcutBindings` |
| 命令表包含 window/menu 通道与 global/composer 作用域；composer 两条默认 `Enter` / `Shift+Enter` | `packages/shared/src/shortcutCommands.ts` |
| 输入框 Enter 族门禁：组合中不拦截；`submitDisabled` 时退回换行；纯空白不发送；业务拒绝（返回 false）时保留草稿 | `packages/ui/src/LexicalChatInput.tsx` `KeyboardPlugin` |
| 非 Enter 改绑由输入根节点的 keydown 捕获分发；`repeat`、组合中、`Enter` 除外 | 同上 `handleNonEnterScopedKeydown` |
| 编辑器需要光标、选区、自动高度、长文本滚动、撤销/重做、粘贴和禁用态 | 同上文件头与 `TextArea` 语义 |
| MyGo `TextAreaBuffer` 提供光标/选区、IME preedit/commit、撤销重做、`Lines(min,max)` 自动高度、`OnPaste`、`OnTextKey`、`HandleInput`、`ReadOnly` | `github.com/egoist/mygo@v0.10.0/ui/textarea.go`、`editor_history.go`、`textinput.go` |

## 2. 范围

### 本轮交付

- 快捷键纯合同（contracts）：
  - 绑定串解析 / 序列化 / 合法性：修饰键顺序不敏感、重复或未知修饰键非法、键名严格规范化，
    `Plus/Equal → =`、`Minus → -`，单字符小写、命名键白名单（F1–F12、方向键、Home/End、
    PageUp/PageDown、Delete/Insert、Enter）。
  - 事件匹配：CmdOrCtrl / Ctrl / Alt / Shift / AltGr 精确匹配；裸键拒绝主修饰键；平台差异由
    调用方传入 `apple` 判定。
  - 噪声：`Repeat`、`Composing`、`IMEEvent`（Process/Dead/229）不匹配。
  - 命令表与生效表：完整 24 条命令、window/menu 通道、global/composer 作用域、默认绑定；
    覆盖整组替换、显式空数组、全部非法回退默认、部分非法丢弃。
  - composer 动作：换行优先于发送；支持任意键位改绑；裸 Enter 回落判定。
- `app.ShortcutController`：生效表的唯一所有者，启动注入默认值，设置页（ND31）后续通过
  `SetOverrides` 写入；composer 解析与窗口命令匹配都只读该控制器。
- composer 键位路由（ui/workbench）：
  - 组合中的键不发送；`HandleInput` 吞掉发送键的长按重复，按键释放不产生动作。
  - 生效表命中换行 → 放行编辑器换行；命中发送 → 空白不发送、业务拒绝保留草稿、成功清空。
  - 发送链路未接线（`SubmitDraft == nil`）按 `submitDisabled` 规则回落：裸 Enter 换行，不再吞键。
  - 非 Enter 发送绑定（如 F9）在输入框内生效，且不注册为全局快捷键。
- 编辑器基座：
  - 草稿输入改为 `TextAreaBuffer` 自动高度（3–12 行，超出滚动），保留光标、选区、撤销/重做、
    中文/emoji/代理对输入与粘贴。
  - 粘贴超过草稿正文上限时拒绝并提示，不把超限内容写入内存。
  - 草稿 scope 切换沿用 ND11 恢复逻辑；只读状态通过 `controls.TextArea` 的 `ReadOnly` 暴露给
    后续会话/忙碌态使用。
- 窗口作用域：命令中心的 `CmdOrCtrl+K` 与 `CmdOrCtrl+Shift+P` 改由生效表匹配，不再硬编码单键。

### 延期登记

- mention、斜杠命令与结构化引用（`/`、`@`、`$`、`#`、`;`、全角别名、引用节点往返）：ND13。
  本轮正文只有纯文本，不伪造引用标签。
- 真实发送、创建 session、失败回包、草稿提升：ND15。本轮提供 `SubmitDraft` 端口与测试，
  runtime 未接线时按禁用发送处理。
- 菜单 accelerator、快捷键录制/冲突检测与设置页覆盖：ND31/ND49。本轮只实现生效表与覆盖入口。
- 非 Enter 换行绑定（如 `Ctrl+J`）和未绑定时的 `Ctrl/Meta+Enter` 隐式换行：MyGo `TextKey` 未暴露
  “在光标处插入换行”的入口，`Shift+Enter` 与裸 Enter 回落已由编辑器原生路径覆盖；其余换行绑定的
  caret 插入待编辑器端口补齐后再接线。
- pane 作用域命令：当前没有 pane 级命令条目；pane 隔离由 MyGo 焦点链保证（只有聚焦编辑器收到
  `OnTextKey`），新增 pane 命令随对应功能任务登记。
- 富文本样式/格式菜单：当前 composer 不消费格式命令，随 mention/ND13 与消息渲染 ND17 处理。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  Table["contracts.ShortcutCommands<br/>默认绑定 + 通道/作用域"]
  Overrides["设置覆盖（ND31）"]
  SC["app.ShortcutController<br/>生效表唯一所有者"]
  Win["ui/workbench 窗口作用域<br/>c.Shortcut"]
  Composer["ui/workbench composer<br/>HandleInput + OnTextKey"]
  Menu["菜单 accelerator（ND49）"]

  Table --> SC
  Overrides -.->|SetOverrides| SC
  SC --> Win
  SC --> Composer
  Table -.->|menu 通道| Menu
```

```mermaid
sequenceDiagram
  participant OS as 键盘/IME
  participant E as MyGo 编辑器
  participant V as workbench.View
  participant C as ShortcutController
  participant D as DraftController
  participant S as SubmitDraft（ND15）
  OS->>E: KeyDown(Enter/F9/…) 或 Composition
  Note over E: 组合未提交：平台过滤普通键；编辑器持有 preedit
  E->>V: HandleInput(KeyDown)
  V->>C: ComposerAction(事件)
  C-->>V: newline / send / 未命中
  alt 命中 send 且为长按 repeat
    V-->>E: 吞掉，不重复发送
  else 命中 send
    V->>D: Snapshot(捕获的 scope)
    V->>S: SubmitDraft(草稿)
    S-->>V: error / nil
    alt error
      V-->>E: 吞键并保留草稿
    else nil
      V->>E: SetText("")（下一次帧同步回 DraftController）
    end
  else 命中 newline 或未命中
    V-->>E: 不拦截，编辑器插入换行
  end
```

规则：

- `ShortcutController` 是生效表的唯一所有者；视图不缓存第二份绑定表，也不在按键回调里重新解析默认表。
- composer 命中只在聚焦编辑器内发生；窗口命令通过 `c.Shortcut` 注册，modal/overlay 打开时由框架
  拦截，不产生重复动作。
- 键位解析使用“按键时捕获的 scope”，发送回包与后续编辑器事件不得改读当前 UI scope。
- 组合态以最近一帧的 `Composing()` 快照为准：组合期间 `Ctrl` 组合键即使到达 composer 也不发送。
- 业务拒绝发送（error）只吞键、不清空草稿；成功才清空，清空通过编辑器 `SetText` 走同一条
  草稿同步路径。

## 4. 分层与文件

| 层 | 文件 | 职责 |
| --- | --- | --- |
| contracts | `shortcut_binding.go` | 绑定解析/序列化、事件匹配、IME/长按噪声 |
| contracts | `shortcut_commands.go` | 命令表、通道/作用域、生效表、composer 动作与裸 Enter 回落 |
| app | `shortcut.go` | 生效表所有者、覆盖入口、composer/窗口命令查询 |
| ui | `workbench/shortcut.go` | MyGo 键位 ↔ 合同键名/事件转换、窗口命令匹配 |
| ui | `workbench/draft.go` | composer 键位路由、自动高度、粘贴上限、组合态快照 |
| ui | `controls/input.go` | `TextArea` 的最小/最大行数与粘贴钩子 |
| ui | `workbench/view.go` | 注入 `Shortcuts`/`SubmitDraft`，窗口命令改走生效表 |
| cmd | `workbench.go` | 装配 `ShortcutController`（默认表，覆盖暂无来源） |

## 5. 验收

| 场景 | 期望 |
| --- | --- |
| 默认键位 | Enter 发送、Shift+Enter 换行；空白正文不发送也不换行 |
| 改绑发送 | `composerSend` 改为 F9 后 F9 发送；裸 Enter 回落换行 |
| 换行优先 | 同一条绑定同时被配成发送与换行时按换行处理 |
| 非 Enter 绑定 | F9/`Ctrl+Enter` 发送只在 composer 内生效，不触发全局快捷键 |
| 发送拒绝 | `SubmitDraft` 返回错误时草稿保留，后续 Enter 可重试 |
| 发送未接线 | `SubmitDraft == nil` 时 Enter 不吞键，按换行处理 |
| 长按 | 发送键 auto-repeat 不重复提交；按键释放不产生动作 |
| IME | preedit 中按 Enter / Ctrl+Enter 不发送；提交后 Enter 只发送一次，正文完整 |
| 中文/emoji | 中文、emoji 与代理对可编辑、撤销/重做与发送后内容不丢失 |
| 粘贴 | 超限粘贴被拒绝并提示；正常粘贴换行规范化为 `\n` |
| 编辑器基座 | 3–12 行自动高度、超出滚动、选区与 Cmd/Ctrl+Z 撤销可用 |
| 覆盖表 | 显式空数组保持未设置；覆盖全非法回退默认；部分非法只丢非法项 |
| 平台匹配 | macOS 的 Cmd/显式 Ctrl 与 Windows/Linux 的 Ctrl 语义分别正确 |
| 多 pane | 只有聚焦 pane 的输入框消费 composer 键；切换 pane 后按各自草稿处理 |
| 覆盖层 | 命令中心打开时 Enter/发送键不落到草稿；关闭后恢复 |

## 6. 验证命令

```bash
pnpm native:test
pnpm native:vet
pnpm native:fmt-check
pnpm architecture:check --changed
pnpm typecheck
pnpm lint
```

## 7. 验证结果（2026-12-01）

- `pnpm native:test`：contracts/app/ui/controls/ui/workbench/platform/transport 全部通过；新增
  `shortcut_binding_test.go`、`shortcut_commands_test.go`、`app/shortcut_test.go`、
  `controls/textarea_test.go`、`workbench/draft_keys_test.go` 与 `workbench/draft_editor_test.go`，
  覆盖绑定解析/平台匹配/IME 与长按噪声、生效表覆盖、换行优先、裸 Enter 回落、非 Enter 改绑、
  发送拒绝保留草稿、未接线回落、组合态 Ctrl+Enter、长按去重、覆盖层拦截、多 pane 焦点隔离、
  窗口命令改绑、选区+emoji+撤销重做、粘贴规范化/超限拒绝、3–12 行自动高度与滚动上限、只读态。
- `pnpm native:vet`、`pnpm native:fmt-check`：通过（gofmt: OK）。
- `pnpm architecture:check --changed`：0 violations；contracts 拆为
  `shortcut_binding.go`（207 行）与 `shortcut_commands.go`（194 行），均在 300 行内；
  `app/shortcut.go`、`ui/workbench/shortcut.go`、`ui/workbench/draft.go` 在 400 行内。
- `pnpm typecheck`：通过；`pnpm lint`：0 errors，69 warnings（与既有基线一致）。
- 已交付：composer 按生效表发送/换行、发送键长按去重与组合态守卫、草稿自动高度/滚动/选区/
  撤销重做/粘贴上限；命令中心的 `CmdOrCtrl+K` 与 `CmdOrCtrl+Shift+P` 走生效表。
- 未交付：mention/结构化引用（ND13）；真实发送、创建会话与草稿提升（ND15）；菜单 accelerator、
  录制、冲突检测与设置页覆盖（ND31/ND49）；非 Enter 换行绑定与 `Ctrl/Meta+Enter` 隐式换行
  需要 MyGo `TextKey` 暴露光标处插入能力后再接线。
