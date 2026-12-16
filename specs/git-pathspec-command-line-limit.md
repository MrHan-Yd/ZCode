# Git 批量路径参数与 Windows 命令行长度上限

## 背景

2026-12-15 提交弹窗报 `spawn ENAMETOOLONG`：本次提交默认全选了 174 个已跟踪修改文件和 501 个未跟踪文件（共 675 个），仓库相对路径合计约 59,908 字符。提交流程先执行 `git add -- <paths...>`，再执行 `git commit -m <message> -- <paths...>`，两条命令都把全部路径塞进 `argv`。

Windows `CreateProcess` 命令行上限是 32,767 字符，Node/libuv 在启动子进程前就因参数过长返回 `ENAMETOOLONG`；此时 `git add` 还没运行，用户看到的是提交失败，且索引没有被改动。只要弹窗默认全选的文件路径总长度超过上限，问题就会重复出现。

## 产品规则

1. **批量路径不得无上限地塞进命令行参数。**
   - 支持 `--pathspec-from-file` 的写命令（`git add`、`git restore`、`git commit`、`git reset`）在估算命令行超过安全预算时，把路径写入 NUL 分隔的临时文件，通过 `--pathspec-from-file=<file> --pathspec-file-nul` 传给 Git；小批量路径继续走原有 `-- <paths...>` 形式，避免无意义的临时文件 IO，也保持对旧版 Git 的兼容。
   - 不支持 `--pathspec-from-file` 的读命令或 plumbing（`git status`、`git ls-files`、`git check-ignore`、`git update-index`、`git ls-tree`、`git diff --numstat`）按同一预算把路径拆成多批顺序执行，再按各自语义合并结果。
   - `stagedOnly` 分支不再逐条 spawn `git update-index --add --cacheinfo`，而是把合并后的 `ls-files --stage -z` 记录通过 stdin 一次性交给 `git update-index -z --index-info`。
   - 命令行预算必须把可执行文件、子命令、`-m` 提交消息以及 Git 注入的 `-c` 配置留出余量；估算时对每个参数按 2 倍长度加引号开销计数，预算固定为 24 KiB，远低于 Windows 32,767 字符上限。
2. **Git 提交/暂存语义保持不变。**
   - 普通提交仍只提交勾选路径，不把其它已暂存文件带进本次提交，也不改动它们的暂存态（与 `git commit -- <paths>` 等价）。
   - `stagedOnly` 提交仍只提交索引里的内容；分批读取 `status` / `ls-files`、分批清理临时 index 与同步真实 index 的结果必须与单条命令一致，绝不拆成多个提交。
   - 分批的写命令只用于临时 index；对用户可见的 stage / unstage / discard / commit / reset 必须保持单条命令原子语义，因此这些命令使用 pathspec 文件而不是拆成多条写命令。
3. **临时 pathspec 文件生命周期限定在单次 Git 命令内。**
   - 每次调用在系统临时目录创建独立目录，写入 `pathspec` 后在 `finally` 中清理；清理失败只忽略，不得覆盖命令本身的结果或错误（与 `specs/git-commit-timeout-recovery.md` 的临时 index 清理规则一致）。
   - 临时文件内容按路径原样写入，以 NUL 结尾，不做换行拼接或引号转义。
4. **失败语义保持显式。**
   - pathspec 文件模式命令失败仍由现有 `ensureGitCommandSucceeded` 校验；分批只读命令任一非 0 退出码（`check-ignore` 的 1 表示未命中忽略规则，继续合并）按原错误抛出。
   - 单个路径本身超过预算时无法再拆，仍交给 Git/系统报错；不静默丢路径。
   - 大路径列表需要 Git 2.25+ 的 `--pathspec-from-file`；小路径列表不受影响。仓库已经无条件使用 `git restore` / `git switch`（Git 2.23+），该版本门槛只在超限批次生效。

## 状态所有者

- **不新增持久化状态。** 唯一的临时状态是单次命令内创建的 pathspec 文件，由 `runGitCommandWithPathspecs` 持有并在 `finally` 释放。
- **Git 命令仍然只经 `GitCommandProvider.run` 启动**；本改动不增加新的进程入口，也不把路径列表缓存到 repo 或 UI。
- **路径规范化、提交范围选择和 UI 勾选状态不变**：`GitActionMenu` 继续传同一份 `paths`，repo 层负责把它安全地传给 Git。

## 接口

新增 `packages/services/src/git/repo/gitPathspec.ts`（repo 层内部工具，不改变 RPC 与 `GitCliRepo` 公开签名）：

```ts
export const GIT_ARGV_PATH_BUDGET_CHARS = 24 * 1024;

export function estimateGitArgvLength(args: readonly string[]): number;
export function shouldUseGitPathspecFile(
  baseArgs: readonly string[],
  paths: readonly string[],
): boolean;
export function splitGitPathBatches(
  baseArgs: readonly string[],
  paths: readonly string[],
  options?: { maxPathsPerBatch?: number },
): string[][];

export async function runGitCommandWithPathspecs(
  commandProvider: GitCommandProvider,
  options: {
    cwd: string;
    baseArgs: readonly string[];
    paths: readonly string[];
    timeoutMs?: number;
    maxOutputBytes?: number;
    env?: NodeJS.ProcessEnv;
  },
): Promise<GitCommandExecutionResult>;
```

接入点：

- `gitCommandProvider`：`GitCommandExecutionOptions` 新增可选 `stdin?: string`；设置时用 pipe 接入子进程标准输入、写入后关闭，并忽略 Git 提前退出导致的 EPIPE。
- `gitCliRepo.stage` / `unstage` / `discard`：使用 `runGitCommandWithPathspecs`。
- `gitCliRepo.getIgnoredPaths`：按 `splitGitPathBatches` 分批 `git check-ignore` 并合并命中路径。
- `gitCliRepo.commit` 普通分支：使用 `runGitCommandWithPathspecs` 提交选中路径。
- `gitCliRepo.commit` 的 `stagedOnly` 分支：`status` / `ls-files` / `update-index --force-remove` 分批执行并合并/校验；`update-index --index-info` 通过 stdin 一次写入全部选中条目；`reset` 使用 pathspec 文件。
- `gitCliRepo` 冲突统计与 `gitCheckpointRepo` 的批量 `ls-tree` / `restore` 同样遵守该预算，避免同源问题。

## 验收场景

1. 675 个路径（路径总字符数超过 Windows 32,767 上限）执行 stage + commit 不再出现 `spawn ENAMETOOLONG`，提交包含全部勾选文件。
2. 大路径列表提交时，一个未勾选但已暂存的文件不会进入本次提交，提交后仍保持暂存态。
3. 大路径列表的 `unstage` / `discard` 通过 pathspec 文件成功执行，不把路径塞进 argv。
4. `stagedOnly` 大路径列表提交成功：分批读取 status / ls-files、分批清理临时 index、reset 同步真实 index 后，HEAD 正确且已提交路径不再残留暂存态。
5. 大路径列表的 ignored 检查、冲突 numstat 与 checkpoint 操作正确合并多批结果。
6. 命令失败或异常时临时 pathspec 目录仍被清理，且清理异常不会掩盖原始错误。
7. 小路径列表命令仍使用原有 argv 形式，既有 Git 服务测试与超时恢复测试保持通过。
