import assert from "node:assert/strict";
import test from "node:test";
import { convertToZCodeAgentMcpServer } from "@zcode/shared";
import {
  EMPTY_FORM,
  formToConfig,
  formToJsonDraft,
  jsonDraftToForm,
  serverToForm,
  type FormState,
} from "../src/settings/mcpSettingsShared.js";

function baseForm(overrides: Partial<FormState> = {}): FormState {
  return {
    ...EMPTY_FORM,
    name: "memory",
    command: "npx",
    args: "-y @modelcontextprotocol/server-memory",
    ...overrides,
  };
}

test("同项目会话共用进程开关默认关闭且不落配置字段", () => {
  assert.equal(EMPTY_FORM.isolation, "");
  assert.equal("isolation" in formToConfig(baseForm()), false);
});

test("stdio 与 HTTP 配置均保留 isolation=workspace", () => {
  const stdio = formToConfig(baseForm({ isolation: "workspace" }));
  assert.equal(stdio.isolation, "workspace");

  const http = formToConfig(
    baseForm({
      type: "http",
      url: "https://mcp.example.com/mcp",
      isolation: "workspace",
    }),
  );
  assert.equal(http.isolation, "workspace");
});

test("共享 DTO 透传 isolation，未设置时不写字段", () => {
  const workspace = convertToZCodeAgentMcpServer("memory", {
    type: "stdio",
    command: "npx",
    isolation: "workspace",
  });
  assert.equal(workspace?.isolation, "workspace");

  const legacy = convertToZCodeAgentMcpServer("memory", {
    type: "stdio",
    command: "npx",
  });
  assert.equal(legacy && "isolation" in legacy ? legacy.isolation : undefined, undefined);
});

test("serverToForm 只识别 workspace，其余值归一为未设置", () => {
  const server = {
    id: "memory",
    name: "memory",
    config: { type: "stdio", command: "npx", isolation: "workspace" as const },
    enabled: true,
    source: "zcodeagentmcp" as const,
    scope: "user" as const,
  };
  assert.equal(serverToForm(server).isolation, "workspace");
  assert.equal(
    serverToForm({
      ...server,
      config: { ...server.config, isolation: "session" as const },
    }).isolation,
    "",
  );
  assert.equal(
    serverToForm({
      ...server,
      config: { ...server.config, isolation: "bogus" as never },
    }).isolation,
    "",
  );
});

test("JSON 模式往返保留 isolation=workspace", () => {
  const form = baseForm({ isolation: "workspace" });
  const draft = formToJsonDraft(form);
  const parsed = jsonDraftToForm(draft, form);
  assert.equal(parsed.isolation, "workspace");
  assert.equal(formToConfig(parsed).isolation, "workspace");

  const restored = jsonDraftToForm(
    JSON.stringify({
      memory: {
        type: "stdio",
        command: "npx",
        args: ["-y", "@modelcontextprotocol/server-memory"],
        isolation: "workspace",
      },
    }),
    form,
  );
  assert.equal(restored.isolation, "workspace");
});
