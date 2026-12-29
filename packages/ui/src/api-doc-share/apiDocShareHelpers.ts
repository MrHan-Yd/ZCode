export const API_DOC_TOKEN_PLACEHOLDER = "<后端提供的 token>";

function buildServerName(projectLabel: string): string {
  const clean = projectLabel
    .toLowerCase()
    .replace(/[^a-z0-9._-]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return `api-docs-${clean || "project"}`;
}

/** 构造可复制的 MCP 客户端配置片段（token 占位符不暴露真实令牌，与公开分享口径一致）。 */
export function buildApiDocShareClientConfigSnippet(params: {
  url: string;
  projectLabel: string;
  tokenEnabled: boolean;
}): string {
  const entry: Record<string, unknown> = { type: "http", url: params.url };
  if (params.tokenEnabled) {
    entry.headers = { Authorization: `Bearer ${API_DOC_TOKEN_PLACEHOLDER}` };
  }
  return JSON.stringify({ mcpServers: { [buildServerName(params.projectLabel)]: entry } }, null, 2);
}

export type ApiDocAgentExampleId = "dsh" | "claude-code" | "cursor" | "zcode" | "vscode";

export interface ApiDocAgentConnectExample {
  id: ApiDocAgentExampleId;
  title: string;
  hintKey: string;
  code: string;
}

/**
 * 常见 Agent 连接示例：只接收 url / 名称 / 是否开启 token，绝不接收真实 Token，
 * 示例里统一用 API_DOC_TOKEN_PLACEHOLDER，保证复制出去也不会泄露密钥。
 */
export function buildAgentConnectExamples(params: {
  url: string;
  projectLabel: string;
  tokenEnabled: boolean;
}): ApiDocAgentConnectExample[] {
  const name = buildServerName(params.projectLabel);
  const authHeader = `Bearer ${API_DOC_TOKEN_PLACEHOLDER}`;

  const claudeArgs = [
    "claude mcp add",
    "--transport http",
    name,
    params.url,
    ...(params.tokenEnabled ? ["--header", `"Authorization: ${authHeader}"`] : []),
  ];

  const cursorEntry: Record<string, unknown> = { url: params.url };
  const zcodeEntry: Record<string, unknown> = { type: "http", url: params.url };
  const vscodeEntry: Record<string, unknown> = { type: "http", url: params.url };
  if (params.tokenEnabled) {
    const headers = { Authorization: authHeader };
    cursorEntry.headers = headers;
    zcodeEntry.headers = headers;
    vscodeEntry.headers = headers;
  }

  // DSH 官方约束：serverName 匹配 [A-Za-z0-9_-]{1,32}（不允许点号），config 里 transport 用 streamable-http。
  const dshServerName = name.replace(/[^A-Za-z0-9_-]/g, "-").slice(0, 32);
  const dshLines = [
    "- insert:",
    `    - id: mcp-${dshServerName}`,
    "      name: '@deepseek-ai/dsh-mcp-client'",
    "      config:",
    `        serverName: ${dshServerName}`,
    "        transport: streamable-http",
    `        url: ${params.url}`,
  ];
  if (params.tokenEnabled) {
    dshLines.push(
      "        headers:",
      `          Authorization: 'Bearer ${API_DOC_TOKEN_PLACEHOLDER}'`,
    );
  }

  return [
    {
      id: "dsh",
      title: "DSH",
      hintKey: "workspace.apiDocShare.examples.hint.dsh",
      code: dshLines.join("\n"),
    },
    {
      id: "claude-code",
      title: "Claude Code",
      hintKey: "workspace.apiDocShare.examples.hint.claudeCode",
      code: claudeArgs.join(" "),
    },
    {
      id: "cursor",
      title: "Cursor",
      hintKey: "workspace.apiDocShare.examples.hint.cursor",
      code: JSON.stringify({ mcpServers: { [name]: cursorEntry } }, null, 2),
    },
    {
      id: "zcode",
      title: "ZCode / WorkBuddy",
      hintKey: "workspace.apiDocShare.examples.hint.zcode",
      code: JSON.stringify({ mcpServers: { [name]: zcodeEntry } }, null, 2),
    },
    {
      id: "vscode",
      title: "VS Code",
      hintKey: "workspace.apiDocShare.examples.hint.vscode",
      code: JSON.stringify({ servers: { [name]: vscodeEntry } }, null, 2),
    },
  ];
}

export function resolveProjectMcpUrl(baseUrl: string, shareId: string): string {
  return `${baseUrl.replace(/\/+$/, "")}/mcp/${shareId}`;
}

/** 统一正斜杠、去掉尾斜杠并按小写比较本机路径（兼容 Windows 大小写与分隔符差异）。 */
export function isSameLocalDir(left: string, right: string): boolean {
  const norm = (value: string) => value.replace(/\\/g, "/").replace(/\/+$/, "").toLowerCase();
  return norm(left) === norm(right);
}

export function findSharedProjectByRootDir<T extends { rootDir: string }>(
  projects: readonly T[],
  rootDir: string,
): T | undefined {
  return projects.find((project) => isSameLocalDir(project.rootDir, rootDir));
}

/** 局域网纯 HTTP 打开 Web 时 navigator.clipboard 可能为空，提供 execCommand 兜底。 */
export async function copyTextToClipboard(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // 继续走 DOM 兜底
  }
  try {
    const textarea = document.createElement("textarea");
    textarea.value = text;
    textarea.style.position = "fixed";
    textarea.style.opacity = "0";
    document.body.appendChild(textarea);
    textarea.select();
    const ok = document.execCommand("copy");
    textarea.remove();
    return ok;
  } catch {
    return false;
  }
}
