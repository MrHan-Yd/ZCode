import assert from "node:assert/strict";
import test from "node:test";
import {
  createZCodeAgentConnectionScope,
  readTrustedZCodeAgentV4Connection,
} from "../src/zcode-agent/zcodeAgentConnectionScope.js";
import type { IZCodeAgentService } from "../src/zcode-agent/zcodeAgent.js";

test("zcodeAgentConnectionScope 为 conversationTurnDirectoryV4 与 conversationRowsAroundV4 注入 trusted connection", async () => {
  const seenDirectoryModes: string[] = [];
  const seenAroundModes: string[] = [];

  const base = {
    helloConversationV4: async () => ({
      protocolVersion: 3,
      serverCapabilities: {},
      clientMode: "desktop-continuous",
      connectionId: "conn-1",
    }),
    initializeConversationV4: async () => {},
    conversationTurnDirectoryV4: async (params: unknown) => {
      const trusted = readTrustedZCodeAgentV4Connection(params);
      assert.ok(trusted, "turnDirectory 必须携带 trusted connection");
      seenDirectoryModes.push(trusted.clientMode);
      return {
        entries: [],
        totalCount: 0,
        nextCursor: null,
        atSeq: 1,
        atRevision: 1,
        atLogEpoch: "epoch-1",
      };
    },
    conversationRowsAroundV4: async (params: unknown) => {
      const trusted = readTrustedZCodeAgentV4Connection(params);
      assert.ok(trusted, "rowsAround 必须携带 trusted connection");
      seenAroundModes.push(trusted.clientMode);
      return {
        rows: [],
        totalCount: 0,
        hasOlder: false,
        hasNewer: false,
        atSeq: 1,
        atRevision: 1,
        atLogEpoch: "epoch-1",
      };
    },
    onDynamicConversationFrame: () => ({ dispose() {} }),
    onDynamicSessionsIndexFrame: () => ({ dispose() {} }),
    onDynamicWorkspaceConfigFrame: () => ({ dispose() {} }),
    onAgentRuntimeLifecycle: () => ({ dispose() {} }),
    onAgentRuntimeRestarted: () => ({ dispose() {} }),
  } as unknown as IZCodeAgentService;

  const scope = createZCodeAgentConnectionScope(base, {
    connectionId: "conn-1",
    clientMode: "desktop-continuous",
  });
  try {
    await scope.service.helloConversationV4();
    await scope.service.initializeConversationV4({
      kind: "clientHello",
      clientId: "client-1",
      appVersion: "4.1.6",
      protocolVersion: 3,
      capabilities: {},
    });
    await scope.service.conversationTurnDirectoryV4?.({
      workspacePath: "/repo",
      sessionId: "sess-1",
    });
    await scope.service.conversationRowsAroundV4?.({
      workspacePath: "/repo",
      sessionId: "sess-1",
      anchorRowId: 10,
    });
    assert.deepEqual(seenDirectoryModes, ["desktop-continuous"]);
    assert.deepEqual(seenAroundModes, ["desktop-continuous"]);
  } finally {
    await scope.dispose();
  }
});
