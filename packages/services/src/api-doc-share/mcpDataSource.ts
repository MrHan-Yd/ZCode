import type { ApiDocShareProjectView } from "./apiDocShare.js";
import { deriveSummary, extractSections, extractTitle } from "./markdown.js";
import type { ApiDocShareMcpDataSource } from "./mcpTools.js";
import { isFileUnderIgnoredDirs, readProjectDocFile } from "./projectDocs.js";

function effectiveSelectedPaths(project: ApiDocShareProjectView): string[] {
  const ignored = project.ignoredDirs ?? [];
  return ignored.length === 0
    ? project.selectedPaths
    : project.selectedPaths.filter((path) => !isFileUnderIgnoredDirs(path, ignored));
}

/**
 * 绑定单个项目的实时数据源：闭包内不缓存 selectedPaths 或正文，每次通过 getProject
 * 读取 owner 最新已提交的项目记录，再按需读磁盘文件。被忽略目录在读取层同样强制排除（纵深防御）。
 */
export function createProjectMcpDataSource(
  getProject: () => ApiDocShareProjectView | undefined,
  label: string,
): ApiDocShareMcpDataSource {
  return {
    label,
    listSelectedIds: () => {
      const project = getProject();
      return project ? effectiveSelectedPaths(project) : [];
    },
    listSummaries: async () => {
      const project = getProject();
      if (!project) return [];
      return await Promise.all(
        effectiveSelectedPaths(project).map(async (relPath) => {
          const read = await readProjectDocFile(project.rootDir, relPath);
          const fallbackTitle =
            relPath
              .split("/")
              .pop()
              ?.replace(/\.(?:md|markdown)$/i, "") ?? relPath;
          if (!read.ok) {
            return {
              id: relPath,
              title: fallbackTitle,
              summary: "",
              updatedAt: "",
              sections: [],
              missing: true,
            };
          }
          return {
            id: relPath,
            title: extractTitle(read.content) ?? fallbackTitle,
            summary: deriveSummary(read.content),
            updatedAt: read.updatedAt,
            sections: extractSections(read.content),
          };
        }),
      );
    },
    readDocContent: async (id: string) => {
      const project = getProject();
      if (!project) {
        return { ok: false as const, error: `文档 "${id}" 未在当前项目中勾选共享或位于已忽略目录` };
      }
      const allowedIds = effectiveSelectedPaths(project);
      const matchedId = allowedIds.includes(id)
        ? id
        : allowedIds.find((item) => item.toLowerCase() === id.toLowerCase());
      if (!matchedId || isFileUnderIgnoredDirs(matchedId, project.ignoredDirs ?? [])) {
        return { ok: false as const, error: `文档 "${id}" 未在当前项目中勾选共享或位于已忽略目录` };
      }
      const read = await readProjectDocFile(project.rootDir, matchedId);
      return read.ok
        ? { ok: true as const, content: read.content }
        : { ok: false as const, error: read.error };
    },
  };
}
