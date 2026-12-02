package app

import (
	"context"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// FileTreeController 是 ND21 文件树的唯一 owner：目录缓存、展开集合、请求序号、
// watcher 失效与搜索结果都按 workspace identity 隔离。
//
// 数据事实来自 Host file 服务；本控制器只保存投影与失效状态。
type FileTreeController struct {
	source  ports.FileBrowserSource
	watcher ports.FileTreeWatcher
	notify  func()
	ctx     context.Context
	cancel  context.CancelFunc

	mu                  sync.Mutex
	trees               map[string]*fileTreeState
	closed              bool
	changeSource        ports.FileTreeChangeSource
	changeSourceVersion uint64
}

type fileTreeState struct {
	scope      contracts.WorkspaceScope
	generation uint64
	children   map[string][]contracts.FileNode
	expanded   map[string]bool
	loaded     map[string]bool
	loading    map[string]bool
	errors     map[string]string
	// request 是目录级请求序号：手动刷新与 watcher 并发时丢弃旧快照。
	request     map[string]uint64
	selected    string
	watchers    map[string]*fileTreeWatch
	onlyChanged bool

	searchQuery   string
	searchVersion uint64
	searchRows    []contracts.FileEntry
	searching     bool
	searchError   string
}

type fileTreeWatch struct {
	id     string
	ctx    context.Context
	cancel context.CancelFunc
}

// NewFileTreeController 构造文件树控制器；source 为 nil 时视图降级为只读提示。
func NewFileTreeController(source ports.FileBrowserSource, watcher ports.FileTreeWatcher, notify func()) *FileTreeController {
	ctx, cancel := context.WithCancel(context.Background())
	return &FileTreeController{
		source:  source,
		watcher: watcher,
		notify:  notify,
		ctx:     ctx,
		cancel:  cancel,
		trees:   make(map[string]*fileTreeState),
	}
}

// SetNotify 替换重绘回调。
func (c *FileTreeController) SetNotify(notify func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.notify = notify
	c.mu.Unlock()
}

// Open 登记 workspace 并加载根目录；同 identity 重复打开幂等。
func (c *FileTreeController) Open(scope contracts.WorkspaceScope) bool {
	if c == nil || c.source == nil {
		return false
	}
	if err := scope.Validate(); err != nil {
		return false
	}
	key := scope.Key()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	state := c.trees[key]
	if state == nil {
		state = newFileTreeState(scope)
		c.trees[key] = state
	} else if state.scope.WorkspacePath != scope.WorkspacePath {
		// 同 identity 指向新路径：清空缓存并换代，旧结果全部作废。
		state.scope = scope
		state.resetLocked()
		state.generation++
	}
	rootKey := contracts.NormalizePathKey(scope.WorkspacePath)
	needLoad := !state.loaded[rootKey] && !state.loading[rootKey]
	c.mu.Unlock()
	if needLoad {
		c.loadDirectory(state, rootKey, false, false)
	}
	c.syncWatchers(state)
	c.fireNotify()
	return true
}

// CloseWorkspace 释放一个 workspace 的目录缓存与 watcher。
func (c *FileTreeController) CloseWorkspace(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	state := c.trees[key]
	delete(c.trees, key)
	if state != nil {
		state.generation++
	}
	var watches []*fileTreeWatch
	if state != nil {
		for path, watch := range state.watchers {
			watches = append(watches, watch)
			delete(state.watchers, path)
		}
	}
	c.mu.Unlock()
	for _, watch := range watches {
		c.stopWatch(watch)
	}
	if state != nil {
		c.fireNotify()
	}
}

// Suspend 停止一个 workspace 的目录 watcher 但保留缓存；切回任务视图时使用。
func (c *FileTreeController) Suspend(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	state := c.trees[key]
	if state == nil {
		c.mu.Unlock()
		return
	}
	watches := make([]*fileTreeWatch, 0, len(state.watchers))
	for path, watch := range state.watchers {
		watches = append(watches, watch)
		delete(state.watchers, path)
	}
	c.mu.Unlock()
	for _, watch := range watches {
		c.stopWatch(watch)
	}
}

// Close 取消全部在途读取与 watcher。
func (c *FileTreeController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	var watches []*fileTreeWatch
	for _, state := range c.trees {
		state.generation++
		for path, watch := range state.watchers {
			watches = append(watches, watch)
			delete(state.watchers, path)
		}
	}
	c.mu.Unlock()
	c.cancel()
	for _, watch := range watches {
		c.stopWatch(watch)
	}
}

func newFileTreeState(scope contracts.WorkspaceScope) *fileTreeState {
	state := &fileTreeState{scope: scope, generation: 1}
	state.resetLocked()
	return state
}

func (s *fileTreeState) resetLocked() {
	s.children = make(map[string][]contracts.FileNode)
	s.expanded = make(map[string]bool)
	s.loaded = make(map[string]bool)
	s.loading = make(map[string]bool)
	s.errors = make(map[string]string)
	s.request = make(map[string]uint64)
	s.watchers = make(map[string]*fileTreeWatch)
	s.selected = ""
}

func (c *FileTreeController) state(key string) *fileTreeState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.trees[key]
}

func (c *FileTreeController) fireNotify() {
	if c == nil {
		return
	}
	c.mu.Lock()
	notify := c.notify
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
}

// loadDirectory 异步读取目录；force=false 时已加载/加载中的目录直接跳过。
func (c *FileTreeController) loadDirectory(state *fileTreeState, directory string, force, silent bool) {
	if c == nil || c.source == nil || state == nil {
		return
	}
	directory = contracts.NormalizePathKey(directory)
	if directory == "" {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if !force && (state.loading[directory] || state.loaded[directory]) {
		c.mu.Unlock()
		return
	}
	generation := state.generation
	version := state.request[directory] + 1
	state.request[directory] = version
	if !silent {
		state.loading[directory] = true
	}
	delete(state.errors, directory)
	c.mu.Unlock()
	if !silent {
		c.fireNotify()
	}

	go func() {
		nodes, err := c.source.ReadDir(c.ctx, directory, true)

		c.mu.Lock()
		if c.closed || state.generation != generation || state.request[directory] != version {
			c.mu.Unlock()
			return
		}
		if err != nil {
			state.loading[directory] = false
			state.errors[directory] = err.Error()
			c.mu.Unlock()
			c.fireNotify()
			return
		}
		contracts.SortFileNodes(nodes)
		// 统一路径键：Windows 反斜杠与盘符根在展开/选中/reveal 比较时必须一致。
		for index := range nodes {
			nodes[index].Path = contracts.NormalizePathKey(nodes[index].Path)
		}
		state.children[directory] = nodes
		state.loaded[directory] = true
		state.loading[directory] = false
		autoLoad := ""
		// 单级普通目录链预加载；软链接目录不参与，避免自引用循环。
		if len(nodes) == 1 && nodes[0].IsDirectory() && !nodes[0].IsSymbolicLink {
			child := nodes[0].Path
			if !state.loaded[child] && !state.loading[child] && state.errors[child] == "" {
				autoLoad = child
			}
		}
		c.mu.Unlock()

		if autoLoad != "" {
			c.loadDirectory(state, autoLoad, false, true)
		}
		c.fireNotify()
	}()
}

// startWatcher 为一个目录建立 watcher 并订阅事件；事件只触发失效重读。
func (c *FileTreeController) startWatcher(state *fileTreeState, directory string) {
	c.mu.Lock()
	watch := state.watchers[directory]
	generation := state.generation
	c.mu.Unlock()
	if watch == nil {
		return
	}
	go func() {
		id, err := c.watcher.Watch(watch.ctx, directory, false)
		if err != nil {
			c.mu.Lock()
			if state.watchers[directory] == watch {
				delete(state.watchers, directory)
			}
			c.mu.Unlock()
			watch.cancel()
			return
		}
		c.mu.Lock()
		if c.closed || state.generation != generation || state.watchers[directory] != watch {
			c.mu.Unlock()
			_ = c.watcher.Unwatch(context.Background(), id)
			watch.cancel()
			return
		}
		watch.id = id
		c.mu.Unlock()

		stream, err := c.watcher.WatchEvents(watch.ctx, id)
		if err != nil {
			return
		}
		defer func() { _ = stream.Close() }()
		for {
			select {
			case <-watch.ctx.Done():
				return
			case _, ok := <-stream.Events():
				if !ok {
					return
				}
				c.loadDirectory(state, directory, true, true)
			}
		}
	}()
}

// syncWatchers 把 watcher 集合对齐到“根目录 + 已展开目录”。
func (c *FileTreeController) syncWatchers(state *fileTreeState) {
	if c == nil || c.watcher == nil || state == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	desired := make(map[string]struct{}, len(state.expanded)+1)
	desired[contracts.NormalizePathKey(state.scope.WorkspacePath)] = struct{}{}
	for path := range state.expanded {
		desired[path] = struct{}{}
	}
	stopped := make([]*fileTreeWatch, 0, 2)
	for path, watch := range state.watchers {
		if _, ok := desired[path]; !ok {
			stopped = append(stopped, watch)
			delete(state.watchers, path)
		}
	}
	started := make([]string, 0, len(desired))
	for path := range desired {
		if _, ok := state.watchers[path]; ok {
			continue
		}
		ctx, cancel := context.WithCancel(c.ctx)
		state.watchers[path] = &fileTreeWatch{ctx: ctx, cancel: cancel}
		started = append(started, path)
	}
	c.mu.Unlock()

	for _, watch := range stopped {
		c.stopWatch(watch)
	}
	for _, path := range started {
		c.startWatcher(state, path)
	}
}

func (c *FileTreeController) stopWatch(watch *fileTreeWatch) {
	if watch == nil {
		return
	}
	watch.cancel()
	if watch.id != "" && c.watcher != nil {
		id := watch.id
		go func() { _ = c.watcher.Unwatch(context.Background(), id) }()
	}
}
