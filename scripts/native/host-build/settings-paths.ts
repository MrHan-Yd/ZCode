import { constants } from "node:fs";
import { copyFile, lstat, mkdir, open, readdir, rmdir, unlink } from "node:fs/promises";
import path from "node:path";
import { validateDataBaseDirTarget } from "@zcode/services/node";

export function nativeSettingsError(code: string, message = code): Error & { code: string } {
  return Object.assign(new Error(message), { code });
}

export function isInside(candidate: string, root: string): boolean {
  const relative = path.relative(root, candidate);
  return (
    relative === "" ||
    (!relative.startsWith(`..${path.sep}`) && relative !== ".." && !path.isAbsolute(relative))
  );
}

export async function assertNoSymlinks(file: string): Promise<void> {
  let current = path.resolve(file);
  while (true) {
    try {
      if ((await lstat(current)).isSymbolicLink())
        throw nativeSettingsError("NATIVE_SETTINGS_SYMLINK");
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== "ENOENT") throw error;
    }
    const parent = path.dirname(current);
    if (parent === current) return;
    current = parent;
  }
}

export function validateNativeTarget(base: string, source: string, userHome: string): string {
  const target = path.join(base, ".zcode-native", ".zcode");
  if (
    !path.isAbsolute(base) ||
    !validateDataBaseDirTarget(base).ok ||
    isInside(base, path.join(userHome, ".zcode")) ||
    path.resolve(base) === path.dirname(source) ||
    (path.resolve(target) !== path.resolve(source) &&
      (isInside(target, source) || isInside(source, target)))
  ) {
    throw nativeSettingsError("NATIVE_SETTINGS_TARGET_INVALID");
  }
  return target;
}

function excluded(name: string): boolean {
  const lower = name.toLowerCase();
  return (
    lower === "setting.json" ||
    /(?:^|[._-])(lock|tmp|temp)(?:[._-]|$)/.test(lower) ||
    /\.(?:lock|tmp|temp|partial|sock|pid)$/.test(lower) ||
    ["tmp", "temp", "logs", "node-compile-cache"].includes(lower)
  );
}

async function assertNotDatabase(file: string): Promise<void> {
  if (/\.(?:db|sqlite|sqlite3)(?:$|-)|(?:-wal|-shm|-journal)$/i.test(file)) {
    throw nativeSettingsError(
      "NATIVE_SETTINGS_DATABASE_SNAPSHOT_REQUIRED",
      "数据目录含数据库，需一致性快照后才能迁移。",
    );
  }
  const handle = await open(file, "r");
  try {
    const header = Buffer.alloc(16);
    await handle.read(header, 0, header.length, 0);
    if (header.toString("ascii") === "SQLite format 3\0") {
      throw nativeSettingsError(
        "NATIVE_SETTINGS_DATABASE_SNAPSHOT_REQUIRED",
        "数据目录含数据库，需一致性快照后才能迁移。",
      );
    }
  } finally {
    await handle.close();
  }
}

async function filesIn(root: string, source: boolean): Promise<string[]> {
  let entries;
  try {
    entries = await readdir(root, { withFileTypes: true });
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === "ENOENT") return [];
    throw error;
  }
  const files: string[] = [];
  for (const entry of entries) {
    const file = path.join(root, entry.name);
    const info = await lstat(file);
    if (info.isSymbolicLink()) {
      if (!source) throw nativeSettingsError("NATIVE_SETTINGS_TARGET_NOT_EMPTY");
      continue;
    }
    if (source && excluded(entry.name)) continue;
    if (info.isDirectory()) files.push(...(await filesIn(file, source)));
    else if (info.isFile()) {
      if (source) await assertNotDatabase(file);
      files.push(file);
    } else if (!source) throw nativeSettingsError("NATIVE_SETTINGS_TARGET_NOT_EMPTY");
  }
  return files;
}

export async function copyNativeData(
  source: string,
  target: string,
  signal?: AbortSignal,
): Promise<void> {
  signal?.throwIfAborted();
  if (path.resolve(source) === path.resolve(target)) return;
  if (isInside(target, source) || isInside(source, target))
    throw nativeSettingsError("NATIVE_SETTINGS_TARGET_INVALID");
  await assertNoSymlinks(source);
  await assertNoSymlinks(target);
  // 跳过 WAL 后复制活跃数据库会丢事务，混合已有目标也会拼接两个数据 owner；先整体预检再写。
  const files = await filesIn(source, true);
  if ((await filesIn(target, false)).length > 0)
    throw nativeSettingsError(
      "NATIVE_SETTINGS_TARGET_NOT_EMPTY",
      "目标数据目录已有文件，不能合并迁移。",
    );
  const createdFiles: string[] = [];
  const createdDirs: string[] = [];
  const ensureDir = async (directory: string): Promise<void> => {
    try {
      const info = await lstat(directory);
      if (!info.isDirectory() || info.isSymbolicLink())
        throw nativeSettingsError("NATIVE_SETTINGS_TARGET_INVALID");
      return;
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== "ENOENT") throw error;
    }
    const parent = path.dirname(directory);
    if (parent !== directory) await ensureDir(parent);
    try {
      await mkdir(directory);
      createdDirs.push(directory);
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== "EEXIST") throw error;
      await assertNoSymlinks(directory);
    }
  };
  try {
    await ensureDir(target);
    for (const from of files) {
      signal?.throwIfAborted();
      const to = path.join(target, path.relative(source, from));
      await assertNoSymlinks(from);
      await assertNotDatabase(from);
      await ensureDir(path.dirname(to));
      await assertNoSymlinks(to);
      await copyFile(from, to, constants.COPYFILE_EXCL);
      createdFiles.push(to);
    }
    signal?.throwIfAborted();
  } catch (error) {
    // 失败仅撤销本次创建的文件和空目录，不触碰预先存在的目标内容或源数据。
    for (const file of createdFiles.reverse()) await unlink(file);
    for (const directory of createdDirs.reverse()) {
      try {
        await rmdir(directory);
      } catch (cleanupError) {
        if (!["ENOTEMPTY", "ENOENT"].includes((cleanupError as NodeJS.ErrnoException).code ?? ""))
          throw cleanupError;
      }
    }
    throw error;
  }
}
