// ND01 minimal performance runner: 5 rounds of the native idle/list/terminal
// scenes, sampled as a process tree. The original comparison stays blocked
// unless ND01_ORIGINAL_EXE names a release build that can be driven.
import { spawnSync } from "node:child_process";
import { access, mkdir, readFile, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../..", import.meta.url));
const bench =
  process.env.ND01_BENCH_EXE ||
  path.join(root, "apps", "zcode-native", "qualification", ".toolchain", "bin", "bench.exe");
const sampler = path.join(root, "scripts", "nd01-perf", "sample.ps1");
const outDir = process.env.ND01_PERF_EVIDENCE_DIR || path.join(os.tmpdir(), "nd01-perf-evidence");
const rounds = Number(process.env.ND01_PERF_ROUNDS || 5);
const modes = [
  { mode: "idle", hold: "4s", timeout: 30 },
  { mode: "list", hold: "4s", timeout: 30 },
  { mode: "terminal", hold: "30s", timeout: 90 },
];

function median(values) {
  if (!values.length) return 0;
  const sorted = [...values].sort((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  return sorted.length % 2 ? sorted[mid] : (sorted[mid - 1] + sorted[mid]) / 2;
}

function mb(bytes) {
  return Math.round((Number(bytes) / (1024 * 1024)) * 10) / 10;
}

async function main() {
  await access(bench).catch(() => {
    throw new Error(`missing ${bench}; build it with go-nd01.sh build -o .toolchain/bin/bench.exe ./cmd/bench`);
  });
  await mkdir(outDir, { recursive: true });

  const perMode = {};
  for (let round = 1; round <= rounds; round++) {
    for (const { mode, hold, timeout } of modes) {
      const benchOut = path.join(outDir, `${mode}-${round}.bench.json`);
      const sampleOut = path.join(outDir, `${mode}-${round}.sample.json`);
      const args = `-mode ${mode} -hold ${hold} -out "${benchOut}"`;
      const result = spawnSync(
        "powershell",
        [
          "-NoProfile",
          "-ExecutionPolicy",
          "Bypass",
          "-File",
          sampler,
          "-Exe",
          bench,
          "-Arguments",
          args,
          "-Out",
          sampleOut,
          "-TimeoutSec",
          String(timeout),
          "-IntervalMs",
          "500",
        ],
        { encoding: "utf8", timeout: (timeout + 30) * 1000 },
      );
      if (result.status !== 0) {
        throw new Error(`sample ${mode} round ${round} failed: ${result.stderr || result.stdout}`);
      }
      const benchReport = JSON.parse(await readFile(benchOut, "utf8"));
      const sample = JSON.parse(await readFile(sampleOut, "utf8"));
      perMode[mode] ??= [];
      perMode[mode].push({ round, bench: benchReport, sample: sample.summary, raw: sampleOut });
      console.log(
        `${mode} round ${round}: firstFrame=${benchReport.firstFrameMs}ms ` +
          `rows=${benchReport.rowsBuilt} terminal=${benchReport.terminalDoneMs}ms ` +
          `medianWS=${mb(sample.summary.medianWorkingSetPrivate)}MB`,
      );
    }
  }

  const summary = {};
  for (const [mode, runs] of Object.entries(perMode)) {
    summary[mode] = {
      rounds: runs.length,
      firstFrameMs: runs.map((run) => run.bench.firstFrameMs),
      firstFrameMedian: median(runs.map((run) => run.bench.firstFrameMs)),
      rowsBuilt: runs.map((run) => run.bench.rowsBuilt),
      terminalDoneMs: runs.map((run) => run.bench.terminalDoneMs),
      terminalDoneMedian: median(runs.map((run) => run.bench.terminalDoneMs)),
      medianWorkingSetPrivateMB: mb(median(runs.map((run) => run.sample.medianWorkingSetPrivate))),
      peakWorkingSetPrivateMB: mb(Math.max(...runs.map((run) => run.sample.peakWorkingSetPrivate))),
      medianPrivateBytesMB: mb(median(runs.map((run) => run.sample.medianPrivateBytes))),
      peakPrivateBytesMB: mb(Math.max(...runs.map((run) => run.sample.peakPrivateBytes))),
      medianHandles: median(runs.map((run) => run.sample.medianHandles)),
      medianThreads: median(runs.map((run) => run.sample.medianThreads)),
    };
  }

  const original = process.env.ND01_ORIGINAL_EXE
    ? { status: "shell-only", exe: process.env.ND01_ORIGINAL_EXE, note: "只采空壳，未驱动列表/终端场景" }
    : { status: "blocked", note: "没有可驱动的原版 release 构建；完整同场景对比留 ND47" };

  const report = {
    generatedAt: new Date().toISOString(),
    rounds,
    bench,
    chromiumNote: "native MyGo scenes only",
    original,
    summary,
    evidenceDir: outDir,
  };
  await writeFile(path.join(outDir, "summary.json"), JSON.stringify(report, null, 2));

  const lines = [
    "# ND01 最小性能基线",
    "",
    `生成时间：${report.generatedAt}`,
    "",
    "仅原生 MyGo 场景；原版对比：" + original.status,
    "",
    "| 场景 | 轮数 | 首帧中位数 | 行数 | 终端完成中位数 | 私有工作集中位数 | 私有工作集峰值 | 私有字节中位数 | 线程中位数 |",
    "| --- | --- | --- | --- | --- | --- | --- | --- | --- |",
  ];
  for (const [mode, value] of Object.entries(summary)) {
    lines.push(
      `| ${mode} | ${value.rounds} | ${value.firstFrameMedian} ms | ${Math.max(...value.rowsBuilt)} | ` +
        `${value.terminalDoneMedian || "-"} ms | ${value.medianWorkingSetPrivateMB} MB | ` +
        `${value.peakWorkingSetPrivateMB} MB | ${value.medianPrivateBytesMB} MB | ${value.medianThreads} |`,
    );
  }
  lines.push("", "首帧、行数和终端完成来自 bench 自报；内存、句柄和线程来自外部进程树采样。");
  lines.push("这些数字只覆盖 ND01 最小场景，不是产品总占用，也不是 ND47 的 15 场景验收。");
  await writeFile(path.join(outDir, "summary.md"), lines.join("\n"));

  console.log(JSON.stringify({ summary: path.join(outDir, "summary.json"), original }, null, 2));
}

main().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
