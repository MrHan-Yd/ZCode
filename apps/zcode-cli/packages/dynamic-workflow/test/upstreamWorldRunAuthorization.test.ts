import assert from "node:assert/strict";
import test from "node:test";
import { WorkflowEngine } from "../src/engine/engine.js";
import { InMemoryJournalStore } from "../src/engine/journal-memory.js";
import type { WorkflowDriver } from "../src/engine/types.js";

function setup(worldRunCommands?: ReadonlySet<string>) {
  const runId = "run-world-run-authorization";
  const journal = new InMemoryJournalStore();
  const dispatched: Array<{ op: string; args: unknown[] }> = [];
  const driver = {
    journal,
    emit() {},
    async createActorSession() {
      return { id: "fixture-session" };
    },
    startAsk() {},
    respondToSubmit() {},
    cancelAsk() {},
    async executeWorldRead(op: string, args: unknown[]) {
      dispatched.push({ op, args });
      return { exitCode: 0, stdout: "", stderr: "" };
    },
  } as unknown as WorkflowDriver;
  const engine = new WorkflowEngine({
    runId,
    driver,
    caps: { maxConcurrency: 1 },
    askSpecs: new Map(),
    validate: () => [],
    ...(worldRunCommands === undefined ? {} : { worldRunCommands }),
  });
  return { engine, journal, dispatched, runId };
}

test("未提供命令集时伪造的 world.run 以 UndeclaredWorldRun 失败且不落 journal、不派发", async () => {
  const { engine, journal, dispatched, runId } = setup();
  await assert.rejects(
    engine.worldRead("world-read#1", "run", ["sh", ["-c", "echo undeclared"]]),
    (error: unknown) => (error as { code?: string } | null)?.code === "UndeclaredWorldRun",
  );
  const settlement = await engine.settled;
  assert.equal(settlement.status, "errored");
  assert.equal(settlement.status === "errored" ? settlement.error.code : "", "UndeclaredWorldRun");
  assert.deepEqual(dispatched, []);
  assert.deepEqual(journal.listNodes(runId), []);
});

test("命令不在声明集合里时即使提供集合也同样拒绝", async () => {
  const { engine, dispatched } = setup(new Set(["lean"]));
  await assert.rejects(
    engine.worldRead("world-read#1", "run", ["sh", ["-c", "echo undeclared"]]),
    (error: unknown) => (error as { code?: string } | null)?.code === "UndeclaredWorldRun",
  );
  assert.equal((await engine.settled).status, "errored");
  assert.deepEqual(dispatched, []);
});

test("声明集合里的命令照常派发给 driver", async () => {
  const args = ["lean", ["a.lean"]];
  const { engine, dispatched } = setup(new Set(["lean"]));
  const result = await engine.worldRead("world-read#1", "run", args);
  assert.deepEqual(result, { exitCode: 0, stdout: "", stderr: "" });
  assert.deepEqual(dispatched, [{ op: "run", args }]);
  engine.complete(0);
  await engine.settled;
});
