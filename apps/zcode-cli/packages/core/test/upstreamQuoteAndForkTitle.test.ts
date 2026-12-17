import assert from "node:assert/strict";
import test from "node:test";
import { analyzeBashCommand } from "../src/tool/handlers/bash-command-parser.js";
import { buildForkedSessionTitle } from "../src/runtime/methods/fork-session-title.js";

test("未闭合 ANSI-C 引号末尾反斜杠不会卡死命令解析", () => {
  const startedAt = Date.now();
  for (const command of ["$'\\", "echo $'abc\\", "echo \"$'abc\\", "echo $'foo' $'\\"]) {
    const analysis = analyzeBashCommand(command);
    assert.equal(analysis.hasParseErrors, true, command);
    assert.equal(analysis.commands.length, 0, command);
  }
  assert.ok(Date.now() - startedAt < 1000, "命令解析必须在毫秒级返回");
  // 正常闭合的 ANSI-C 引号与转义反斜杠仍可解析。
  assert.equal(analyzeBashCommand("echo $'a\\\\'").hasParseErrors, false);
  assert.equal(analyzeBashCommand("echo $'a\\n'").hasParseErrors, false);
});

test("fork 会话标题按父标题末尾编号递增", () => {
  assert.equal(buildForkedSessionTitle("执行下 pwd"), "执行下 pwd(2)");
  assert.equal(buildForkedSessionTitle("执行下 pwd(2)"), "执行下 pwd(3)");
  assert.equal(buildForkedSessionTitle("任务(9)"), "任务(10)");
  assert.equal(buildForkedSessionTitle("任务(草稿)"), "任务(草稿)(2)");
  assert.equal(buildForkedSessionTitle("Fork of 任务"), "Fork of 任务(2)");
  assert.equal(buildForkedSessionTitle(""), "(2)");
});
