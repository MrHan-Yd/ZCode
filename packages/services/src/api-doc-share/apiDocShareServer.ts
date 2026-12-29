import { timingSafeEqual } from "node:crypto";
import http, { type IncomingMessage, type ServerResponse } from "node:http";
import { networkInterfaces } from "node:os";
import { StreamableHTTPServerTransport } from "@modelcontextprotocol/sdk/server/streamableHttp.js";
import { createApiDocShareMcpServer, type ApiDocShareMcpDataSource } from "./mcpTools.js";

export const HEALTH_SERVICE_NAME = "zcode-api-doc-share";
// MCP 工具调用入参通常只有几百字节；限制 1 MiB 防止局域网异常客户端用超大 body 撑高 Host 内存。
const MAX_MCP_REQUEST_BODY_BYTES = 1024 * 1024;

export interface StartApiDocShareHttpOptions {
  host: string;
  port: number;
  getToken: () => string;
  resolveSource: (shareId: string) => ApiDocShareMcpDataSource | null;
}

export interface RunningApiDocShareHttpServer {
  host: string;
  port: number;
  close(): Promise<void>;
}

function sendJson(res: ServerResponse, status: number, body: unknown): void {
  const payload = JSON.stringify(body);
  res.writeHead(status, {
    "Content-Type": "application/json; charset=utf-8",
    "Content-Length": Buffer.byteLength(payload),
  });
  res.end(payload);
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

function isAuthorized(req: IncomingMessage, token: string): boolean {
  if (!token) return true;
  const header = req.headers.authorization;
  if (typeof header !== "string") return false;
  const actual = Buffer.from(header, "utf8");
  const expected = Buffer.from(`Bearer ${token}`, "utf8");
  return actual.length === expected.length && timingSafeEqual(actual, expected);
}

function lanAddressScore(address: string): number {
  if (address.startsWith("192.168.")) return 0;
  if (address.startsWith("10.")) return 1;
  if (/^172\.(1[6-9]|2\d|3[01])\./.test(address)) return 2;
  return 3;
}

export function detectLanIpv4Addresses(): string[] {
  const candidates: Array<{ address: string; score: number }> = [];
  const seen = new Set<string>();
  for (const list of Object.values(networkInterfaces())) {
    for (const item of list ?? []) {
      if (item.family !== "IPv4" || item.internal || item.address.startsWith("169.254.")) continue;
      if (seen.has(item.address)) continue;
      seen.add(item.address);
      candidates.push({ address: item.address, score: lanAddressScore(item.address) });
    }
  }
  candidates.sort(
    (left, right) => left.score - right.score || left.address.localeCompare(right.address),
  );
  return candidates.map((candidate) => candidate.address);
}

export function buildLanBaseUrls(host: string, port: number): string[] {
  const loopback = `http://127.0.0.1:${port}`;
  if (host === "127.0.0.1" || host === "localhost" || host === "::1") return [loopback];
  const urls = detectLanIpv4Addresses().map((ip) => `http://${ip}:${port}`);
  return [...urls, loopback];
}

async function handleRequest(
  req: IncomingMessage,
  res: ServerResponse,
  options: StartApiDocShareHttpOptions,
): Promise<void> {
  let pathname: string;
  try {
    pathname = new URL(req.url ?? "/", "http://localhost").pathname;
  } catch {
    sendJson(res, 400, { error: "Bad request" });
    return;
  }
  if (pathname === "/healthz") {
    if (req.method !== "GET") {
      res.writeHead(405, { Allow: "GET" });
      res.end(JSON.stringify({ error: "Method not allowed" }));
      return;
    }
    sendJson(res, 200, { ok: true, service: HEALTH_SERVICE_NAME });
    return;
  }
  const match = /^\/mcp\/([A-Za-z0-9-]+)$/.exec(pathname);
  if (!match) {
    sendJson(res, 404, { error: "Not found" });
    return;
  }
  // 先鉴权再判方法与项目存在性，避免未授权探测已分享项目。
  if (!isAuthorized(req, options.getToken())) {
    res.writeHead(401, {
      "Content-Type": "application/json; charset=utf-8",
      "WWW-Authenticate": "Bearer",
    });
    res.end(JSON.stringify({ error: "Unauthorized" }));
    return;
  }
  if (req.method !== "POST" && req.method !== "GET" && req.method !== "DELETE") {
    res.writeHead(405, {
      "Content-Type": "application/json; charset=utf-8",
      Allow: "POST, GET, DELETE",
    });
    res.end(JSON.stringify({ error: "Method not allowed" }));
    return;
  }
  if (req.method === "POST") {
    const rawLength = req.headers["content-length"];
    const declared = typeof rawLength === "string" ? Number(rawLength) : 0;
    if (Number.isFinite(declared) && declared > MAX_MCP_REQUEST_BODY_BYTES) {
      sendJson(res, 413, { error: "Request body too large" });
      return;
    }
  }
  const source = options.resolveSource(match[1] ?? "");
  if (!source) {
    sendJson(res, 404, { error: "Project share not found" });
    return;
  }
  // 无状态 Streamable HTTP：每请求独立 Server + Transport，不缓存项目勾选与文档正文。
  const server = createApiDocShareMcpServer(source);
  const transport = new StreamableHTTPServerTransport({
    sessionIdGenerator: undefined,
    enableJsonResponse: true,
  });
  let cleaned = false;
  const cleanup = () => {
    if (cleaned) return;
    cleaned = true;
    void transport.close().catch(() => {});
    void server.close().catch(() => {});
  };
  res.once("close", cleanup);
  try {
    await server.connect(transport);
    await transport.handleRequest(req, res);
  } catch (error) {
    if (!res.headersSent) {
      sendJson(res, 500, {
        jsonrpc: "2.0",
        error: { code: -32603, message: errorMessage(error) },
        id: null,
      });
    } else if (!res.writableEnded) {
      res.end();
    }
  }
}

export async function startApiDocShareHttpServer(
  options: StartApiDocShareHttpOptions,
): Promise<RunningApiDocShareHttpServer> {
  const server = http.createServer((req, res) => {
    void handleRequest(req, res, options).catch((error: unknown) => {
      if (!res.headersSent) sendJson(res, 500, { error: errorMessage(error) });
      else if (!res.writableEnded) res.end();
    });
  });
  await new Promise<void>((resolveListen, rejectListen) => {
    const onError = (error: Error) => {
      server.off("error", onError);
      rejectListen(error);
    };
    server.once("error", onError);
    server.listen(options.port, options.host, () => {
      server.off("error", onError);
      resolveListen();
    });
  });
  const address = server.address();
  const actualPort = typeof address === "object" && address ? address.port : options.port;
  return {
    host: options.host,
    port: actualPort,
    close: async () => {
      await new Promise<void>((resolveClose) => {
        server.close(() => resolveClose());
        server.closeAllConnections();
      });
    },
  };
}

export async function launchApiDocShareHttpServer(
  settings: { host: string; port: number },
  getToken: () => string,
  resolveSource: StartApiDocShareHttpOptions["resolveSource"],
): Promise<{ ok: true; server: RunningApiDocShareHttpServer } | { ok: false; message: string }> {
  try {
    const server = await startApiDocShareHttpServer({
      host: settings.host,
      port: settings.port,
      getToken,
      resolveSource,
    });
    return { ok: true, server };
  } catch (error) {
    return { ok: false, message: `启动接口文档共享服务失败: ${errorMessage(error)}` };
  }
}
