import assert from "node:assert/strict";
import test from "node:test";
import { shouldRegisterComposerModelSelection } from "../src/hooks/useComposerModelSelection.js";
import { createComposerModelSelectionPort } from "../src/v4/composer/composerModelSelectionPort.js";

test("模型选择端口不因 pane 失焦而注销，只受可见性、只读与辅助对话约束", () => {
  assert.equal(
    shouldRegisterComposerModelSelection({
      focused: false,
      telemetryVisible: true,
      readOnly: false,
      selectionSideChat: false,
    }),
    true,
  );
  assert.equal(
    shouldRegisterComposerModelSelection({
      focused: true,
      telemetryVisible: false,
      readOnly: false,
      selectionSideChat: false,
    }),
    false,
  );
  assert.equal(
    shouldRegisterComposerModelSelection({
      focused: true,
      telemetryVisible: true,
      readOnly: true,
      selectionSideChat: false,
    }),
    false,
  );
  assert.equal(
    shouldRegisterComposerModelSelection({
      focused: true,
      telemetryVisible: true,
      readOnly: false,
      selectionSideChat: true,
    }),
    false,
  );
});

test("模型选择端口按会话 scope 隔离，旧清理不删除新注册", () => {
  const port = createComposerModelSelectionPort();
  const sessionA = { workspacePath: "C:/repo", sessionId: "session-a" };
  const sessionB = { workspacePath: "C:/repo", sessionId: "session-b" };
  const modelA = { providerId: "provider-a", modelId: "model-a" };
  const modelB = { providerId: "provider-b", modelId: "model-b" };
  const modelA2 = { providerId: "provider-a", modelId: "model-a-2" };

  const disposeA = port.register(sessionA, () => modelA);
  const disposeB = port.register(sessionB, () => modelB);
  assert.deepEqual(port.read(sessionA), modelA);
  assert.deepEqual(port.read(sessionB), modelB);

  const disposeA2 = port.register(sessionA, () => modelA2);
  disposeA();
  assert.deepEqual(port.read(sessionA), modelA2);
  disposeA2();
  disposeB();
  assert.equal(port.read(sessionA), null);
  assert.equal(port.read(sessionB), null);
});
