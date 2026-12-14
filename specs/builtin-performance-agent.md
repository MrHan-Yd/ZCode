# 内置性能优化智能体 `performance`

## 背景

编排模式已有 `bug-fixer`、`tester` 等执行角色，但「先测量、再优化、用前后数据证明收益」没有独立角色，
性能任务容易落到通用角色上变成猜测式微调。本次新增一个内置专业角色 `performance`，只参与编排团队，
不改变经典模式默认可见角色。

## 产品规则

1. **稳定身份**：角色名 `performance` 是写入团队配置、编排计划与历史记录的稳定 id，后续不改名。
   它是专业角色，可被团队选择器勾选/取消，不属于 `GENERIC_SUBAGENT_NAMES`。
2. **目录元数据**（`packages/shared/src/builtin-subagents.ts`）：

   | 字段             | 值                                                  |
   | ---------------- | --------------------------------------------------- |
   | `name`           | `performance`                                       |
   | `color`          | `indigo`（UI 既有 16 色板内，未与其他内置角色重复） |
   | `canWrite`       | `true`                                              |
   | `tools`          | `["*"]`                                             |
   | `maxTurns`       | `40`                                                |
   | `injectAgentsMd` | `true`                                              |
   | `tags`           | `["性能", "Profiler", "Benchmark", "内存", "延迟"]` |

3. **系统提示词**（`apps/zcode-cli/packages/core/src/subagent/performance.ts` +
   `builtin-agents.ts`）固定性能优化纪律：先建立可复现基线，再定位真实热点；在所有者层修复；
   保持行为与兼容边界；用同一条件复测并报告前后数据；避免无测量的微优化和无关重构。
4. **团队入口**：`full-stack` 预设自动包含 `performance`；`solo` 与
   `ORCHESTRATION_DEFAULT_TEAM` 保持不变（仍为 `general-purpose + Explore + bug-fixer + reviewer`），
   避免静默扩大所有用户的默认团队。
5. **上限调整**：专业角色从 7 个变为 8 个，`ORCHESTRATION_MAX_TEAM_SIZE` 从 9 提到 10
   （2 个通用 + 8 个专业），否则全选会被静默截断。软上限 6 不变；面板可选专业角色数变为 8。
6. **经典模式不回归**：未开启编排时 `performance` 不出现在可见角色里；Agent 工具描述仍只列
   `general-purpose` / `Explore`。
7. **身份色唯一来源**：设置列表、Agent 工具行、状态面板与编排步骤统一从目录读取 `indigo`，
   不新增第二份配色表。

## 状态所有者

- 角色目录：`packages/shared/src/builtin-subagents.ts`（唯一元数据来源）。
- 角色名单：`packages/shared/src/subagents-types.ts` 的 `BUILT_IN_SUBAGENT_NAMES`。
- 团队默认与上限：`packages/shared/src/orchestration.ts` 的 `ORCHESTRATION_DEFAULT_TEAM` /
  `ORCHESTRATION_MAX_TEAM_SIZE`；UI preset、CLI 校验与协议 schema 都读这一份。
- 提示词：`apps/zcode-cli/packages/core/src/subagent/performance.ts` 的
  `buildPerformanceAgentSystemPrompt`，由 `builtin-agents.ts` 的 `BUILT_IN_AGENT_PROMPTS` 消费。

## 接口

```ts
// packages/shared/src/subagents-types.ts
export const BUILT_IN_SUBAGENT_NAMES = [..., "performance"] as const;

// packages/shared/src/builtin-subagents.ts
{
  name: "performance",
  description: "Performance optimization agent for profiling hot paths, reducing latency, memory, and bundle size, and proving gains with benchmarks.",
  color: "indigo",
  canWrite: true,
  tools: ["*"],
  maxTurns: 40,
  injectAgentsMd: true,
  tags: ["性能", "Profiler", "Benchmark", "内存", "延迟"],
}

// packages/shared/src/orchestration.ts
export const ORCHESTRATION_MAX_TEAM_SIZE = 10;
```

不新增协议字段、RPC、持久化版本或第二份运行状态；设置页与团队选择器从共享目录动态派生。

## 验收场景

1. 设置页内置分组出现 `performance`，描述/颜色/标签来自目录；可单独配置模型覆盖。
2. 编排团队选择器出现 `performance`，可勾选/取消；搜索「性能」「profiler」能命中。
3. 点击「全栈」→ 生效 10 个角色（2 通用 + 8 专业），`performance` 在列，不被截断。
4. 点击「精简」或首次开启编排 → 生效团队仍是 `general-purpose, Explore, bug-fixer, reviewer`。
5. 编排计划可使用 `performance` 角色；它可写文件，写步骤仍必须声明 `writeScope`。
6. 未开启编排时，Agent 工具描述只列 `general-purpose` / `Explore`，不出现 `performance`。
7. 身份色在设置列表、Agent 工具行、状态面板与编排步骤中一致为 `indigo`。

## 已知限制

- 团队上限与角色目录随 UI/CLI 一起升级。若 UI 已升级而远端 CLI 仍是旧版本（上限 9、目录没有
  `performance`），选择全栈（10 人）或勾选 `performance` 会被旧 host 拒绝。Desktop 打包的
  UI 与 CLI 版本一致，不受影响；远端工作区应与桌面同步升级。
- `performance` 只提供角色与提示词，不内置 profiler/benchmark 工具；测量手段来自仓库既有命令与
  `Bash` 工具。
