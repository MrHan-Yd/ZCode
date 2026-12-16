import assert from "node:assert/strict";
import test from "node:test";
import type { McpPort, McpServerConfig, McpServerStatus } from "@zcode/contracts";
import { createMcpConnectionPool } from "../src/mcp/pool.js";

function createFakeAdapter() {
  const connected: string[] = [];
  let closed = 0;
  const adapter = {
    async connectServer(name: string, config: McpServerConfig): Promise<McpServerStatus> {
      connected.push(`${name}:${config.type}`);
      return { status: "connected", transport: "stdio", toolCount: 0, updatedAt: "now" };
    },
    async connectConfiguredServers() {
      return { statuses: {}, tools: [] };
    },
    async disconnectServer() {
      return undefined;
    },
    async status() {
      return {
        memory: {
          status: "connected" as const,
          transport: "stdio" as const,
          toolCount: 0,
          updatedAt: "now",
        },
      };
    },
    async listTools() {
      return [];
    },
    async callTool() {
      return { content: [] };
    },
    async close() {
      closed += 1;
    },
  } as unknown as McpPort;
  return { adapter, connected, closeCount: () => closed };
}

test("默认 session 隔离：不同 lease 不共享进程，即使 workspace 相同", async () => {
  const fakes: Array<ReturnType<typeof createFakeAdapter>> = [];
  const pool = createMcpConnectionPool({
    idleGraceMs: 0,
    createAdapter: () => {
      const fake = createFakeAdapter();
      fakes.push(fake);
      return fake.adapter;
    },
  });
  try {
    const config: McpServerConfig = { type: "stdio", command: "memory" };
    const leaseA = pool.acquireLease({ leaseId: "session-a", sessionId: "s-a" });
    const leaseB = pool.acquireLease({ leaseId: "session-b", sessionId: "s-b" });
    await leaseA.connectServer("memory", config, { workspaceIdentity: "ws-1" });
    await leaseB.connectServer("memory", config, { workspaceIdentity: "ws-1" });
    assert.equal(fakes.length, 2);
    assert.equal(pool.stats().activeConnections, 2);
    await leaseA.close();
    await new Promise((resolve) => setTimeout(resolve, 0));
    assert.equal(fakes[0]?.closeCount(), 1);
    assert.equal(fakes[1]?.closeCount(), 0);
  } finally {
    await pool.close();
  }
});

test("workspace 共享：同 workspace 复用同一进程，引用计数归零才关闭；不同 workspace 隔离", async () => {
  const fakes: Array<ReturnType<typeof createFakeAdapter>> = [];
  const pool = createMcpConnectionPool({
    idleGraceMs: 0,
    createAdapter: () => {
      const fake = createFakeAdapter();
      fakes.push(fake);
      return fake.adapter;
    },
  });
  try {
    const config: McpServerConfig = {
      type: "stdio",
      command: "memory",
      isolation: "workspace",
    };
    const leaseC = pool.acquireLease({ leaseId: "session-c", sessionId: "s-c" });
    const leaseD = pool.acquireLease({ leaseId: "session-d", sessionId: "s-d" });
    const leaseE = pool.acquireLease({ leaseId: "session-e", sessionId: "s-e" });
    await leaseC.connectServer("memory", config, {
      workingDirectory: "C:/project",
      workspaceIdentity: "ws-1",
    });
    await leaseD.connectServer("memory", config, {
      workingDirectory: "D:/other-path-same-identity",
      workspaceIdentity: "ws-1",
    });
    await leaseE.connectServer("memory", config, {
      workingDirectory: "C:/project",
      workspaceIdentity: "ws-2",
    });
    assert.equal(fakes.length, 2);
    assert.equal(pool.stats().activeConnections, 2);

    await leaseC.close();
    await new Promise((resolve) => setTimeout(resolve, 0));
    assert.equal(fakes[0]?.closeCount(), 0, "仍有会话持有共享连接时不能关闭");

    await leaseD.close();
    await new Promise((resolve) => setTimeout(resolve, 0));
    assert.equal(fakes[0]?.closeCount(), 1, "最后一个共享会话释放后关闭");

    await leaseE.close();
    await new Promise((resolve) => setTimeout(resolve, 0));
    assert.equal(fakes[1]?.closeCount(), 1);
  } finally {
    await pool.close();
  }
});
