import assert from "node:assert/strict";
import { createInterface } from "node:readline";
import { PassThrough } from "node:stream";
import test from "node:test";
import vm from "node:vm";
import { childMain } from "../src/child-source.js";

interface CellMessage {
  kind: string;
  ok?: boolean;
  value?: unknown;
  id?: string;
  error?: unknown;
  type?: string;
  siteId?: string;
  name?: string;
  artifactOp?: string;
  op?: string;
  message?: string;
}

async function runCell(lowered: string): Promise<{ messages: CellMessage[]; complete: CellMessage }> {
  const stdin = new PassThrough();
  const messages: CellMessage[] = [];
  const stdout = {
    write(chunk: string) {
      for (const line of chunk.split("\n")) {
        if (!line.trim()) continue;
        const message = JSON.parse(line) as CellMessage;
        messages.push(message);
        if (message.kind === "request" && typeof message.id === "string") {
          setImmediate(() => {
            stdin.write(
              `${JSON.stringify({ kind: "response", id: message.id, ok: true, value: [] })}\n`,
            );
          });
        }
      }
      return true;
    },
  };
  await childMain({
    vm,
    createInterface,
    stdin,
    stdout,
    payload: { lowered },
  });
  const complete = messages.find((message) => message.kind === "complete");
  assert.ok(complete, "sandbox must emit a complete message");
  return { messages, complete };
}

async function evalInCell(expression: string): Promise<unknown> {
  const { complete } = await runCell(`return ${expression};`);
  assert.equal(complete.ok, true, `cell failed: ${JSON.stringify(complete.error)}`);
  return complete.value;
}

test("工作流沙箱隐藏外层传输函数并隔离 realm", async () => {
  assert.deepEqual(
    await evalInCell("[typeof globalThis.__send, typeof globalThis.__finish]"),
    ["undefined", "undefined"],
  );
  assert.equal(
    await evalInCell(
      '(() => { try { return typeof globalThis.constructor.constructor("return process")(); } catch (e) { return "blocked"; } })()',
    ),
    "blocked",
  );
  const foreign = await evalInCell(`(() => {
    const foreign = (v) => (typeof v === "function" || (typeof v === "object" && v !== null)) && v.constructor !== undefined && v.constructor.constructor !== Function;
    const hits = [];
    for (const k of Object.getOwnPropertyNames(globalThis)) {
      let value;
      try { value = globalThis[k]; } catch (e) { continue; }
      if (foreign(value)) hits.push(k);
    }
    for (const k of Object.keys(__host)) if (foreign(__host[k])) hits.push("__host." + k);
    return hits;
  })()`);
  assert.deepEqual(foreign, []);
});

test("工作流沙箱传输拒绝非字符串且不泄漏外层异常", async () => {
  const result = await evalInCell(`(() => {
    const foreign = (v) => (typeof v === "function" || (typeof v === "object" && v !== null)) && v.constructor !== undefined && v.constructor.constructor !== Function;
    try {
      __emitLine(Symbol("x"));
      return "no-throw";
    } catch (error) {
      return foreign(error) ? "FOREIGN" : "native";
    }
  })()`);
  assert.notEqual(result, "FOREIGN");
});

test("工作流沙箱保留 fork 扩展 API 的调用与线协议", async () => {
  const { messages, complete } = await runCell(`
    const actor = __host.createActor("ask#1", "worker", { role: "Explore" });
    __host.log("hello");
    __host.enterPhase("plan");
    __host.declareArtifact("report#1", "table", [{ id: "t1", title: "Table" }]);
    const askResult = await __host.ask("ask#1", actor, "do it");
    const worldResult = await __host.worldRead("world#1", "glob", ["*"]);
    const publishResult = await __host.publishArtifact("artifact#1", "file", ["notes.md", "hello", {}]);
    __host.report("report#1", { summary: "ok" }, "artifact#1");
    return { askResult, worldResult, publishResult };
  `);
  assert.equal(complete.ok, true, JSON.stringify(complete.error));
  assert.deepEqual(complete.value, { askResult: [], worldResult: [], publishResult: [] });
  assert.ok(messages.some((message) => message.kind === "create-actor" && message.siteId === "ask#1"));
  assert.ok(
    messages.some(
      (message) => message.kind === "event" && message.type === "log" && message.message === "hello",
    ),
  );
  assert.ok(
    messages.some(
      (message) =>
        message.kind === "event" && message.type === "phase-entered" && message.name === "plan",
    ),
  );
  assert.ok(
    messages.some(
      (message) =>
        message.kind === "event" &&
        message.type === "declare-artifact" &&
        message.siteId === "report#1",
    ),
  );
  assert.ok(
    messages.some(
      (message) =>
        message.kind === "request" && message.type === "ask" && message.siteId === "ask#1",
    ),
  );
  assert.ok(
    messages.some(
      (message) =>
        message.kind === "request" &&
        message.type === "world-read" &&
        message.op === "glob" &&
        message.siteId === "world#1",
    ),
  );
  assert.ok(
    messages.some(
      (message) =>
        message.kind === "request" &&
        message.type === "publish-artifact" &&
        message.artifactOp === "file" &&
        message.siteId === "artifact#1",
    ),
  );
});

test("工作流沙箱外层不调用脚本替换的入口，也不对 cell promise 调 then", async () => {
  const result = await evalInCell(`await (async () => {
    const foreign = (v) => (typeof v === "function" || (typeof v === "object" && v !== null)) && v.constructor !== undefined && v.constructor.constructor !== Function;
    const originalThen = Promise.prototype.then;
    let leaked = "none";
    Promise.prototype.then = function (a, b) {
      if (foreign(a) || foreign(b)) leaked = "host";
      return originalThen.call(this, a, b);
    };
    globalThis.__deliver = function () { leaked = "swapped-deliver"; };
    const paths = await __host.worldRead("world-read#1", "glob", ["*"]);
    Promise.prototype.then = originalThen;
    return { paths, leaked };
  })()`);
  assert.deepEqual(result, { paths: [], leaked: "none" });
});
