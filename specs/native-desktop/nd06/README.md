# ND06：双版本身份、数据隔离与兼容

**状态：已完成（2026-12-01）。** 依赖 ND00、ND02。本任务固定原生版的应用身份、根布局、单实例与深链归属，实现原版根只读探测与显式内容导入（副本、校验、回滚、取消）；原版历史库/凭据/设置 schema 的导入按证据延期，见「未完成与延期」。验证结果：`pnpm native:test` / `native:vet` / `native:fmt-check` / `architecture:check --changed` 全部通过（Windows x64）。

## 目标

1. 固定原生版应用身份：应用名、AppID、可执行名、用户数据根、缓存根、更新通道与深链 scheme，且不与原版 `ZCode` 共享任何一项。
2. 固定根布局与所有者：启动定位设置、数据根、用户数据（UI 布局/草稿）、缓存、项目 workspace 各自独立，不合并为单一根。
3. 单实例按「身份 + 用户数据根」判定；原生版与原版可并排运行，互不激活、互不劫持登录/更新/深链。
4. 原版根只读探测：识别原版数据根、内容规模、SQLite schema 版本，不写原版目录。
5. 显式导入：对可迁移的用户内容做独立副本，带清单、SHA-256 校验、冲突不覆盖、失败/取消回滚；原版目录始终保持只读。
6. 普通 workspace 与 Git 继续使用用户选定的同一工作路径；身份隔离不伪造第二套项目路径。

## 非目标

- 不实现原生设置 UI、登录、更新通道的联网接线（ND31–ND33、ND49）。
- 不实现原版 SQLite 历史库迁移与 schema 升级（依赖原生会话读取器，ND15；Node 迁移随 ND31）。
- 不导入凭据、登录态、`v2/setting.json` 与 `cli/config.json` 的混合配置（schema 未定，见延期项）。
- 不改 `main`/`ZCode-classic`，不改原版 Electron 构建、安装器与发行流程。

## 一、已核实的事实（写此规格的依据）

| #   | 事实                                                                                                                                            | 证据                                                                                                       |
| --- | ----------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| 1   | 原版生产身份：`appId=dev.zcode.app`、`productName=ZCode`、Linux 可执行/包名 `zcode`；Preview 身份独立为 `dev.zcode.app.preview`/`ZCode Preview` | `packages/desktop/electron-builder.config.js:456`；`packages/desktop/scripts/desktop-product-identity.mjs` |
| 2   | 原版 Electron `userData` 为 `<appData>/<runtimeApplicationName>`，`sessionData` 为 `<userData>/session`                                         | `packages/desktop/src/main/desktopRuntimeEnv.ts:71-80`；`index.ts:280`                                     |
| 3   | 原版启动早期只从固定位置 `~/.zcode/v2/setting.json` 读取 `dataBaseDir`                                                                          | `packages/desktop/src/main/desktopDataBaseDirBootstrap.ts:7-50`                                            |
| 4   | 原版数据根为 `<dataBaseDir>/.zcode`，优先级 `setDataBaseDir > ZCODE_DATA_BASE_DIR > homedir()`                                                  | `packages/services/src/paths.ts:9-44`                                                                      |
| 5   | 候选根固定为「家目录根永远存在 + 自定义数据根（仅当 ≠ 家目录）」                                                                                | `packages/services/src/storage/adapters/rootsResolver.ts`                                                  |
| 6   | 设置固定在 `~/.zcode/v2/setting.json`；记忆跟随数据根 `<dataBaseDir>/.zcode/cli/memories/projects`                                              | `specs/memory-data-root-continuity.md`；`memoryService.ts`                                                 |
| 7   | 原版任务索引为 `<data root>/v2/tasks-index.sqlite`，会话库为 `<data root>/cli/db/db.sqlite`                                                     | `packages/services/src/paths.ts:196`；`storage/domain/storageCatalog.ts:55-56`                             |
| 8   | 原版深链 scheme 为 `zcode`；单实例由 Electron `requestSingleInstanceLock` 保证                                                                  | `desktopOAuthDeepLink.ts:405`；`packages/desktop/src/main/index.ts:1952`                                   |
| 9   | 用户级记忆、技能、子代理分别是 `<data root>/cli/memories/projects`、`<data root>/skills`、`<data root>/agents`                                  | `memoryService.ts`；`skillsService.ts:84`；`subagentStorage.ts:20`                                         |

### 1.1 身份对照

| 维度         | 原版 ZCode                   | 原生 ZCode Native                               | 隔离规则                     |
| ------------ | ---------------------------- | ----------------------------------------------- | ---------------------------- |
| AppID        | `dev.zcode.app`              | `dev.zcode.native`                              | 安装/注册项不同              |
| 产品名       | `ZCode`                      | `ZCode Native`                                  | 单实例与窗口类名不同         |
| 可执行名     | `zcode`                      | `zcode-native`                                  | 安装目录与 PATH 入口不同     |
| 深链 scheme  | `zcode`                      | `zcode-native`                                  | 原生版不注册 `zcode`         |
| 更新通道     | 生产/Preview 由原版发行决定  | `native`（Preview 为 `native-preview`）         | 不共用原版 feed              |
| 用户数据根   | `<appData>/ZCode`            | `<appData>/ZCode Native`                        | UI 布局/草稿/锁各自独立      |
| 缓存根       | Electron 默认（随 userData） | `<localAppData>/ZCode Native/Cache`（平台对应） | 不共用缓存目录               |
| 启动定位设置 | `~/.zcode/v2/setting.json`   | `~/.zcode-native/v2/setting.json`               | 各自只读自己的 `dataBaseDir` |
| 数据根       | `<dataBaseDir>/.zcode`       | `<dataBaseDir>/.zcode-native`                   | 同盘并存，目录名不同         |
| 单实例锁     | Electron SingletonLock       | `<userData>/instance.lock`                      | 锁路径由身份决定，互不冲突   |

## 二、根布局与所有者

```
home Dir
├── .zcode/                     # 原版根（只读；导入源）
│   └── v2/setting.json         # 原版 dataBaseDir 指针
└── .zcode-native/              # 原生固定启动根（bootstrap）
    └── v2/setting.json         # 仅 bootstrap 关键字段（dataBaseDir）

<dataBaseDir>（默认 homeDir，可由原生设置覆盖）
├── .zcode/                     # 原版数据根（只读）
└── .zcode-native/              # 原生数据根（唯一写入所有者：native services）
    ├── v2/                     # 设置、任务索引
    ├── cli/                    # db/log/rollout/记忆/插件/编译缓存
    ├── workspace/default/      # 非项目会话共享工作目录
    ├── skills/ agents/         # 用户级技能与子代理
    ├── imports/                # 导入批次清单与暂存
    └── feedback/ export-log/ git-checkpoint-index/

<appData>/ZCode Native/         # 原生用户数据根（UI 布局、草稿、session、instance.lock）
<localAppData>/ZCode Native/    # 原生缓存根
用户选定的 workspace 路径        # 项目文件与 Git，两版共用，不复制、不改写
```

所有者规则：

- 原生数据根只由原生进程写入；原版根只读，任何导入路径都必须经过 `contracts.ValidateImportPlan` 的越界校验。
- 固定启动根只存 `dataBaseDir` 指针等启动必需字段；不得把完整设置写回固定根。
- UI 布局/草稿属于用户数据根，不进数据根；缓存属于缓存根，不作为任何业务事实来源。
- 数据根、用户数据根、缓存根三者不得相等或互相嵌套，解析时直接报错。

## 三、导入合同

### 3.1 可迁移内容

| Artifact   | 源（相对原版数据根）              | 目标（相对原生数据根）  | 类型      | 状态                          |
| ---------- | --------------------------------- | ----------------------- | --------- | ----------------------------- |
| `memories` | `cli/memories/projects`           | `cli/memories/projects` | 目录      | 可导入                        |
| `skills`   | `skills`                          | `skills`                | 目录      | 可导入                        |
| `agents`   | `agents`                          | `agents`                | 目录      | 可导入                        |
| `history`  | `v2/tasks-index.sqlite`、`cli/db` | 同相对路径              | 文件/目录 | 仅只读盘点，导入延期 ND15     |
| `settings` | `v2/setting.json`                 | —                       | 文件      | 延期 ND31（含凭据，禁止导入） |
| `commands` | `cli/config.json`                 | —                       | 文件      | 延期 ND31（混合配置 schema）  |

### 3.2 计划与执行

```mermaid
sequenceDiagram
    participant U as 用户
    participant P as Importer.Plan
    participant S as 原版根(只读)
    participant N as 原生数据根
    U->>P: 选择 artifacts + 冲突策略(skip/fail)
    P->>S: 遍历源文件(只读) + 存在性检查
    P-->>U: ImportPlan(条目/冲突/警告)；越界或源根不合法即失败
    U->>N: Execute(ctx, plan)
    N->>N: 创建 imports/<batchId>/ 暂存
    N->>N: 逐文件复制 + SHA-256 记录 + 复核
    N->>N: 写 manifest.json（来源、条目、哈希、策略）
    N->>N: 提交：目标 O_CREATE|O_EXCL 创建，绝不覆盖
    alt 冲突跳过
        N-->>U: 跳过条目记入 Skipped
    else 任何错误/取消
        N->>N: 逆序删除本批次新建文件与空目录
        N-->>U: 返回错误 + 回滚结果（残留路径如实列出）
    end
```

硬性规则：

1. 源根必须是 basename 为 `.zcode` 的原版根，且不得与任何原生根重叠；目标必须是原生数据根内的路径。
2. 任何文件都不覆盖：目标已存在按冲突处理，默认 `fail`，可显式选择 `skip`。
3. 先写暂存目录并复核 SHA-256，再提交到目标；提交同样使用独占创建。
4. 取消或失败必须回滚本批次新建的文件；绝不删除导入前已存在的文件或目录。
5. 导入过程只读源目录（`O_RDONLY`），跳过符号链接，记录警告。
6. 批次清单 `imports/<batchId>.manifest.json` 保留来源根、条目哈希与策略，供审计与重复导入判断。

## 四、单实例与深链

- 锁文件：`<userData>/instance.lock`，内容为 `{appId, pid, startedAt}`；获取方式为独占创建。
- 锁已存在时读取持有者：进程仍存活则拒绝启动并返回 `ErrInstanceLocked`；进程已退出则清理陈旧锁后重试一次。
- 原生版只注册 `zcode-native` scheme；原版 `zcode` 与 `zcode://` 保持不变，不因原生版安装而改变默认处理者。
- 同一 dataBaseDir 下两版可并排运行：锁路径、scheme、AppID、数据根目录名均不同。

## 五、验收场景

1. 默认环境：原生根解析为 `~/.zcode-native`，数据根 `~/.zcode-native` 与用户数据根 `%APPDATA%/ZCode Native` 互不嵌套。
2. 原生 bootstrap 写入 `dataBaseDir=D:\ZCode\data` → 数据根变为 `D:\ZCode\data\.zcode-native`；固定启动根仍在家目录，且不读取原版 `~/.zcode` 的指针。
3. 原版根探测：只读列出家目录根与自定义根、内容计数、SQLite 头部与 `user_version`；原版目录无任何写入。
4. 导入 `memories`+`skills`：成功条目哈希一致；manifest 记录完整；重复导入全部判定为冲突。
5. 冲突策略 `fail`：存在任意目标文件时执行失败且不创建任何目标文件；`skip` 时只导入非冲突文件，冲突条目进入 `Skipped`。
6. 导入中取消：返回 `context.Canceled`，本批次新建文件被删除，导入前已有文件保持不变。
7. 源根伪造（非 `.zcode`、位于原生根内、指向数据根自身）→ 计划阶段拒绝。
8. 单实例：同身份第二次获取锁失败并给出持有者 PID；释放后可再次获取；陈旧锁（进程已退出）被清理。
9. 身份隔离：原生身份与 `ClassicIdentity()` 的 AppID、产品名、scheme、锁名、根路径全部不同。

## 六、未完成与延期（如实登记）

- **历史库导入未实现**：`v2/tasks-index.sqlite` 与 `cli/db` 只做只读盘点（含 SQLite `user_version`），迁移需要原生会话读取器（ND15）与关闭原版后的静止快照，本轮不复制运行中的数据库。
- **凭据与设置不导入**：原生登录/设置 schema 未定（ND31），导入会带来登录劫持与密钥共享风险；`v2/setting.json`、`cli/config.json` 明确禁止导入。
- **更新通道与深链注册未接线**：身份值已固定，实际 feed 与协议注册属发行任务（ND49）与平台任务（ND07）。
- **安装器与 Windows AppUserModelID 未实现**：ND49。
- 原生 UI 尚未消费这些根（无产品 UI），本任务的验证为 Go 合同/文件系统/进程锁层面。

## 七、验证

```bash
pnpm native:test          # 合同、根解析、探测、导入、回滚、单实例锁
pnpm native:vet
pnpm native:fmt-check
pnpm architecture:check --changed
pnpm typecheck && pnpm lint
```

Windows x64 为本轮实测平台；路径比较与锁存活检测含 Windows 专用实现（`syscall.OpenProcess`/`GetExitCodeProcess`）。

## 八、证据

- 身份与 AppID：[electron-builder 配置](../../../packages/desktop/electron-builder.config.js)、[产品身份脚本](../../../packages/desktop/scripts/desktop-product-identity.mjs)
- 数据根规则：[paths.ts](../../../packages/services/src/paths.ts)、[rootsResolver.ts](../../../packages/services/src/storage/adapters/rootsResolver.ts)、[记忆根连续性](../../memory-data-root-continuity.md)
- 启动定位与 userData：[desktopDataBaseDirBootstrap.ts](../../../packages/desktop/src/main/desktopDataBaseDirBootstrap.ts)、[desktopRuntimeEnv.ts](../../../packages/desktop/src/main/desktopRuntimeEnv.ts)
- 深链与原版单实例：[desktopOAuthDeepLink.ts](../../../packages/desktop/src/main/desktopOAuthDeepLink.ts)、[main/index.ts](../../../packages/desktop/src/main/index.ts)
- 实现：[contracts/identity.go](../../../apps/zcode-native/internal/contracts/identity.go)、[contracts/import.go](../../../apps/zcode-native/internal/contracts/import.go)、[platform/roots_resolve.go](../../../apps/zcode-native/internal/platform/roots_resolve.go)、[platform/legacy_probe.go](../../../apps/zcode-native/internal/platform/legacy_probe.go)、[platform/import_exec.go](../../../apps/zcode-native/internal/platform/import_exec.go)、[platform/instance_lock.go](../../../apps/zcode-native/internal/platform/instance_lock.go)
