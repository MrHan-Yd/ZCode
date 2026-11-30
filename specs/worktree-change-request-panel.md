# Worktree 会话与变更请求面板（测试版）

## 背景

DSH 的 `@deepseek-ai/dsh-experimental-forge-bundle` 为 Git 仓库中的 Session 提供两件事：会话跑在独立 worktree 中，以及一个展示分支 / PR / checks / reviews 的变更请求面板。ZCode 的插件体系是自研 manifest 模型，无法加载 Cordis bundle，因此这里以原生能力复刻主路径，作为可演示的测试版。

参考实现：`@deepseek-ai/dsh-experimental-forge-bundle`（MIT，`deepseek-harness` 的 `packages/experimental/forge-bundle`）。本仓库不引入其依赖，也不实现 Cordis/DSH 兼容层。

## 当前状态

用户入口当前通过 `packages/ui/src/lib/experimentalWorktreeChangeRequest.ts` 的 `WORKTREE_CHANGE_REQUEST_ENABLED = false` 隐藏：composer 不渲染 Worktree 开关，标题栏不渲染变更请求入口，侧栏残留 tab 不参与可见性并在状态恢复时丢弃。实现、协议与后端服务保留，后续把开关改为 `true` 即可恢复。

## 产品规则

1. **Worktree 只作用于新会话的草稿态**。已存在的会话不迁移目录；切换会话不改变 worktree。
2. **Worktree 是会话运行目录，不是 workspace 身份**。`workspaceId` / `workspaceKey` / `workspaceIdentity` 始终是仓库根；只有 Agent 运行时的 `workingDirectory` 指向 worktree。禁止把 worktree 路径写进 `workspaceId`，否则会拉起另一个 CLI 进程和另一套 workspace 身份。
3. **创建时机**：用户打开 Worktree 开关并发送首条消息时，由 UI 先调用 `gitWorktreeService.create`，成功后才派发 `createSession`；失败则中止发送、保留草稿并显示错误。不产生孤儿 worktree 或半创建会话。
4. **目录与分支**：默认目录 `~/.zcode/worktrees/<repo-hash>/<slug>`，分支名 `zcode/<yyyyMMdd-HHmmss>`，从当前 HEAD 创建。目录已存在、分支冲突或权限失败时返回稳定错误码，不覆盖任何已有目录。
5. **不复制未提交改动**：worktree 从 HEAD 创建，未提交改动不出现在新会话中。UI 必须说明这一点。MVP 不自动删除 worktree。
6. **冷恢复保持 cwd**：创建会话时把 worktree 路径持久化为 `session_entry` 的 `runtime/working_directory`。恢复时若目录仍存在则继续使用；不存在则回退仓库根并给出告警，不阻塞会话。
7. **变更请求面板只读**：优先使用 ZCode 已登录的 GitHub 账号直接调用 GitHub GraphQL API（`owner/repo` 从 git `origin` 解析）；没有账号或调用失败时，回退到 Host 的 `gh` CLI。不创建、合并或编辑 PR。两种数据源都不可用时降级为「只显示分支 + 提示」，不阻塞会话。
8. **远程边界**：GitHub API 与 `gh` 都注册在每个 workspace Host 上，随 workspace 走；远程 workspace 使用远端机器的凭据与命令，不把远端路径拿到本机查询。`gitWorktreeService` 同样随 workspace Host 走：远程 workspace 的 worktree 创建在远端机器上，返回远端路径。
9. **面板可见性**：只有活动会话的 cwd 位于 Git 仓库时才渲染头部入口；非 Git 会话不显示。侧栏 tab 按 `workspaceKey` 隔离。
10. **文件树与 Git 面板不跟随 worktree**（MVP 已知限制）：工作区文件树、Git 面板仍以仓库根为根；面板需显式展示会话 worktree 路径与分支。

## 状态所有者

| 状态 | 所有者 | 说明 |
| --- | --- | --- |
| 草稿 Worktree 开关 | `useDraftConfigControl` / `composerDraftStore` | UI 唯一；只影响下一次创建 |
| worktree 实体与分支 | `IGitWorktreeService` | git 是唯一真源；路径计算也在服务内 |
| 会话运行目录 | CLI `runtimeConfig.workingDirectory` | 创建时写入；`session_entry` 持久化后作为恢复唯一来源 |
| 路由与身份 key | `workspaceIdentity?.trim() \|\| workspacePath` | 保持仓库根，不因 worktree 改变 |
| PR / checks / reviews | `IGithubChangeRequestService` | 只读查询；UI store 仅是展示缓存，不构成第二真源 |

数据流：

```
draft(toggle) ──send──▶ gitWorktreeService.create
                          │ 成功 path
                          ▼
                   createSession { workspaceId: repoRoot, workingDirectory: worktree }
                          ▼
                   CLI record.runtimeConfig { workingDirectory: worktree, workspacePath: repoRoot }
                          ▼
                   AgentRuntime cwd / workspaceRoot = worktree
                          ▼
                   session_entry[runtime/working_directory] = worktree

header button ─▶ side pane tab ─▶ useGithubChangeRequest ─▶ IGithubChangeRequestService
                                                              ├─ GitHub GraphQL API（ZCode 账号 token）
                                                              └─ gh pr list --json（兜底）
```

## 接口

### Git worktree

```ts
interface GitWorktreeInfo {
  path: string;
  head: string | null;
  branch: string | null;
  isDetached: boolean;
  isMain: boolean;
  isPrunable: boolean;
}

type GitWorktreeFailureCode =
  | "git-unavailable"
  | "not-repository"
  | "path-already-exists"
  | "branch-already-exists"
  | "invalid-path"
  | "command-failed";

interface GitWorktreeSuggestion {
  path: string;
  branchName: string;
}

interface GitWorktreeCreateRequest extends GitRepositoryRequest {
  path?: string;
  branchName?: string;
  startPoint?: string;
}

type GitWorktreeCreateResult =
  | { ok: true; worktree: GitWorktreeInfo; branchName: string; path: string }
  | { ok: false; code: GitWorktreeFailureCode; message: string };

interface IGitWorktreeService {
  suggest(params: GitRepositoryRequest): Promise<GitWorktreeSuggestion>;
  list(params: GitRepositoryRequest): Promise<GitWorktreeInfo[]>;
  create(params: GitWorktreeCreateRequest): Promise<GitWorktreeCreateResult>;
  remove(params: GitWorktreeRemoveRequest): Promise<GitWorktreeMutationResult>;
  prune(params: GitRepositoryRequest): Promise<GitWorktreeMutationResult>;
}
```

### 会话 cwd

```ts
// v4 createSession payload 新增可选字段
workingDirectory?: string;
```

- 缺省时行为不变：`workingDirectory = workspacePath`。
- `createRecord` 写入 `runtimeConfig.workingDirectory = params.workingDirectory ?? workspace.workspacePath`。
- `events.ts` 在首次持久化时写 `session_entry`：`type = "runtime/working_directory"`，`data = { workingDirectory }`。
- 恢复时读取该 entry 并校验目录存在；缺失回退仓库根。

### 变更请求

```ts
interface GithubChangeRequestSummary {
  number: number;
  title: string;
  url: string;
  state: "open" | "closed" | "merged" | "draft";
  headRefName: string;
  baseRefName: string;
  author: string | null;
  isDraft: boolean;
  updatedAt: string | null;
  reviewDecision: "approved" | "changes-requested" | "review-required" | "none";
  checks: { total: number; success: number; failure: number; pending: number };
}

type GithubChangeRequestUnavailableReason =
  | "gh-not-installed"
  | "gh-not-authenticated"
  | "not-github-repository"
  | "timeout"
  | "unknown";

type GithubChangeRequestListResult =
  | { available: true; source: "api" | "gh"; repository: string | null; pullRequests: GithubChangeRequestSummary[] }
  | { available: false; reason: GithubChangeRequestUnavailableReason; message: string };

interface IGithubChangeRequestService {
  list(params: { workspacePath: string }): Promise<GithubChangeRequestListResult>;
}
```

数据源顺序：`GitHub GraphQL API（ZCode 账号 token）` → `gh CLI` → `available: false`。
API 路径从 `git remote get-url origin` 解析 `owner/repo`；非 `github.com` 直接判定 `not-github-repository`。

## 验收场景

1. Git 仓库草稿态打开 Worktree 并发送：会话 `pwd` 为 worktree，分支为新建 `zcode/*`，`workspacePath` 仍为仓库根。
2. 非 Git 工作区不显示 Worktree 开关；即使开关残留也不创建。
3. worktree 目录已存在 / 分支冲突 / 权限失败：显示稳定错误，不创建会话，草稿保留。
4. 冷恢复后 cwd 仍为 worktree；worktree 被删除时回退仓库根并提示。
5. Git 会话显示头部入口；点击打开侧栏「变更请求」tab；非 Git 会话不显示。
6. ZCode GitHub 账号已登录（或 `gh` 已登录）：显示 PR 列表、checks 汇总、review 结论；两者都不可用：只显示分支与提示。
7. 切换工作区或关闭会话后，标签页与缓存按 `workspaceKey` 隔离。
8. 桌面与 Web 均可创建 worktree 会话；远程 workspace 的 worktree 与 `gh` 查询都在远端 Host 执行。
9. 旧客户端（不带 `workingDirectory`）创建会话行为不变；新字段缺省时 cwd 等于 `workspacePath`。

## E2E 锚点

- `TID_V4_COMPOSER_WORKTREE_TOGGLE`：composer worktree 开关。
- `TID_CHANGE_REQUEST_ENTRY`：会话头部入口。
- `TID_CHANGE_REQUEST_PANE`：侧栏面板。
- `TID_CHANGE_REQUEST_LIST`：PR 列表容器。
- `TID_CHANGE_REQUEST_UNAVAILABLE`：降级提示。

## 已知限制

- 文件树、Git 面板仍以仓库根为根，不跟随 worktree。
- 变更请求面板展示仓库根分支与仓库级 PR 列表，MVP 未按 worktree 分支过滤。
- worktree 不包含未提交改动，且不会自动清理。
- 变更请求只支持 `github.com` 与本地 workspace，不做写操作；GitLab/Gitee 等不支持。
- 不实现 DSH/Cordis bundle 加载。
