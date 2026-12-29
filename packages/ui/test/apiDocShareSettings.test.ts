import { buildDocDirectoryGroups, toDocListItem } from "../src/api-doc-share/apiDocGrouping.js";
import assert from "node:assert/strict";
import test from "node:test";
import {
  buildAgentConnectExamples,
  buildApiDocShareClientConfigSnippet,
  findSharedProjectByRootDir,
  isSameLocalDir,
  resolveProjectMcpUrl,
} from "../src/api-doc-share/apiDocShareHelpers.js";

test("findSharedProjectByRootDir matches Windows separators and casing", () => {
  const projects = [
    { rootDir: "D:\\work\\proj-a", id: "a" },
    { rootDir: "D:\\work\\proj-b", id: "b" },
  ];
  assert.ok(isSameLocalDir("D:/work/proj-a/", "d:\\work\\proj-a"));
  assert.equal(findSharedProjectByRootDir(projects, "d:/WORK/proj-a/")?.id, "a");
  assert.equal(findSharedProjectByRootDir(projects, "d:/work/proj-c"), undefined);
});

test("buildApiDocShareClientConfigSnippet omits auth headers when token is disabled", () => {
  const raw = buildApiDocShareClientConfigSnippet({
    url: "http://192.168.1.20:7321/mcp/p-abc1234567",
    projectLabel: "推广项目库",
    tokenEnabled: false,
  });
  const parsed = JSON.parse(raw) as { mcpServers: Record<string, Record<string, unknown>> };
  const entry = Object.values(parsed.mcpServers)[0];
  assert.ok(entry);
  assert.equal(entry.type, "http");
  assert.equal(entry.url, "http://192.168.1.20:7321/mcp/p-abc1234567");
  assert.equal("headers" in entry, false);
});

test("buildApiDocShareClientConfigSnippet uses placeholder token and never embeds real token", () => {
  const raw = buildApiDocShareClientConfigSnippet({
    url: "http://192.168.1.20:7321/mcp/p-abc1234567",
    projectLabel: "Order API",
    tokenEnabled: true,
  });
  const parsed = JSON.parse(raw) as {
    mcpServers: Record<string, { headers: Record<string, string> }>;
  };
  assert.equal(
    parsed.mcpServers["api-docs-order-api"]?.headers.Authorization,
    "Bearer <后端提供的 token>",
  );
});

test("resolveProjectMcpUrl strips trailing slashes on base url", () => {
  assert.equal(
    resolveProjectMcpUrl("http://192.168.1.20:7321/", "p-0123456789"),
    "http://192.168.1.20:7321/mcp/p-0123456789",
  );
});

test("buildAgentConnectExamples builds valid per-agent snippets with URL and placeholder token", () => {
  const url = "http://192.168.1.66:7321/mcp/p-1c52d7ba12";
  const noToken = buildAgentConnectExamples({ url, projectLabel: "推广库", tokenEnabled: false });
  assert.deepEqual(
    noToken.map((e) => e.id),
    ["dsh", "claude-code", "cursor", "zcode", "vscode"],
  );
  for (const item of noToken) {
    assert.ok(item.code.includes(url), item.id);
  }
  const cursorJson = JSON.parse(noToken[2]!.code) as Record<
    string,
    Record<string, Record<string, unknown>>
  >;
  assert.equal(cursorJson.mcpServers["api-docs-project"]?.url, url);
  assert.equal("headers" in cursorJson.mcpServers["api-docs-project"]!, false);
  const vscodeJson = JSON.parse(noToken[4]!.code) as Record<
    string,
    Record<string, Record<string, unknown>>
  >;
  assert.equal(vscodeJson.servers["api-docs-project"]?.type, "http");

  const withToken = buildAgentConnectExamples({ url, projectLabel: "Order", tokenEnabled: true });
  assert.ok(
    withToken[1]!.code.includes("--header") &&
      withToken[1]!.code.includes("Bearer <后端提供的 token>"),
  );
  for (const item of [withToken[2]!, withToken[3]!, withToken[4]!]) {
    assert.ok(item.code.includes("<后端提供的 token>"));
    const parsed = JSON.parse(item.code) as Record<
      string,
      Record<string, Record<string, { headers: Record<string, string> }>>
    >;
    const group = parsed.mcpServers ?? parsed.servers;
    assert.ok(group);
  }
});

test("DSH example uses streamable-http YAML plugin and safe serverName (no dots, <=32 chars)", () => {
  const examples = buildAgentConnectExamples({
    url: "http://192.168.1.66:7321/mcp/p-537b325ba9",
    projectLabel: "my.proj name that is very long indeed over thirty two chars",
    tokenEnabled: true,
  });
  const dsh = examples[0]!;
  assert.equal(dsh.id, "dsh");
  assert.ok(dsh.code.includes("name: '@deepseek-ai/dsh-mcp-client'"));
  assert.ok(dsh.code.includes("transport: streamable-http"));
  assert.ok(dsh.code.includes("url: http://192.168.1.66:7321/mcp/p-537b325ba9"));
  assert.ok(dsh.code.includes("Authorization: 'Bearer <后端提供的 token>'"));
  const match = /serverName: ([^\n]+)/.exec(dsh.code);
  assert.ok(match?.[1] && /^[A-Za-z0-9_-]{1,32}$/.test(match[1]));
  const noTokenDsh = buildAgentConnectExamples({
    url: "http://x/mcp/p-1",
    projectLabel: "abc",
    tokenEnabled: false,
  })[0]!.code;
  assert.ok(!noTokenDsh.includes("headers:"));
});

test("buildDocDirectoryGroups groups by top-level dir with root first and dot-dirs last", () => {
  const paths = [
    "README.md",
    "docs/api/user.md",
    "docs/guide/intro.md",
    ".opencode/agents/a.md",
    ".opencode/skills/SKILL.md",
    "server/readme.md",
  ];
  const items = paths.map((p) => toDocListItem(p, "根目录"));
  const groups = buildDocDirectoryGroups(items, ["docs/api/user.md", "server/readme.md"], "根目录");
  assert.deepEqual(
    groups.map((g) => g.key),
    ["", "docs", "server", ".opencode"],
  );
  assert.equal(groups[0]!.label, "根目录");
  assert.equal(groups[1]!.selectedCount, 1);
  assert.equal(groups[1]!.rows.length, 2);
  assert.equal(groups[3]!.rows.length, 2);
  const agentItem = toDocListItem(".opencode/skills/SKILL.md", "根目录");
  assert.equal(agentItem.name, "SKILL.md");
});
