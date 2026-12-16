import assert from "node:assert/strict";
import test from "node:test";
import {
  formatWorkflowActorResolvedModel,
  WorkflowActorPinnedModelError,
  workflowActorModelPolicy,
} from "../src/app/workflow-actor-model.js";

test("4.2.1 回归：resume pin 保存并恢复 reasoningLevel，不被父会话新档位覆盖", () => {
  const selection = {
    providerId: "account:zai-team-coding-plan",
    modelId: "GLM-5.4",
    options: { reasoningLevel: "low" },
  };
  const pinned = formatWorkflowActorResolvedModel(selection);
  assert.equal(pinned, "account:zai-team-coding-plan/GLM-5.4$low");
  const policy = workflowActorModelPolicy(
    {
      parentSelection: {
        providerId: "account:zai-team-coding-plan",
        modelId: "GLM-5.4",
        options: { reasoningLevel: "high" },
      },
    },
    pinned,
  );
  assert.deepEqual(policy.configOverrides.modelSelection, {
    providerId: "account:zai-team-coding-plan",
    modelId: "GLM-5.4",
    options: { reasoningLevel: "low" },
  });
});

test("resume pin 在不同主模型下也保留原推理档位；显式 run 选择仍优先", () => {
  const pinned = "provider/a$low";
  assert.deepEqual(
    workflowActorModelPolicy(
      {
        parentSelection: { providerId: "provider", modelId: "b", options: { reasoningLevel: "high" } },
      },
      pinned,
    ).configOverrides.modelSelection,
    { providerId: "provider", modelId: "a", options: { reasoningLevel: "low" } },
  );

  assert.deepEqual(
    workflowActorModelPolicy(
      {
        parentSelection: { providerId: "provider", modelId: "a", options: { reasoningLevel: "high" } },
        runSelection: { providerId: "provider", modelId: "c", options: { reasoningLevel: "max" } },
      },
      pinned,
    ).configOverrides.modelSelection,
    { providerId: "provider", modelId: "c", options: { reasoningLevel: "max" } },
  );
});

test("旧 journal 无档位 pin 保持同身份继承行为；同身份同档位不重复覆盖", () => {
  const parent = {
    providerId: "provider",
    modelId: "a",
    options: { reasoningLevel: "high" },
  };
  assert.deepEqual(
    workflowActorModelPolicy({ parentSelection: parent }, "provider/a").configOverrides,
    {},
  );
  assert.deepEqual(
    workflowActorModelPolicy({ parentSelection: parent }, "provider/a$high").configOverrides,
    {},
  );
  assert.equal(
    workflowActorModelPolicy({ parentSelection: parent }, "provider/a$low").configOverrides
      .modelSelection?.options?.reasoningLevel,
    "low",
  );
  assert.throws(
    () => workflowActorModelPolicy({ parentSelection: parent }, "missing-provider"),
    WorkflowActorPinnedModelError,
  );
});
