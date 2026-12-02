package app

import (
	"context"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// FilePreviewController 是 ND21 只读代码预览的唯一 owner：文本切片、行选区与评论
// 按 workspace identity + 路径隔离；不写文件，也不把预览变成编辑器。
type FilePreviewController struct {
	source ports.FileBrowserSource
	opener ports.FileOpener
	notify func()
	ctx    context.Context
	cancel context.CancelFunc

	mu       sync.Mutex
	previews map[string]*filePreviewState
	closed   bool
}

type filePreviewState struct {
	scope      contracts.WorkspaceScope
	path       string
	generation uint64
	version    uint64
	slice      contracts.FileTextSlice
	loaded     bool
	loading    bool
	err        string
	lineAnchor int

	selectionStart int
	selectionEnd   int
	comments       []contracts.CodeComment
}

// NewFilePreviewController 构造预览控制器；source 为 nil 时视图显示不可用。
func NewFilePreviewController(source ports.FileBrowserSource, opener ports.FileOpener, notify func()) *FilePreviewController {
	ctx, cancel := context.WithCancel(context.Background())
	return &FilePreviewController{
		source:   source,
		opener:   opener,
		notify:   notify,
		ctx:      ctx,
		cancel:   cancel,
		previews: make(map[string]*filePreviewState),
	}
}

// SetNotify 替换重绘回调。
func (c *FilePreviewController) SetNotify(notify func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.notify = notify
	c.mu.Unlock()
}

// Open 打开或复用文件预览；lineAnchor>0 时记录定位行。
func (c *FilePreviewController) Open(scope contracts.WorkspaceScope, path string, lineAnchor int) bool {
	if c == nil || c.source == nil || scope.Validate() != nil {
		return false
	}
	normalized := contracts.NormalizePathKey(path)
	if normalized == "" {
		return false
	}
	key := previewKey(scope.Key(), normalized)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	state := c.previews[key]
	created := false
	if state == nil {
		state = &filePreviewState{scope: scope, path: normalized, generation: 1}
		c.previews[key] = state
		created = true
	} else if state.scope.Key() != scope.Key() {
		state.scope = scope
		state.generation++
		state.slice = contracts.FileTextSlice{}
		state.loaded = false
	}
	if lineAnchor > 0 {
		state.lineAnchor = lineAnchor
	}
	needLoad := created || (!state.loaded && !state.loading)
	c.mu.Unlock()

	if needLoad {
		c.load(state, created)
	}
	return true
}

// ClosePreview 释放一个文件的预览状态；评论与选区一并清空。
func (c *FilePreviewController) ClosePreview(scopeKey, path string) {
	if c == nil {
		return
	}
	key := previewKey(scopeKey, contracts.NormalizePathKey(path))
	c.mu.Lock()
	state := c.previews[key]
	delete(c.previews, key)
	if state != nil {
		state.generation++
	}
	c.mu.Unlock()
	if state != nil {
		c.fireNotify()
	}
}

// CloseWorkspace 释放一个 workspace 下的全部预览。
func (c *FilePreviewController) CloseWorkspace(scopeKey string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	removed := false
	for key, state := range c.previews {
		if state.scope.Key() != scopeKey {
			continue
		}
		state.generation++
		delete(c.previews, key)
		removed = true
	}
	c.mu.Unlock()
	if removed {
		c.fireNotify()
	}
}

// Close 取消在途读取。
func (c *FilePreviewController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	for _, state := range c.previews {
		state.generation++
	}
	c.mu.Unlock()
	c.cancel()
}

// Reload 强制重读当前文件；用于文件被外部修改后的显式刷新。
func (c *FilePreviewController) Reload(scopeKey, path string) bool {
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, contracts.NormalizePathKey(path))]
	if state == nil || c.closed {
		c.mu.Unlock()
		return false
	}
	c.mu.Unlock()
	c.load(state, true)
	return true
}

func (c *FilePreviewController) load(state *filePreviewState, force bool) {
	c.mu.Lock()
	if c.closed || state == nil {
		c.mu.Unlock()
		return
	}
	if !force && state.loading {
		c.mu.Unlock()
		return
	}
	generation := state.generation
	version := state.version + 1
	state.version = version
	state.loading = true
	state.err = ""
	path := state.path
	c.mu.Unlock()
	c.fireNotify()

	go func() {
		slice, err := c.source.ReadTextFile(c.ctx, path, 0, contracts.FileViewerMaxTextBytes)

		c.mu.Lock()
		if c.closed || state.generation != generation || state.version != version {
			c.mu.Unlock()
			return
		}
		state.loading = false
		if err != nil {
			state.err = err.Error()
			state.slice = contracts.FileTextSlice{}
			state.loaded = false
			c.mu.Unlock()
			c.fireNotify()
			return
		}
		state.slice = slice
		state.loaded = true
		state.err = ""
		state.clampSelectionLocked()
		c.mu.Unlock()
		c.fireNotify()
	}()
}

func (s *filePreviewState) clampSelectionLocked() {
	lineCount := s.slice.LineCount()
	if lineCount == 0 {
		s.selectionStart, s.selectionEnd = 0, 0
		return
	}
	if s.selectionStart > lineCount {
		s.selectionStart = lineCount
	}
	if s.selectionEnd > lineCount {
		s.selectionEnd = lineCount
	}
	if s.selectionStart > s.selectionEnd {
		s.selectionStart, s.selectionEnd = s.selectionEnd, s.selectionStart
	}
}

func (c *FilePreviewController) fireNotify() {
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

func previewKey(scopeKey, path string) string {
	return scopeKey + "\x00" + contracts.NormalizePathKey(path)
}
