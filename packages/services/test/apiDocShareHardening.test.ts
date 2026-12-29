import assert from "node:assert/strict";
import { request as httpRequest } from "node:http";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js";
import { createApiDocShareService } from "../src/api-doc-share/apiDocShareService.js";

test("ignored directories are also blocked at MCP read layer even if forced into selectedPaths", async () => {
  const base = await mkdtemp(join(tmpdir(), "zcode-doc-hardening-"));
  let service: ReturnType<typeof createApiDocShareService> | null = null;
  let client: Client | null = null;
  try {
    const rootDir = join(base, "repo");
    await mkdir(join(rootDir, ".opencode"), { recursive: true });
    await writeFile(join(rootDir, ".opencode", "secret-agent.md"), "AGENT-INTERNAL-SECRET");
    service = createApiDocShareService({ dataDir: join(base, "cfg") });
    const added = await service.addProject({ rootDir, label: "repo" });
    assert.ok(added.ok);
    if (!added.ok) return;
    await service.setIgnoredDirs({
      projectKey: added.value.projectKey,
      ignoredDirs: [".opencode"],
    });
    // 绕过 UI 强行把被忽略目录里的文件放进 selectedPaths（服务端 setProjectDocs 不查忽略表）。
    await service.setProjectDocs({
      projectKey: added.value.projectKey,
      selectedPaths: [".opencode/secret-agent.md"],
    });
    await service.updateServerSettings({ host: "127.0.0.1", port: 0 });
    const started = await service.startServer();
    assert.ok(started.ok);
    if (!started.ok) return;

    const url = `http://127.0.0.1:${started.value.runtime.port}/mcp/${added.value.shareId}`;
    client = new Client({ name: "hardening-test", version: "1.0.0" });
    await client.connect(new StreamableHTTPClientTransport(new URL(url)));

    const listed = JSON.stringify(await client.callTool({ name: "list_api_docs", arguments: {} }));
    assert.ok(!listed.includes("secret-agent.md"), "list_api_docs 不应列出被忽略目录下的文件");
    const fetched = await client.callTool({
      name: "get_api_doc",
      arguments: { id: ".opencode/secret-agent.md" },
    });
    const text = JSON.stringify(fetched);
    assert.equal(fetched.isError, true);
    assert.ok(!text.includes("AGENT-INTERNAL-SECRET"), "get_api_doc 不得泄露被忽略文件内容");
  } finally {
    if (client) await client.close().catch(() => {});
    if (service) await service.disposeAllAndWait();
    await rm(base, { recursive: true, force: true });
  }
});

test("dispose during startServer never leaves a listening port behind", async () => {
  for (let round = 0; round < 8; round += 1) {
    const base = await mkdtemp(join(tmpdir(), "zcode-doc-race-"));
    try {
      const service = createApiDocShareService({ dataDir: join(base, "cfg") });
      await service.updateServerSettings({ host: "127.0.0.1", port: 0 });
      const starting = service.startServer();
      // 不等待 startServer 完成立即 dispose（模拟 Host 关闭与服务启动并发）。
      await service.disposeAllAndWait();
      await starting;
      const state = await service.getState();
      assert.equal(state.runtime.running, false);
      // 再启动必须拒绝（服务已 disposed）
      const after = await service.startServer();
      assert.equal(after.ok, false);
      assert.equal((await service.getState()).runtime.running, false);
    } finally {
      await rm(base, { recursive: true, force: true });
    }
  }
});

test("POST /mcp/<shareId> rejects declared oversized Content-Length with 413", async () => {
  const base = await mkdtemp(join(tmpdir(), "zcode-doc-413-"));
  let service: ReturnType<typeof createApiDocShareService> | null = null;
  try {
    const rootDir = join(base, "repo");
    await mkdir(rootDir, { recursive: true });
    service = createApiDocShareService({ dataDir: join(base, "cfg") });
    await service.addProject({ rootDir });
    await service.updateServerSettings({ host: "127.0.0.1", port: 0 });
    const started = await service.startServer();
    assert.ok(started.ok);
    if (!started.ok) return;

    const status = await new Promise<number>((resolveStatus, rejectStatus) => {
      const req = httpRequest(
        {
          host: "127.0.0.1",
          port: started.value.runtime.port,
          path: `/mcp/${service && "x"}`,
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "Content-Length": String(2 * 1024 * 1024),
          },
        },
        (res) => {
          res.resume();
          res.on("end", () => resolveStatus(res.statusCode ?? 0));
        },
      );
      req.on("error", rejectStatus);
      req.end();
    });
    assert.equal(status, 413);
  } finally {
    if (service) await service.disposeAllAndWait();
    await rm(base, { recursive: true, force: true });
  }
});

test("port 0 auto-assigned port is persisted so restart keeps the same fixed port", async () => {
  const base = await mkdtemp(join(tmpdir(), "zcode-doc-sticky-"));
  let service: ReturnType<typeof createApiDocShareService> | null = null;
  try {
    service = createApiDocShareService({ dataDir: join(base, "cfg") });
    await service.updateServerSettings({ host: "127.0.0.1", port: 0 });
    const started = await service.startServer();
    assert.ok(started.ok);
    if (!started.ok) return;
    const assignedPort = started.value.runtime.port;
    assert.ok(assignedPort > 0);
    // settings.port 已被回写为固定端口号（不再是 0）
    assert.equal(started.value.settings.port, assignedPort);
    await service.disposeAllAndWait();

    service = createApiDocShareService({ dataDir: join(base, "cfg") });
    const restarted = await service.startServer();
    assert.ok(restarted.ok);
    if (restarted.ok) assert.equal(restarted.value.runtime.port, assignedPort);
  } finally {
    if (service) await service.disposeAllAndWait();
    await rm(base, { recursive: true, force: true });
  }
});

test("changing listener port to an occupied port fails but restores old listener so existing clients keep working", async () => {
  const base = await mkdtemp(join(tmpdir(), "zcode-doc-rollback-"));
  let service: ReturnType<typeof createApiDocShareService> | null = null;
  const blocker = (await import("node:http")).createServer();
  try {
    await new Promise<void>((resolveListen) =>
      blocker.listen(0, "127.0.0.1", () => resolveListen()),
    );
    const bAddress = blocker.address();
    const occupiedPort = typeof bAddress === "object" && bAddress ? bAddress.port : 0;

    service = createApiDocShareService({ dataDir: join(base, "cfg") });
    await service.updateServerSettings({ host: "127.0.0.1", port: 0 });
    const started = await service.startServer();
    assert.ok(started.ok);
    if (!started.ok) return;
    const originalPort = started.value.runtime.port;

    const changed = await service.updateServerSettings({ port: occupiedPort });
    assert.equal(changed.ok, false);
    const state = await service.getState();
    assert.equal(state.runtime.running, true, "改端口失败后原监听必须恢复运行");
    assert.equal(state.runtime.port, originalPort);

    const health = await fetch(`http://127.0.0.1:${originalPort}/healthz`);
    assert.equal(health.status, 200);
  } finally {
    if (service) await service.disposeAllAndWait();
    await new Promise<void>((resolveClose) => blocker.close(() => resolveClose()));
    await rm(base, { recursive: true, force: true });
  }
});

test("get_api_doc falls back to case-insensitive match only within selected docs", async () => {
  const base = await mkdtemp(join(tmpdir(), "zcode-doc-case-"));
  let service: ReturnType<typeof createApiDocShareService> | null = null;
  let client: Client | null = null;
  try {
    const rootDir = join(base, "repo");
    await mkdir(join(rootDir, "docs"), { recursive: true });
    await writeFile(join(rootDir, "docs", "OrderAPI.md"), "# 订单接口\nOK-CONTENT");
    await writeFile(join(rootDir, "docs", "Unshared.md"), "SHOULD-NOT-READ");
    service = createApiDocShareService({ dataDir: join(base, "cfg") });
    const added = await service.addProject({ rootDir });
    assert.ok(added.ok);
    if (!added.ok) return;
    await service.setProjectDocs({
      projectKey: added.value.projectKey,
      selectedPaths: ["docs/OrderAPI.md"],
    });
    await service.updateServerSettings({ host: "127.0.0.1", port: 0 });
    const started = await service.startServer();
    assert.ok(started.ok);
    if (!started.ok) return;

    client = new Client({ name: "case-test", version: "1.0.0" });
    await client.connect(
      new StreamableHTTPClientTransport(
        new URL(`http://127.0.0.1:${started.value.runtime.port}/mcp/${added.value.shareId}`),
      ),
    );
    const okRes = await client.callTool({
      name: "get_api_doc",
      arguments: { id: "DOCS/orderapi.md" },
    });
    assert.ok(!okRes.isError);
    assert.ok(JSON.stringify(okRes).includes("OK-CONTENT"));
    const badRes = await client.callTool({
      name: "get_api_doc",
      arguments: { id: "docs/unshared.md" },
    });
    assert.equal(badRes.isError, true);
  } finally {
    if (client) await client.close().catch(() => {});
    if (service) await service.disposeAllAndWait();
    await rm(base, { recursive: true, force: true });
  }
});
