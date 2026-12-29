import { ServiceChannels } from "@zcode/shared";
import { createServiceDescriptor } from "../descriptors.js";

export const API_DOC_SHARE_SCHEMA_VERSION = 1 as const;
export const DEFAULT_API_DOC_SHARE_PORT = 7321;
export const DEFAULT_API_DOC_SHARE_HOST = "0.0.0.0";
export const MAX_DOC_SHARE_BYTES = 2 * 1024 * 1024;
export const MAX_SELECTED_PATHS = 500;

export interface ApiDocShareServerSettings {
  /** 默认 0.0.0.0 允许局域网访问；127.0.0.1 仅本机。 */
  host: string;
  /** 0-65535；0 表示启动时由系统分配空闲端口。 */
  port: number;
  /** 空字符串表示不启用 Bearer Token 鉴权。 */
  token: string;
}

export interface ApiDocShareProjectView {
  /** 本地项目为规范化后的 rootDir（保留与 workspaceIdentity 语义一致的扩展位）。 */
  projectKey: string;
  /** 稳定短标识，用于 URL 路径 /mcp/<shareId>，跨重启不变。 */
  shareId: string;
  /** 本机规范化绝对目录（realpath）。 */
  rootDir: string;
  label: string;
  /** POSIX 风格项目内相对路径，已去重排序。 */
  selectedPaths: string[];
  /** 按项目忽略的目录相对路径（前缀匹配目录路径），已忽略目录下文件不再扫描且自动取消勾选。 */
  ignoredDirs: string[];
}

export interface ApiDocShareRuntimeView {
  running: boolean;
  host: string;
  port: number;
  /** 拼项目专属 MCP URL 可用的 base URL 列表（按局域网优先级排序）。 */
  lanBaseUrls: string[];
  startedAt: string | null;
}

export interface ApiDocShareStateView {
  settings: ApiDocShareServerSettings;
  projects: ApiDocShareProjectView[];
  runtime: ApiDocShareRuntimeView;
  warning: string | null;
}

export interface ApiDocShareFileCandidate {
  /** POSIX 相对路径，同时作为对外文档 id。 */
  path: string;
  /** 文件名（不含扩展名）。 */
  title: string;
  sizeBytes: number;
}

export type ApiDocShareFailureReason =
  | "invalid-input"
  | "not-found"
  | "invalid-directory"
  | "path-outside-root"
  | "too-many-selected"
  | "io-error"
  | "start-failed";

export type ApiDocShareResult<T = ApiDocShareStateView> =
  | { ok: true; value: T }
  | { ok: false; reason: ApiDocShareFailureReason; message: string; state?: ApiDocShareStateView };

/**
 * 项目接口文档局域网共享服务（browser-safe 契约）。
 * 独立于既有 MCP 配置体系；唯一所有者是本机 Host 侧的 ApiDocShareService 实例。
 * 预期失败通过可序列化 result union 返回，避免 RPC 传输丢失错误原因。
 */
export interface IApiDocShareService {
  getState(): Promise<ApiDocShareStateView>;
  updateServerSettings(
    input: Partial<ApiDocShareServerSettings>,
  ): Promise<ApiDocShareResult<ApiDocShareStateView>>;
  startServer(): Promise<ApiDocShareResult<ApiDocShareStateView>>;
  stopServer(): Promise<ApiDocShareResult<ApiDocShareStateView>>;
  addProject(input: {
    rootDir: string;
    label?: string;
  }): Promise<ApiDocShareResult<ApiDocShareProjectView>>;
  removeProject(input: { projectKey: string }): Promise<ApiDocShareResult<ApiDocShareStateView>>;
  listProjectFiles(input: {
    projectKey: string;
  }): Promise<ApiDocShareResult<{ files: ApiDocShareFileCandidate[]; truncated: boolean }>>;
  setProjectDocs(input: {
    projectKey: string;
    selectedPaths: string[];
  }): Promise<ApiDocShareResult<ApiDocShareStateView>>;
  setIgnoredDirs(input: {
    projectKey: string;
    ignoredDirs: string[];
  }): Promise<ApiDocShareResult<ApiDocShareStateView>>;
}

export const IApiDocShareService = createServiceDescriptor<IApiDocShareService>(
  ServiceChannels.ApiDocShare,
);
