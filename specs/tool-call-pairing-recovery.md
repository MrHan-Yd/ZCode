# 工具调用配对修复（Tool Call / Tool Result Pairing Recovery）

## 背景

2026-12-08 的线上会话（`sess_74305f15` / `sess_6a01e71c`）在 `database is locked` 之后进入不可恢复状态：

1. `session.event.persistence` 或工具 part 写入失败，turn 以 `Turn execution failed` 结束；
2. assistant 消息只写了一半——没有 `time.completed`，部分 tool part 停在 `running/pending`，没有落库 tool result；
3. 用户切换模型后仍然报同一个错误，因为失败发生在**本地历史转 provider 请求**阶段，与模型无关：
   AI SDK 在 `standardizePrompt` 中检测到「assistant 声明了 tool call，但后续 user/system 消息之前没有对应
   tool result」，抛 `AI_MissingToolResultsError`；
4. 分类器把它兜底成 `Model request failed.`，用户看不到真实原因；
5. 用户点「继续」只会再追加一条 user 消息，同进程的实时内存历史不会走冷恢复修补，悬空调用越积越多。

冷恢复路径（`session-history-hydrator.ts`）已经会把 `running/pending` 的 tool part 修补成
`[Tool execution was interrupted before resume]`。缺的是**实时链路**和**请求投影**上的同一语义。

## 产品规则

1. **单一语义**：悬空 tool call 一律以 error tool result `[Tool execution was interrupted before resume]`
   闭合，实时请求、live 历史修补与冷恢复三处使用同一个常量与同一条规则。
2. **请求投影是最后防线**：`buildProviderRequestMessages` 在渲染 provider 消息前扫描
   `assistant.toolCalls`，遇到无法在下一个 `user/system` 消息之前闭合的 call、或历史末尾仍未闭合的 call，
   按声明顺序插入 error tool result。`providerExecuted` 的调用不需要结果，跳过。
3. **不改写用户消息**：修补只新增内部 tool result entry，不移动、不删除、不重写 user/assistant 原文。
4. **live 历史自愈**：turn 失败或取消时，用同一规则修补 canonical `messageHistory`，使下一次请求不再依赖
   投影兜底，也不再把脏历史带到后续 turn。
5. **可诊断**：`failure-classifier` 识别 `AI_MissingToolResultsError`，返回
   `InvalidModelRequest` + 明确文案，而不是通用 `Model request failed.`；该错误不可重试。
6. **顺序稳定**：同一请求重复投影必须得到相同结果（幂等），不因修补改变 cache-control 锚点语义。

## 状态所有者

- **canonical 历史**：`MessageHistory`（runtime 内唯一可变所有者）。live 修补通过 `replaceMessages` 整体替换。
- **请求投影**：`buildProviderRequestMessages` 是纯函数，只产出本次请求的视图，不回写历史。
- **持久化**：session store 中的 part 状态不改写；冷恢复继续由 `hydrateMessageHistoryFromSession` 修补。
- **错误分类**：`classifyModelFailure` 只读错误对象，不持有状态。

## 事件顺序

```text
tool part 写入失败 / turn 取消
  → turn catch
  → repairLiveToolCallHistory(messageHistory)          // 幂等闭合悬空 call
  → appendTurnOutcomeEvent / TurnError

下一次请求（无论 live 还是冷恢复）
  → entries
  → projectIncoming / mid-system / legacy reminder 重排
  → repairDanglingToolCalls(entries)                   // 最后防线，幂等
  → render ModelInputMessage[]
  → toAiSdkMessages
```

修补插入位置固定在「悬空 call 所属 assistant 之后、下一个 user/system 之前」；如果历史末尾仍未闭合，
追加在末尾。这样 provider 看到的形态始终是 `assistant(tool-call) → tool(tool-result)` 连续序列。

## 验收场景

1. assistant 声明 3 个 tool call，只落了 1 个 result，随后是 user 消息：投影补齐剩余 2 个 error result，
   请求可以发出。
2. assistant 声明 tool call 后历史直接结束：投影在末尾补齐 error result。
3. 正常 `assistant → tool result → user`：投影结果与改动前逐项相等（不新增、不重排）。
4. `providerExecuted` 的 tool call：不产生补丁。
5. 冷恢复与 live 修补使用同一常量文案，同一历史两条路径得到相同 provider 序列。
6. `AI_MissingToolResultsError` 分类为 `invalid_model_request`、`retryable=false`，文案提示历史中有未完成工具调用。

## 验证

- `pnpm typecheck`
- `pnpm lint`
- `pnpm architecture:check --changed`
- `node --import tsx --test apps/zcode-cli/packages/core/test/toolCallPairingRepair.test.ts`
- `node --import tsx --test apps/zcode-cli/packages/adapters/test/failure-classifier.test.ts`
