import type { GitCommandProvider } from "../git/providers/gitCommandProvider.js";

const GITHUB_HOST = "github.com";
const REMOTE_TIMEOUT_MS = 10_000;

function toOwnerRepo(host: string | null, pathPart: string): string | null {
  if (!host || host.toLowerCase() !== GITHUB_HOST) {
    return null;
  }
  const cleaned = pathPart
    .replace(/^\/+/u, "")
    .replace(/\.git$/iu, "")
    .replace(/\/+$/u, "");
  const [owner, repo] = cleaned.split("/");
  if (!owner || !repo) {
    return null;
  }
  return `${owner}/${repo}`;
}

/**
 * 从 git remote URL 解析 `owner/repo`，只接受 github.com。
 *
 * 支持 HTTPS、ssh://、git:// 和 scp 形式（`git@github.com:owner/repo.git`）。
 * 其它 host（GitLab、Gitee、自建）返回 null，由上层显示“非 GitHub 仓库”。
 */
export function parseGithubRepositoryFromRemoteUrl(raw: string): string | null {
  const url = raw.trim();
  if (!url) return null;

  // scp-like：user@host:path。URL 解析器无法识别这种形式。
  const scp = /^[^@\s]+@([^:\s]+):(.+)$/u.exec(url);
  if (scp) {
    return toOwnerRepo(scp[1] ?? null, scp[2] ?? "");
  }

  try {
    const parsed = new URL(url);
    return toOwnerRepo(parsed.hostname, parsed.pathname);
  } catch {
    return null;
  }
}

export function createGitRemoteRepositoryResolver(
  commandProvider: GitCommandProvider,
): (workspacePath: string) => Promise<string | null> {
  return async (workspacePath: string): Promise<string | null> => {
    const result = await commandProvider.run({
      cwd: workspacePath,
      args: ["remote", "get-url", "origin"],
      timeoutMs: REMOTE_TIMEOUT_MS,
    });
    if (result.exitCode !== 0 || result.timedOut) {
      return null;
    }
    return parseGithubRepositoryFromRemoteUrl(result.stdout);
  };
}
