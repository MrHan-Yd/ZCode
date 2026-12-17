import assert from "node:assert/strict";
import http from "node:http";
import test from "node:test";
import {
  ZCODE_OFFICIAL_ENDPOINT_ENV_KEY,
  ZCODE_OFFICIAL_ENDPOINT_TOKEN_ENV_KEY,
} from "@zcode/shared";
import { createOfficialCommandEndpoint } from "../src/official-command-endpoint/endpoint.js";

function requestSocket(
  socketPath: string,
  path: string,
  headers: Record<string, string> = {},
): Promise<{ statusCode: number; headers: http.IncomingHttpHeaders; body: string }> {
  return new Promise((resolve, reject) => {
    const req = http.request(
      {
        socketPath,
        path,
        method: "GET",
        headers,
      },
      (res) => {
        let body = "";
        res.setEncoding("utf8");
        res.on("data", (chunk) => {
          body += chunk;
        });
        res.on("end", () => {
          resolve({ statusCode: res.statusCode ?? 0, headers: res.headers, body });
        });
      },
    );
    req.once("error", reject);
    req.end();
  });
}

test("OfficialCommandEndpoint 校验 Bearer Token、拦截编码穿越、剥离敏感头并转发白名单请求", async () => {
  const forwardedRequests: Array<{ url: string; headers: Headers }> = [];
  const endpoint = createOfficialCommandEndpoint({
    appVersion: "4.1.6",
    resolveZCodeApiOrigin: () => "https://api.example.test",
    resolveHeaders: async () => ({
      ok: true,
      headers: { Authorization: "Bearer upstream-secret" },
    }),
    fetch: async (input, init) => {
      forwardedRequests.push({
        url: String(input),
        headers: new Headers(init?.headers),
      });
      return new Response(JSON.stringify({ ok: true }), {
        status: 200,
        headers: {
          "content-type": "application/json",
          "set-cookie": "should-be-dropped=1",
        },
      });
    },
  });

  try {
    const env = await endpoint.envForSession("sess-1", { workspacePath: "/repo" });
    const socketPath = env[ZCODE_OFFICIAL_ENDPOINT_ENV_KEY]!;
    const token = env[ZCODE_OFFICIAL_ENDPOINT_TOKEN_ENV_KEY]!;
    assert.ok(socketPath);
    assert.ok(token);

    // 1. 未知/缺失 token 返回 403。
    const unauth = await requestSocket(socketPath, "/api/v1/sites");
    assert.equal(unauth.statusCode, 403);

    // 2. 非白名单路径与编码路径穿越（%2e%2e / %2f）一律拒绝，不得带鉴权头转发上游。
    const disallowed = await requestSocket(socketPath, "/api/v1/other", {
      Authorization: `Bearer ${token}`,
    });
    assert.equal(disallowed.statusCode, 403);
    const traversal = await requestSocket(socketPath, "/api/v1/sites/%2e%2e/admin", {
      Authorization: `Bearer ${token}`,
    });
    assert.equal(traversal.statusCode, 403);
    assert.equal(forwardedRequests.length, 0);

    // 3. 合法路由注入服务端真实身份头、强制覆盖伪造的 X-Zcode-Session-Id，并过滤 set-cookie。
    const ok = await requestSocket(socketPath, "/api/v1/sites?limit=5", {
      Authorization: `Bearer ${token}`,
      "X-Zcode-Session-Id": "spoofed-session",
      Accept: "application/json",
    });
    assert.equal(ok.statusCode, 200);
    assert.equal(ok.headers["set-cookie"], undefined);
    assert.equal(forwardedRequests.length, 1);
    assert.equal(forwardedRequests[0]?.url, "https://api.example.test/api/v1/sites?limit=5");
    assert.equal(forwardedRequests[0]?.headers.get("authorization"), "Bearer upstream-secret");
    assert.equal(forwardedRequests[0]?.headers.get("x-zcode-session-id"), "sess-1");
    assert.equal(forwardedRequests[0]?.headers.get("x-zcode-app-version"), "4.1.6");
  } finally {
    await endpoint.close();
  }
});
