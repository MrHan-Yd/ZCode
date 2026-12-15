import assert from "node:assert/strict";
import test from "node:test";
import { createSessionId, markUnparsedToolInput } from "@zcode/contracts";
import { defaultPermissionConfig, PermissionService } from "../src/runtime/deps.js";
import { createToolExecutor } from "../src/tool/executor.js";
import { createErrorResult } from "../src/tool/executor/errors.js";
import {
  createUnparsedToolInputError,
  getInitialInputValidationModelContent,
} from "../src/tool/executor/validation.js";
import { writeToolEntry } from "../src/tool/handlers/write.js";
import { createToolRegistry } from "../src/tool/registry.js";

test("非法 JSON 入参在 executor 侧返回可读错误且不进入 schema 校验", () => {
  const raw = '{"path": "C:\\tmp';
  const marked = markUnparsedToolInput(raw);
  const error = createUnparsedToolInputError("Read", marked);
  assert.ok(error);
  const modelContent = getInitialInputValidationModelContent(error);
  assert.match(modelContent ?? "", /could not be parsed as JSON/u);
  assert.match(modelContent ?? "", /first .* bytes/u);
  assert.equal(modelContent?.includes(raw), true);

  const result = createErrorResult(
    { id: "call-1", name: "Read", input: marked },
    error,
  );
  assert.equal(result.success, false);
  assert.match(String(result.modelContent), /InputValidationError: Read/u);
  assert.equal(JSON.stringify(marked), "{}");
});

test("普通空对象不触发未解析 JSON 错误", () => {
  assert.equal(createUnparsedToolInputError("Read", {}), undefined);
  assert.equal(createUnparsedToolInputError("Read", undefined), undefined);
});

test("executor 在编排策略、runtime schema 与 validateInput 之前拒绝非法 JSON 入参", async () => {
  let runtimeSchemaCalls = 0;
  let validateInputCalls = 0;
  let handlerCalls = 0;
  const registry = createToolRegistry();
  registry.register({
    ...writeToolEntry,
    runtimeInputSchema: {
      safeParse(value: unknown) {
        runtimeSchemaCalls += 1;
        return { success: true, data: value };
      },
    },
    validateInput: () => {
      validateInputCalls += 1;
      return { result: true };
    },
    handler: async () => {
      handlerCalls += 1;
      return { ok: true };
    },
  });
  const executor = createToolExecutor({
    registry,
    permissionService: new PermissionService(defaultPermissionConfig),
    emitEvent: async () => undefined,
    sessionId: createSessionId("unparsed-input-session"),
    hardAllowedToolNames: [],
    getWorkingDirectory: () => "/workspace",
    getWorkspaceRoot: () => "/workspace",
    getMode: () => "build",
  });
  const result = await executor.execute({
    id: "unparsed-1",
    name: "Write",
    input: markUnparsedToolInput('{"file_path": "/workspace/a.txt"'),
  });
  assert.equal(result.success, false);
  assert.match(result.error?.message ?? "", /could not be parsed as JSON/u);
  assert.equal(runtimeSchemaCalls, 0);
  assert.equal(validateInputCalls, 0);
  assert.equal(handlerCalls, 0);
});
