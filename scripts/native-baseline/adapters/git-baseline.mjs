import { execFile } from "node:child_process";
import { readFile } from "node:fs/promises";
import path from "node:path";
import { promisify } from "node:util";

const execute = promisify(execFile);
const GIT_OPTIONS = { windowsHide: true, maxBuffer: 8 * 1024 * 1024 };

// 本轮允许新增的文档与验证入口；其余 tracked/untracked 变化都视为产品、协议或工具链漂移。
// ND01 授权 qualification 资格模块；ND02 起授权正式原生模块、原生工具链与架构工具的 Go 扩展。
const WORKTREE_ALLOWED_PREFIXES = [
  "specs/native-desktop/",
  "scripts/native-baseline/",
  "scripts/native/",
  "scripts/architecture/",
  "scripts/nd01/",
  "scripts/nd01-content/",
  "scripts/nd01-perf/",
  "apps/zcode-native/",
];
const WORKTREE_ALLOWED_FILES = new Set(["architecture-policy.yaml", "package.json"]);
// 原版提交到原生起点之间按合同只允许这五份准备文档；验证脚本不得混入起点提交。
const NATIVE_START_ALLOWED_FILES = new Set([
  "apps/zcode-native/README.md",
  "specs/native-desktop/README.md",
  "specs/native-desktop/interaction-parity.md",
  "specs/native-desktop/performance-baseline.md",
  "specs/native-desktop/reconstruction-tasks.md",
]);

async function run(cwd, args) {
  const { stdout } = await execute("git", args, { cwd, ...GIT_OPTIONS });
  return stdout;
}

async function git(cwd, args) {
  return (await run(cwd, args)).trim();
}

async function isAncestor(cwd, ancestor, descendant) {
  try {
    await run(cwd, ["merge-base", "--is-ancestor", ancestor, descendant]);
    return true;
  } catch (error) {
    // git merge-base 用 exit 1 表示“不是祖先”，其余失败必须继续上抛。
    if (error?.code === 1 || error?.code === "1") return false;
    throw error;
  }
}

async function listPaths(cwd, args) {
  const output = await git(cwd, args);
  return output
    ? output
        .split(/\r?\n/)
        .map((item) => item.trim())
        .filter(Boolean)
    : [];
}

function allowedPath(file, prefixes, files) {
  const normalized = file.replaceAll("\\", "/");
  return files.has(normalized) || prefixes.some((prefix) => normalized.startsWith(prefix));
}

function parseWorktrees(output) {
  return output.split(/\r?\n\r?\n/).flatMap((block) => {
    const lines = block.split(/\r?\n/).map((line) => line.replace(/\r$/, ""));
    const worktreeLine = lines.find((line) => line.startsWith("worktree "));
    if (!worktreeLine) return [];
    const branchLine = lines.find((line) => line.startsWith("branch "));
    return [
      {
        path: worktreeLine.slice("worktree ".length),
        branch: branchLine ? branchLine.slice("branch ".length) : null,
      },
    ];
  });
}

export async function checkGitBaseline(repositoryRoot, baseline) {
  const errors = [];
  const hasCommits =
    /^[a-f0-9]{40}$/.test(baseline?.classicCommit ?? "") &&
    /^[a-f0-9]{40}$/.test(baseline?.nativeStartCommit ?? "");
  if (!hasCommits) errors.push("baseline: full classic and native start commit IDs are required");
  if (typeof baseline?.version !== "string" || baseline.version.trim() === "") {
    errors.push("baseline: product version is required");
  }
  if (typeof baseline?.branch !== "string" || baseline.branch.trim() === "") {
    errors.push("baseline: working branch is required");
  }
  if (errors.length > 0) return errors;

  const rootPackage = JSON.parse(await readFile(path.join(repositoryRoot, "package.json"), "utf8"));
  if (rootPackage.version !== baseline.version) {
    errors.push(`baseline: product version changed to ${rootPackage.version}`);
  }
  if ((await git(repositoryRoot, ["rev-parse", "main"])) !== baseline.classicCommit) {
    errors.push("baseline: main reference changed; review and explicitly accept the new baseline");
  }
  if ((await git(repositoryRoot, ["branch", "--show-current"])) !== baseline.branch) {
    errors.push(`baseline: expected working branch ${baseline.branch}`);
  }

  await git(repositoryRoot, ["cat-file", "-e", `${baseline.nativeStartCommit}^{commit}`]);
  if (!(await isAncestor(repositoryRoot, baseline.classicCommit, baseline.nativeStartCommit))) {
    errors.push("baseline: native start is not descended from the classic commit");
  }
  if (!(await isAncestor(repositoryRoot, baseline.nativeStartCommit, "HEAD"))) {
    errors.push("baseline: native start is not in the current branch history");
  }

  // 原版提交到原生起点之间若混入产品文件，说明冻结基线本身不可信。
  // 显式关闭 rename 检测，避免产品文件被搬入允许目录时只显示目标路径而隐藏源文件删除。
  const startChanges = (
    await listPaths(repositoryRoot, [
      "diff",
      "--no-renames",
      "--name-only",
      baseline.classicCommit,
      baseline.nativeStartCommit,
      "--",
    ])
  ).filter((file) => !allowedPath(file, [], NATIVE_START_ALLOWED_FILES));
  if (startChanges.length > 0) {
    errors.push(
      `baseline: classic to native start changed files outside the declared preparation documents: ${startChanges.join(", ")}`,
    );
  }

  // 对比整个仓库而不是固定子目录，避免漏掉根工具链、pnpm lock、workflow、config 与现有启动/发行脚本。
  // 同样关闭 rename 检测，staged rename 必须同时报告产品源文件删除。
  const trackedDrift = await listPaths(repositoryRoot, [
    "diff",
    "--no-renames",
    "--name-only",
    baseline.classicCommit,
    "--",
  ]);
  const untrackedDrift = await listPaths(repositoryRoot, [
    "ls-files",
    "--others",
    "--exclude-standard",
  ]);
  const drift = [...new Set([...trackedDrift, ...untrackedDrift])].filter(
    (file) => !allowedPath(file, WORKTREE_ALLOWED_PREFIXES, WORKTREE_ALLOWED_FILES),
  );
  if (drift.length > 0) {
    errors.push(`baseline: product source drift requires review: ${drift.join(", ")}`);
  }

  const worktrees = parseWorktrees(await git(repositoryRoot, ["worktree", "list", "--porcelain"]));
  const mainWorktrees = worktrees.filter((item) => item.branch === "refs/heads/main");
  if (mainWorktrees.length === 0) {
    errors.push("baseline: classic main worktree is missing");
  } else if (mainWorktrees.length > 1) {
    errors.push("baseline: multiple classic main worktrees found");
  } else {
    const classicPath = mainWorktrees[0].path;
    if ((await git(classicPath, ["rev-parse", "HEAD"])) !== baseline.classicCommit) {
      errors.push("baseline: classic worktree HEAD changed");
    }
    if (await git(classicPath, ["status", "--porcelain", "-uall"])) {
      errors.push("baseline: classic worktree contains changes; do not overwrite them");
    }
  }

  return errors;
}
