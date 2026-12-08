# 子智能体 Markdown 扫描跳过文件锁目录

## 背景

`~/.zcode/agents` 与 `<workspace>/.zcode/agents` 是内容目录：子智能体列表、运行时
profile 加载、Markdown 迁移、配置同步都会递归扫描里面的 `*.md` / `*.markdown`。

用户级子智能体的写入与迁移通过 `withFileLock` / `acquireFileLock` 串行化，而文件锁的
具体形态是**与被锁文件同目录的同名目录**：

```text
~/.zcode/agents/code-diagnostician.md
~/.zcode/agents/code-diagnostician.md.lock/
  owner-<pid>-<ts>-<rand>.json
```

锁目录只在写入期间存在，随后被 `rmdir` 删除。目录扫描器此前把任意子目录都当作
「可能包含嵌套 agent 的目录」递归进入，于是出现竞态：

```text
scanner: readdir(agents) → 看到 code-diagnostician.md.lock (directory)
scanner: lstat(lockDir)  → 仍是目录
writer:  releaseLock()   → rm owner 文件 + rmdir(lockDir)
scanner: readdir(lockDir) → ENOENT: no such file or directory, scandir '...md.lock'
```

`SubagentsService.list()` 没有捕获该错误，异常经 RPC 冒泡到 `/` 命令面板的
`subagentsError`，界面直接显示 `ENOENT ... scandir '...md.lock'`。CLI 运行时的同步扫描
`readdirSync` 也可能在启动加载 profile 时抛同样的错误。

## 产品规则

1. **锁目录不是内容**：扫描子智能体 Markdown 时，`<name>.md.lock` /
   `<name>.markdown.lock` 目录必须整体跳过，不递归、不产生条目。
2. **扫描容忍并发消失**：扫描期间某个目录被删除（锁释放、用户删除目录）只应丢弃该
   目录下尚未发现的结果，不得让整个目录列表失败。仅 `ENOENT` / `ENOTDIR` 被忽略，
   其他错误照旧冒泡。
3. **唯一扫描实现**：用户目录、项目目录、插件目录、迁移与配置同步共用同一个扫描器，
   不各自维护一份「哪些条目算 Markdown」的规则。
4. **结果稳定**：返回路径按 `localeCompare` 排序，与既有目录列表顺序一致。
5. **不改变优先级/启用语义**：本次只修正扫描边界，`applyRuntimePrecedence`、
   `attachEnabledState`、迁移写入规则都不变。

## 状态所有者

- **扫描规则（唯一所有者）**：`packages/shared/src/node/subagentMarkdownFiles.ts`
  的 `listSubagentMarkdownFiles` 与 `isSubagentLockDirectoryName`。
- **内容写入/加锁**：`subagentsService`（写队列）与 `migrateUserSubagentMarkdown`；
  它们继续使用 `@zcode/shared/node` 的锁实现，扫描器只负责忽略锁目录。
- **目录列表投影**：`packages/services/src/subagents/subagentsService.ts` 的 `list()`；
  扫描器返回的路径集合是它唯一输入。

## 事件顺序

```text
SubagentsService.list()
  → migrateUserSubagentMarkdown(agents)   （逐个 md 加锁 → 迁移 → 释放锁）
  → listSubagentMarkdownFiles(agents)     （跳过 *.md.lock，ENOENT 容错）
  → parse + 优先级投影
```

并发写入时：

```text
writer:  mkdir(code-diagnostician.md.lock) … write … rmdir(lock)
scanner: readdir(agents) 可能看到锁目录
         → isSubagentLockDirectoryName → 跳过（不 readdir 锁目录）
即使其他目录被并发删除，readdir 的 ENOENT/ENOTDIR 也按空目录处理
```

## 接口

```ts
// packages/shared/src/node/subagentMarkdownFiles.ts
export function isSubagentLockDirectoryName(name: string): boolean;

/** 递归列出 root 下的 agent Markdown 文件；root 不存在或非目录时返回 []。 */
export function listSubagentMarkdownFiles(root: string): Promise<string[]>;
```

## 验收场景

1. agents 根目录存在遗留的 `code-diagnostician.md.lock/`（含 owner 文件）→
   `SubagentsService.list()` 成功返回，列表只包含 `code-diagnostician`，不出现锁目录条目。
2. 扫描过程中锁目录被删除 → 不抛出 `ENOENT`，列表成功返回。
3. 扫描根路径不存在或是普通文件 → 返回空列表，不抛错。
4. 嵌套子目录中的 `*.md` 仍被递归发现；`.markdown` 同样被识别。
5. `loadZCodeAgentProfiles`（CLI 运行时）与迁移路径使用同一扫描器，行为一致。

## 已知限制

- 扫描器不清理遗留锁目录；回收由 `acquireFileLock` 的 stale 逻辑负责。
- 不增加文件系统 watcher；本次只修正一次性扫描的容错边界。
