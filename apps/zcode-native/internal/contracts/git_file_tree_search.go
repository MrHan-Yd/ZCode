package contracts

import "strings"

// BuildGitFileSearchRows 复用同一 Git 快照装饰平铺搜索行；删除行只匹配当前查询。
func BuildGitFileSearchRows(root string, entries []FileEntry, query string, snapshot GitFileChangesSnapshot, onlyChanged bool) []FileTreeRow {
	if !snapshot.Available {
		return BuildFileSearchRows(entries)
	}
	onlyChanged = onlyChanged && !snapshot.Loading && snapshot.Error == ""
	statuses := buildGitFileTreeStatuses(root, snapshot.Changes)
	rows := make([]FileTreeRow, 0, len(entries))
	seen := map[string]bool{}
	for _, row := range BuildFileSearchRows(entries) {
		path := gitFileTreeContainedPath(root, row.Path)
		if path == "" || seen[path] {
			continue
		}
		row.Path = path
		seen[path] = true
		rows = append(rows, row)
	}
	rows = decorateGitFileTreeRows(rows, statuses, onlyChanged)
	normalizedQuery := strings.ToLower(strings.TrimSpace(query))
	if normalizedQuery != "" {
		for _, path := range statuses.paths {
			status := statuses.files[path]
			if seen[path] || (!onlyChanged && status != "D" && status != "U") {
				continue
			}
			relative := WorkspaceRelativePath(root, path)
			if !strings.Contains(strings.ToLower(relative), normalizedQuery) {
				continue
			}
			// 删除行无法由文件索引命中；按当前相对路径匹配，不能复用旧搜索的删除列表。
			rows = append(rows, FileTreeRow{Path: path, Name: relative, Type: "file", GitStatus: status, Deleted: status == "D"})
			if len(rows) >= FileTreeSearchLimit {
				break
			}
		}
	}
	if len(rows) > FileTreeSearchLimit {
		rows = rows[:FileTreeSearchLimit]
	}
	return rows
}
