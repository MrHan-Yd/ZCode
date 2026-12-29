import assert from "node:assert/strict";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js";
import { createApiDocShareService } from "../src/api-doc-share/apiDocShareService.js";

function textOf(result: unknown): string {
  if (
    !result ||
    typeof result !== "object" ||
    !("content" in result) ||
    !Array.isArray(result.content)
  ) {
    return "";
  }
  for (const item of result.content as unknown[]) {
    if (
      item &&
      typeof item === "object" &&
      "type" in item &&
      item.type === "text" &&
      "text" in item
    ) {
      return typeof item.text === "string" ? item.text : "";
    }
  }
  return "";
}

async function connectClient(url: string, token?: string): Promise<Client> {
  const client = new Client({ name: "test-client", version: "1.0.0" });
  const transport = new StreamableHTTPClientTransport(new URL(url), {
    requestInit: token ? { headers: { Authorization: `Bearer ${token}` } } : undefined,
  });
  await client.connect(transport);
  return client;
}

async function occupyPort(): Promise<{ port: number; close: () => Promise<void> }> {
  const srv = createServer();
  await new Promise<void>((resolveListen) => srv.listen(0, "127.0.0.1", () => resolveListen()));
  const address = srv.address();
  const port = typeof address === "object" && address ? address.port : 0;
  return {
    port,
    close: async () => {
      await new Promise<void>((resolveClose) => srv.close(() => resolveClose()));
    },
  };
}

test("project-scoped LAN MCP server isolates docs, updates live and enforces auth", async () => {
  const base = await mkdtemp(join(tmpdir(), "zcode-doc-mcp-"));
  let service: ReturnType<typeof createApiDocShareService> | null = null;
  const clients: Client[] = [];
  try {
    const rootA = join(base, "a");
    const rootB = join(base, "b");
    await mkdir(rootA, { recursive: true });
    await mkdir(rootB, { recursive: true });
    const docAPath = join(rootA, "api.md");
    await writeFile(
      docAPath,
      "# 接口A\n\n项目A摘要。\n\n## 查询接口\nGET /a\n\n## 删除接口\nDELETE /a",
    );
    await writeFile(join(rootB, "b.md"), "# 接口B\nSECRET-B-DOC");

    service = createApiDocShareService({ dataDir: join(base, "cfg") });
    const projA = await service.addProject({ rootDir: rootA, label: "项目A" });
    const projB = await service.addProject({ rootDir: rootB, label: "项目B" });
    assert.ok(projA.ok && projB.ok);
    if (!projA.ok || !projB.ok) return;

    await service.setProjectDocs({ projectKey: projA.value.projectKey, selectedPaths: ["api.md"] });
    await service.setProjectDocs({ projectKey: projB.value.projectKey, selectedPaths: ["b.md"] });

    // 运行中改配置：port 0 让系统分配空闲端口，监听地址仅本机回环用于测试
    await service.updateServerSettings({ host: "127.0.0.1", port: 0 });
    const started = await service.startServer();
    assert.ok(started.ok);
    if (!started.ok) return;
    const state = started.value;
    assert.equal(state.runtime.running, true);
    const baseUrl = `http://127.0.0.1:${state.runtime.port}`;
    const urlA = `${baseUrl}/mcp/${projA.value.shareId}`;
    const urlB = `${baseUrl}/mcp/${projB.value.shareId}`;

    const health = await fetch(`${baseUrl}/healthz`);
    assert.equal(health.status, 200);

    const clientA = await connectClient(urlA);
    clients.push(clientA);
    const tools = await clientA.listTools();
    assert.deepEqual(tools.tools.map((t) => t.name).sort(), ["get_api_doc", "list_api_docs"]);
    for (const tool of tools.tools) {
      assert.equal(tool.annotations?.readOnlyHint, true);
      assert.equal(tool.annotations?.destructiveHint, false);
    }

    const listA = await clientA.callTool({ name: "list_api_docs", arguments: {} });
    const listAText = textOf(listA);
    assert.ok(listAText.includes("api.md"));
    assert.ok(
      !listAText.includes("GET /a") && !listAText.includes("DELETE /a"),
      "list 不得返回正文接口内容",
    );
    assert.ok(!listAText.includes("b.md"));

    const crossGet = await clientA.callTool({ name: "get_api_doc", arguments: { id: "b.md" } });
    assert.equal(crossGet.isError, true);

    const fullA = await clientA.callTool({ name: "get_api_doc", arguments: { id: "api.md" } });
    assert.ok(textOf(fullA).includes("SECRET") === false && textOf(fullA).includes("DELETE /a"));
    const secA = await clientA.callTool({
      name: "get_api_doc",
      arguments: { id: "api.md", section: "查询接口" },
    });
    assert.ok(textOf(secA).includes("GET /a"));
    assert.ok(!textOf(secA).includes("DELETE /a"));

    const missingSec = await clientA.callTool({
      name: "get_api_doc",
      arguments: { id: "api.md", section: "不存在" },
    });
    assert.equal(missingSec.isError, true);
    assert.ok(textOf(missingSec).includes("查询接口"));

    // 实时勾选新文件不重启、不重连即可见；取消勾选立即不可读；修改源文件立即读到新内容
    await writeFile(join(rootA, "second.md"), "# 第二篇\nV1-CONTENT");
    await service.setProjectDocs({
      projectKey: projA.value.projectKey,
      selectedPaths: ["api.md", "second.md"],
    });
    const listAfterAdd = textOf(await clientA.callTool({ name: "list_api_docs", arguments: {} }));
    assert.ok(listAfterAdd.includes("second.md"));
    const v1 = textOf(
      await clientA.callTool({ name: "get_api_doc", arguments: { id: "second.md" } }),
    );
    assert.ok(v1.includes("V1-CONTENT"));
    await writeFile(join(rootA, "second.md"), "# 第二篇\nV2-UPDATED");
    const v2 = textOf(
      await clientA.callTool({ name: "get_api_doc", arguments: { id: "second.md" } }),
    );
    assert.ok(v2.includes("V2-UPDATED") && !v2.includes("V1-CONTENT"));

    // 项目 B 只能看到自己的 b.md
    const clientB = await connectClient(urlB);
    clients.push(clientB);
    const listB = textOf(await clientB.callTool({ name: "list_api_docs", arguments: {} }));
    assert.ok(listB.includes("b.md") && !listB.includes("api.md"));

    // 未知 shareId 返回 404（带 token 场景测试）
    await service.updateServerSettings({ token: "secret-token" });
    await assert.rejects(
      clientA.callTool({ name: "list_api_docs", arguments: {} }),
      /401|Unauthorized/i,
    );
    const badAuth = await fetch(urlA, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    });
    assert.equal(badAuth.status, 401);

    const authedUnknown = await fetch(`${baseUrl}/mcp/p-0000000000`, {
      method: "POST",
      headers: { "Content-Type": "application/json", Authorization: "Bearer secret-token" },
      body: "{}",
    });
    assert.equal(authedUnknown.status, 404);
    const badMethod = await fetch(urlA, {
      method: "PUT",
      headers: { Authorization: "Bearer secret-token" },
    });
    assert.equal(badMethod.status, 405);

    const clientAuthed = await connectClient(urlA, "secret-token");
    clients.push(clientAuthed);
    const okAgain = await clientAuthed.callTool({
      name: "get_api_doc",
      arguments: { id: "api.md" },
    });
    assert.ok(textOf(okAgain).includes("GET /a"));

    // 移除共享记录后对应 URL 立即失效（404）
    await service.removeProject({ projectKey: projB.value.projectKey });
    const goneProjectB = await fetch(urlB, {
      method: "POST",
      headers: { "Content-Type": "application/json", Authorization: "Bearer secret-token" },
      body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "ping" }),
    });
    assert.equal(goneProjectB.status, 404);

    // 重复停止幂等
    assert.ok((await service.stopServer()).ok);
    assert.ok((await service.stopServer()).ok);
    assert.equal((await service.getState()).runtime.running, false);
  } finally {
    for (const client of clients) await client.close().catch(() => {});
    if (service) await service.disposeAllAndWait();
    await rm(base, { recursive: true, force: true });
  }
});

test("port conflict returns start-failed and recovers after port freed", async () => {
  const base = await mkdtemp(join(tmpdir(), "zcode-doc-port-"));
  let service: ReturnType<typeof createApiDocShareService> | null = null;
  const blocker = await occupyPort();
  try {
    service = createApiDocShareService({ dataDir: join(base, "cfg") });
    await service.updateServerSettings({ host: "127.0.0.1", port: blocker.port });
    const failed = await service.startServer();
    assert.equal(failed.ok, false);
    assert.equal((await service.getState()).runtime.running, false);

    await blocker.close();
    const started = await service.startServer();
    assert.ok(started.ok && started.value.runtime.port === blocker.port);
    // 幂等重复启动
    assert.ok((await service.startServer()).ok);
  } finally {
    await blocker.close().catch(() => {});
    if (service) await service.disposeAllAndWait();
    await rm(base, { recursive: true, force: true });
  }
});
