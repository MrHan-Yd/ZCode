# ND00 Settings ledger

## Scope and evidence status

本文件是 ND31、ND32、ND33 的设置合同，同时保存全部设置注册键、SectionId 兼容键、隐藏集合和 SettingsPage 路由的事实。核对对象为 `native/mygo` 当前检出的产品源码；`packages/**`、CLI、根工具链、协议和现有启动脚本本轮均未修改。

本域交付是源码合同，未启动应用、浏览器、真实网络或原生 UI。正式设置场景仍为 `planned/source-reviewed`，不是 `passed`。本轮已集中运行相关纯函数/静态设置断言、根 typecheck/lint 与 ND00 校验；实际文件、计数和退出结果见 [validation.md](validation.md)。局部断言通过不表示整个设置 UI、所有字段写入或 MyGo/native 行为通过。

本文件的分工边界：

- 本文件负责全部 Settings 注册、导航、跨链接，以及 `general`、`appearance`、`shortcuts`、`modelProvider`、`modelSmartConfig` 的内部细节。
- 插件、MCP、Skill、Subagents、commands、prompt library、hooks、memory、usage、request logs、archive 的业务内部交接给 [capabilities.md](capabilities.md)；其内部 owner、字段和场景不由本文件重复定义。
- browser、computerUse、automations、migration、GitHub 账户中的产品/平台条件细节交接给 [auxiliary.md](auxiliary.md) 和 [navigation.md](navigation.md)。本文件只保留其注册、可见性和路由事实。
- 本文件不恢复任何当前隐藏或已移除的写入口；兼容读取与历史字段按源码现状记录。

## SET-REG registry summary

来源：[settingsPageConfig.ts](../../../packages/ui/src/settings/settingsPageConfig.ts)、[settingsNavigation.ts](../../../packages/ui/src/lib/settingsNavigation.ts)、[SettingsPage.tsx](../../../packages/ui/src/SettingsPage.tsx)。

**精确集合数量**

- `BASE_SETTINGS_SECTIONS`：**20** 项。
- `SettingsSectionId`：**22** 个字面量。
- `HIDDEN_SETTINGS_SECTIONS`：**4** 项（`automations`、`plugins`、`workspaceFileSearch`、`computerUse`）。
- `SETTINGS_SECTIONS` 与 `createSettingsPageConfig()` 的有效可见分区：**17** 项（Web、Windows、macOS、Linux 均为 17；平台布尔不能把隐藏项重新加回）。
- `BASE_SETTINGS_SECTION_GROUPS`：**3** 组。

**20 项注册顺序**（`BASE_SETTINGS_SECTIONS`，不是最终可见顺序）：

`general`, `appearance`, `modelProvider`, `modelSmartConfig`, `memory`, `subagents`, `plugin`, `mcp`, `skill`, `commands`, `promptLibrary`, `automations`, `hooks`, `browser`, `computerUse`, `shortcuts`, `workspaceFileSearch`, `usage`, `requestLogs`, `archive`.

**3 组及有效可见成员**

- `basics`：`general`, `appearance`, `modelProvider`, `modelSmartConfig`, `browser`, `shortcuts`（6）。
- `agentCapabilities`：`memory`, `subagents`, `plugin`, `mcp`, `skill`, `commands`, `promptLibrary`, `hooks`（8）。
- `dataAndStats`：`usage`, `requestLogs`, `archive`（3）。

合计 **17 visible**。`createSettingsPageConfig` 按 `groupId` 重新聚合并删除空组，所以侧栏顺序是上述组内顺序，不是 `BASE_SETTINGS_SECTIONS` 的原始交错顺序。

**可见数核算（纠正 16 的误算）**：`BASE_SETTINGS_SECTIONS` 有 20 项，其中落在 hidden 集合且需要从 BASE 过滤掉的只有 `automations`、`workspaceFileSearch`、`computerUse` **3 项**；hidden 集合的第 4 项 `plugins` 本来就不在 BASE（它是 `SettingsSectionId` 兼容别名，resolve 到 `plugin`），不能在 20 上再减一次。因此 `SETTINGS_SECTIONS` 与 `createSettingsPageConfig(...).settingsSections` 的实际长度都是 **20 − 3 = 17**。逐项为：`general`, `appearance`, `modelProvider`, `modelSmartConfig`, `browser`, `shortcuts`, `memory`, `subagents`, `plugin`, `mcp`, `skill`, `commands`, `promptLibrary`, `hooks`, `usage`, `requestLogs`, `archive`。仓库当前没有名为 `getSettingsSections` 的导出；该结论来自 `SETTINGS_SECTIONS`、`createSettingsPageConfig` 和 `isSettingsSectionEnabled` 的实际函数体。

**22 个 `SettingsSectionId`**

`general`, `appearance`, `migration`, `browser`, `modelProvider`, `modelSmartConfig`, `memory`, `plugin`, `mcp`, `skill`, `plugins`, `usage`, `requestLogs`, `subagents`, `commands`, `promptLibrary`, `hooks`, `workspaceFileSearch`, `computerUse`, `automations`, `archive`, `shortcuts`.

其中 `migration` 和 `plugins` **不在** `BASE_SETTINGS_SECTIONS`；`migration` 也不是 hidden 成员。`plugins` 是 hidden 成员，`resolveSettingsSection("plugins")` 先把它解析成 `plugin` 再判断可见性。

**平台行为**

`createSettingsPageConfig({isDesktop,isMacDesktop,isWindowsDesktop})` 先计算 `showComputerUse`，再执行 `isSettingsSectionEnabled`。当前 hidden 集合仍拒绝 `computerUse`，因此 `showComputerUse` 为 true 也不会展示它。不能按旧注释推断桌面端有 Computer Use 设置入口。

**隐藏与兼容**

- hidden 4 项：`automations`、`plugins`、`workspaceFileSearch`、`computerUse`。
- `automations`：注册和条件 JSX 仍在，但 Settings 导航不展示；workspace 主视图另有完整入口（ND40）。
- `workspaceFileSearch`：设置页入口隐藏；`.zcodeignore` 规则仍生效（ND21）。
- `computerUse`：入口隐藏；`zcode-cua` 当前是 unavailable/fail-closed 占位，不把旧桥代码当已启用能力。
- `plugins`：旧插件市场 ID，resolve 到 `plugin`，没有独立 section handler。
- `migration`：没有 BASE 注册，也没有 hidden 标记。SettingsPage 的 `activeSectionMeta` 来自可见 `settingsSections`，因此 `activeSection = "migration"` 会走到 `if (!activeSectionMeta) return null`；其 `MigrationSection` JSX 虽然存在，但当前设置导航不可达。引导/导入 path 在 [auxiliary.md](auxiliary.md) 的 ND42 中处理，不能据此恢复一个假侧栏项。

**上次分区与一次性意图别名**

`readLastSettingsSectionPreference`、`consumeInitialSettingsSection`、`consumePendingSettingsSection` 是条件分支，不存在独立 alias map：

- 上次值 `plugins` → `plugin`，并写入 pending plugin tab `plugins`。
- 上次值 `skills` → `skill`。
- 上次值 `codePreview` → `appearance`。
- pending session 值只有 `skills` → `skill`；pending **不**识别 `codePreview`。
- 其它合法但 hidden 的值通过 `resolveSettingsSection(raw, fallback)` 回落。
- 未知非空上次值会被删除；未知 pending 值被消费后回落。
- `plugins` 是 22 个 `SettingsSectionId` 的兼容成员并在 hidden 集合内，解析到 `plugin`；`skills` 和 `codePreview` 只是存储意图兼容值，不是类型成员。

## Machine-readable registry index

以下每个注册键独立成 ASCII 条目；隐藏键在同一 entry 额外列出 `hiddenSettingsSections` 行。所有条目路由场景均为本文件的 [SC-SET-01](#sc-set-01-registry-routing-and-aliases)，内部细节场景在正文与条目中链接。除 20 个 section 注册、22 个 SectionId 和 4 个 hidden 成员外，本索引也单列脚本核对的分组注册与 `THEME_MODES` 注册。

### SET-REG-general General

- Key: `general`
- Registry: settingsSections; key: general; task: ND31; scenario: SC-SET-01.
- Registry: settingSectionIds; key: general; task: ND31; scenario: SC-SET-01.
- Metadata: groupId=basics; titleId=settings.systemTitle; position in basics=1.
- Current: implemented; visible; 27 writable controls reviewed in [SET-GEN](#set-gen-general), including the Git commit model row.
- Detail scenarios: [SC-SET-02](#sc-set-02-client-local-preferences), [SC-SET-03](#sc-set-03-terminal-and-network-drafts), [SC-SET-04](#sc-set-04-persisted-switches-and-desktop-effects), [SC-SET-05](#sc-set-05-data-directory-transaction), [SC-SET-06](#sc-set-06-git-commit-model-override).
- Other task owners in body: ND06/ND07/ND15/ND16/ND17/ND22/ND23/ND38.

### SET-REG-appearance Appearance

- Key: `appearance`
- Registry: settingsSections; key: appearance; task: ND31; scenario: SC-SET-01.
- Registry: settingSectionIds; key: appearance; task: ND31; scenario: SC-SET-01.
- Metadata: groupId=basics; titleId=settings.appearanceTitle; position in basics=2.
- Current: implemented; visible; 7 writable store/localStorage controls reviewed in [SET-APP](#set-app-appearance). It does not write `AppSettings`.
- Detail scenario: [SC-SET-07](#sc-set-07-appearance-and-legacy-display-values).
- Other task owners in body: ND03/ND17/ND24.

### SET-REG-modelProvider Model provider

- Key: `modelProvider`
- Registry: settingsSections; key: modelProvider; task: ND32; scenario: SC-SET-01.
- Registry: settingSectionIds; key: modelProvider; task: ND32; scenario: SC-SET-01.
- Metadata: groupId=basics; titleId=settings.modelProviderTitle; position in basics=3.
- Current: implemented; visible; sidebar currently renders only the `custom` provider group; built-in preset/Start Plan sidebar entries are removed. Empty custom list renders an empty card, not an endless loading state.
- Owner: SettingsPage injects `ServiceProvider services={localHostServices}` and `ModelProviderSection`; it is not given `workspaceIdentity`.
- Detail scenarios: [SC-SET-09](#sc-set-09-provider-navigation-and-crud), [SC-SET-10](#sc-set-10-provider-fields-models-and-connectivity), [SC-SET-11](#sc-set-11-provider-compatibility-empty-and-failure-states).
- Other task owners in body: ND04/ND20/ND33 (provider config gist sync).

### SET-REG-modelSmartConfig Sync configuration

- Key: `modelSmartConfig`
- Registry: settingsSections; key: modelSmartConfig; task: ND33; scenario: SC-SET-01.
- Registry: settingSectionIds; key: modelSmartConfig; task: ND33; scenario: SC-SET-01.
- Metadata: groupId=basics; titleId=settings.syncConfig.title; position in basics=4.
- Current: implemented; visible; navigation label and page title are “同步配置”. The ID remains `modelSmartConfig` for routing/persistence compatibility.
- Entry: local `ServiceProvider(localHostServices) → SyncConfigPage`, which stacks model smart config rules and the GitHub account section.
- Detail scenarios: [SC-SET-12](#sc-set-12-sync-page-and-model-smart-config), [SC-SET-14](#sc-set-14-github-device-flow-lifecycle); provider profile gist sync is on the model provider page and is covered by [SC-SET-13](#sc-set-13-provider-profile-gist-sync).

### SET-REG-memory Memory

- Key: `memory`
- Registry: settingsSections; key: memory; task: ND37; scenario: SC-SET-01.
- Registry: settingSectionIds; key: memory; task: ND37; scenario: SC-SET-01.
- Metadata: groupId=agentCapabilities; titleId=settings.memory; position in agentCapabilities=1.
- Current: implemented; visible; local `MemorySettingsSection` with local `memoryService`; project viewer additionally gated by `isDesktop`.
- Handoff: business fields, memory root continuity, double-write order, CRUD and sync evidence are owned by [capabilities.md](capabilities.md) (ND37/ND06).

### SET-REG-subagents Subagents

- Key: `subagents`
- Registry: settingsSections; key: subagents; task: ND35; scenario: SC-SET-01.
- Registry: settingSectionIds; key: subagents; task: ND35; scenario: SC-SET-01.
- Metadata: groupId=agentCapabilities; titleId=settings.subagents.title; position in agentCapabilities=2.
- Current: implemented; visible; receives `workspacePath`, `workspaceIdentity`, `onManageModels` → `modelProvider`, and `onOpenSyncConfigSettings` → `modelSmartConfig`.
- Handoff: definition/CRUD/child-runtime internals belong to [capabilities.md](capabilities.md) (ND35/ND20).

### SET-REG-plugin Plugin

- Key: `plugin`
- Registry: settingsSections; key: plugin; task: ND34; scenario: SC-SET-01.
- Registry: settingSectionIds; key: plugin; task: ND34; scenario: SC-SET-01.
- Metadata: groupId=agentCapabilities; titleId=settings.plugins.title; position in agentCapabilities=3.
- Current: implemented; visible; `PluginsSection` with `initialTab`, `initialScopeKey`, `workspacePath`, `workspaceIdentity`, plugin-store breadcrumb; `key="plugin:${settingsSectionNavigationVersion}"` resets New/Edit/Detail on same-section re-entry.
- Handoff: store, source, install/uninstall, lifecycle and remote sync details belong to [capabilities.md](capabilities.md) (ND34).

### SET-REG-mcp MCP

- Key: `mcp`
- Registry: settingsSections; key: mcp; task: ND35; scenario: SC-SET-01.
- Registry: settingSectionIds; key: mcp; task: ND35; scenario: SC-SET-01.
- Metadata: groupId=agentCapabilities; titleId=settings.mcpTitle; position in agentCapabilities=4.
- Current: implemented; visible; `PluginsSection mode="mcp"`; `key="mcp:${settingsSectionNavigationVersion}"`.
- Handoff: MCP status/form/credential/sync internals belong to [capabilities.md](capabilities.md) (ND35).

### SET-REG-skill Skill

- Key: `skill`
- Registry: settingsSections; key: skill; task: ND35; scenario: SC-SET-01.
- Registry: settingSectionIds; key: skill; task: ND35; scenario: SC-SET-01.
- Metadata: groupId=agentCapabilities; titleId=settings.skills.title; position in agentCapabilities=5.
- Current: implemented; visible; `PluginsSection mode="skill"`; `key="skill:${settingsSectionNavigationVersion}"`.
- Handoff: sources, discovery, enable/delete and scope internals belong to [capabilities.md](capabilities.md) (ND35).

### SET-REG-commands Commands

- Key: `commands`
- Registry: settingsSections; key: commands; task: ND35; scenario: SC-SET-01.
- Registry: settingSectionIds; key: commands; task: ND35; scenario: SC-SET-01.
- Metadata: groupId=agentCapabilities; titleId=settings.commands.title; position in agentCapabilities=6.
- Current: implemented; visible; `PluginsSection mode="command"` is an independent section, not the plugin tab. It has no version `key` prop.
- Handoff: authoring/execution semantics and command-vs-prompt-library distinction belong to [capabilities.md](capabilities.md) (ND35).

### SET-REG-promptLibrary Prompt library

- Key: `promptLibrary`
- Registry: settingsSections; key: promptLibrary; task: ND37; scenario: SC-SET-01.
- Registry: settingSectionIds; key: promptLibrary; task: ND37; scenario: SC-SET-01.
- Metadata: groupId=agentCapabilities; titleId=settings.promptLibrary.title; position in agentCapabilities=7.
- Current: implemented; visible; local `ServiceProvider(localHostServices) → PromptLibrarySection`; registers an unsaved-edit `onLeaveGuardChange` guard with SettingsPage.
- Handoff: prompt CRUD, storage, i18n/trigger and sync internals belong to [capabilities.md](capabilities.md) (ND37).

### SET-REG-automations Automations

- Key: `automations`
- Registry: settingsSections; key: automations; task: ND40; scenario: SC-SET-01.
- Registry: settingSectionIds; key: automations; task: ND40; scenario: SC-SET-01.
- Registry: hiddenSettingsSections; key: automations; task: ND40; scenario: SC-SET-01.
- Metadata: groupId=agentCapabilities; titleId=settings.automations.title; titleBadgeId=settings.automations.betaBadge.
- Current: hidden; the conditional `AutomationsSection` JSX is retained in SettingsPage but the section never enters the visible navigation. Do not restore it to Settings; the workspace main view is the current ND40 entry.
- Handoff: workspace entry, offpeak, saved workflows and scheduler behavior belong to [auxiliary.md](auxiliary.md) (ND40).

### SET-REG-hooks Hooks

- Key: `hooks`
- Registry: settingsSections; key: hooks; task: ND36; scenario: SC-SET-01.
- Registry: settingSectionIds; key: hooks; task: ND36; scenario: SC-SET-01.
- Metadata: groupId=agentCapabilities; titleId=settings.hooks.title; position in agentCapabilities=8.
- Current: implemented; visible; receives `workspacePath` and `workspaceIdentity`.
- Handoff: declaration list/form, trust review, digest and fail-closed execution belong to [capabilities.md](capabilities.md) (ND36/ND16).

### SET-REG-browser Browser

- Key: `browser`
- Registry: settingsSections; key: browser; task: ND28; scenario: SC-SET-01.
- Registry: settingSectionIds; key: browser; task: ND28; scenario: SC-SET-01.
- Metadata: groupId=basics; titleId=settings.browser.title; position in basics=5.
- Current: implemented; visible on all platforms; internal native actions are conditional (`isDesktop` + `platform.importChromeBrowserData` / `clearEmbeddedBrowserData`). The insecure-certificate switch belongs to this section, not General.
- Handoff: browser plugin toggle, Chrome import, clear-data confirmation and TLS scope belong to [auxiliary.md](auxiliary.md) (ND28).

### SET-REG-computerUse Computer use

- Key: `computerUse`
- Registry: settingsSections; key: computerUse; task: ND07; scenario: SC-SET-01.
- Registry: settingSectionIds; key: computerUse; task: ND07; scenario: SC-SET-01.
- Registry: hiddenSettingsSections; key: computerUse; task: ND07; scenario: SC-SET-01.
- Metadata: groupId=basics; titleId=settings.computerUse.title.
- Current: hidden; capability status is `unavailable` for the current `zcode-cua` placeholder. `createSettingsPageConfig` may compute `showComputerUse=true` for desktop but the hidden filter still rejects the section.
- Handoff: platform support matrix, permission preparation/restart and fail-closed behavior belong to [auxiliary.md](auxiliary.md) (ND07).

### SET-REG-shortcuts Shortcuts

- Key: `shortcuts`
- Registry: settingsSections; key: shortcuts; task: ND31; scenario: SC-SET-01.
- Registry: settingSectionIds; key: shortcuts; task: ND31; scenario: SC-SET-01.
- Metadata: groupId=basics; titleId=settings.shortcuts.title; position in basics=6.
- Current: implemented; visible; `ShortcutSettingsSection isDesktop={Boolean(isDesktop)}`. It persists `AppSettings.shortcutBindings` through `useSettings()`; 24 commands are registered, 22 are listed, 2 remain registered but hidden from the list.
- Detail scenario: [SC-SET-08](#sc-set-08-shortcut-overrides-and-recording).
- Other task owner in body: ND12.

### SET-REG-workspaceFileSearch Workspace file search

- Key: `workspaceFileSearch`
- Registry: settingsSections; key: workspaceFileSearch; task: ND21; scenario: SC-SET-01.
- Registry: settingSectionIds; key: workspaceFileSearch; task: ND21; scenario: SC-SET-01.
- Registry: hiddenSettingsSections; key: workspaceFileSearch; task: ND21; scenario: SC-SET-01.
- Metadata: groupId=basics; titleId=settings.workspaceFileSearch.title.
- Current: hidden; conditional `WorkspaceFileSearchSection` JSX is retained. The `.zcodeignore` rule file still takes effect; do not delete the rule behavior when the UI entry is hidden.
- Handoff: file search scope/ignore behavior belongs to [capabilities.md](capabilities.md) and ND21.

### SET-REG-usage Usage

- Key: `usage`
- Registry: settingsSections; key: usage; task: ND38; scenario: SC-SET-01.
- Registry: settingSectionIds; key: usage; task: ND38; scenario: SC-SET-01.
- Metadata: groupId=dataAndStats; titleId=settings.usageTitle; position in dataAndStats=1.
- Current: implemented; visible; App usage plus real Coding Plan sources; app/team/personal source tabs are derived, not a second registered section.
- Handoff: source/plan gates, pagination and entitlement facts belong to [capabilities.md](capabilities.md) and [auxiliary.md](auxiliary.md) (ND38/ND39).

### SET-REG-requestLogs Request logs

- Key: `requestLogs`
- Registry: settingsSections; key: requestLogs; task: ND38; scenario: SC-SET-01.
- Registry: settingSectionIds; key: requestLogs; task: ND38; scenario: SC-SET-01.
- Metadata: groupId=dataAndStats; titleId=settings.requestLogs.title; position in dataAndStats=2.
- Current: implemented; visible; receives `workspacePath` and `workspaceIdentity`.
- Handoff: pagination/filter/field and complete-IO distinction belong to [capabilities.md](capabilities.md) (ND38).

### SET-REG-archive Archive

- Key: `archive`
- Registry: settingsSections; key: archive; task: ND38; scenario: SC-SET-01.
- Registry: settingSectionIds; key: archive; task: ND38; scenario: SC-SET-01.
- Metadata: groupId=dataAndStats; titleId=settings.archiveTitle; position in dataAndStats=3.
- Current: implemented; visible; `ArchiveManagementSection workspaceTabs={workspaceTabs}`.
- Handoff: cross-workspace restore/delete, auto-archive and purge-vs-close semantics belong to [capabilities.md](capabilities.md) (ND38).

### SET-REG-migration Migration

- Key: `migration`
- Registry: settingSectionIds; key: migration; task: ND42; scenario: SC-SET-01.
- Metadata: no groupId; no BASE registration; **not** a hidden-set member.
- Current: unavailable as a SettingsPage route. `resolveSettingsSection("migration")` returns `migration`, but `activeSectionMeta` is derived from visible `settingsSections` and is absent; the page returns `null` before the `MigrationSection` JSX branch. There is no current producer of a `migration` pending intent.
- Handoff: onboarding migration request, external-agent import, preflight/backup/rollback belong to [auxiliary.md](auxiliary.md) (ND42). Do not add a Settings sidebar entry to “fix” the dead route.

### SET-REG-plugins Plugins legacy alias

- Key: `plugins`
- Registry: settingSectionIds; key: plugins; task: ND34; scenario: SC-SET-01.
- Registry: hiddenSettingsSections; key: plugins; task: ND34; scenario: SC-SET-01.
- Metadata: no BASE registration; hidden compatibility ID.
- Current: `resolveSettingsSection("plugins")` → `plugin`; last-section migration also writes pending plugin tab `plugins`; no independent section handler.
- Handoff: plugin business internals belong to [capabilities.md](capabilities.md) (ND34).

## Additional registries checked by the baseline script

`scripts/native-baseline/adapters/registries.mjs` 还核对 `settings-groups` 与 `theme-modes`。它们不是 `SettingsSectionId`，必须单独列出，不能只靠 section 条目的 metadata 隐式覆盖。

### SET-GRP-basics Basics group

- Key: `basics`
- Registry: settingsSectionGroups; key: basics; task: ND31; scenario: SC-SET-01.
- Metadata: titleId=settings.sidebar.group.basics; members (after hidden filter)=`general`, `appearance`, `modelProvider`, `modelSmartConfig`, `browser`, `shortcuts`.
- Current: implemented; visible; 6 sections; group is dropped only when its filtered member list is empty.
- Detail evidence: [SC-SET-01](#sc-set-01-registry-routing-and-aliases).

### SET-GRP-agentCapabilities Agent capabilities group

- Key: `agentCapabilities`
- Registry: settingsSectionGroups; key: agentCapabilities; task: ND31; scenario: SC-SET-01.
- Metadata: titleId=settings.sidebar.group.agentCapabilities; members (after hidden filter)=`memory`, `subagents`, `plugin`, `mcp`, `skill`, `commands`, `promptLibrary`, `hooks`.
- Current: implemented; visible; 8 sections. `automations` is in the BASE group but hidden and therefore absent from the effective group.
- Detail evidence: [SC-SET-01](#sc-set-01-registry-routing-and-aliases); business internals in [capabilities.md](capabilities.md).

### SET-GRP-dataAndStats Data and stats group

- Key: `dataAndStats`
- Registry: settingsSectionGroups; key: dataAndStats; task: ND31; scenario: SC-SET-01.
- Metadata: titleId=settings.sidebar.group.dataAndStats; members=`usage`, `requestLogs`, `archive`.
- Current: implemented; visible; 3 sections.
- Detail evidence: [SC-SET-01](#sc-set-01-registry-routing-and-aliases); business internals in [capabilities.md](capabilities.md) and [auxiliary.md](auxiliary.md).

### SET-THEME-system System theme

- Key: `system`
- Registry: themeModes; key: system; task: ND03; scenario: SC-SET-01.
- Tasks in body: ND03 (design/system appearance), ND31 (settings appearance); detail [SC-SET-07](#sc-set-07-appearance-and-legacy-display-values).
- Metadata: `THEME_MODES` order=1; icon=Monitor; visible in Appearance theme Select.

### SET-THEME-zai-dark Zai dark theme

- Key: `zai-dark`
- Registry: themeModes; key: zai-dark; task: ND03; scenario: SC-SET-01.
- Tasks in body: ND03 (design/system appearance), ND31 (settings appearance); detail [SC-SET-07](#sc-set-07-appearance-and-legacy-display-values).
- Metadata: `THEME_MODES` order=2; icon=Moon; value stored/displayed by Appearance.

### SET-THEME-zai-light Zai light theme

- Key: `zai-light`
- Registry: themeModes; key: zai-light; task: ND03; scenario: SC-SET-01.
- Tasks in body: ND03 (design/system appearance), ND31 (settings appearance); detail [SC-SET-07](#sc-set-07-appearance-and-legacy-display-values).
- Metadata: `THEME_MODES` order=3; icon=Sun; value stored/displayed by Appearance.

## SET-OWN owners, persistence, broadcast and lifecycle

### Routing owner and event order

```text
sidebar click / pending section intent / last-section value
  → SettingsPage activeSection + breadcrumb (UI owner)
  → resolveSettingsSection(section, fallback)
  → visible/platform fallback (resolveSettingsSectionForPlatform)
  → localStorage last-section write
  → section content mounts/unmounts; business owner takes over
```

- 初始值：`consumeInitialSettingsSection("general")` 先读上次值，再消费 pending，最后 `resolveSettingsSectionForPlatform(initial, visibleSections)`；首次挂载立即写回当前落点。
- 点击侧栏：先跑 prompt-library leave guard；若 pending 未取消，清空 `pluginNavigationOrigin`、递增 `settingsSectionNavigationVersion`，再 `setActiveSettingsSection(id)`。
- `setActiveSettingsSection`：`resolveSettingsSection` 后更新 activeSection，并写 localStorage。hidden 目标回落到调用者给的 fallback（默认当前 section）；`plugins` 先变 `plugin`。
- 已打开的设置页监听 `zcode:settings-section-intent`：先清空全部 pending key，再应用 section；此时即使同 section 也递增 version。`usageTab`、plugin tab/scope/origin、`modelProviderId` 只在该事件存在时应用。
- 卸载时移除事件监听；section 卸载不会撤销已提交设置、不会停止任务，也不会清理其他业务 owner 的资源。
- `activeSectionMeta` 缺失时整页返回 `null`；`settingsSections` 变化时 effect 才把当前 section 回落，因此 `migration` 这类“已启用但未注册”的值没有正常可用的页面。
- 侧栏返回：若 `pluginNavigationOrigin === "plugin-store"`，先 `requestPluginStoreOpen("user")` 再执行 `onBack`；这是返回商店，不是恢复设置分区。
- 提示词库 guard：`guard(action)` 决定是否执行切区/返回；取消时不改变 activeSection。
- plugin/mcp/skill 因 version key 重建；commands 没有 version key；不能把该重置规则扩展到未 keyed 的其它 section。
- breadcrumb 是派生 UI，不是服务状态；分组标题、选中态和 `data-active-section` 属于 UI owner。

持久化 key：

- 上次分区：`zcode-settings-last-section`（localStorage）。
- pending section：`zcode-settings-section-intent`、`zcode-settings-usage-tab-intent`、`zcode-settings-plugin-tab-intent`、`zcode-settings-plugin-origin-intent`、`zcode-settings-plugin-scope-key-intent`、`zcode-settings-model-provider-id-intent`（sessionStorage）。
- 同窗口事件：`zcode:settings-section-intent`。
- storage 不可用：读/写/事件失败被捕获，不阻断设置页；已知持久值在解析时被规范化或删除。

### Setting service is the authoritative settings owner

- 公开端口：[setting.ts](../../../packages/services/src/setting/setting.ts) `get()`、`update(Partial<AppSettings>, expectedAccountSettings?)`、`updateDataBaseDir(string | undefined)`、`ensureDefaultProject(homedir)`。
- 持久化文件：[settingService.ts](../../../packages/services/src/setting/settingService.ts) 固定解析用户 HOME（`ZCODE_DESKTOP_HOME_DIR` → `HOME` → `USERPROFILE` → `homedir()`）下的 `.zcode/v2/setting.json`。**它不在自定义 `dataBaseDir` 下**；`dataBaseDir` 只改变其它数据根（例如 `getAppConfigDir()` 下的 provider/credential/规则/同步元数据）。
- 写入顺序：`normalizeSettingsPatch` → `appSettingsPatchSchema` → 在写队列内重读 → `appSettingsSchema` merge → `recentProjects` 去重最多 10 → 原子写。写队列与 generation 阻止提交前超时的旧 rename 覆盖新值。
- 读取：等待已入队写；损坏 JSON 先 300ms 间隔重试 3 次，仍失败才隔离为 `.corrupt-*` 备份并返回默认值；schema 失败返回默认值，但不等于 JSON 隔离。缺失文件返回默认值。
- `get()` 可能执行一次性迁移并写入（legacy account connections、close-to-tray、show-reasoning 的初始化标记）。
- `updateDataBaseDir`：先校验 Windows 安装目录禁区，再 `copyDataDirectory(current, target)`，成功后才写 `dataBaseDir` 定位字段。复制会跳过 `setting.json*` 中间态和符号链接；源/目标相同时不复制。
- `quiesceForClearAllData()` 等待真实 update/commit 队列终点；清数据不属于设置页 UI owner。

### `useSettings` commit and failure semantics

[useSettingService.ts](../../../packages/ui/src/hooks/useSettingService.ts)：

```text
update(patch)
  → settingService.update(patch)                  // 权威持久化；失败即抛出
  → platform.syncAppSettings?.(patch)             // 桌面即时副作用
  → refresh()                                     // single-flight 重读
  → 若 patch 含 askUser/modelIo：                 // 额外运行时同步
       agent.syncAppRuntimePreferences + bots...  // allSettled
       broadcast settings:app-runtime-preferences
       → 有失败则在完成广播后抛出第一个失败      // 已落盘，不回滚
```

- snapshot/inflight 按 Service 实例用 `WeakMap` 隔离；Local/Remote 不共享快照。
- `refresh` 单飞；读失败保留旧 snapshot 并暴露 error。
- 卸载只移除当前 listener 与 `platform.onSettingsChanged` 订阅；不改已提交设置。
- 广播回环：Zustand store 只有 `theme`、`locale`、`uiFontSizePx`、`interfaceMode` 进入 `state:*` 广播；收到消息时 `applyingBroadcast` 阻止再次广播，setter 仍执行 localStorage 与 DOM 副作用。`codePreviewSettings`、通知、performanceMode 不参与该广播。
- 语言另有一条 `state:locale` 结构化广播：IntlProvider 发送 `{preference, resolvedLocale}`，并用 `ignoredLocalLocaleBroadcastPayload` 去本地回声；store 的 `state:locale` 只接受字符串，IntlProvider 只接受字符串或结构化对象，两条路径不会互相制造无限回环。
- `askUserQuestionAutoResolutionEnabled` 与 `modelIoFullRetentionEnabled` 还会向 Agent/Bots 同步并广播 `settings:app-runtime-preferences`；其它窗口的 Root 收到后刷新设置并再同步 Agent/Bots，不把它当新的持久写入。

### Local/base versus workspace-scoped services

这条是当前代码的真实分界，不能统一说成“设置页总是写本机”：

- `general`、`shortcuts` 的 `useSettings()` / `settingService` 来自 SettingsPage 外层 `useServices()`，即当前 workspace-scoped ServiceProvider。Appearance 只用客户端 store。
- `modelProvider`、`modelSmartConfig`、`memory`、`promptLibrary` 在 SettingsPage 内显式包了 `ServiceProvider services={localHostServices}`（`useBaseWorkspaceServices()`），因此不随远端 workspace 注入远端 Host。
- `useWorkspaceServices` 在远端 identity/target 下可以返回远端或断连 accessor；现有 root 代码也明确记录“远程窗口的 host 不提供 settingService”。因此远端 workspace 下 general/shortcuts 的 settingService 调用可能拒绝，失败时没有回退到本地 Host 的写路径。
- 结论：model provider、sync、memory、prompt library 的本地隔离是已接线事实；general/shortcuts 不具备同样的显式 local 隔离。原生实现必须保持这个区别，不能为了方便把所有设置统一路由到任意一个 Host。

## SET-GEN General

入口：[SettingsPage general routing](../../../packages/ui/src/SettingsPage.tsx) `GeneralSectionContent`；源码：[settingsPageHelpers.tsx](../../../packages/ui/src/settingsPageHelpers.tsx) 和 SettingsPage callbacks。**当前可写控件 27 项**，其中 locale 控件写 `localePreference` 并派生 `locale`，派生值不重复计数；Git 提交模型行计一项。

`D` = 页面直接 `settingService.update` 成功后才 set 局部值；`H` = `updateSharedSettings`；`L` = 客户端 store/Intl/localStorage owner。页面没有统一的内联错误 UI；失败的 `void` callback 不会乐观改值（`H` 的已落盘后同步失败例外，见 SET-OWN）。

| 字段 / 控件与参数                                                    | 真实 callback → 唯一提交端口                                                                                                          | 结果、gate 与异常                                                                                                                                                                                           | 持久化 / owner                                                                                                               | ND / 场景              |
| -------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- | ---------------------- |
| `localePreference`：Select `system` / `zh-CN` / `en-US`              | `GeneralSectionContent` onValueChange → `handleFooterLocaleChange` → IntlProvider `setLocalePreference`                               | 只接受三个值；最新操作 seq 生效；`system` 解析宿主语言；迟到 system 解析不覆盖新选择；native resolve 失败回 navigator                                                                                       | localStorage `zcode-locale-preference`；同时 `settingService.update({locale, localePreference})`；结构化 `state:locale` 广播 | ND31、ND07 / SC-SET-02 |
| `interfaceMode`：Select `coding` / `office`                          | onValueChange → store `setInterfaceMode(normalizeInterfaceMode(value))`                                                               | 旧 `general`/`concise` 归一为 `office`；只是展示/入口模式，不改 permission/submission mode                                                                                                                  | localStorage `zcode-interface-mode`；`state:interfaceMode` 广播                                                              | ND31、ND20 / SC-SET-02 |
| `terminalInheritSystemProfile`：Switch                               | `handleTerminalInheritSystemProfileChange` → D `{terminalInheritSystemProfile}`                                                       | 默认 true；保存成功后才 set 本地                                                                                                                                                                            | `setting.json`                                                                                                               | ND31、ND23 / SC-SET-03 |
| `terminalFontFamily`：Input draft + Save/dirty Enter                 | helper `handleTerminalFontFamilySave` → `handleTerminalFontFamilyChange` → D                                                          | trim 后与 prop 比较决定 dirty；空串由 service 归一为 undefined，删除旧 override；不影响已启动 shell                                                                                                         | `setting.json`；`terminalFontFamily`                                                                                         | ND31、ND23 / SC-SET-03 |
| `integratedTerminalShell`：Select `auto` 或当前 shell option         | helper `handleIntegratedTerminalShellChange` → page `handleIntegratedTerminalShellChange` → D                                         | gate=`localHostServices.systemService.info().platform === "win32"`；显式写 `{mode:"shell",dialect,id,label,path}`；未知 id noop；`auto` 由 service 归一为 undefined；当前已选但不在列表的 option 仍保留显示 | `setting.json`；只使用本机 systemService 枚举                                                                                | ND31、ND23 / SC-SET-03 |
| `nativeSearchEnhancementsEnabled`：Switch                            | `handleNativeSearchEnhancementsEnabledChange` → H                                                                                     | 默认 true；隐藏的 workspaceFileSearch 页面不因该开关恢复                                                                                                                                                    | `setting.json`                                                                                                               | ND31、ND21 / SC-SET-04 |
| `httpProxy`：Input draft + Save/dirty Enter                          | helper → `handleHttpProxyChange` → D                                                                                                  | trim；空串表示显式直连，service 删字段；成功后 toast `settings.httpProxySavedHint` 并提示重启；不声称运行中 Agent 已换代理                                                                                  | `setting.json`                                                                                                               | ND31、ND07 / SC-SET-03 |
| `httpProxyNoProxy`：Input draft + Save/dirty Enter                   | helper → `handleHttpProxyNoProxyChange` → D                                                                                           | 逗号拆分、逐项 trim、去空、重新 join；空串删字段；成功后代理保存 toast                                                                                                                                      | `setting.json`                                                                                                               | ND31、ND07 / SC-SET-03 |
| `httpProxyCaCertPath`：Input draft + Save/dirty Enter                | helper → `handleHttpProxyCaCertPathChange` → D                                                                                        | trim；空串删路径；成功后 toast 并提示重启；不等价于全局 TLS 放行                                                                                                                                            | `setting.json`；启动时注入 `NODE_EXTRA_CA_CERTS`                                                                             | ND31、ND07 / SC-SET-03 |
| `desktopChromiumHardwareAccelerationEnabled`：Switch                 | `handleDesktopChromiumHardwareAccelerationChange` → D                                                                                 | gate=`isDesktop`，默认 true；成功后 toast 提示重启；当前 Chromium 进程不重建，启动早期 bootstrap 读取后 `app.disableHardwareAcceleration()`                                                                 | `setting.json`；main bootstrap                                                                                               | ND31、ND07 / SC-SET-04 |
| `autoDownloadAndInstallUpdates`：Switch                              | `handleAutoDownloadAndInstallUpdatesChange` → H                                                                                       | gate=`isDesktop`，默认 false；本页不调用 `platform.setAutoDownloadAndInstallUpdates`；main autoUpdater 按共享 `setting.json` 读取                                                                           | `setting.json`；main autoUpdater                                                                                             | ND31、ND42 / SC-SET-04 |
| `notificationEnabled`：Switch                                        | `setNotificationEnabled` inline → store action                                                                                        | localStorage；不是 AppSettings 字段；不会主动索取系统通知权限                                                                                                                                               | localStorage `zcode-notification-enabled`                                                                                    | ND31、ND07 / SC-SET-02 |
| `notificationSoundEnabled`：Switch                                   | `setNotificationSoundEnabled` inline → store action                                                                                   | 总通知关闭时 disabled；保留独立声效偏好，实际生效值仍与总开关相与                                                                                                                                           | localStorage `zcode-notification-sound-enabled`                                                                              | ND31、ND07 / SC-SET-02 |
| `closeToTrayOnWindows`：Switch                                       | `handleCloseToTrayOnWindowsChange` → D → `platform.syncAppSettings({closeToTrayOnWindows})`                                           | gate=`isWindowsDesktop`，默认 true；main 只更新关闭行为，close/hide 与真正 quit 分开                                                                                                                        | `setting.json`；main `closeToTrayOnWindows`                                                                                  | ND31、ND07 / SC-SET-04 |
| `keepAwakeWhileRunning`：Switch                                      | `handleKeepAwakeWhileRunningChange` → H（H 内同步 platform）                                                                          | gate=`isDesktop`，默认 false；main 持 `powerSaveBlocker("prevent-app-suspension")`；不阻止合盖/手动睡眠                                                                                                     | `setting.json`；main blocker                                                                                                 | ND31、ND07 / SC-SET-04 |
| `zcodeInteractionBehavior`：Select `queue` / `guide`                 | `handleZCodeInteractionBehaviorChange` → H                                                                                            | 默认 queue；只配置下一次 busy 交互意图，不创建第二 accepted queue                                                                                                                                           | `setting.json`                                                                                                               | ND31、ND15 / SC-SET-04 |
| `askUserQuestionAutoResolutionEnabled`：Switch                       | `handleAskUserQuestionAutoResolutionEnabledChange` → H                                                                                | 默认 true；盘写成功后若 Agent/Bots 同步失败仍 reject，保留部分成功；不撤销已落盘值                                                                                                                          | `setting.json` + runtime preferences 广播                                                                                    | ND31、ND16 / SC-SET-04 |
| `modelIoFullRetentionEnabled`：Switch                                | `handleModelIoFullRetentionEnabledChange` → H                                                                                         | 默认 false；与 requestLogs/model trajectory 不同源；关闭不等于删除历史正文                                                                                                                                  | `setting.json` + runtime preferences 广播                                                                                    | ND31、ND38 / SC-SET-04 |
| `messageStreamShowReasoning`：Switch                                 | `handleMessageStreamShowReasoningChange` → H                                                                                          | 默认 true；一次性 migration 标记存在；只影响投影显示，不改 runtime 原事实                                                                                                                                   | `setting.json`                                                                                                               | ND31、ND17 / SC-SET-04 |
| `messageStreamShowTodos`：Switch                                     | `handleMessageStreamShowTodosChange` → H                                                                                              | 默认 false；仅显示偏好                                                                                                                                                                                      | `setting.json`                                                                                                               | ND31、ND17 / SC-SET-04 |
| `toolGroupingExploreEnabled`：Switch                                 | `handleToolGroupingExploreEnabledChange` → H                                                                                          | 默认 true；不改工具执行/记录                                                                                                                                                                                | `setting.json`                                                                                                               | ND31、ND17 / SC-SET-04 |
| `toolGroupingTerminalEnabled`：Switch                                | `handleToolGroupingTerminalEnabledChange` → H                                                                                         | 默认 true；不停止后台 Bash                                                                                                                                                                                  | `setting.json`                                                                                                               | ND31、ND17 / SC-SET-04 |
| `toolGroupingChangesEnabled`：Switch                                 | `handleToolGroupingChangesEnabledChange` → H                                                                                          | 默认 false；不写 Git 文件结果                                                                                                                                                                               | `setting.json`                                                                                                               | ND31、ND17 / SC-SET-04 |
| `gitCommitMessageModelSelection`：模型选择器 + “跟随当前会话” footer | [GitCommitMessageModelRow](../../../packages/ui/src/settings/GitCommitMessageModelRow.tsx) `handleValueChange` → `useSettings.update` | 选择固定模型写 `{providerId,modelId}`；`inherit` 必须写 `null`（`undefined` 会被 RPC 吞掉）；非法 encoded value noop；本地 modelSelectionView 未 ready 时 disabled；不写会话模型                            | `setting.json`                                                                                                               | ND31、ND22 / SC-SET-06 |
| `taskAutoArchiveEnabled`：Switch                                     | `handleTaskAutoArchiveEnabledChange` → D                                                                                              | 默认 false；切换不代表立即 purge                                                                                                                                                                            | `setting.json`                                                                                                               | ND31、ND38 / SC-SET-04 |
| `taskAutoArchiveOlderThanDays`：Select 3/7/14/30 → Number            | `handleTaskAutoArchiveOlderThanDaysChange` → D                                                                                        | 开关关闭时 disabled；schema 接受正整数 ≤365，UI 只提供四个值；成功后才 set                                                                                                                                  | `setting.json`                                                                                                               | ND31、ND38 / SC-SET-04 |
| `dataBaseDir`：只读 Input + Browse + Save                            | [DataBaseDirControl](../../../packages/ui/src/settings/DataBaseDirControl.tsx) → `handleDataBaseDirChange` → `updateDataBaseDir`      | 只能经系统目录对话框修改草稿；取消返回 null 不改草稿；dirty 且非 picking/saving 才可 Save；home 转空串后 service 收到 undefined；失败区分非法安装目录/复制失败；成功显示重启提示                            | 定位字段写固定 HOME `setting.json`；数据复制到目标根                                                                         | ND31、ND06 / SC-SET-05 |

**不在这 27 项里的 General 相关字段**：`locale` 是 Intl 派生实际语言；`embeddedBrowserAllowInsecureCertificates` 属于 Browser；`receivePreviewUpdates` 已无 UI 写入口；`startPlanRecommendationDismissed` 由启动推荐 hook 写；`desktopZoomLevel`/`desktopWindowSize` 由窗口/头像菜单路径写；`memoryEnabled` 属于 Memory；`shortcutBindings` 属于 Shortcuts；`providerFamily*` 属于 provider 账号动作。不要把 schema 中存在的字段自动当成 General 可见控件。

## SET-APP Appearance

入口：[AppearanceSectionContent](../../../packages/ui/src/settingsCodePreview.tsx)；store 与广播：[store/index.ts](../../../packages/ui/src/store/index.ts)。**当前可写字段 7 项**，全部是客户端 store/localStorage owner，不写 `AppSettings`。视觉 token 遵循 [DESIGN](../../../DESIGN.md) 的 `text-ui-*` 与 `--ui-font-size` 合同。

| 字段 / 控件与参数                                     | callback → 唯一 owner                                           | 结果、异常与清理                                                                                                                                                                                | ND / 场景              |
| ----------------------------------------------------- | --------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------- |
| `theme`：Select `system` / `zai-dark` / `zai-light`   | `setTheme` → Page `handleFooterThemeChange` → store `setTheme`  | store 归一旧 `light`/`dark` 为 Zai；写 `zcode-theme`、应用 DOM、广播 `state:theme`；切 system 时注册媒体查询 listener，切离 system 时先解除旧 listener；页面关闭不额外释放全应用 store listener | ND03、ND31 / SC-SET-07 |
| `uiFontSizePx`：number draft，12–20                   | FontSizeInput commit → Page telemetry → store `setUiFontSizePx` | blur 或 Enter（Enter 先 blur）提交；空/非 finite 回原值；`Math.round` 后 clamp 12–20；Escape 还原；只设置 `--ui-font-size`，不改根 font-size/rem 几何；广播 `state:uiFontSizePx`                | ND03、ND31 / SC-SET-07 |
| `codePreviewSettings.lightTheme`：ThemeSelect         | `setCodePreviewSettings({lightTheme})` → store merge            | 写 localStorage `zcode-code-preview-settings`；与 UI 主题独立；不参与跨窗口广播；预览卡只读派生                                                                                                 | ND31、ND24 / SC-SET-07 |
| `codePreviewSettings.darkTheme`：ThemeSelect          | `setCodePreviewSettings({darkTheme})`                           | 同上；不覆盖其它子字段                                                                                                                                                                          | ND31、ND24 / SC-SET-07 |
| `codePreviewSettings.showLineNumbers`：Switch         | `setCodePreviewSettings({showLineNumbers})`                     | 对象 merge；只影响代码/Diff 预览                                                                                                                                                                | ND31、ND24 / SC-SET-07 |
| `codePreviewSettings.wrapLongLines`：Switch           | `setCodePreviewSettings({wrapLongLines})`                       | 代码/Diff 换行偏好，不是终端换行设置                                                                                                                                                            | ND31、ND24 / SC-SET-07 |
| `codePreviewSettings.fontSizePx`：number draft，12–20 | FontSizeInput commit → `setCodePreviewSettings({fontSizePx})`   | store 对数值 round/clamp 12–20；缺失值回到默认；独立于 UI 字号和 terminal 字号                                                                                                                  | ND31、ND24 / SC-SET-07 |

- 主题选项来源是 `THEME_MODES`，只有 3 个；Page callback 额外接受 legacy `light`/`dark` 是兼容 store 内部/旧调用，不新增可见 option。
- 广播集合只有 `theme`、`locale`、`uiFontSizePx`、`interfaceMode`；code preview 设置、通知、performanceMode 不在其中。
- `applyTheme` 在 system 模式下把 DOM 归一为 `zai-dark`/`zai-light`，但 store 值仍保留 `system`；系统主题变化 listener 在 store 内只保留一个。
- 页面内未提交的 FontSize draft 随组件卸载丢弃；已提交 localStorage 值不回滚。没有公开 store-wide dispose，不能声称关闭设置页就释放全应用主题/语言订阅。

## SET-KEY Shortcuts

入口：[ShortcutSettingsSection](../../../packages/ui/src/settings/ShortcutSettingsSection.tsx)；命令表：[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts)；录制/冲突：[useShortcutRecording.ts](../../../packages/ui/src/settings/useShortcutRecording.ts)、[useShortcutKeySearch.ts](../../../packages/ui/src/settings/useShortcutKeySearch.ts)、`shortcuts/conflicts.ts`、`shortcuts/bindings.ts`。

**当前注册与显示**：`SHORTCUT_COMMANDS` 共 24 条；列表过滤掉 `openOnboarding` 与 `toggleInterfaceMode`，因此可见 22 行，但这两条仍保留注册、默认键和冲突检测，不能从命令表删除。作用域列只显示 `composer` 或 `global`；`channel:"menu"` 在 Web 上禁止录制/清空，默认键仍被根级回退监听消费。

| 动作 / 参数                                      | callback → 提交端口                                                      | 结果、gate 与异常                                                                                                                                                |
| ------------------------------------------------ | ------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 文本搜索：query                                  | 本地 `setQuery` 过滤 id/命令名                                           | 不落盘；空 query 显示全部可见命令                                                                                                                                |
| 按组合键搜索：arm / capture / Escape / Backspace | `useShortcutKeySearch`                                                   | 武装时与行内录制互斥；`recordShortcutBinding` 产出 binding 后退出武装；Backspace 清过滤；Escape 退出                                                             |
| 替换一条绑定                                     | `ShortcutBindingRow.onRecord(index)` → replace 录制                      | 录制期间 window keydown capture 独占键盘；Escape 取消；同命令物理等价重复拒绝                                                                                    |
| 未分配命令录第一条                               | `bindingIndex=null` → append                                             | 与追加第一条等价；不新增第二条的可见按钮                                                                                                                         |
| 删除命令全部绑定                                 | 垃圾桶 → `clearAllBindings` → `update({shortcutBindings:{...,[id]:[]}})` | 显式空数组 = 未分配，不回退默认；Web menu 通道禁用                                                                                                               |
| 录制态 Backspace 恢复默认                        | `clearBinding` → 删除 override key                                       | 默认键被其它 app 命令占用时提示且不落盘；系统保留键无确认入口                                                                                                    |
| 冲突抢绑                                         | `stealBinding` → `buildShortcutOverridesAfterSteal`                      | `reserved` 拒绝；`occupied` 显示占用者并二次确认；按录制时的行级语义替换/追加，不静默删除同命令其余绑定                                                          |
| 全部恢复默认                                     | confirm dialog → `persistBindings({})`                                   | 没有 overrides 时 disabled；取消不写盘                                                                                                                           |
| 保存                                             | `persistBindings` → `useSettings.update({shortcutBindings})`             | `savingRef` 阻止同页并发保存；失败只记录 logger，不乐观覆盖；成功后 platform.syncAppSettings → main `rebuildMenu()` + 所有窗口 `SettingsChanged`                 |
| 录制独占清理                                     | `keyboardExclusive` effect                                               | 录制或按键搜索时 renderer `setShortcutRecordingActive(true)` 且 `platform.setShortcutRecordingActive(true)`；退出/卸载时两者都 false；main 摘/装菜单 accelerator |

当前没有可见的“给同一命令追加第二条绑定”按钮；`RecordingState.mode="add"` 在类型中存在，但 Section 的 `onRecord` 固定写 `mode:"replace"`。只有未分配占位的 `bindingIndex=null` 会走 append。

## SET-MOD Model provider

### Navigation and current entry surface

入口：[SettingsPage](../../../packages/ui/src/SettingsPage.tsx) 为 `modelProvider` 注入 `ServiceProvider services={localHostServices}`，并把 `workspacePath`（展示/候选）与 `connectivityWorkspacePath`（本机 connectivity cwd）分开。`ModelProviderSection` 不接 `workspaceIdentity`，避免把本机 provider 配置写到远端 Environment。

- 侧栏 `navigationGroups` **只包含 `custom` 组**：`modelProviders.filter(config.group === "standard-personal")` 后按 display order 排序；组为空时连标题也不渲染。
- 内置 preset 组、BigModel/Start Plan 默认导航已下线；`Detail` 的 preset/plan/购买分支仍存在但当前 sidebar 没有入口。`ProviderTemplatePicker` 仍可创建带 `bigmodel-api`/`zai-api` 等模板的 API Key 自定义 provider，这不等于恢复内置账号入口。
- 无自定义 provider 且不在 loading：`ModelProviderEmptyCard`（“暂无自定义模型供应商”）；首屏 loading 仍是 loading card；加载错误显示错误 + Retry。
- 侧栏选中项不在侧栏时回落到第一张自定义卡片；侧栏为空则无选中项。
- 外部 pending target：`resolveCodingPlanIntentProviderId` 只识别六个内置 coding-plan/start-plan provider id。未知 id 显示 `navigationUnavailable` 错误并消费 pending；已知 id 会映射到 family 节点，但该节点不在侧栏，最终仍按“选中项不在侧栏”回落到第一张自定义卡片。当前仓库没有实际调用方传 `modelProviderId`。
- 跨链接：provider 状态行的“去登录” → `setActiveSettingsSection("modelSmartConfig")`；Subagents 的 manage models 和 sync 也是同类 section 跳转。provider profile gist 的 Go login 同样跳同步配置。

### Provider form fields

源码：[InlineEditableProviderCard](../../../packages/ui/src/settings/model-provider-section/InlineEditableProviderCard.tsx)、[ProviderCardSections](../../../packages/ui/src/settings/model-provider-section/ProviderCardSections.tsx)、[ProviderDraftSave](../../../packages/ui/src/settings/model-provider-section/ProviderDraftSave.ts)。

| 可写字段 / 动作 | 控件与参数                                                                                                  | 提交语义 / gate                                                                                            |
| --------------- | ----------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| provider 名称   | 标题菜单“重命名” → Input；Enter/blur 确认，Escape 取消                                                      | 只在确认时写 `providerNameUpdate`；普通连接编辑不物化继承名称                                              |
| provider 启停   | Switch（仅非 account provider）                                                                             | `saveProvider({...draft, enabledUpdate: enabled})`；同一次保存带未提交连接草稿；失败不乐观改 enabled       |
| API 格式        | Select 4 值：`anthropic-messages`、`openai-chat-completions`、`openai-responses`、`gemini-generate-content` | 只写变更的 `api.type`；保留 Base URL、Key、headers；空配置默认显示 `anthropic-messages`                    |
| Base URL        | Input；blur/idle/Enter(blur) 保存                                                                           | trim、去掉末尾 `/`；只折叠“同一个完整 URL 被重复拼接”的安全形态；未变化不写个人覆盖；account provider 只读 |
| API Key         | 密码 Input + 显隐切换；blur/idle 保存                                                                       | 仅 `api-key` access 可见；保留未编辑的 headers；不写日志；`apiKey` 属于本地个人配置覆盖                    |
| provider 删除   | 菜单删除 → `confirmAndDeleteModelProvider`                                                                  | 确认后删除；卸载 cleanup 通过 `deleteRequestedRef` 防止删除后又被保存草稿复活                              |

Provider 保存 owner：[useModelProviders](../../../packages/ui/src/hooks/useModelProviders.ts) → `providerSettingsService.saveProvider/createPersonalProvider/...` → `PersonalProviderConfigRepository`（`provider_config.json`，位于 `getAppConfigDir()`，随 `dataBaseDir` 变化）。UI 只提交 mutation 返回的权威 `ProviderSettingsView`，[useProviderSettingsServiceView](../../../packages/ui/src/hooks/useProviderSettingsView.ts) 用 Service 实例与 revision 守卫拒绝旧 Environment/旧 revision 回写；卸载时 dispose 订阅。

### Model fields inside provider detail

源码：[ProviderModelMetadataDialog](../../../packages/ui/src/settings/model-provider-section/ProviderModelMetadataDialog.tsx)、[ProviderModelMetadata](../../../packages/ui/src/settings/model-provider-section/ProviderModelMetadata.ts)、[ProviderModelModalityOptions](../../../packages/ui/src/settings/model-provider-section/ProviderModelModalityOptions.tsx)。

| 模型字段 / 动作 | 控件与参数                                                                                      | 提交语义 / 校验                                                                                                                      |
| --------------- | ----------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| 模型 ID         | 文本 Input；新增时自动聚焦，编辑内置模型只读                                                    | trim 后必须非空；新增/改名写 `originalModelId → nextModelId`                                                                         |
| 跟随推荐配置    | `ModelSmartConfigSwitch`                                                                        | 默认 true；关闭时进入固定个人配置；从固定切回推荐时清空已有 overlay 的比较基线                                                       |
| 上下文窗口      | 数字文本 Input；placeholder 为继承值                                                            | 正整数；留空且推荐模式可继承；显式填写即写入个人覆盖，即使等于推荐值                                                                 |
| 最大输出 token  | 数字文本 Input；新增且模型 ID 为空时 disabled                                                   | 正整数；固定模式必须填写；只表达模型硬上限 `optionSpecs.maxOutputTokens.max`                                                         |
| 输入模态        | `text`（锁定选中）/ `image` / `video` / `pdf` 按钮                                              | `text` 不可取消；audio 只在保留的 draft 中不丢失，不提供 UI 写入；至少文本为 true，否则校验失败                                      |
| 能力            | `supportsJsonSchemaOutput`、`supportsNativeWebSearch`、`supportsMidConversationSystem` 复选按钮 | 稀疏写入个人 `properties`；未触碰的继承字段不物化                                                                                    |
| 推理等级顺序    | 可增删的等级列表                                                                                | 非空、去空格后无空项、无重复；否则校验失败                                                                                           |
| 推理等级映射    | JSON Textarea，可继承                                                                           | 必须能通过 `EnumOptionSpec`（values + map）的完整性校验；与等级列表同源                                                              |
| 恢复推荐        | Dialog “恢复” → `editor.restore()`                                                              | 清当前草稿差异，不直接写盘；仍需保存提交                                                                                             |
| 新增模型        | “添加模型” → add dialog                                                                         | 校验通过且 `onAddModel` 成功后关闭；失败保留草稿与错误                                                                               |
| 编辑模型        | 行内铅笔 → edit dialog                                                                          | 提交时带 `basedOnRevision`；保存期间禁止 Esc/遮罩重开                                                                                |
| 启用/停用模型   | 行 Switch                                                                                       | `onSetPersonalModelEnabled(providerId, modelId, enabled)`；保存中 disabled                                                           |
| 测试模型        | 行内 Unplug → `onTestModel(providerId, modelId)`                                                | 先 flush 当前 provider 草稿；provider 未启用/模型 ID 空/无回调时 disabled；provider-unavailable、model-unavailable、message 分别展示 |
| 删除模型        | 行内垃圾桶，仅非 builtin                                                                        | `onDeletePersonalModel`；内置模型不显示删除                                                                                          |
| 模型排序        | 拖拽列表                                                                                        | `reorderPersonalModels(providerId, modelIds)`；失败只记录日志，不保留乐观顺序                                                        |
| provider 排序   | 侧栏拖拽                                                                                        | `saveDisplayOrder({providerIds})`；只重排可排序个人 provider                                                                         |

Connectivity gate：`resolveModelProviderConnectivityWorkspacePath` 只在存在本机 workspace/cwd 时给测试目标；远端激活时 `connectivityWorkspaceRequired=true`，没有本机目标就返回本地 unavailable，不拿远端 workspacePath 当本机 cwd。

## SET-SYNC Sync configuration

### `modelSmartConfig` page composition

[SyncConfigPage](../../../packages/ui/src/settings/SyncConfigPage.tsx) 由两个堆叠分区组成：

1. 模型智能配置：[ModelSmartConfigSection](../../../packages/ui/src/settings/ModelSmartConfigSection.tsx)。
2. GitHub 账号：[GithubAccountSection](../../../packages/ui/src/settings/GithubAccountSection.tsx)。

页面本身没有 `AppSettings` 可写字段；它是只读投影 + 显式动作入口。设置导航 label 使用 `settings.syncConfig.title`（“同步配置”），内部第一分区标题仍是 `settings.modelSmartConfig.title`。

### Model smart config: current controls/actions

| 控件 / 动作       | 真实端口                                   | 结果、异常与清理                                                                                                                                      |
| ----------------- | ------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| 本地路径          | 只读 Field `view.filePath`                 | 来自 service，不可在 UI 编辑；默认 `getAppConfigDir()/model-smart-config.json`                                                                        |
| 远端 URL          | 只读 Field `view.remoteUrl`                | 固定公开 gist raw 根，不可编辑；打开页面不联网                                                                                                        |
| “从远端仓库同步”  | `modelSmartConfigService.syncFromRemote()` | 取 index + 分片、校验、合并、`atomicWriteText` 写本地；成功后 `providerSettingsService.refresh("model-smart-config-sync")`；失败 toast 且本地文件不变 |
| “重新加载”        | `modelSmartConfigService.read()`           | 重新读本地文件；失败 toast，保留当前 view                                                                                                             |
| 规则标题展开/收起 | `Collapsible` 组件局部状态                 | 有规则才显示展开控件；展开状态不持久化；空/错误状态直接显示在标题下                                                                                   |
| 规则列表          | `view.entries` 只读                        | 展示 modelMatch/template/provider/model 及字段；不提供编辑                                                                                            |

持久化 owner：`IModelSmartConfigService`（host service）→ `providerConfigService` 读取合并后的规则快照；`model-smart-config.json` 唯一写入方是同步 service。UI 不维护第二份权威规则。

### Provider profile ↔ GitHub gist sync

这不是 `modelSmartConfig` 页面的一部分；动作位于 `ModelProviderSectionLayout` 顶部溢出菜单，与刷新/添加供应商同一行：[useProviderConfigSync](../../../packages/ui/src/settings/model-provider-section/useProviderConfigSync.ts)。

| 动作                   | 公开端口                                                           | 结果 / 失败                                                                                                                                   |
| ---------------------- | ------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------- |
| “上传到 GitHub”        | `providerSettingsService.syncConfigToGist({confirmSecretUpload?})` | 未登录返回 `not_authenticated`，不发网络；无变更返回 `unchanged`；疑似密钥先返回 `secret_warning`，确认后再传；成功写私有 gist + 元数据并刷新 |
| “从 GitHub 下载”       | `previewConfigFromGist()` → UI 计划                                | 先只读预览，不写文件；确认后 `applyConfigFromGist({strategy:"merge"                                                                           | "replace", expectedRemoteRevision, confirmReplace})` |
| merge 应用             | 同上                                                               | 远端同名覆盖，本地独有保留；模型规则按 `(providerId,modelId)` 覆盖式合并且幂等；本机 API Key 补回                                             |
| replace 应用           | 同上 + 二次确认勾选                                                | 供应商集合镜像远端，本地独有删除；仍需确认；本机同 provider 同 access 类型的 API Key 补回                                                     |
| 取消下载/密钥确认/还原 | 本地 dialog state                                                  | 只关闭当前确认，不写盘；不修改已生成的预览事实                                                                                                |
| 还原备份               | `listConfigSyncBackups()` / `restoreConfigSyncBackup({backupDir})` | 只接受已知备份；还原前再备份当前状态；整份覆盖需确认；不修改 gist 元数据；失败保持本地                                                        |
| “去登录”               | `onOpenSyncConfigSettings` → `modelSmartConfig`                    | 只是设置分区跳转；不伪造已登录状态                                                                                                            |

同步规则：API Key 永不出网（`stripProviderApiKey`）；下载时 `restoreLocalApiKey` 只对同 providerId、同 access 类型补回；远端 `settings.json` 在预览阶段校验；失败发生在首次写盘前，写盘失败用备份回滚；不做定时/自动同步；不触碰 builtin provider 配置、model-smart-config 或账号 credential。文件/元数据位置随 `getAppConfigDir()`（`dataBaseDir`）。

### GitHub account device flow

[GithubAccountSection](../../../packages/ui/src/settings/GithubAccountSection.tsx) + [githubAuthFlowModel](../../../packages/ui/src/settings/githubAuthFlowModel.ts)：

- 挂载时 `githubAuthService.getAccount()` 一次；有 token 但 GitHub API 不可达时保持 connected/unverified，不伪造账号名。
- “登录” → `beginDeviceAuth()`；成功展示 user code、自动 `platform.openExternal(verificationUri)`；`not_configured` / `device_flow_disabled` 不提供重试按钮；其它失败进入 error。
- 授权中可“重新打开浏览器”或“取消”；取消只停止本地轮询并回 idle，device code 在 host 侧无状态。
- 轮询用 setTimeout 链，interval 由 host 在 `slow_down` 时递增，UI 必须回传上次 interval；最多一条当前 deviceCode 的轮询链。没有独立的“Refresh account”按钮；刷新只在挂载。
- 终止态：`denied`、`expired`、`device_flow_disabled`、`error`、`reauth_required` 均停止轮询；渲染端时钟只驱动倒计时，不作为过期判据；迟到轮询结果在 reducer 中因 phase 变化被忽略。
- 已连接显示 name/login 或仅 connected；`signOut()` 成功后回 idle，失败 toast 且保持 connected。
- 凭据 owner：`GithubAuthService` 只通过 `credentialService` 写加密 `credentials.json`；token set key 为 `github:oauth:token_set`，legacy `github:oauth:access_token` 只作迁移读取；token 不写日志。
- 当前实现没有显式“登录请求 in-flight”按钮锁；双击登录可能发起两个 begin 请求，但 effect 以当前 `phase/deviceCode` 为依赖并清理旧 timer，只有当前 deviceCode 的链继续轮询。不能把它描述为跨 begin 的严格 single-flight。

## Compatibility, hidden entries and removed write surfaces

- `receivePreviewUpdates`：schema 字段仍在，默认 false；main autoUpdater 读取它决定 preview/stable，并在 `syncImmediateAppSettings` 收到该字段变化时刷新通道。设置页**没有**开关，也不恢复旧行。改通道只能改配置文件。
- 设置页引导卡/侧栏引导按钮：已删除；`CmdOrCtrl+Shift+O` 和首启/欢迎弹窗仍存在。不要因为本文件提“引导”就加回设置页入口。
- BigModel/Start Plan 默认 provider 导航：已移除；底层账号 provider、OAuth、套餐/购买链路仍在。模板选择器里的智谱模板是创建 API Key 自定义 provider 的快捷方式，不是恢复 preset 侧栏。
- `migration`：`SettingsSectionId` 成员但没有 BASE 注册；`MigrationSection` JSX 存在但被 `activeSectionMeta` 提前返回挡住。引导迁移和外部 Agent 导入 path 属于 ND42/auxiliary，不是设置页注册项。
- `computerUse`：hidden + capability `unavailable`；不恢复设置入口，不把占位桥当已启用。
- `workspaceFileSearch`：hidden；`.zcodeignore` 仍生效；不能删除规则读取/搜索范围逻辑。
- `automations`：Settings hidden；workspace main view 是当前入口；不要恢复设置侧栏。
- `plugins`：hidden compatibility ID → `plugin`；没有独立页面。
- `startPlanRecommendationDismissed`：由 `useStartPlanRecommendation` 写入，不在 General 控件表。
- `embeddedBrowserAllowInsecureCertificates`：General 不显示；它在 Browser section，且有启动/TLS scope 语义。
- `desktopZoomLevel`、`desktopWindowSize`、`recentProjects`、`lastWorkspaceSession`、`lastActiveTabIndex`、`lastActiveTaskByWorkspace`、`pendingPostUpdateReleaseNotes`、`skippedElectronUpdateVersions`、`settingsSyncFirstRunPromptHandled`、`zcodeEndpointOrigin`、`onboardingOccupation`、`proactiveSuggestionsEnabled` 等 schema 字段不是本组 General 可见控件；不能按接口字段反推 UI。
- `closeToTrayOnWindowsMigrationInitialized`、`messageStreamShowReasoningMigrationInitialized` 是迁移标记，不是用户控件。
- `receivePreviewUpdates`、旧 `plugins` section、旧设置页引导都不属于“当前可写入口”；读取兼容不能变成新 UI。

## Formal acceptance scenarios

所有场景都是正式合同设计，不是本轮已执行测试。合成 fixture 必须隔离 HOME、data root 和凭据目录，禁止真实用户数据、真实 token、内网地址；原生证据全部仍为 `missing-native-evidence`。

### SC-SET-01 Registry routing and aliases

- **Setup**：参数化 20 个 `settingsSections`、22 个 `settingSectionIds`、3 个 `settingsSectionGroups`、4 个 hidden、3 个 `THEME_MODES`；Web/Windows/macOS/Linux 平台布尔；正常 storage、拒绝 localStorage/sessionStorage、无 window；上次值 `plugins`/`skills`/`codePreview`/hidden/未知；pending section、usage tab、plugin tab/origin/scope、modelProviderId；已打开页事件。
- **Action**：逐键打开设置并点击导航；对每个 hidden key 直接 `setActiveSettingsSection` 和 pending 事件；对 `migration` 注入 pending；重复点击同一 section；返回 workspace/plugin store；触发 prompt-library leave guard 后取消/确认；刷新 `settingsSections`；逐个渲染/选择 Appearance 的三个主题 option。
- **Assertions**：20/22/3/4 与 17 visible 精确；`20 − 3` 的可见数核算成立（`plugins` 不在 BASE，不能再减）；组内顺序与成员精确；三组标题 key 与过滤后成员精确；`THEME_MODES` 精确为 `system`/`zai-dark`/`zai-light` 且顺序/标签可解析；平台布尔不复活 `computerUse`；`plugins→plugin` 且没有独立 handler；`skills→skill` 只在上次值与 pending 中；`codePreview→appearance` 只在 last-section；未知值删除/回落；显式 pending 优先于上次值且消费后不复活；事件清理 pending；hidden pending 回落当前 section，不显示隐藏项；`migration` 在 SettingsPage 无可见 meta、不得新增侧栏项；plugin/mcp/skill 同 section 重入重置 version，commands 无 version key；storage 拒绝不阻断导航；切区不撤销已提交设置/不停任务。
- **Required evidence**：`BASE_SETTINGS_SECTIONS`/`SettingsSectionId`/`HIDDEN_SETTINGS_SECTIONS`/`BASE_SETTINGS_SECTION_GROUPS`/`THEME_MODES` 的静态 AST 快照；`settingsNavigation` 单测（若新增）；真实 SettingsPage 组件/浏览器 storage + guard + theme option 断言；同平台 MyGo 焦点/重挂证据由 ND31/ND48 补。现有 `promptLibrarySettings.test.ts` 只断言 promptLibrary 注册、group/title、紧跟 commands、pending 接受与未知回落，不覆盖本场景全表。
- **Status**：source-reviewed；execution planned（未运行）。

### SC-SET-02 Client local preferences

- **Setup**：General 的 `localePreference`、`interfaceMode`、`notificationEnabled`、`notificationSoundEnabled`；system 语言、host resolve 慢/失败、固定→system→固定快速切换、禁用 localStorage、双窗口。
- **Action**：逐字段选择/切换；locale 依次 fixed → system → fixed；关闭总通知后尝试声音；重挂设置页；收到另一窗口 `state:interfaceMode`/`state:locale`。
- **Assertions**：只接受 locale 三值；最新 locale seq 生效且 `system` 语义保留；持久化失败不撤本地 UI；结构化 locale 广播不回环；interfaceMode 只改展示模式且旧 `general`/`concise` 归一 office；通知字段不伪装成 AppSettings；声音 disabled 时旧偏好仍保留；跨窗口收到后执行 setter 副作用但不回广播。
- **Required evidence**：IntlProvider/store/taskNotificationPreferences 的真实 callback 与合成 storage/broadcast fixture；ND07 通知平台证据另补。
- **Status**：source-reviewed；execution planned。

### SC-SET-03 Terminal and network drafts

- **Setup**：`terminalInheritSystemProfile`、`terminalFontFamily`、`integratedTerminalShell`（win32 gate）；`httpProxy`、`httpProxyNoProxy`、`httpProxyCaCertPath`；本机 shell option 列表、当前已选但列表中缺席的 option、未知 option、空串/空白/逗号脏值、写失败。
- **Action**：逐字段输入但不保存；Save/Enter；清空；auto/显式 shell 切换；切 section 卸载；本机/远端 workspace 交叉。
- **Assertions**：draft 不提前写；trim/逗号归一；dirty 门禁；空串由 normalize 删除旧字段；未知 shell noop；`auto` 清 override；已选失联 option 保留；只使用本机 systemService 枚举；成功后局部值与重启提示一致；失败不伪装已切换策略；远端 workspace 不提供本机 shell 列表。
- **Required evidence**：helper/page→settingService callback；`normalizeSettingsPatch` + schema + 合成 setting.json 断言；不需要真实网络；PTY/代理注入另由 ND07/ND23 验证。
- **Status**：source-reviewed；execution planned。

### SC-SET-04 Persisted switches and desktop effects

- **Setup**：逐键参数化 `nativeSearchEnhancementsEnabled`、`desktopChromiumHardwareAccelerationEnabled`、`autoDownloadAndInstallUpdates`、`closeToTrayOnWindows`、`keepAwakeWhileRunning`、`zcodeInteractionBehavior`、`askUserQuestionAutoResolutionEnabled`、`modelIoFullRetentionEnabled`、`messageStreamShowReasoning`、`messageStreamShowTodos`、`toolGroupingExploreEnabled`、`toolGroupingTerminalEnabled`、`toolGroupingChangesEnabled`、`taskAutoArchiveEnabled`、`taskAutoArchiveOlderThanDays`；desktop/Windows gates、多窗口、Agent/Bots 拒绝。
- **Action**：逐字段切开关/选项；读回；重启/平台 sync；对 Ask/IO 让一个 runtime 同步失败；把归档天数设为 1/365 与 UI 四值；切换总通知关。
- **Assertions**：每个字段只经过表中的 D/H 端口，不写无关字段；Ask/IO 盘成功但同步失败仍报告失败且不回滚；runtime preferences 广播只含这两个字段；close-to-tray 只改 main close 行为、不等于 quit；keep-awake 启停真实 blocker；硬件加速只在下一次启动生效；auto-update 本页不调用平台 setter；归档天数持久域 1..365 与 UI 3/7/14/30 区分；sound 依赖通知总开关；关闭开关不立即 purge；D 回调失败无成功局部投影。
- **Required evidence**：字段 callback + patch schema + 合成 settings/Agent/Bots/broadcast/main 记录；ND07 原生副作用、ND38 归档真实服务另验。
- **Status**：source-reviewed；execution planned。

### SC-SET-05 Data directory transaction

- **Setup**：隔离合成 home/source/target；Windows 安装目录禁区；复制/rename 故障；源=目标；源无 memories；目标已有冲突文件；Browse 取消。
- **Action**：Browse 取消/选择；Save；复制失败/成功；切区/重挂/重启；与清数据 quiescence 竞争；直接 RPC 传 whitespace/空串。
- **Assertions**：Browse 只改草稿不复制；Input 只读；dirty 且非 picking/saving 才可 Save；home→空串→service undefined；先 copy 再写定位字段，失败不改成功路径；非法安装目录在 service 层拒绝；`setting.json` 不被复制；memories 源缺失跳过；成功需重启，旧数据不按 UI 猜测 move；quiescence 等待真实队列终点。
- **Required evidence**：DataBaseDirControl callback、`settingService.updateDataBaseDir`、`copyDataDirectory` 的合成磁盘结果与 finally 清理；原生目录对话框由 ND06/ND07 补。
- **Status**：source-reviewed；execution planned。

### SC-SET-06 Git commit model override

- **Setup**：本地 `modelSelectionView` ready/unavailable；合法完整 provider/model；`inherit`；非法 encoded value；内置/账号模型候选。
- **Action**：选择固定模型；选择“跟随当前会话”；生成 Git 提交信息；切换会话模型；重挂设置页。
- **Assertions**：只写 `gitCommitMessageModelSelection`；`inherit` 写 `null` 而非被 RPC 吞掉的 `undefined`；固定模型与会话模型不串写；候选未 ready 时 disabled；非法 decode noop；解析顺序由 Git 服务证据决定，不由本控件推断。
- **Required evidence**：`GitCommitMessageModelRow.handleValueChange`、Git 提交模型公开服务和合成候选 scope 断言；现有 `gitCommitMessageModel.browser.test.ts` 存在但本轮未运行，不能外推本场景。
- **Status**：source-reviewed；execution planned。

### SC-SET-07 Appearance and legacy display values

- **Setup**：7 字段；旧 `light`/`dark`；system media 变化；异常 number/draft；storage 拒绝；双窗口；code preview 10 个主题选项。
- **Action**：逐字段 change；字号 blur/Enter/Escape/空值；theme 切 system 再 fixed；code light/dark/line/wrap/font 变化；接收另一窗口 theme/font 广播。
- **Assertions**：theme 归一 Zai、system listener 切换时解除；`uiFontSizePx` 与 code 12–20 分开，只改 `--ui-font-size`；code 对象 merge 不丢子字段；广播只四字段且无回环；预览卡只读；未提交 draft 卸载丢弃；已提交 localStorage 不回滚；页面关闭不声称释放全应用 store listener。
- **Required evidence**：真实 FontSizeInput/store/theme/code callback 与组件 fixture；ND03 原生视觉/IME/DPI/辅助技术证据仍缺。
- **Status**：source-reviewed；execution planned。

### SC-SET-08 Shortcut overrides and recording

- **Setup**：24 个命令、2 个隐藏命令、22 个可见行；平台默认/override；冲突 reserved/occupied；同命令重复；Web menu 通道；IME/组合键；搜索武装与录制互斥。
- **Action**：文本搜索；按组合键搜索；替换每条绑定；未分配录第一条；清空全部；录制态 Escape/Backspace；冲突抢绑；全部恢复；切区/卸载。
- **Assertions**：隐藏命令仍在 effective/冲突表但不显示；替换只改目标条；未分配走第一条；清空写显式空数组不回退默认；Backspace 恢复默认在冲突时拒绝；reserved 无确认、occupied 需确认；Web menu 命令不能录制/清空但默认键仍被回退监听消费；keyup/listener/录制独占在卸载时清理；保存并发只允许一个；失败不乐观覆盖；成功后 main 重建菜单并通知所有窗口。
- **Required evidence**：ShortcutSettingsSection/bindings/conflicts/useShortcutRecording/useShortcutKeySearch 的真实 callback 与新增 fixture；当前没有发现专门的设置快捷键测试文件，不能声称已有覆盖；ND12 原生键位/IME 证据另补。
- **Status**：source-reviewed；execution planned。

### SC-SET-09 Provider navigation and CRUD

- **Setup**：Local provider service；空列表、一个/多个 custom、模板列表、loading、load error；active remote workspace；pending target 已知 coding-plan id/未知 id；provider order。
- **Action**：打开 modelProvider；点侧栏项；Add provider → template/custom → create；rename；enable/disable；delete 确认/取消；拖拽 provider 排序；refresh/retry；状态行“去登录”；切换 section。
- **Assertions**：侧栏只出现 custom 组；空组不渲染标题且右侧空态；loading 与空态分开；load error 可重试；选中项失效回落第一张卡片；没有 BigModel/Start Plan preset 入口；模板选择器仍能创建模板 provider；create 完成后等列表可见再选中；删除确认后卸载 cleanup 不复活；排序写 display order；失败真实反馈；provider 配置只走本地 Host，不随 remote workspace 写。
- **Required evidence**：navigation hook/form/hook/service/file callback；合成 provider CRUD/ordering fixture；现有 browser API-format fixture 不是 CRUD 测试且未运行。
- **Status**：source-reviewed；execution planned。

### SC-SET-10 Provider fields, models and connectivity

- **Setup**：4 种 API 格式；已配置 URL/Key/headers；空配置；继承与个人 overlay；合法/非法模型字段；recommended/fixed；本地 connectivity 目标缺失；remote active workspace；provider/model 不可用。
- **Action**：逐字段编辑并 blur/idle/Enter/Save；改 API 格式；改 URL；改 Key；rename；add/edit/enable/delete/reorder model；restore recommended；Test；连续保存/旧 revision 返回。
- **Assertions**：每种格式只改 `api.type`，保留 URL/Key/headers；URL 归一不破坏合法路径；个人 overlay 稀疏，未编辑字段不物化；模型 ID/contextWindow/maxOutput/inputFormat/reasoning 校验按函数体；text 不可取消；reasoning map 完整；builtin 模型不可删/ID 只读；测试先 flush 草稿并使用正式 providerId/modelId；无本地 cwd 时 fail-closed，不改当前会话或远端 scope；旧 revision/旧 service 结果不覆盖新 view；Key 不进日志/fixture。
- **Required evidence**：`modelProviderApiFormat.test.ts` 的纯函数断言（4 格式顺序/标签/sparse save/reload）与 `modelProviderApiFormat.browser.test.ts`（存在，需要 Chrome，本轮未运行）；新增组件 fixture 覆盖 model dialog 校验；合成 provider service revision/旧 Environment 断言。
- **Status**：source-reviewed；execution planned。

### SC-SET-11 Provider compatibility, empty and failure states

- **Setup**：无 custom；首屏慢；load error；旧 preset/plan 配置仍存在；pending target 指向内置/未知；account provider 存在；active remote workspace。
- **Action**：首帧打开；refresh 慢/失败；unknown target；known builtin target；切区；点 provider 配置同步的 Go login。
- **Assertions**：不恢复 hidden preset/plan 写入口，但既有配置读取/账号执行保留；未知 target 被消费并显示真实不可用；known builtin 回落第一张 custom；空侧栏显示空态不转圈；load error 可重试；UI pending/selected 与 service 权威不同 owner；本地 provider 事实源与执行 workspace 分离；不把远端 workspace 当作本机 provider 配置。
- **Required evidence**：useModelProviderNavigation/ModelProviderSection/service 版本/取消/cleanup 源码与 fixture；隐藏账号内部见 auxiliary。
- **Status**：source-reviewed；execution planned。

### SC-SET-12 Sync page and model smart config

- **Setup**：service 缺失；本地文件缺失/合法/损坏；远端 404/非法 JSON/超时/超限；打开页面；规则列表长列表；provider refresh 失败。
- **Action**：打开 modelSmartConfig；读路径/URL；点 sync；点 reload；展开/收起规则；切区/卸载；同步中再点。
- **Assertions**：打开不联网；路径/URL 只读；service 缺失显示 unavailable；sync 成功才原子写本地并刷新 provider；失败保留本地 view/file；reload 只读；规则明细默认收起且不持久化；空/错误状态直接显示；没有 AppSettings 可写字段；本地规则 owner 不写远端 home。
- **Required evidence**：ModelSmartConfigSection/IModelSmartConfigService/`modelSmartConfigService` 与 `model-smart-config.json` 合成 fixture；现有 `packages/services/test/modelSmartConfig.test.ts` 存在但未运行。
- **Status**：source-reviewed；execution planned。

### SC-SET-13 Provider profile gist sync

- **Setup**：未登录/已登录；无 gistId/有 gistId；本机无变更/有变更；疑似密钥；远端新增/修改/删除；revision 冲突；merge/replace；备份列表/非法备份；本机与远端同 provider 的 API Key。
- **Action**：upload；download preview；merge apply；replace 未确认/确认；cancel preview；secret warning 取消/确认；restore 选择/取消/确认；Go login；刷新/模型变更期间再点。
- **Assertions**：未登录不发网络；未变化返回 unchanged 且零网络；上传文件不含 apiKey；merge 保留本地独有、规则合并幂等；replace 需 `confirmReplace` 且镜像远端；两种策略都补回本机同类型 Key；远端 `settings.json` 在预览阶段拒绝；revision 冲突/超限/非法远端零写；备份还原走唯一写路径并再次备份；不自动同步、不碰 builtin/model-smart/credential；只使用 Local Host。
- **Required evidence**：`providerConfigSyncModel.test.ts`、`providerConfigSync.test.ts` 与 config-sync 共享测试（存在，未运行）；UI dialog/callback 源码；合成 fetch/credential，不访问真实 GitHub。
- **Status**：source-reviewed；execution planned。

### SC-SET-14 GitHub device flow lifecycle

- **Setup**：未登录、已保存 credential、远端失效；`not_configured`、`device_flow_disabled`、pending、slow_down、expired、denied、error、reauth_required、connected-without-login；双点击；组件卸载；网络中断。
- **Action**：打开页面自动读账号；Sign in；查看并手动复制 user code（源码是 `select-all` 文本，没有专门复制按钮）；Reopen browser；Cancel；轮询 pending/slow_down；签出；卸载/重挂；让 signOut 失败。
- **Assertions**：只有一条当前 deviceCode 的轮询链；interval 回传并递进；渲染端不自行判过期；取消/迟到结果不覆盖新状态；终止态停止轮询；没有 Refresh account 按钮；已连接无 login 时不伪造账号名；signOut 失败保持 connected；token 只走 credential service 加密存储，legacy key 只读，不写日志；不把缓存展示当在线认证；不发真实 GitHub 请求（fixture）。
- **Required evidence**：本轮已运行 `githubAuthFlowModel.test.ts` 与 `credentialDeleteIf.test.ts` 的局部状态机/compare-delete 断言，范围见 [validation.md](validation.md)；`githubAuth.test.ts`、`githubTokenProvider.test.ts` 和 GithubAccountSection 完整组件状态 fixture 未执行；ND33/ND06 原生凭据隔离仍 planned。
- **Status**：source-reviewed；execution planned。

## Existing test and evidence boundaries

已核实的测试入口与断言范围：本轮已运行 `promptLibrarySettings`、`modelProviderApiFormat`、`githubAuthFlowModel` 与 `credentialDeleteIf` 的局部断言，其他专项及全部 browser/native 设置场景未执行；真实结果见 [validation.md](validation.md)。

- [promptLibrarySettings.test.ts](../../../packages/ui/test/promptLibrarySettings.test.ts)：注册 `promptLibrary` 的 group/title、紧跟 `commands`、`SETTINGS_SECTIONS` 包含、pending 接受、未知 id 回落；不是全部注册表测试。
- [modelProviderApiFormat.test.ts](../../../packages/ui/test/modelProviderApiFormat.test.ts)：4 种 API 格式顺序和标签、只写 `api.type`、保留 URL/Key/headers、重读无幽灵保存。
- [modelProviderApiFormat.browser.test.ts](../../../packages/ui/test/modelProviderApiFormat.browser.test.ts)：真实组件/Chrome fixture，缺少浏览器时 skip；本轮未运行。
- [githubAuthFlowModel.test.ts](../../../packages/ui/test/githubAuthFlowModel.test.ts)：状态迁移、slow_down 间隔、终止态、取消/迟到、reauth、账号名。
- `packages/services/test/providerConfigSyncModel.test.ts`、`providerConfigSync.test.ts`、`configSync*.test.ts`、`githubAuth.test.ts`、`githubTokenProvider.test.ts`、`modelSmartConfig.test.ts`、`credentialDeleteIf.test.ts`：服务/纯函数层存在，范围和是否通过需单独执行。
- 未发现专门的 Settings 注册总数、SettingsPage routing、ShortcutSettingsSection 或 General/Appearance 组件行为测试；不能把上述文件存在扩展为这些场景已覆盖。

本轮已实际执行的相关验证入口（结果与参数化文件清单见 validation）：

```bash
pnpm typecheck
pnpm lint
node scripts/test-desktop-regressions.mjs --list
TSX_TSCONFIG_PATH=packages/ui/tsconfig.test.json node --import tsx --experimental-test-module-mocks --test --test-concurrency=1 packages/ui/test/promptLibrarySettings.test.ts
```

服务侧纯函数/临时文件测试需按目标包 `tsconfig.test.json` 设置 `TSX_TSCONFIG_PATH` 后逐个运行；涉及 GitHub/网络/真实凭据的用例必须先确认使用 fixture、临时 HOME/data root，并在 finally 清理。任何上述命令通过只证明对应断言范围，不证明 MyGo 原生 UI、焦点、IME、DPI、无障碍或真正跨窗口广播通过。
