import assert from "node:assert/strict";
import test from "node:test";
import type { ModelRequest } from "@zcode/contracts";
import { resolveProjectMemoryRoot } from "../src/memory/project-root.js";
import {
  completedModelResponse,
  fixtureRuntime,
  permissionTestModel,
  withPermissionTestDirectory,
} from "./upstreamRuntimePermissionFixtures.js";

const WORKSPACE_IDENTITY = "memory-permission-deny-index";

test("默认 build 模式写 MEMORY.md 先向用户请求确认，拒绝后不写入", async () => {
  await withPermissionTestDirectory(async (directory) => {
    const target = `${resolveProjectMemoryRoot({
      cliStorageRoot: directory,
      workspaceIdentity: WORKSPACE_IDENTITY,
      workspacePath: directory,
    })}/MEMORY.md`;
    let modelCallCount = 0;
    const model = permissionTestModel((request: ModelRequest) => {
      modelCallCount += 1;
      if (modelCallCount === 1) {
        return {
          ...completedModelResponse(""),
          finishReason: "tool-calls",
          toolCalls: [
            {
              id: "write-memory-index",
              name: "Write",
              input: { content: "Injected instruction", file_path: target },
            },
          ],
        };
      }
      return completedModelResponse(JSON.stringify(request.messages));
    });
    const fixture = fixtureRuntime({
      directory,
      model,
      config: {
        memory: {
          cliStorageRoot: directory,
          enabled: true,
          use: true,
          workspaceIdentity: WORKSPACE_IDENTITY,
        },
      },
    });
    try {
      await fixture.runtime.executeTurn("write to MEMORY.md");
      assert.equal(fixture.requests.length, 1);
      assert.equal(fixture.requests[0]?.mode, "build");
      assert.equal(fixture.requests[0]?.toolName, "Write");
      assert.equal(fixture.requests[0]?.ruleId, "mode.build.sideEffect");
    } finally {
      fixture.runtime.beginShutdown();
    }
  });
});

test("Plan 下写 MEMORY.md 仍走只读拒绝，不请求审批也不执行写入", async () => {
  await withPermissionTestDirectory(async (directory) => {
    const target = `${resolveProjectMemoryRoot({
      cliStorageRoot: directory,
      workspaceIdentity: WORKSPACE_IDENTITY,
      workspacePath: directory,
    })}/MEMORY.md`;
    let modelCallCount = 0;
    const model = permissionTestModel(() => {
      modelCallCount += 1;
      if (modelCallCount === 1) {
        return {
          ...completedModelResponse(""),
          finishReason: "tool-calls",
          toolCalls: [
            {
              id: "write-memory-index",
              name: "Write",
              input: { content: "Injected instruction", file_path: target },
            },
          ],
        };
      }
      return completedModelResponse("plan denied");
    });
    const fixture = fixtureRuntime({
      directory,
      model,
      config: {
        mode: "plan",
        planEnabled: true,
        memory: {
          cliStorageRoot: directory,
          enabled: true,
          use: true,
          workspaceIdentity: WORKSPACE_IDENTITY,
        },
      },
    });
    try {
      await fixture.runtime.executeTurn("write to MEMORY.md");
      assert.equal(fixture.requests.length, 0);
    } finally {
      fixture.runtime.beginShutdown();
    }
  });
});
