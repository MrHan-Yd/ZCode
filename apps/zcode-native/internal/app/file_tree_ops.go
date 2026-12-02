package app

import (
	"strings"
	"unicode/utf8"

	"zcode-native/internal/contracts"
)

// 本文件是 FileTreeController 的交互入口与视图投影。

// Expand 展开目录；未加载时触发读取并按“根 + 展开目录”同步 watcher。
func (c *FileTreeController) Expand(key, path string) bool {
	path = contracts.NormalizePathKey(path)
	if c == nil || path == "" {
		return false
	}
	c.mu.Lock()
	state := c.trees[key]
	if state == nil || c.closed {
		c.mu.Unlock()
		return false
	}
	already := state.expanded[path]
	state.expanded[path] = true
	needLoad := !state.loaded[path] && !state.loading[path]
	c.mu.Unlock()

	if needLoad {
		c.loadDirectory(state, path, false, false)
	}
	c.syncWatchers(state)
	if already && !needLoad {
		c.fireNotify()
	}
	return true
}

// Collapse 折叠目录；paths 可传入被自动合并的目录链。
func (c *FileTreeController) Collapse(key string, paths ...string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	state := c.trees[key]
	if state == nil || c.closed {
		c.mu.Unlock()
		return false
	}
	changed := false
	for _, path := range paths {
		normalized := contracts.NormalizePathKey(path)
		if state.expanded[normalized] {
			delete(state.expanded, normalized)
			changed = true
		}
	}
	c.mu.Unlock()
	if !changed {
		return false
	}
	c.syncWatchers(state)
	c.fireNotify()
	return true
}

// Refresh 顺序重读根目录与全部已加载目录。
func (c *FileTreeController) Refresh(key string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	state := c.trees[key]
	if state == nil || c.closed {
		c.mu.Unlock()
		return false
	}
	directories := make([]string, 0, len(state.loaded)+1)
	directories = append(directories, state.scope.WorkspacePath)
	for path := range state.loaded {
		if path != state.scope.WorkspacePath {
			directories = append(directories, path)
		}
	}
	c.mu.Unlock()

	go func() {
		for _, directory := range directories {
			c.loadDirectory(state, directory, true, true)
		}
	}()
	return true
}

// Reveal 展开文件/目录的祖先并选中；includeSelf 用于定位目录本身。
func (c *FileTreeController) Reveal(key, path string, includeSelf bool) bool {
	path = contracts.NormalizePathKey(path)
	if c == nil || path == "" {
		return false
	}
	c.mu.Lock()
	state := c.trees[key]
	if state == nil || c.closed {
		c.mu.Unlock()
		return false
	}
	targets := contracts.FileTreeAncestors(state.scope.WorkspacePath, path)
	if includeSelf {
		targets = append(targets, path)
	}
	for _, directory := range targets {
		state.expanded[directory] = true
	}
	state.selected = path
	c.mu.Unlock()

	go func() {
		for _, directory := range targets {
			c.loadDirectory(state, directory, false, false)
		}
	}()
	c.syncWatchers(state)
	c.fireNotify()
	return true
}

// Select 记录文件树选中路径；不存在时仍保留，用于搜索结果定位。
func (c *FileTreeController) Select(key, path string) bool {
	if c == nil {
		return false
	}
	path = contracts.NormalizePathKey(path)
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.trees[key]
	if state == nil || c.closed {
		return false
	}
	if state.selected == path {
		return true
	}
	state.selected = path
	return true
}

// Selected 返回文件树选中路径。
func (c *FileTreeController) Selected(key string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.trees[key]
	if state == nil {
		return ""
	}
	return state.selected
}

// Search 提交文件搜索；相同查询只保留一次，版本号丢弃迟到结果。
func (c *FileTreeController) Search(key, query string) {
	if c == nil || c.source == nil {
		return
	}
	trimmed := truncateSearchQuery(strings.TrimSpace(query))
	c.mu.Lock()
	state := c.trees[key]
	if state == nil || c.closed {
		c.mu.Unlock()
		return
	}
	if state.searchQuery == trimmed {
		c.mu.Unlock()
		return
	}
	state.searchQuery = trimmed
	version := state.searchVersion + 1
	state.searchVersion = version
	if trimmed == "" {
		state.searchRows = nil
		state.searching = false
		state.searchError = ""
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	scope := state.scope
	state.searching = true
	state.searchError = ""
	c.mu.Unlock()
	c.fireNotify()

	go func() {
		entries, err := c.source.SearchWorkspaceFiles(c.ctx, scope.WorkspacePath,
			scope.WorkspaceIdentity, trimmed, contracts.FileTreeSearchLimit)

		c.mu.Lock()
		if c.closed || state.searchVersion != version {
			c.mu.Unlock()
			return
		}
		state.searching = false
		if err != nil {
			state.searchRows = nil
			state.searchError = err.Error()
		} else {
			state.searchRows = entries
			state.searchError = ""
		}
		c.mu.Unlock()
		c.fireNotify()
	}()
}

// RefreshSearch 对当前查询重新请求；失败后允许显式重试。
func (c *FileTreeController) RefreshSearch(key string) bool {
	c.mu.Lock()
	state := c.trees[key]
	if state == nil || c.closed || state.searchQuery == "" {
		c.mu.Unlock()
		return false
	}
	query := state.searchQuery
	state.searchQuery = ""
	c.mu.Unlock()
	c.Search(key, query)
	return true
}

// View 返回文件树的只读投影；搜索态与树态互斥。
func (c *FileTreeController) View(key string) contracts.FileTreeView {
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.trees[key]
	if state == nil {
		return contracts.FileTreeView{}
	}
	scope := state.scope
	rootKey := contracts.NormalizePathKey(scope.WorkspacePath)
	view := contracts.FileTreeView{
		RootPath:    rootKey,
		RootLoading: state.loading[rootKey],
		RootError:   state.errors[rootKey],
		Selected:    state.selected,
		SearchQuery: state.searchQuery,
		Searching:   state.searching,
		SearchError: state.searchError,
	}
	if state.searchQuery == "" {
		view.Rows = contracts.BuildFileTreeRows(contracts.FileTreeState{
			RootPath: rootKey,
			Children: state.children,
			Expanded: state.expanded,
			Loaded:   state.loaded,
			Loading:  state.loading,
			Errors:   state.errors,
		})
	} else {
		view.SearchRows = contracts.BuildFileSearchRows(state.searchRows)
	}
	return view
}

func truncateSearchQuery(query string) string {
	if len(query) <= contracts.FileSearchQueryMaxBytes {
		return query
	}
	truncated := query[:contracts.FileSearchQueryMaxBytes]
	for len(truncated) > 0 && !utf8.ValidString(truncated) {
		truncated = truncated[:len(truncated)-1]
	}
	return truncated
}
