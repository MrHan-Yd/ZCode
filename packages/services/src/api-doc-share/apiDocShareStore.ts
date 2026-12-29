import { readFile } from "node:fs/promises";
import { atomicWritePrivateTextFile, backupCorruptFile } from "@zcode/shared/node";
import {
  API_DOC_SHARE_SCHEMA_VERSION,
  DEFAULT_API_DOC_SHARE_HOST,
  DEFAULT_API_DOC_SHARE_PORT,
  type ApiDocShareProjectView,
  type ApiDocShareServerSettings,
} from "./apiDocShare.js";
import {
  isValidRelativeDocPath,
  normalizeIgnoredDirs,
  normalizeSelectedPaths,
} from "./projectDocs.js";

export interface ApiDocSharePersistedData {
  settings: ApiDocShareServerSettings;
  projects: ApiDocShareProjectView[];
}

export function createDefaultPersistedData(): ApiDocSharePersistedData {
  return {
    settings: { host: DEFAULT_API_DOC_SHARE_HOST, port: DEFAULT_API_DOC_SHARE_PORT, token: "" },
    projects: [],
  };
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function parseProject(value: unknown): ApiDocShareProjectView | null {
  if (!isRecord(value)) return null;
  if (
    typeof value.projectKey !== "string" ||
    !value.projectKey ||
    typeof value.shareId !== "string" ||
    !/^[A-Za-z0-9-]{1,64}$/.test(value.shareId) ||
    typeof value.rootDir !== "string" ||
    !value.rootDir ||
    typeof value.label !== "string" ||
    !Array.isArray(value.selectedPaths)
  ) {
    return null;
  }
  const selectedPaths = value.selectedPaths;
  if (!selectedPaths.every((item) => isValidRelativeDocPath(item))) return null;
  // 兼容旧配置：没有 ignoredDirs 字段时按空数组处理；存在则必须是合法字符串数组。
  let ignoredDirs: string[] = [];
  if (value.ignoredDirs !== undefined) {
    if (!Array.isArray(value.ignoredDirs)) return null;
    const normalized = normalizeIgnoredDirs(value.ignoredDirs as string[]);
    if (!normalized) return null;
    ignoredDirs = normalized;
  }
  return {
    projectKey: value.projectKey,
    shareId: value.shareId,
    rootDir: value.rootDir,
    label: value.label,
    selectedPaths: normalizeSelectedPaths(selectedPaths),
    ignoredDirs,
  };
}

function parsePersisted(value: unknown): ApiDocSharePersistedData | null {
  if (!isRecord(value) || value.schemaVersion !== API_DOC_SHARE_SCHEMA_VERSION) return null;
  if (!isRecord(value.settings) || !Array.isArray(value.projects)) return null;
  const { host, port, token } = value.settings;
  if (
    typeof host !== "string" ||
    !host.trim() ||
    typeof port !== "number" ||
    !Number.isInteger(port) ||
    port < 0 ||
    port > 65535 ||
    typeof token !== "string"
  ) {
    return null;
  }
  const projects: ApiDocShareProjectView[] = [];
  const keys = new Set<string>();
  const shareIds = new Set<string>();
  for (const rawProject of value.projects) {
    const project = parseProject(rawProject);
    if (!project || keys.has(project.projectKey) || shareIds.has(project.shareId)) return null;
    keys.add(project.projectKey);
    shareIds.add(project.shareId);
    projects.push(project);
  }
  return { settings: { host: host.trim(), port, token }, projects };
}

export async function readApiDocShareStore(
  filePath: string,
): Promise<{ data: ApiDocSharePersistedData; warning: string | null }> {
  let text: string;
  try {
    text = await readFile(filePath, "utf8");
  } catch (error) {
    const code = isRecord(error) ? error.code : undefined;
    if (code === "ENOENT") return { data: createDefaultPersistedData(), warning: null };
    return {
      data: createDefaultPersistedData(),
      warning: `读取共享配置文件失败，暂用默认配置：${error instanceof Error ? error.message : String(error)}`,
    };
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(text);
  } catch {
    parsed = null;
  }
  const valid = parsed === null ? null : parsePersisted(parsed);
  if (valid) return { data: valid, warning: null };
  const backupPath = await backupCorruptFile(filePath).catch(() => null);
  return {
    data: createDefaultPersistedData(),
    warning: backupPath
      ? `共享配置文件格式非法，已备份到 ${backupPath} 并恢复默认配置`
      : "共享配置文件格式非法且备份失败，已恢复默认配置（原文件未覆盖）",
  };
}

export async function writeApiDocShareStore(
  filePath: string,
  data: ApiDocSharePersistedData,
): Promise<void> {
  await atomicWritePrivateTextFile(
    filePath,
    `${JSON.stringify({ schemaVersion: API_DOC_SHARE_SCHEMA_VERSION, ...data }, null, 2)}\n`,
  );
}

export function parseServerSettingsPatch(
  current: ApiDocShareServerSettings,
  input: Partial<ApiDocShareServerSettings>,
): { ok: true; settings: ApiDocShareServerSettings } | { ok: false; message: string } {
  if (
    input.host !== undefined &&
    (typeof input.host !== "string" || !input.host.trim() || input.host.trim().length > 128)
  ) {
    return { ok: false, message: "监听地址 host 不能为空（最多 128 字符）" };
  }
  if (
    input.port !== undefined &&
    (typeof input.port !== "number" ||
      !Number.isInteger(input.port) ||
      input.port < 0 ||
      input.port > 65535)
  ) {
    return { ok: false, message: "端口必须是 0-65535 的整数（0 表示自动分配）" };
  }
  if (
    input.token !== undefined &&
    (typeof input.token !== "string" || input.token.trim().length > 256)
  ) {
    return { ok: false, message: "Token 必须为字符串且不超过 256 字符" };
  }
  return {
    ok: true,
    settings: {
      host: input.host === undefined ? current.host : input.host.trim(),
      port: input.port === undefined ? current.port : input.port,
      token: input.token === undefined ? current.token : input.token.trim(),
    },
  };
}
