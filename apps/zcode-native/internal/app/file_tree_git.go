package app

import (
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// SetChangeSource 接入 Git 唯一 owner；文件树只保存端口，不保存 Git 数据集。
func (c *FileTreeController) SetChangeSource(source ports.FileTreeChangeSource) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.changeSource = source
	c.changeSourceVersion++
	c.mu.Unlock()
	c.fireNotify()
}

// SetOnlyChanged 记录 workspace identity 的过滤意图；Git 不可用时投影暂停过滤。
func (c *FileTreeController) SetOnlyChanged(key string, onlyChanged bool) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	state := c.trees[key]
	if state == nil || c.closed {
		c.mu.Unlock()
		return false
	}
	changed := state.onlyChanged != onlyChanged
	state.onlyChanged = onlyChanged
	c.mu.Unlock()
	if changed {
		c.fireNotify()
	}
	return true
}

func (c *FileTreeController) derivedFileTreeView(key string) contracts.FileTreeView {
	if c == nil {
		return contracts.FileTreeView{}
	}
	c.mu.Lock()
	state := c.trees[key]
	if state == nil || c.closed {
		c.mu.Unlock()
		return contracts.FileTreeView{}
	}
	scope, generation := state.scope, state.generation
	source, sourceVersion := c.changeSource, c.changeSourceVersion
	c.mu.Unlock()

	var snapshot contracts.GitFileChangesSnapshot
	// 修复依据：Git owner 可能回调文件树；读取端口时持有树锁会形成反向锁顺序。
	if source != nil {
		snapshot = source.FileChangesSnapshot(scope)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	current := c.trees[key]
	if current == nil || c.closed {
		return contracts.FileTreeView{}
	}
	// 端口读取期间可能关闭/重开 workspace、同身份换路径或换 provider，旧事实不进入新投影。
	if current != state || current.generation != generation || current.scope != scope || c.changeSourceVersion != sourceVersion {
		snapshot = contracts.GitFileChangesSnapshot{}
	}
	root := contracts.NormalizePathKey(current.scope.WorkspacePath)
	view := contracts.FileTreeView{
		RootPath: root, RootLoading: current.loading[root], RootError: current.errors[root],
		Selected: current.selected, SearchQuery: current.searchQuery,
		Searching: current.searching, SearchError: current.searchError,
		OnlyChanged: current.onlyChanged, GitAvailable: snapshot.Available,
		GitLoading: snapshot.Loading, GitError: snapshot.Error, GitRevision: snapshot.Revision,
	}
	if current.searchQuery == "" {
		view.Rows = contracts.BuildGitFileTreeRows(contracts.FileTreeState{
			RootPath: root, Children: current.children, Expanded: current.expanded,
			Loaded: current.loaded, Loading: current.loading, Errors: current.errors,
		}, snapshot, current.onlyChanged)
	} else {
		view.SearchRows = contracts.BuildGitFileSearchRows(root, current.searchRows, current.searchQuery, snapshot, current.onlyChanged)
	}
	return view
}
