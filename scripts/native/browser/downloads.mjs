import path from "node:path";

let sequence = 0;

// 下载先落临时目录，完成后由 Go 复制到用户下载目录；失败保留状态供 UI/Agent 查询。
export function registerDownload({ tab, download, dir, emit }) {
  const id = `download-${++sequence}`;
  const filename = download.suggestedFilename();
  const entry = { id, filename, state: "pending" };
  tab.downloads.set(id, entry);
  emit({ event: "download", tabId: tab.id, download: { ...entry } });
  const safeName = filename.replace(/[\\/:*?"<>|]/g, "_");
  const target = path.join(dir, `${id}-${safeName}`);
  download
    .saveAs(target)
    .then(() => {
      entry.state = "completed";
      entry.path = target;
      emit({ event: "download", tabId: tab.id, download: { ...entry } });
    })
    .catch((error) => {
      entry.state = "failed";
      emit({ event: "download", tabId: tab.id, download: { ...entry, error: error.message } });
    });
}
