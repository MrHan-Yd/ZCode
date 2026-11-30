# ND01 最小性能基线

实测日期：2026-11-30。环境：Windows 11 build 26200，x64，本机 96 DPI（100%）。

范围：只测 ND01 覆盖的三个最小原生场景（空壳、10,000 行列表、10 MB 终端输出），不测完整产品，也不替代 ND47 的 15 场景验收。

## 方法

- 应用：`apps/zcode-native/qualification/cmd/bench`，三种模式 `idle` / `list` / `terminal`。
- 采样：`scripts/nd01-perf/sample.ps1` 启动进程，按 500 ms 采样整棵进程树的 `WorkingSetPrivate` 和 `PrivateBytes`，同时记录句柄/线程。
- 轮数：`scripts/nd01-perf/run.mjs` 每场景 5 轮，共 15 次启动。
- 首帧与终端完成时间来自 bench 自报；内存、句柄、线程来自外部采样。
- 仅原生侧；没有可驱动的原版 release 构建，原版同场景对比标 `blocked`，完整矩阵留 ND47。

```bash
cd apps/zcode-native/qualification
./.toolchain/go-nd01.sh build -o .toolchain/bin/bench.exe ./cmd/bench
cd ../../..
MYGO_GHOSTTY_VT="$PWD/apps/zcode-native/qualification/.toolchain/natives/ghostty-vt.dll" \
  node scripts/nd01-perf/run.mjs
```

证据写到 `ND01_PERF_EVIDENCE_DIR`（默认 `%TEMP%/nd01-perf-evidence`），不提交。

## 结果（5 轮中位数 / 峰值）

| 场景     | 首帧中位数 | 行数 | 终端完成中位数 | 私有工作集中位数 | 私有工作集峰值 | 私有字节中位数 | 线程中位数 |
| -------- | ---------- | ---- | -------------- | ---------------- | -------------- | -------------- | ---------- |
| idle     | 218 ms     | 0    | —              | 10.6 MB          | 11.2 MB        | 68.9 MB        | 29         |
| list     | 200 ms     | 43   | —              | 14.1 MB          | 15.2 MB        | 72.4 MB        | 32         |
| terminal | 230 ms     | 0    | 4,283 ms       | 39.1 MB          | 76.9 MB        | 97.1 MB        | 41         |

补充：

- 列表场景每帧只构建 43 行，符合虚拟列表有界构建；`list` 的首帧包含窗口创建，不是“10,000 行全部排版”。
- 终端场景输出 10 MB，历史保留约 1.23 MB（scrollback 上限），完成中位数约 4.3 s；峰值内存包含输出/渲染瞬时开销。
- 空壳中位数 10.6 MB 私有工作集与 68.9 MB 私有字节，和 [ownership](ownership.md) 的首次空壳样本同量级，但口径是进程树采样，不能直接与单次任务管理器数字混用。

## 边界

- 没有原版同场景基线；不能据此宣称原生版更快或更省内存。
- 没有 GPU、Node sidecar、Host/CLI、工具子进程、文档/浏览器后端；这些在 ND47 计入总占用。
- 没有输入到显示的 P50/P95/P99；只有首帧构建和终端完成时间。
- 这些数字只用于建立可重复的起点；数值预算要在第一轮同场景结果后固定，不能反向当成目标。
