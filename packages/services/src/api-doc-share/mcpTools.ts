import { Server } from "@modelcontextprotocol/sdk/server/index.js";
import {
  CallToolRequestSchema,
  ErrorCode,
  ListToolsRequestSchema,
  McpError,
  type CallToolResult,
  type Tool,
} from "@modelcontextprotocol/sdk/types.js";
import { extractSections, sliceSection } from "./markdown.js";

export interface ApiDocShareDocSummary {
  id: string;
  title: string;
  summary: string;
  updatedAt: string;
  sections: string[];
  missing?: boolean;
}

export interface ApiDocShareMcpDataSource {
  label: string;
  listSummaries(): Promise<ApiDocShareDocSummary[]>;
  readDocContent(id: string): Promise<{ ok: true; content: string } | { ok: false; error: string }>;
  listSelectedIds(): string[];
}

const TOOL_DEFINITIONS: Tool[] = [
  {
    name: "list_api_docs",
    title: "List shared API docs",
    description:
      "List API documents explicitly shared for this project. Returns id, title, summary, updatedAt and `##` section headings (never document bodies). Use query to narrow, then call get_api_doc with one id.",
    inputSchema: {
      type: "object",
      properties: {
        query: {
          type: "string",
          description:
            "Case-insensitive substring match against id, title, summary and section headings.",
        },
      },
      additionalProperties: false,
    },
    annotations: {
      readOnlyHint: true,
      destructiveHint: false,
      idempotentHint: true,
      openWorldHint: false,
    },
  },
  {
    name: "get_api_doc",
    title: "Get one shared API doc",
    description:
      "Read one shared API document by id from list_api_docs. Pass section (exact `##` heading text) to read only that endpoint section, or omit section for the full document. Only documents selected for this project are accessible.",
    inputSchema: {
      type: "object",
      properties: {
        id: { type: "string", description: "Document id (relative path) from list_api_docs." },
        section: {
          type: "string",
          description:
            "Exact `##` heading text from list_api_docs sections; returns only that section.",
        },
      },
      required: ["id"],
      additionalProperties: false,
    },
    annotations: {
      readOnlyHint: true,
      destructiveHint: false,
      idempotentHint: true,
      openWorldHint: false,
    },
  },
];

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function textResult(text: string): CallToolResult {
  return { content: [{ type: "text", text }] };
}

function errorResult(text: string): CallToolResult {
  return { content: [{ type: "text", text }], isError: true };
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export async function handleListSharedApiDocs(
  source: ApiDocShareMcpDataSource,
  rawArgs: unknown,
): Promise<CallToolResult> {
  try {
    const args = isRecord(rawArgs) ? rawArgs : {};
    const rawQuery = args.query;
    if (rawQuery !== undefined && typeof rawQuery !== "string") {
      return errorResult('Argument "query" must be a string');
    }
    const query = (rawQuery ?? "").trim().toLowerCase();
    const summaries = await source.listSummaries();
    const docs = summaries
      .filter((doc) => {
        if (!query) return true;
        return [doc.id, doc.title, doc.summary, ...doc.sections]
          .join("\n")
          .toLowerCase()
          .includes(query);
      })
      .map((doc) => ({
        id: doc.id,
        title: doc.title,
        summary: doc.summary,
        updatedAt: doc.updatedAt,
        sections: doc.sections,
        ...(doc.missing ? { missing: true } : {}),
      }));
    return textResult(JSON.stringify({ project: source.label, docs }));
  } catch (error) {
    return errorResult(errorMessage(error));
  }
}

export async function handleGetSharedApiDoc(
  source: ApiDocShareMcpDataSource,
  rawArgs: unknown,
): Promise<CallToolResult> {
  try {
    const args = isRecord(rawArgs) ? rawArgs : {};
    const id = typeof args.id === "string" ? args.id.trim() : "";
    if (!id) return errorResult('Argument "id" is required and must be a non-empty string');
    const selectedIds = source.listSelectedIds();
    const matchedId = selectedIds.includes(id)
      ? id
      : selectedIds.find((item) => item.toLowerCase() === id.toLowerCase());
    if (!matchedId) {
      const available = selectedIds.length > 0 ? selectedIds.slice(0, 50).join(", ") : "(none)";
      return errorResult(`Doc "${id}" is not shared for this project. Available ids: ${available}`);
    }
    const read = await source.readDocContent(matchedId);
    if (!read.ok) return errorResult(read.error);
    const rawSection = args.section;
    if (rawSection !== undefined && typeof rawSection !== "string") {
      return errorResult('Argument "section" must be a string');
    }
    const section = (rawSection ?? "").trim();
    if (!section) return textResult(read.content);
    const sliced = sliceSection(read.content, section);
    if (sliced === null) {
      const sections = extractSections(read.content);
      const listed =
        sections.length > 0 ? sections.map((s) => JSON.stringify(s)).join(", ") : "(none)";
      return errorResult(
        `Section "${section}" not found in doc "${id}". Available sections: ${listed}`,
      );
    }
    return textResult(sliced);
  } catch (error) {
    return errorResult(errorMessage(error));
  }
}

/** 为单个请求创建只读 MCP Server；闭包绑定指定项目的数据源。 */
export function createApiDocShareMcpServer(source: ApiDocShareMcpDataSource): Server {
  const server = new Server(
    { name: "api-doc-share", version: "1.0.0" },
    { capabilities: { tools: {} } },
  );
  server.setRequestHandler(ListToolsRequestSchema, async () => ({ tools: TOOL_DEFINITIONS }));
  server.setRequestHandler(CallToolRequestSchema, async (request) => {
    const { name, arguments: rawArgs } = request.params;
    if (name === "list_api_docs") return await handleListSharedApiDocs(source, rawArgs);
    if (name === "get_api_doc") return await handleGetSharedApiDoc(source, rawArgs);
    throw new McpError(ErrorCode.InvalidParams, `Unknown tool: ${name}`);
  });
  return server;
}
