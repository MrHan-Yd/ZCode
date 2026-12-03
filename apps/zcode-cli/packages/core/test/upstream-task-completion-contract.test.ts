import assert from "node:assert/strict";
import test from "node:test";
import type { TodoItem } from "@zcode/contracts";
import type { AgentRuntimeInternal } from "../src/runtime/internal.js";
import {
  TODO_CONTINUATION_MAX_ATTEMPTS,
  buildTodoContinuationReminderBody,
  resolveTodoContinuationDecision,
} from "../src/runtime/helpers/runtime-reminders.js";
import type { RegularTurnLoopState } from "../src/runtime/methods/turn-loop-state.js";
import { maybeContinueForUnfinishedTodoPlan } from "../src/runtime/methods/turn-stop.js";

/**
 * 任务计划收尾契约（specs/task-completion-contract.md）。
 *
 * 本轮写过的计划还有未完成项且没有阻塞时，runtime 不允许静默收尾；
 * 收尾判定只用当前轮次的计划事实，不把历史遗留计划强加到新轮次。
 */

function todo(content: string, status: TodoItem["status"]): TodoItem {
  return { content, status, priority: "medium" };
}

test("keeps running when this turn's plan still has unfinished items", () => {
  const decision = resolveTodoContinuationDecision({
    planUpdatedThisTurn: true,
    todos: [todo("done", "completed"), todo("next", "pending"), todo("working", "in_progress")],
    continuationCount: 0,
  });

  assert.equal(decision.shouldContinue, true);
  assert.deepEqual(
    decision.pendingTodos.map((item) => item.content),
    ["next", "working"],
  );
});

test("allows the turn to finish when every planned item is completed", () => {
  const decision = resolveTodoContinuationDecision({
    planUpdatedThisTurn: true,
    todos: [todo("done", "completed")],
    continuationCount: 0,
  });

  assert.equal(decision.shouldContinue, false);
  assert.deepEqual(decision.pendingTodos, []);
});

test("does not force a plan created in an earlier turn", () => {
  const decision = resolveTodoContinuationDecision({
    planUpdatedThisTurn: false,
    todos: [todo("old", "pending")],
    continuationCount: 0,
  });

  assert.equal(decision.shouldContinue, false);
});

test("stops continuing after the attempt cap", () => {
  const decision = resolveTodoContinuationDecision({
    planUpdatedThisTurn: true,
    todos: [todo("still-open", "pending")],
    continuationCount: TODO_CONTINUATION_MAX_ATTEMPTS,
  });

  assert.equal(decision.shouldContinue, false);
  assert.deepEqual(
    decision.pendingTodos.map((item) => item.content),
    ["still-open"],
  );
});

test("reminder body lists unfinished items and requires explicit questions", () => {
  const body = buildTodoContinuationReminderBody([
    todo("next", "pending"),
    todo("working", "in_progress"),
  ]);

  assert.match(body, /2 item\(s\) are still unfinished/);
  assert.match(body, /AskUserQuestion/);
  assert.match(body, /- \[pending\] next/);
  assert.match(body, /- \[in_progress\] working/);
});

function loopState(overrides: Partial<RegularTurnLoopState> = {}): RegularTurnLoopState {
  return {
    todoPlanUpdatedThisTurn: true,
    todoContinuationCount: 0,
    turnAbortSignal: new AbortController().signal,
    turnRequestState: { entries: [], outputTokenContinuationCount: 0 },
    turnTraceContext: {} as never,
    turnMachine: { aggregateResults: () => ({}) } as never,
    ...overrides,
  } as unknown as RegularTurnLoopState;
}

function runtimeFor(input: {
  planEnabled?: boolean;
  backgroundRunning?: boolean;
  taskType?: string;
  todos?: readonly TodoItem[];
}): AgentRuntimeInternal {
  return {
    config: { taskType: input.taskType },
    getPlanEnabled: () => input.planEnabled ?? false,
    hasRunningBackgroundTasks: () => input.backgroundRunning ?? false,
    readSessionTodosForContext: async () => [...(input.todos ?? [])],
    logger: undefined,
  } as unknown as AgentRuntimeInternal;
}

test("runtime 收尾遇到本轮未完成计划时注入续跑提醒", async () => {
  const state = loopState();
  const continued = await maybeContinueForUnfinishedTodoPlan.call(
    runtimeFor({ todos: [todo("next", "pending")] }),
    state,
  );

  assert.equal(continued, true);
  assert.equal(state.todoContinuationCount, 1);
  assert.equal(state.turnRequestState.entries.length, 1);
  const entry = state.turnRequestState.entries[0] as {
    content?: string;
    metadata?: { source?: string };
  };
  assert.equal(entry.metadata?.source, "todo_reminder");
  assert.match(String(entry.content), /- \[pending\] next/);
});

test("runtime 收尾契约在完成、Plan、后台任务、子智能体与上限时放行", async () => {
  const cases = [
    {
      name: "全部完成",
      runtime: runtimeFor({ todos: [todo("done", "completed")] }),
      state: loopState(),
    },
    {
      name: "本轮没写计划",
      runtime: runtimeFor({ todos: [todo("open", "pending")] }),
      state: loopState({ todoPlanUpdatedThisTurn: false }),
    },
    {
      name: "Plan 模式",
      runtime: runtimeFor({ planEnabled: true, todos: [todo("open", "pending")] }),
      state: loopState(),
    },
    {
      name: "后台任务运行中",
      runtime: runtimeFor({ backgroundRunning: true, todos: [todo("open", "pending")] }),
      state: loopState(),
    },
    {
      name: "子智能体",
      runtime: runtimeFor({ taskType: "subagent_child", todos: [todo("open", "pending")] }),
      state: loopState(),
    },
    {
      name: "达到续跑上限",
      runtime: runtimeFor({ todos: [todo("open", "pending")] }),
      state: loopState({ todoContinuationCount: TODO_CONTINUATION_MAX_ATTEMPTS }),
    },
  ];

  for (const testCase of cases) {
    const continued = await maybeContinueForUnfinishedTodoPlan.call(
      testCase.runtime,
      testCase.state,
    );
    assert.equal(continued, false, testCase.name);
    assert.equal(testCase.state.turnRequestState.entries.length, 0, testCase.name);
  }
});
