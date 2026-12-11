# Git 提交超时恢复（提交已落库不误报失败）

## 背景

2026-12-11 线上事故：一次实际成功的 `git commit` 被 UI 报成失败，用户重试又撞上残留的 `index.lock`，最后一次尝试的错误还被临时目录清理异常覆盖。日志证据（同一台机器，依次发生）：

- 16:24:27：`git commit timed out after 15000ms (elapsed=19302ms, killAt=15017ms, cleanup=4285ms, forceKill=true, orphaned=true)`。通用 15s 超时触发；`forceKill=true` + `orphaned=true` 说明强杀没有真正结束 git（Windows 上 helper / filter 进程可能拖住句柄），命令在超时后仍继续运行。
- 16:24:36：用户重试，报 `fatal: Unable to create 'F:/Han/demo/test01/ZCode/.git/index.lock': File exists`。上一条超时命令的进程没有被真正杀掉，仍持有真实仓库的 `index.lock`。
- 16:24:40：reflog 出现该提交 `916ebca8 -> 6fb64e44 ... feat(zcode-native): 接入记忆与提示词库设置及 prompts 候选`。即超时之后 git 继续执行并成功提交，**本次提交早已落库**，UI 的超时失败是误报。
- 16:25:28：第三次尝试走 `stagedOnly` 临时 index 路径，最终抛 `EBUSY: resource busy or locked, unlink 'C:\Users\hzkj\AppData\Local\Temp\zcode-git-index-52nJeH\index.lock'`。`finally` 里 `rm(..., { recursive: true, force: true })` 的清理异常覆盖了本次调用的真实结果/错误，用户看到的是清理失败而不是提交结果。

根因有三个，互相独立：

1. `git commit` 沿用通用 `DEFAULT_GIT_COMMAND_TIMEOUT_MS`（15s）。提交可能被仓库 hook、杀软扫描、大仓库对象写入拖长；中途强杀在 Windows 上会留下 `index.lock`。
2. `ensureGitCommandSucceeded` 把 `timedOut` 无条件当作失败，没有核对提交是否已经落地。超时只代表「等不到命令结束」，不代表「没有提交」。
3. `stagedOnly` 分支 `finally` 里清理临时 index 目录是强一致语义：`force: true` 在 Windows 上仍可能因文件被占用抛 `EBUSY`，且会覆盖提交本身的返回值或错误。

## 产品规则

1. **`git commit` 使用独立超时 `DEFAULT_GIT_COMMIT_TIMEOUT_MS`（10 分钟，与 push / pull 一致），不再沿用通用 15s。**
   - 只放宽 `git commit` 本身（普通分支与 `stagedOnly` 分支里那条 `commit` 调用）；`status` / `ls-files` / `read-tree` / `update-index` / `rev-parse` / `reset` 等辅助命令继续使用 `DEFAULT_GIT_COMMAND_TIMEOUT_MS`。
   - 理由：提交可能被仓库 hook、杀软扫描、大仓库对象写入拖长；用 15s 强杀既容易误报，又会在 Windows 上留下 `index.lock`，把一次正常提交变成后续提交的阻塞源。
2. **超时不等于失败：以 HEAD 是否（前移）变化作为「是否落库」的唯一事实来源。**
   - 提交前先读一次 HEAD（复用 `readVerifiedHeadOid`：`rev-parse --verify --quiet HEAD`，空仓库返回 `null`，不当错误）；提交后再读一次，比较两次 oid。
   - 任意一次 HEAD 读取失败都按「未知」处理并继续轮询，**不能**据此判定提交失败。
   - 旧 HEAD 为 `null`（unborn HEAD）：提交后能读到任意 oid 即视为提交成功（首次提交）。
   - 超时后若 HEAD 已变化：视为本次提交成功，`commit()` resolve 新 HEAD oid；记录一条 `warn` 日志，带上原始超时遥测（`elapsed` / `killAt` / `cleanup` / `forceKill` / `orphaned`）和 `旧 oid -> 新 oid`，并照常 `invalidate(workspacePath)`，让 UI 刷新看到提交。
   - `stagedOnly` 分支在恢复成功后**仍需执行** `git reset --quiet HEAD -- <cleanupRepoPaths>`，把已提交路径从真实 index 的暂存态同步到新 HEAD，保留其它已暂存文件。该步骤失败沿用既有错误上报，不改变「本次提交已落库」这一事实。
3. **超时后允许有限窗口轮询 HEAD（默认 30s、1s 间隔），覆盖强杀失败、git 仍在收尾的情况；窗口结束仍未前移才按超时失败上报。**
   - 轮询从 `git commit` 返回 `timedOut` 后立即开始；每次轮询读 HEAD，只要读到与提交前不同的 oid 就判定成功并结束。
   - 窗口内 HEAD 始终不可读或始终等于提交前 oid → 调用原有的 `ensureGitCommandSucceeded` 抛出超时错误，**错误文案与改动前完全一致**（`<label> timed out after <timeoutMs>ms (...)`），调用方和 UI 无需改动。
   - 只有 `timedOut` 进入恢复流程；`outputTruncated`、非 0 退出码等失败保持原有语义：直接抛错，不做 HEAD 恢复判定。
4. **临时 index 目录清理是 best-effort：对 `EBUSY` / `EPERM` / `EACCES` / `ENOTEMPTY` 做短暂重试，最终失败只记 `warn`，绝不能抛出覆盖提交本身的结果或错误。**
   - 删除 `tempIndexDir` 时遇到上述错误码按固定间隔重试（最多 6 次：50 / 100 / 200 / 400 / 800 / 1600ms，总等待约 3.15s）；成功或耗尽后都只返回，不向调用方抛异常。
   - 仍失败时记录 `warn`，包含错误码与路径，便于排查残留临时目录。
   - 这条规则同时约束成功路径与失败路径：提交成功不能被清理异常改成失败，提交超时/失败也不能被清理异常改成另一个错误（事故 16:25:28 的直接成因）。
5. **不自动删除真实仓库的 `.git/index.lock`。**
   - 该锁可能属于其它 git 进程（用户终端、IDE、另一个工具）；本流程无法确认归属，删除会制造新的并发破坏。我们只保证自己的临时目录可清理。
   - 超时后若真实仓库仍有残留进程持锁，用户重试可能仍报 `index.lock`；这是外部进程状态，本流程只负责不再由自己制造新的误报。
   - **已知取舍**：超时窗口内若有外部并发提交让 HEAD 前移，会被当成本次提交成功。UI 的 `mutationPending` 已串行化 ZCode 自身的 mutation，只剩用户终端 / 外部工具能造成这种交错；相比之下，误报失败会诱导用户重试并撞上 `index.lock`，因此选择「宁可把外部提交记成本次成功，也不把已落库说成失败」。

### 超时判定时序

```text
读取 HEAD（before，可为 null）
        │
   git commit（超时 10min）
        │
   ├─ 正常结束（timedOut=false）──> 原有 ensureGitCommandSucceeded 校验
   │
   └─ timedOut=true
          │
          轮询 HEAD（最多 30s，每 1s）
          │
          ├─ HEAD != before ──> warn 日志 + invalidate + resolve { commitHash: 新 oid }
          │                     （stagedOnly 再执行 reset --quiet HEAD -- <paths>）
          │
          └─ 30s 内未变化 ──> ensureGitCommandSucceeded 抛原始超时错误
```

## 状态所有者

- **不新增状态。** 「是否落库」的唯一判据是仓库的 HEAD；`commit()` 在前后各读一次 HEAD，轮询也是同一次调用内的局部计时，不持久化、不跨调用共享。
- **不依赖 `git commit` 的 `exitCode` / `stdout` 作为成功判据**。超时或 `orphaned` 时这两者不可信（进程可能仍在运行，也可能已成功但输出管道已断开）。
- 真实 Git 事实仍由 repo 层与 `getStatus` 快照持有；恢复成功后照常 `invalidate(workspacePath)`，不存在第二份状态。
- UI 的进行中 / 结果状态不变，仍由 `GitActionMenu` 的 `mutationPending` 串行化；本次不给 UI 增加新字段或新分支。
- `stagedOnly` 临时 index 目录的生命周期仍限定在该分支的 `try/finally` 内，清理失败也不外溢成共享状态。

## 接口

```ts
// packages/services/src/git/config.ts
export const DEFAULT_GIT_COMMIT_TIMEOUT_MS = 10 * 60_000;
```

超时后 30s / 1s 的 HEAD 轮询与清理重试延迟序列是模块内实现细节，不导出、不属于公开接口。

- `DEFAULT_GIT_COMMAND_TIMEOUT_MS` 保持 15s，供其余 Git 命令继续使用。
- **`commit()` 签名与返回值不变**：

  ```ts
  commit(
    workspacePath: string,
    message: string,
    paths?: string[],
    options?: { stagedOnly?: boolean },
  ): Promise<{ commitHash: string }>;
  ```

- **共享协议不变**：`GitCommitRequest`、`GitCommitResult`、RPC 方法与 UI 调用方式都不改；恢复成功的 `commitHash` 同样通过现有返回值透传。
- 内部实现约定：
  - 普通分支在 `git commit` 前补一次 `readVerifiedHeadOid`，提交后比较；`stagedOnly` 分支复用已有的 `parentHash` 读取。
  - 恢复逻辑只包住 `git commit` 这一条调用；其它命令的超时与错误处理不动。
  - 超时失败仍由 `ensureGitCommandSucceeded` 抛出同类 `Error`，保留原有 label、`timeoutMs` 与遥测字段，保证日志与用户可见文案不回归。
  - 临时目录清理抽成 best-effort helper（对指定错误码重试、最终只 `warn`），只在 stagedOnly 分支的 finally 一处调用。

## 验收场景

1. **慢提交超时但已落库**：仓库 hook 把 `git commit` 拖过 10 分钟（或等价模拟 `timedOut=true` 而后 HEAD 前移）→ 轮询窗口内检测到 HEAD 变化 → `commit()` resolve `{ commitHash: 新 oid }`，记录 `warn`（含原始超时遥测与新旧 oid），`invalidate` 生效，UI 显示成功而非超时。
2. **超时且 HEAD 未动**：`git commit` 超时后 30s 内 HEAD 始终等于提交前 oid → 抛原始 `<label> timed out after 600000ms (...)`，不返回 `commitHash`；错误文案与改动前一致。
3. **`stagedOnly` 超时但已落库**：返回新 hash；随后 `git reset --quiet HEAD -- <cleanupRepoPaths>` 正常执行，这些路径退出暂存态，其它已暂存文件保持原样。
4. **临时目录 EBUSY**：恢复成功的提交不因 `rm` 抛 `EBUSY` 而失败，只记录 `warn`；提交本身失败时，用户看到的仍是真实提交错误，而不是 `EBUSY`。
5. **普通路径行为不变**：命令在超时内正常结束时，返回值、`invalidate`、`rev-parse HEAD` 取 hash、错误分类都与改动前一致；唯一变化是超时阈值从 15s 拉长到 10 分钟。
6. **非超时失败不被恢复**：`git commit` 返回非 0 退出码（如 hook 拒绝提交）→ 直接抛原始错误，不做 HEAD 轮询，也不误判为成功。
7. **真实仓库存在外部 `.git/index.lock`**：本流程不删除该锁，命令按 Git 原始输出失败并上报，不出现「删了别人的锁」的行为。
8. **unborn HEAD 首次提交**：提交前 HEAD 为 `null`，超时后能读到任意 oid → 判定成功并返回该 oid，而不是把「之前没有 HEAD」当成无法比较。
9. **`stagedOnly` 的其它命令**：`status` / `ls-files` / `read-tree` / `update-index` / `rev-parse` / `reset` 仍使用 15s 通用超时，超时行为不变。

## 已知限制

- 超时窗口内的外部并发提交（用户终端、IDE、其它工具）若让 HEAD 前移，会被记成本次提交成功，返回的 `commitHash` 可能不是本进程产生的提交。`mutationPending` 只串行化 ZCode 自身的 mutation，无法阻止外部进程；这是为了优先避免「已落库却报失败」的既定取舍。
- 真正挂死的 `git commit`（例如 hook 等待输入）仍会在 10 分钟超时 + 30s 轮询后失败；本方案不引入新的进程终止机制，Windows 上 `orphaned` 的残留进程和它持有的锁仍可能需要用户手动处理。
- 不清理真实仓库的 `.git/index.lock`，残留锁导致的重试失败需要等待残留进程结束或用户手动删除。
- 临时目录清理是 best-effort，极端情况下可能留下 `zcode-git-index-*` 临时目录（位于系统临时目录），仅记录 `warn`，不影响提交结果，也不进入仓库工作区。
- 超时失败的最坏上报延迟增加最多 30s；这是为了覆盖强杀失败、git 仍在收尾的窗口，属于有意付出的等待成本。
- 恢复判定只看 HEAD 是否变化，不核对新提交的内容或提交信息；若外部进程恰好提交了别的内容，本流程无法区分（与上一条同源的取舍）。
