package contracts

import (
	"sort"
	"strings"
)

// BuildGitFileTreeRows 只派生本次视图；Git 快照和目录缓存均不被改写。
func BuildGitFileTreeRows(state FileTreeState, snapshot GitFileChangesSnapshot, onlyChanged bool) []FileTreeRow {
	if !snapshot.Available {
		return BuildFileTreeRows(state)
	}
	// 修复依据：失败/刷新中的空数组不是已确认的零变更，不能据此隐藏普通文件。
	onlyChanged = onlyChanged && !snapshot.Loading && snapshot.Error == ""
	statuses := buildGitFileTreeStatuses(state.RootPath, snapshot.Changes)
	state.Children = gitFileTreeDerivedChildren(state, statuses, onlyChanged)
	return decorateGitFileTreeRows(BuildFileTreeRows(state), statuses, onlyChanged)
}

type gitFileTreeStatuses struct {
	files       map[string]string
	directories map[string]string
	paths       []string
}

func buildGitFileTreeStatuses(root string, changes []GitFileChange) gitFileTreeStatuses {
	statuses := gitFileTreeStatuses{files: map[string]string{}, directories: map[string]string{}}
	for _, change := range changes {
		path := gitFileTreeContainedPath(root, change.Path)
		status := gitFileTreeStatus(change)
		if path != "" && gitFileTreeFilePriority(status) > gitFileTreeFilePriority(statuses.files[path]) {
			statuses.files[path] = status
		}
	}
	for path := range statuses.files {
		statuses.paths = append(statuses.paths, path)
	}
	sort.Strings(statuses.paths)
	for _, path := range statuses.paths {
		status := statuses.files[path]
		for _, ancestor := range FileTreeAncestors(root, path) {
			statuses.directories[ancestor] = mergeGitFileTreeDirectoryStatus(statuses.directories[ancestor], status)
		}
	}
	return statuses
}

func gitFileTreeContainedPath(root, file string) string {
	path := NormalizePathKey(file)
	if !IsPathInside(root, path) || path == NormalizePathKey(root) || strings.ContainsAny(path, "\x00\r\n") {
		return ""
	}
	// 修复依据：仅前缀判断会把 workspace/../outside 误认为内部路径；拒绝非规范相对段。
	for _, segment := range strings.Split(WorkspaceRelativePath(root, path), "/") {
		if segment == "" || segment == "." || segment == ".." {
			return ""
		}
	}
	return path
}

func gitFileTreeStatus(change GitFileChange) string {
	if change.IsConflicted || change.Section == "conflicted" {
		return "!"
	}
	if change.IsUntracked || change.Section == "untracked" {
		return "U"
	}
	switch change.Kind {
	case "modified", "added", "deleted", "renamed":
		return change.StatusLabel()
	default:
		return ""
	}
}

func gitFileTreeFilePriority(status string) int {
	switch status {
	case "!":
		return 6
	case "U":
		return 5
	case "A":
		return 4
	case "D":
		return 3
	case "R":
		return 2
	case "M":
		return 1
	default:
		return 0
	}
}

func mergeGitFileTreeDirectoryStatus(current, next string) string {
	priority := func(status string) int {
		if status == "!" {
			return 8
		}
		if status == "M" {
			return 7
		}
		return gitFileTreeFilePriority(status)
	}
	// 目录沿用原版独立优先级：M 高于新增/删除/未跟踪；冲突仍必须显式可见。
	if priority(next) > priority(current) {
		return next
	}
	return current
}

func decorateGitFileTreeRows(rows []FileTreeRow, statuses gitFileTreeStatuses, onlyChanged bool) []FileTreeRow {
	decorated := make([]FileTreeRow, 0, len(rows))
	for _, row := range rows {
		path := NormalizePathKey(row.Path)
		row.GitStatus = statuses.files[path]
		if row.IsDirectory() {
			row.GitStatus = mergeGitFileTreeDirectoryStatus(row.GitStatus, statuses.directories[path])
			// 修复依据：合并目录代表整条链，不能只按最终目录丢掉上层兄弟文件的装饰。
			for _, represented := range row.CompactedPaths {
				row.GitStatus = mergeGitFileTreeDirectoryStatus(row.GitStatus, statuses.directories[NormalizePathKey(represented)])
			}
		}
		row.Deleted = !row.IsDirectory() && row.GitStatus == "D"
		if !onlyChanged || row.GitStatus != "" {
			decorated = append(decorated, row)
		}
	}
	return decorated
}

func gitFileTreeDerivedChildren(state FileTreeState, statuses gitFileTreeStatuses, onlyChanged bool) map[string][]FileNode {
	children := state.Children
	known := make(map[string]FileNode)
	for _, nodes := range children {
		for _, node := range nodes {
			known[NormalizePathKey(node.Path)] = node
		}
	}
	copied := false
	touched := map[string]bool{}
	add := func(parent string, node FileNode) bool {
		if existing, ok := known[node.Path]; ok {
			return existing.IsDirectory() == node.IsDirectory()
		}
		if !copied {
			children = make(map[string][]FileNode, len(state.Children))
			for directory, nodes := range state.Children {
				children[directory] = nodes
			}
			copied = true
		}
		if !touched[parent] {
			children[parent] = append([]FileNode(nil), children[parent]...)
			touched[parent] = true
		}
		children[parent] = append(children[parent], node)
		known[node.Path] = node
		return true
	}
	for _, path := range statuses.paths {
		if !onlyChanged && statuses.files[path] != "D" {
			continue
		}
		// 已删除文件不在 readdir 里；只把 source 行及必要祖先加入本次投影，不触发读取。
		parent := NormalizePathKey(state.RootPath)
		contained := true
		for _, ancestor := range FileTreeAncestors(state.RootPath, path) {
			if !add(parent, FileNode{Path: ancestor, Name: PathLeaf(ancestor), Type: "directory"}) {
				contained = false
				break
			}
			parent = ancestor
		}
		if contained {
			add(parent, FileNode{Path: path, Name: PathLeaf(path), Type: "file"})
		}
	}
	for parent := range touched {
		SortFileNodes(children[parent])
	}
	return children
}
