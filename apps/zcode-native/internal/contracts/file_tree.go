package contracts

import (
	"sort"
	"strings"
)

// 本文件是 ND21 文件树的行投影，对应
// packages/ui/src/workspace-file-tree/model.ts 与 searchRows.ts。

// FileTreeRow 是文件树的一行；目录状态由所属目录的条目决定。
type FileTreeRow struct {
	Path           string
	Name           string
	Type           string
	Depth          int
	IsSymbolicLink bool
	Expanded       bool
	Loaded         bool
	Loading        bool
	Error          string
	// GitStatus 与 Deleted 只来自 Git owner 的当前派生快照，不表示文件读取结果。
	GitStatus string
	Deleted   bool
	// CompactedPaths 记录被自动合并的单级目录链；展开状态以链上任一目录为准。
	CompactedPaths []string
}

// IsDirectory 判断行是否为目录。
func (r FileTreeRow) IsDirectory() bool { return r.Type == "directory" }

// FileTreeState 是文件树投影所需的只读状态；map 允许为 nil。
type FileTreeState struct {
	RootPath string
	Children map[string][]FileNode
	Expanded map[string]bool
	Loaded   map[string]bool
	Loading  map[string]bool
	Errors   map[string]string
}

// SortFileNodes 按目录优先、名称升序排序；保持稳定输出便于测试。
func SortFileNodes(nodes []FileNode) {
	sort.SliceStable(nodes, func(left, right int) bool {
		leftNode, rightNode := nodes[left], nodes[right]
		if leftNode.IsDirectory() != rightNode.IsDirectory() {
			return leftNode.IsDirectory()
		}
		leftName := strings.ToLower(leftNode.Name)
		rightName := strings.ToLower(rightNode.Name)
		if leftName != rightName {
			return leftName < rightName
		}
		return leftNode.Name < rightNode.Name
	})
}

// DirectoryChildDepth 返回目录相对 workspace 根的层级；根目录为 0。
func DirectoryChildDepth(rootPath, directoryPath string) int {
	if !IsPathInside(rootPath, directoryPath) {
		return 0
	}
	if NormalizePathKey(rootPath) == NormalizePathKey(directoryPath) {
		return 0
	}
	relative := WorkspaceRelativePath(rootPath, directoryPath)
	if relative == "" || relative == "." {
		return 0
	}
	return len(strings.Split(relative, "/"))
}

// FileTreeAncestors 返回从 workspace 根到文件所在目录的祖先目录（不含文件本身）。
func FileTreeAncestors(rootPath, filePath string) []string {
	if !IsPathInside(rootPath, filePath) {
		return nil
	}
	normalizedRoot := NormalizePathKey(rootPath)
	normalizedFile := NormalizePathKey(filePath)
	if normalizedFile == normalizedRoot {
		return nil
	}
	prefix := pathKeyPrefix(normalizedRoot)
	if !strings.HasPrefix(normalizedFile, prefix) {
		return nil
	}
	relative := strings.TrimPrefix(normalizedFile, prefix)
	segments := strings.Split(relative, "/")
	if len(segments) <= 1 {
		return nil
	}
	ancestors := make([]string, 0, len(segments)-1)
	current := strings.TrimSuffix(normalizedRoot, "/")
	for _, segment := range segments[:len(segments)-1] {
		if segment == "" {
			continue
		}
		current += "/" + segment
		ancestors = append(ancestors, current)
	}
	return ancestors
}

// ParentDirectory 返回目录的父目录；根目录或越界路径返回空串。
func ParentDirectory(rootPath, directoryPath string) string {
	ancestors := FileTreeAncestors(rootPath, directoryPath)
	if len(ancestors) == 0 {
		return ""
	}
	return ancestors[len(ancestors)-1]
}

// BuildFileTreeRows 按展开集合投影可见行；单级目录链自动合并，软链接目录不参与。
func BuildFileTreeRows(state FileTreeState) []FileTreeRow {
	rows := make([]FileTreeRow, 0, 32)
	var visit func(directoryPath string, depthOffset int)
	visit = func(directoryPath string, depthOffset int) {
		children := state.Children[directoryPath]
		for _, child := range children {
			depth := DirectoryChildDepth(state.RootPath, child.Path) - depthOffset
			node, compactedPaths, childOffset := compactFileTreeDirectory(state, child)
			represented := compactedPaths
			if len(represented) == 0 {
				represented = []string{node.Path}
			}
			expanded := false
			for _, path := range represented {
				if state.Expanded[path] {
					expanded = true
					break
				}
			}
			rows = append(rows, FileTreeRow{
				Path:           node.Path,
				Name:           node.Name,
				Type:           node.Type,
				Depth:          maxInt(depth, 0),
				IsSymbolicLink: node.IsSymbolicLink,
				Expanded:       expanded,
				Loaded:         state.Loaded[node.Path],
				Loading:        state.Loading[node.Path],
				Error:          state.Errors[node.Path],
				CompactedPaths: compactedPaths,
			})
			if node.IsDirectory() && expanded {
				visit(node.Path, depthOffset+childOffset)
			}
		}
	}
	visit(state.RootPath, 0)
	return rows
}

// compactFileTreeDirectory 沿已加载的单级普通目录链合并；返回合并后的节点与链上路径。
func compactFileTreeDirectory(state FileTreeState, node FileNode) (FileNode, []string, int) {
	if !node.IsDirectory() || node.IsSymbolicLink {
		return node, nil, 0
	}
	chain := []FileNode{node}
	current := node
	for {
		if !state.Loaded[current.Path] || state.Loading[current.Path] || state.Errors[current.Path] != "" {
			break
		}
		children := state.Children[current.Path]
		if len(children) != 1 {
			break
		}
		next := children[0]
		if !next.IsDirectory() || next.IsSymbolicLink {
			break
		}
		current = next
		chain = append(chain, current)
	}
	if len(chain) == 1 {
		return node, nil, 0
	}
	compacted := node
	compacted.Path = current.Path
	names := make([]string, 0, len(chain))
	paths := make([]string, 0, len(chain))
	for _, entry := range chain {
		names = append(names, entry.Name)
		paths = append(paths, entry.Path)
	}
	compacted.Name = strings.Join(names, "/")
	return compacted, paths, len(chain) - 1
}

// BuildFileSearchRows 把搜索命中投影为平铺行；名称使用相对路径以区分同名文件。
func BuildFileSearchRows(entries []FileEntry) []FileTreeRow {
	rows := make([]FileTreeRow, 0, len(entries))
	for _, entry := range entries {
		name := strings.TrimSpace(entry.RelativePath)
		if name == "" {
			name = entry.Name
		}
		rows = append(rows, FileTreeRow{
			Path: entry.Path,
			Name: name,
			Type: entry.Type,
		})
	}
	return rows
}
