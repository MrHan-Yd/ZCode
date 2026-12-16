import assert from "node:assert/strict";
import test from "node:test";
import type { ModelSelection } from "@zcode/contracts";
import type { EffectiveModelSelectionResult } from "@zcode/shared/model-selection";
import {
  resolveSubagentDefaultFlashSelection,
  resolveSubagentSelection,
  SUBAGENT_DEFAULT_FLASH_MODEL_ID,
} from "../src/runtime/helpers/subagent-selection.js";
import {
  childRequest,
  completedModelResponse,
  fixtureRuntime,
  permissionTestModel,
  withPermissionTestDirectory,
} from "./upstreamRuntimePermissionFixtures.js";

const CODING_PLAN_PROVIDERS = [
  "account:zai-individual-coding-plan",
  "account:zai-team-coding-plan",
  "account:bigmodel-individual-coding-plan",
  "account:bigmodel-team-coding-plan",
] as const;

function flashResolver(calls: Array<{ selection: ModelSelection; options?: unknown }>) {
  return (
    selection: ModelSelection,
    options?: { completeMissingReasoningLevel?: boolean },
  ): EffectiveModelSelectionResult => {
    calls.push({ selection, options });
    if (selection.options?.reasoningLevel) return { effectiveSelection: selection };
    if (options?.completeMissingReasoningLevel) {
      return { effectiveSelection: { ...selection, options: { reasoningLevel: "max" } } };
    }
    return { effectiveSelection: selection, selectionIssue: "reasoning-level-missing" };
  };
}

test("默认规则只对 Coding Plan 的 GLM-5.4 / GLM-5.3 生效，大小写不敏感", () => {
  for (const providerId of CODING_PLAN_PROVIDERS) {
    for (const modelId of ["GLM-5.4", "GLM-5.3", "glm-5.4", "glm-5.3"]) {
      assert.deepEqual(resolveSubagentDefaultFlashSelection({ providerId, modelId }), {
        providerId,
        modelId: SUBAGENT_DEFAULT_FLASH_MODEL_ID,
      });
    }
  }

  for (const parent of [
    { providerId: "account:zai-start-plan", modelId: "GLM-5.4" },
    { providerId: "custom:third-party", modelId: "GLM-5.4" },
    { providerId: "account:zai-individual-coding-plan", modelId: "GLM-5.2" },
    { providerId: "account:zai-individual-coding-plan", modelId: "GLM-5.3-Flash" },
  ]) {
    assert.equal(resolveSubagentDefaultFlashSelection(parent), undefined, parent.providerId);
  }
  assert.equal(resolveSubagentDefaultFlashSelection(null), undefined);
  assert.equal(resolveSubagentDefaultFlashSelection(undefined), undefined);
});

test("内置子智能体默认模型规则：同 Provider Flash，档位由解析器按主动选模型补", () => {
  const parent = {
    providerId: "account:zai-team-coding-plan",
    modelId: "GLM-5.4",
    options: { reasoningLevel: "high" },
  };
  const calls: Array<{ selection: ModelSelection; options?: unknown }> = [];
  const result = resolveSubagentSelection({
    parentSelection: parent,
    applyDefaultModelRule: true,
    resolveSelection: flashResolver(calls),
  });
  assert.deepEqual(result, {
    hasConcreteModel: true,
    selection: {
      providerId: parent.providerId,
      modelId: SUBAGENT_DEFAULT_FLASH_MODEL_ID,
      options: { reasoningLevel: "max" },
    },
  });
  assert.deepEqual(calls, [
    {
      selection: { providerId: parent.providerId, modelId: SUBAGENT_DEFAULT_FLASH_MODEL_ID },
      options: { completeMissingReasoningLevel: true },
    },
  ]);
});

test("未启用默认规则、没有解析器或 Flash 解析失败时保持继承父模型", () => {
  const parent = {
    providerId: "account:zai-team-coding-plan",
    modelId: "GLM-5.4",
    options: { reasoningLevel: "high" },
  };
  const calls: Array<{ selection: ModelSelection; options?: unknown }> = [];
  assert.deepEqual(
    resolveSubagentSelection({
      parentSelection: parent,
      resolveSelection: flashResolver(calls),
    }),
    { hasConcreteModel: false, selection: parent },
  );
  assert.equal(calls.length, 0);

  assert.deepEqual(
    resolveSubagentSelection({ parentSelection: parent, applyDefaultModelRule: true }),
    { hasConcreteModel: false, selection: parent },
  );

  for (const failure of [
    { effectiveSelection: null, selectionIssue: "model-not-found" as const },
    { effectiveSelection: parent, selectionIssue: "model-not-found" as const },
    { effectiveSelection: null },
  ]) {
    assert.deepEqual(
      resolveSubagentSelection({
        parentSelection: parent,
        applyDefaultModelRule: true,
        resolveSelection: () => failure,
      }),
      { hasConcreteModel: false, selection: parent },
    );
  }
});

test("显式模型选择与内部 override 始终优先于默认规则", () => {
  const parent = {
    providerId: "account:zai-team-coding-plan",
    modelId: "GLM-5.4",
    options: { reasoningLevel: "high" },
  };
  const explicit = {
    providerId: parent.providerId,
    modelId: "GLM-5.1",
    options: { reasoningLevel: "high" },
  };
  const calls: Array<{ selection: ModelSelection; options?: unknown }> = [];
  const resolveSelection = flashResolver(calls);

  assert.equal(
    resolveSubagentSelection({
      profileSelection: explicit,
      parentSelection: parent,
      applyDefaultModelRule: true,
      resolveSelection,
    }).selection.modelId,
    "GLM-5.1",
  );
  assert.deepEqual(resolveSubagentSelection({
    overrideSelection: explicit,
    parentSelection: parent,
    applyDefaultModelRule: true,
    resolveSelection,
  }).selection, explicit);
  // 显式选择只走一次普通解析，不请求补档位。
  assert.equal(calls.length, 1);
  assert.equal(calls[0]?.options, undefined);
});

async function runChild(input: {
  parent: ModelSelection;
  agentType?: string;
  customProfile?: boolean;
  explicitBuiltIn?: ModelSelection;
}) {
  return withPermissionTestDirectory(async (directory) => {
    const calls: Array<{ selection: ModelSelection; options?: unknown }> = [];
    const effectiveSelections: ModelSelection[] = [];
    const model = permissionTestModel(() => completedModelResponse());
    const runtime = fixtureRuntime({
      directory,
      model,
      resolveEffectiveModelSelection: flashResolver(calls),
      modelFactory: (target) => {
        effectiveSelections.push(target.selection);
        return model;
      },
      config: {
        modelSelection: input.parent,
        subagents: {
          outputRootDir: directory,
          ...(input.explicitBuiltIn
            ? { builtInModelSelectionOverrides: { Explore: input.explicitBuiltIn } }
            : {}),
          ...(input.customProfile
            ? {
                profiles: [
                  {
                    name: "fixture-profile",
                    source: "user" as const,
                    description: "Fixture profile",
                    systemPrompt: "Return a fixture result",
                    tools: ["*"],
                  },
                ],
              }
            : {}),
        },
      },
    });
    try {
      const port = runtime.internal.subagentPort;
      assert.ok(port);
      const output = await port.run(
        childRequest(
          runtime.runtime,
          directory,
          input.agentType ?? (input.customProfile ? "fixture-profile" : "Explore"),
        ),
      );
      assert.equal(output.status, "completed");
      return { calls, effectiveSelections };
    } finally {
      runtime.runtime.beginShutdown();
    }
  });
}

test("运行期内置子智能体 Default：主代理 GLM-5.4 时实际使用同 Provider Flash", async () => {
  const parent = {
    providerId: "account:zai-team-coding-plan",
    modelId: "GLM-5.4",
    options: { reasoningLevel: "high" },
  };
  const result = await runChild({ parent });
  assert.equal(result.calls.length, 1);
  assert.deepEqual(result.calls[0]?.selection, {
    providerId: parent.providerId,
    modelId: SUBAGENT_DEFAULT_FLASH_MODEL_ID,
  });
  assert.deepEqual(result.effectiveSelections.at(-1), {
    providerId: parent.providerId,
    modelId: SUBAGENT_DEFAULT_FLASH_MODEL_ID,
    options: { reasoningLevel: "max" },
  });
});

test("运行期显式子智能体模型与自定义 profile 不套用默认规则", async () => {
  const parent = {
    providerId: "account:zai-team-coding-plan",
    modelId: "GLM-5.4",
    options: { reasoningLevel: "high" },
  };
  const explicit = {
    providerId: parent.providerId,
    modelId: "GLM-5.1",
    options: { reasoningLevel: "high" },
  };
  const explicitResult = await runChild({ parent, explicitBuiltIn: explicit });
  assert.equal(explicitResult.effectiveSelections.at(-1)?.modelId, "GLM-5.1");

  const customResult = await runChild({ parent, customProfile: true });
  assert.equal(customResult.calls.length, 0);
  assert.equal(customResult.effectiveSelections.at(-1)?.modelId, parent.modelId);
  assert.deepEqual(customResult.effectiveSelections.at(-1), parent);
});
