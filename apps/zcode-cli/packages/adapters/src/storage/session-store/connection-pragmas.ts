import type { DatabaseSync } from "node:sqlite";

/**
 * 大库（数 GB 级）的连接级调优。SQLite 默认 page cache 只有约 2MB，大 B 树随机读
 * 会反复回表；默认 synchronous=FULL 在慢盘上会拉长每次提交的写锁持有时间。
 *
 * - cache_size：32MB 页缓存（默认 -2000 页 ≈ 2MB）。每个 Agent 进程独立一份。
 * - mmap_size：128MB 内存映射，减少大 B 树随机读的系统调用；不支持时 SQLite 返回 0。
 * - synchronous=NORMAL：WAL 下的标准配置；断电最多丢最后一个事务，库本身保持一致，
 *   仓库内 tasks-index 等库已采用同样设置。
 * - temp_store=MEMORY：排序与临时表不进磁盘。
 */
export const SESSION_STORE_CACHE_SIZE_KIB = 32 * 1024;
export const SESSION_STORE_MMAP_SIZE_BYTES = 128 * 1024 * 1024;

export function applySessionStoreConnectionPragmas(db: DatabaseSync): void {
  db.exec(`pragma cache_size = -${SESSION_STORE_CACHE_SIZE_KIB}`);
  db.exec(`pragma mmap_size = ${SESSION_STORE_MMAP_SIZE_BYTES}`);
  db.exec("pragma synchronous = normal");
  db.exec("pragma temp_store = memory");
}
