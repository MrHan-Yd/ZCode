import { createHash } from "node:crypto";
import { realpath, stat } from "node:fs/promises";
import { basename, join, resolve } from "node:path";
import {
  DEFAULT_API_DOC_SHARE_HOST,
  DEFAULT_API_DOC_SHARE_PORT,
  MAX_SELECTED_PATHS,
  type ApiDocShareProjectView,
  type ApiDocShareFailureReason,
  type ApiDocShareResult,
  type ApiDocShareServerSettings,
  type ApiDocShareStateView,
  type IApiDocShareService,
} from "./apiDocShare.js";
import {
  parseServerSettingsPatch,
  readApiDocShareStore,
  writeApiDocShareStore,
  type ApiDocSharePersistedData,
} from "./apiDocShareStore.js";
import { createProjectMcpDataSource } from "./mcpDataSource.js";
import { buildLanBaseUrls } from "./apiDocShareServer.js";
import { ApiDocShareListenerLifecycle } from "./listenerLifecycle.js";
import {
  computeIgnoredDirsUpdate,
  isValidRelativeDocPath,
  normalizeSelectedPaths,
  scanProjectMarkdownFiles,
} from "./projectDocs.js";
import { getAppConfigDir } from "../paths.js";

export interface CreateApiDocShareServiceOptions {
  /** 测试可注入临时目录；默认使用全局 appConfigDir。 */
  dataDir?: string;
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

function normalizeLabel(raw: string | undefined, rootDir: string): string {
  const trimmed = (raw ?? "").trim().slice(0, 80);
  if (trimmed) return trimmed;
  return basename(rootDir.replace(/[\\/]+$/, "")) || rootDir;
}

function fail<T>(
  reason: ApiDocShareFailureReason,
  message: string,
  state?: ApiDocShareStateView,
): ApiDocShareResult<T> {
  return state === undefined
    ? { ok: false, reason, message }
    : { ok: false, reason, message, state };
}

function cloneProject(project: ApiDocShareProjectView): ApiDocShareProjectView {
  return {
    ...project,
    selectedPaths: [...project.selectedPaths],
    ignoredDirs: [...(project.ignoredDirs ?? [])],
  };
}

/**
 * 项目接口文档共享唯一所有者：所有配置写与监听启停都收敛在串行 mutationQueue 中，
 * 先原子落盘成功再替换内存已提交状态；MCP 读取路径每次实时读内存最新勾选与磁盘源文件。
 */
export class ApiDocShareService implements IApiDocShareService {
  private readonly filePath: string;
  private readonly lifecycle: ApiDocShareListenerLifecycle;
  private initPromise: Promise<void> | null = null;
  private mutationQueue: Promise<unknown> = Promise.resolve();
  private settings: ApiDocShareServerSettings = {
    host: DEFAULT_API_DOC_SHARE_HOST,
    port: DEFAULT_API_DOC_SHARE_PORT,
    token: "",
  };
  private projects: ApiDocShareProjectView[] = [];
  private warning: string | null = null;
  private disposed = false;

  constructor(options: CreateApiDocShareServiceOptions = {}) {
    this.filePath = join(options.dataDir ?? getAppConfigDir(), "api-doc-share.json");
    this.lifecycle = new ApiDocShareListenerLifecycle({
      getToken: () => this.settings.token,
      resolveSource: (shareId) => {
        const project = this.projects.find((item) => item.shareId === shareId);
        if (!project) return null;
        const key = project.projectKey;
        return createProjectMcpDataSource(
          () => this.projects.find((item) => item.projectKey === key),
          project.label,
        );
      },
      onStickyPortAssigned: async (port) => {
        this.settings = { ...this.settings, port };
        await this.persistData({ settings: this.settings, projects: this.projects }).catch(
          () => {},
        );
      },
    });
  }

  private ensureInitialized(): Promise<void> {
    if (!this.initPromise) {
      this.initPromise = (async () => {
        const loaded = await readApiDocShareStore(this.filePath);
        this.settings = { ...loaded.data.settings };
        this.projects = loaded.data.projects.map(cloneProject);
        this.warning = loaded.warning;
      })();
    }
    return this.initPromise;
  }

  private enqueueMutation<T>(task: () => Promise<T>): Promise<T> {
    const next = this.mutationQueue.then(task, task);
    this.mutationQueue = next.then(
      () => undefined,
      () => undefined,
    );
    return next;
  }

  private snapshotState(): ApiDocShareStateView {
    const rt = this.lifecycle.runtime;
    const effectiveHost = rt.running ? rt.host : this.settings.host;
    const effectivePort = rt.running ? rt.port : this.settings.port;
    return {
      settings: { ...this.settings },
      projects: this.projects.map(cloneProject),
      runtime: {
        running: rt.running,
        host: effectiveHost,
        port: effectivePort,
        lanBaseUrls: buildLanBaseUrls(effectiveHost, effectivePort),
        startedAt: rt.startedAt,
      },
      warning: this.warning,
    };
  }

  private persistData(data: ApiDocSharePersistedData): Promise<void> {
    return writeApiDocShareStore(this.filePath, data);
  }

  async getState(): Promise<ApiDocShareStateView> {
    await this.ensureInitialized();
    return this.snapshotState();
  }

  async updateServerSettings(
    input: Partial<ApiDocShareServerSettings>,
  ): Promise<ApiDocShareResult<ApiDocShareStateView>> {
    await this.ensureInitialized();
    return await this.enqueueMutation(async () => {
      const parsed = parseServerSettingsPatch(this.settings, input);
      if (!parsed.ok) {
        return { ok: false as const, reason: "invalid-input" as const, message: parsed.message };
      }
      const prevSettings = this.settings;
      const nextSettings = parsed.settings;
      const listenChanged =
        nextSettings.host !== prevSettings.host || nextSettings.port !== prevSettings.port;
      try {
        await this.persistData({ settings: nextSettings, projects: this.projects });
      } catch (error) {
        return fail("io-error", `保存配置失败: ${errorMessage(error)}`, this.snapshotState());
      }
      this.settings = nextSettings;
      if (listenChanged && this.lifecycle.runtime.running) {
        const replaced = await this.lifecycle.replace(this.settings, prevSettings);
        if (!replaced.ok) return fail("start-failed", replaced.message, this.snapshotState());
      }
      return { ok: true as const, value: this.snapshotState() };
    });
  }

  async startServer(): Promise<ApiDocShareResult<ApiDocShareStateView>> {
    await this.ensureInitialized();
    return await this.enqueueMutation(async () => {
      const started = await this.lifecycle.start(this.settings);
      if (!started.ok)
        return fail("start-failed", started.message ?? "启动失败", this.snapshotState());
      return { ok: true as const, value: this.snapshotState() };
    });
  }

  async stopServer(): Promise<ApiDocShareResult<ApiDocShareStateView>> {
    await this.ensureInitialized();
    return await this.enqueueMutation(async () => {
      await this.lifecycle.stop();
      return { ok: true as const, value: this.snapshotState() };
    });
  }

  async addProject(input: {
    rootDir: string;
    label?: string;
  }): Promise<ApiDocShareResult<ApiDocShareProjectView>> {
    await this.ensureInitialized();
    return await this.enqueueMutation(async () => {
      const rawRoot = typeof input.rootDir === "string" ? input.rootDir.trim() : "";
      if (!rawRoot) {
        return fail("invalid-input", "项目目录路径不能为空");
      }
      let canonicalRoot: string;
      try {
        canonicalRoot = await realpath(resolve(rawRoot));
        if (!(await stat(canonicalRoot)).isDirectory()) {
          return fail("invalid-directory", `路径不是文件夹: ${canonicalRoot}`);
        }
      } catch (error) {
        return fail("invalid-directory", `项目目录不存在或不可访问: ${errorMessage(error)}`);
      }
      const existing = this.projects.find((item) => item.rootDir === canonicalRoot);
      if (existing) {
        return { ok: true as const, value: cloneProject(existing) };
      }
      const usedShareIds = new Set(this.projects.map((item) => item.shareId));
      let shareId = "";
      for (let salt = 0; salt < 1000; salt += 1) {
        const candidate = `p-${createHash("sha256").update(`${canonicalRoot}#${salt}`).digest("hex").slice(0, 10)}`;
        if (!usedShareIds.has(candidate)) {
          shareId = candidate;
          break;
        }
      }
      if (!shareId) {
        return fail("io-error", "生成项目标识失败，请重试");
      }
      const project: ApiDocShareProjectView = {
        projectKey: canonicalRoot,
        shareId,
        rootDir: canonicalRoot,
        label: normalizeLabel(input.label, canonicalRoot),
        selectedPaths: [],
        ignoredDirs: [],
      };
      const nextProjects = [...this.projects, project];
      try {
        await this.persistData({ settings: this.settings, projects: nextProjects });
      } catch (error) {
        return fail("io-error", `保存项目共享记录失败: ${errorMessage(error)}`);
      }
      this.projects = nextProjects;
      return { ok: true as const, value: cloneProject(project) };
    });
  }

  async removeProject(input: {
    projectKey: string;
  }): Promise<ApiDocShareResult<ApiDocShareStateView>> {
    await this.ensureInitialized();
    return await this.enqueueMutation(async () => {
      const nextProjects = this.projects.filter((item) => item.projectKey !== input.projectKey);
      try {
        await this.persistData({ settings: this.settings, projects: nextProjects });
      } catch (error) {
        return fail(
          "io-error",
          `移除项目共享记录失败: ${errorMessage(error)}`,
          this.snapshotState(),
        );
      }
      this.projects = nextProjects;
      return { ok: true as const, value: this.snapshotState() };
    });
  }

  async listProjectFiles(input: { projectKey: string }): Promise<
    ApiDocShareResult<{
      files: Array<{ path: string; title: string; sizeBytes: number }>;
      truncated: boolean;
    }>
  > {
    await this.ensureInitialized();
    const project = this.projects.find((item) => item.projectKey === input.projectKey);
    if (!project) {
      return { ok: false, reason: "not-found", message: `未找到项目共享记录: ${input.projectKey}` };
    }
    const scanned = await scanProjectMarkdownFiles(project.rootDir, project.ignoredDirs ?? []);
    if (!scanned.ok) return { ok: false, reason: "invalid-directory", message: scanned.error };
    return { ok: true, value: { files: scanned.files, truncated: scanned.truncated } };
  }

  async setProjectDocs(input: {
    projectKey: string;
    selectedPaths: string[];
  }): Promise<ApiDocShareResult<ApiDocShareStateView>> {
    await this.ensureInitialized();
    return await this.enqueueMutation(async () => {
      const target = this.projects.find((item) => item.projectKey === input.projectKey);
      if (!target) {
        return fail("not-found", `未找到项目共享记录: ${input.projectKey}`, this.snapshotState());
      }
      if (!Array.isArray(input.selectedPaths) || input.selectedPaths.length > MAX_SELECTED_PATHS) {
        return fail(
          "too-many-selected",
          `勾选数量超出上限（最多 ${MAX_SELECTED_PATHS} 份）`,
          this.snapshotState(),
        );
      }
      for (const item of input.selectedPaths) {
        if (!isValidRelativeDocPath(item)) {
          const reason =
            typeof item === "string" &&
            (item.includes("..") || item.startsWith("/") || item.includes("\\"))
              ? ("path-outside-root" as const)
              : ("invalid-input" as const);
          return {
            ok: false as const,
            reason,
            message: `非法的文档相对路径: ${String(item)}`,
            state: this.snapshotState(),
          };
        }
      }
      const selectedPaths = normalizeSelectedPaths(input.selectedPaths);
      const nextProjects = this.projects.map((item) =>
        item.projectKey === target.projectKey ? { ...item, selectedPaths } : item,
      );
      try {
        await this.persistData({ settings: this.settings, projects: nextProjects });
      } catch (error) {
        return fail("io-error", `保存勾选列表失败: ${errorMessage(error)}`, this.snapshotState());
      }
      this.projects = nextProjects;
      return { ok: true as const, value: this.snapshotState() };
    });
  }

  async setIgnoredDirs(input: {
    projectKey: string;
    ignoredDirs: string[];
  }): Promise<ApiDocShareResult<ApiDocShareStateView>> {
    await this.ensureInitialized();
    return await this.enqueueMutation(async () => {
      const target = this.projects.find((item) => item.projectKey === input.projectKey);
      if (!target) {
        return fail("not-found", `未找到项目共享记录: ${input.projectKey}`, this.snapshotState());
      }
      const update = computeIgnoredDirsUpdate(target.selectedPaths, input.ignoredDirs);
      if (!update.ok) return fail("invalid-input", update.message, this.snapshotState());
      const { ignoredDirs: normalized, nextSelected } = update;
      const nextProjects = this.projects.map((item) =>
        item.projectKey === target.projectKey
          ? { ...item, ignoredDirs: normalized, selectedPaths: nextSelected }
          : item,
      );
      try {
        await this.persistData({ settings: this.settings, projects: nextProjects });
      } catch (error) {
        return fail("io-error", `保存忽略目录失败: ${errorMessage(error)}`, this.snapshotState());
      }
      this.projects = nextProjects;
      return { ok: true, value: this.snapshotState() };
    });
  }

  /** 同步 dispose 钩子（供 disposeServiceResources 调用）。 */
  disposeAll(): void {
    this.disposed = true;
    this.lifecycle.disposeAll();
  }

  /** 异步 dispose 钩子：先置释放标记阻止在途启动，再排入写队列等前序任务收口后停监听。 */
  async disposeAllAndWait(): Promise<void> {
    this.disposed = true;
    this.lifecycle.markDisposed();
    await this.enqueueMutation(async () => {
      await this.lifecycle.stop();
    });
  }
}

export function createApiDocShareService(
  options: CreateApiDocShareServiceOptions = {},
): ApiDocShareService {
  return new ApiDocShareService(options);
}
