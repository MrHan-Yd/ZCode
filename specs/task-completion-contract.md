# 任务计划收尾契约

## 范围

主会话中，模型通过 `TodoWrite` 建立或更新任务计划后，文本收尾（模型不再调用工具）前必须处理计划中的未完成项。覆盖 core runtime 的收尾判定、续跑提示、续跑上限和状态面板文案；不改变子智能体自己的 turn、Goal 验证流程和用户主动 Stop 的既有语义。

## 产品规则

1. **有计划才受约束**：只有本轮内主 Agent 成功写入过 `TodoWrite`，本轮的收尾才受本契约约束。跨轮遗留的旧计划不在新轮次中强制续跑；用户发来新消息（包括运行中的 guide）即视为可以重新规划或清空计划，旧契约随之失效。
2. **无阻塞就必须做完**：收尾时 session todo 仍有 `pending` 或 `in_progress`，且不存在合法阻塞时，不结束本轮；注入一条续跑提示，让模型继续处理剩余项。
3. **合法阻塞**：以下情况允许收尾，不属于违约：
   - todo 全部 `completed`；
   - 用户主动 Stop（`TurnComplete(resultType:"cancelled")`）；
   - 通过 `AskUserQuestion` 等工具等待用户回答（属于工具调用，不进入纯文本收尾路径）；
   - 等待权限确认等工具交互；
   - 上下文、预算或运行时不可恢复错误；
   - `automationCreateLimitReached` 等既有强制收口分支；
   - Plan 模式尚未退出（只读，不能把需要写入的剩余项强推下去）；
   - 本轮仍有运行中的后台任务（后台 Bash / 子代理 / 工作流），等待其完成通知属于合法暂停。
4. **必须显式提问**：模型确实需要用户输入时，必须调用 `AskUserQuestion`，不能用一段纯文本问题结束本轮。
5. **续跑上限**：同一 turn 最多自动续跑 5 次。达到上限后允许正常收尾，状态面板必须显示"本轮暂停 · N"（N 为未完成项数），不得用"会话结束"暗示任务完成。
6. **Stop hook 优先**：用户配置的 Stop hook 续跑先于本契约执行；本契约只在 Stop hook 没有续跑时生效。
7. **不改协议与持久化**：续跑提示只进入当前 turn 的 provider 请求，不新增消息类型、协议字段或数据库字段。todo 事实仍以 `sessionStore` 的 `todo` 表为准。

## 状态所有者与接口

- **todo 事实**：CLI `sessionStore`，按 session 持久化；`TodoWrite` 全量替换，`TodoRead` 读取。
- **续跑判定**：core runtime `finishModelStepWithoutToolCalls`。只用本轮 loop state 的两项事实：`todoPlanUpdatedThisTurn`、`todoContinuationCount`，加上 `readSessionTodosForContext` 的只读结果。
- **UI**：只读 `snapshot.plan` 与 `snapshot.control.phase`，不新增 todo 缓存、队列或运行状态。
- **子智能体**：`subagent_child`、`workflow_child`、`nested_workflow_child` 不启用本契约，继续使用各自的 `maxTurns`。

## 事件顺序

```text
模型输出纯文本（无可执行工具调用）
  → persistCompletedAssistantStep
  → drainInlineGuideForNextRequest（有 guide 则先续跑）
  → Stop hook 续跑（配置存在且允许则续跑）
  → 任务收尾契约：
       本轮写过 TodoWrite？
         ├─ 否 → 正常收尾
         └─ 是 → 读取 session todo
               ├─ 无 pending/inProgress → 正常收尾
               ├─ 续跑次数 >= 5       → 正常收尾（UI 显示本轮暂停）
               └─ 否则 → 本次 +1，注入续跑提示 → 下一次 provider 请求
  → TurnComplete(success)
```

续跑提示只提醒模型继续处理未完成项，并说明需要用户输入时必须调用 `AskUserQuestion`；不伪造用户消息，不写入持久化 transcript。

## 验收场景

1. 本轮 `TodoWrite` 写入 3 项，其中 2 项未完成，模型输出纯文本：不结束，注入续跑提示并继续请求。
2. 本轮 `TodoWrite` 的项全部完成，模型输出纯文本：正常 `TurnComplete(success)`。
3. 用户主动 Stop：不进入续跑，保持 `cancelled` 收口。
4. 连续 5 次收尾仍有未完成项：第 6 次允许收尾；状态面板显示"本轮暂停 · N"。
5. 本轮没有写入 `TodoWrite`，但历史 session 仍有未完成 todo：不强制续跑。
6. `automationCreateLimitReached` 分支命中：跳过续跑，保持既有纯文本收口。
7. Stop hook 已要求续跑：先执行 hook 续跑，本契约不重复叠加。
8. 子智能体 / workflow child 的 turn：不启用本契约，仍受各自 `maxTurns` 约束。
9. 运行中收到用户 guide：重置本轮计划契约，模型需要重新写入 `TodoWrite` 才再次受约束。
10. Plan 模式未退出，或仍有运行中的后台任务：允许收尾，不触发续跑。
11. 状态面板在 `completedSuccess` 且 plan 有未完成项时显示"本轮暂停 · N"；`running` 或还有后台工作/活动 Goal 时不显示暂停。

## 范围边界

本契约只解决"本轮有计划却静默收尾"的运行时时序问题，以及状态面板的暂停表达。完成通知、侧栏任务状态和 turn header 仍沿用现有 `TurnComplete(success)` 语义；它们要区分"任务完成 / 本轮暂停"需要单独的协议事实与产品改造，不在本次范围内。

## 正式验证入口

- 纯判定与提示文本：`apps/zcode-cli/packages/core/test/upstream-task-completion-contract.test.ts`。
- 状态面板模型与真实 SSR 渲染：`packages/ui/test/orchestrationStatusPanelModel.test.ts`、`packages/ui/test/orchestrationStatusPanelRender.test.ts`。
- 必跑 `pnpm typecheck`、`pnpm lint`、`pnpm architecture:check --changed`。
- UI 文案改动执行对应 locale 与面板测试；如有浏览器回归入口，一并执行。
