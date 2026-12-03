package app

import (
	"context"
	"sync"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// FilePreviewController 是 ND21/ND24 只读预览的唯一 owner：按 source 判别路由到
// 文本、图片或媒体；文本切片、行选区与评论按 workspace identity + 路径隔离。
// 不写文件，也不把预览变成编辑器。
type FilePreviewController struct {
	source             ports.FileBrowserSource
	mediaSource        ports.MediaPreviewSource
	pdfEngine          ports.PDFEngine
	officeEngine       ports.OfficeEngine
	presentationEngine ports.PresentationEngine
	presentationSaver  ports.PresentationPDFSaver
	fileWatcher        ports.FileTreeWatcher
	opener             ports.FileOpener
	notify             func()
	ctx                context.Context
	cancel             context.CancelFunc

	mu       sync.Mutex
	previews map[string]*filePreviewState
	closed   bool
}

type filePreviewState struct {
	scope      contracts.WorkspaceScope
	path       string
	sourceType contracts.PreviewSourceType
	generation uint64
	version    uint64

	text    contracts.FileTextSlice
	loaded  bool
	loading bool
	err     string
	errKind contracts.PreviewErrorKind

	image        contracts.FileMediaPreview
	imageLoaded  bool
	imageLoading bool
	imageErr     string
	imageErrKind contracts.PreviewErrorKind
	imageVersion uint64

	mediaKind    contracts.PreviewMediaKind
	media        contracts.MediaPreviewPreparation
	mediaReady   bool
	mediaLoad    bool
	mediaErr     string
	mediaErrKind contracts.PreviewErrorKind

	lineAnchor int

	selectionStart int
	selectionEnd   int
	comments       []contracts.CodeComment

	// ND25 PDF：文档句柄与当前页/倍率由控制器唯一拥有；UI 只读快照。
	pdfLoading       bool
	pdfReady         bool
	pdfErr           string
	pdfErrKind       contracts.PreviewErrorKind
	pdfDoc           ports.PDFDocument
	pdfPageCount     int
	pdfPage          int
	pdfZoom          float64
	pdfInfo          contracts.PDFPageInfo
	pdfRendering     bool
	pdfRenderSeq     uint64
	pdfRenderErr     string
	pdfBitmap        contracts.PDFPageBitmap
	pdfBitmapVersion uint64
	pdfText          contracts.PDFTextPage
	pdfTextErr       string
	pdfLinks         []contracts.PDFLink
	pdfLinkErr       string
	pdfTimer         *time.Timer
	// pdfRestorePage/Zoom 只用于 ReloadSource 保留当前阅读位置。
	pdfRestorePage int
	pdfRestoreZoom float64
	office         *officePreviewState
	presentation   *presentationPreviewState
	// pptx 引用跳转与 watch 重试跨 load 代际保留，直到文档成功接纳。
	pptxRefPage        int
	pptxRefFingerprint string
	pptxRestorePage    int
	pptxRestoreZoom    int
	pptxWatchReload    bool
	pptxRetryLeft      int
}

// NewFilePreviewController 构造预览控制器；source 为 nil 时视图显示不可用。
//
// mediaSource 为 nil 时媒体预览显示“未接线”；pdfEngine 为 nil 时 PDF 显示未接线。
func NewFilePreviewController(source ports.FileBrowserSource, mediaSource ports.MediaPreviewSource,
	pdfEngine ports.PDFEngine, opener ports.FileOpener, notify func()) *FilePreviewController {
	ctx, cancel := context.WithCancel(context.Background())
	return &FilePreviewController{
		source:      source,
		mediaSource: mediaSource,
		pdfEngine:   pdfEngine,
		opener:      opener,
		notify:      notify,
		ctx:         ctx,
		cancel:      cancel,
		previews:    make(map[string]*filePreviewState),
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

// Open 打开或复用文件预览；来源类型按路径推断。
func (c *FilePreviewController) Open(scope contracts.WorkspaceScope, path string, lineAnchor int) bool {
	return c.OpenSource(scope, "", path, lineAnchor)
}

// OpenSource 打开指定来源的预览；sourceType 为空时按路径推断。
func (c *FilePreviewController) OpenSource(scope contracts.WorkspaceScope, sourceType contracts.PreviewSourceType,
	path string, lineAnchor int) bool {
	if c == nil || c.source == nil || scope.Validate() != nil {
		return false
	}
	normalized := contracts.NormalizePathKey(path)
	if normalized == "" {
		return false
	}
	resolvedType := contracts.ResolvePreviewSourceType(sourceType, normalized)
	key := previewKey(scope.Key(), resolvedType, normalized)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	state := c.previews[key]
	created := false
	if state == nil {
		state = &filePreviewState{
			scope: scope, path: normalized, sourceType: resolvedType, generation: 1,
		}
		c.previews[key] = state
		created = true
	} else if state.scope.Key() != scope.Key() {
		state.scope = scope
		state.generation++
		state.resetLoadedLocked()
	}
	if lineAnchor > 0 {
		state.lineAnchor = lineAnchor
	}
	needLoad := created || state.needsLoadLocked()
	c.mu.Unlock()

	if needLoad {
		c.load(state, created)
	}
	return true
}

// needsLoadLocked 判断当前来源是否还需要首次加载。
func (s *filePreviewState) needsLoadLocked() bool {
	switch s.sourceType {
	case contracts.PreviewSourceImage:
		return !s.imageLoaded && !s.imageLoading
	case contracts.PreviewSourceMedia:
		return !s.mediaReady && !s.mediaLoad
	case contracts.PreviewSourcePDF:
		return !s.pdfReady && !s.pdfLoading
	case contracts.PreviewSourceOffice:
		return s.office == nil
	case contracts.PreviewSourcePptx:
		return s.presentation == nil
	case contracts.PreviewSourcePatch, contracts.PreviewSourceMultiFileDiff:
		// patch/diff 内容来自会话工具结果，本轮不读磁盘。
		return false
	default:
		return !s.loaded && !s.loading
	}
}

// resetLoadedLocked 清空已加载内容；只保留 scope/path/type 与选区上限。
func (s *filePreviewState) resetLoadedLocked() {
	s.version++
	s.text = contracts.FileTextSlice{}
	s.loaded = false
	s.loading = false
	s.err = ""
	s.errKind = contracts.PreviewErrorNone
	s.image = contracts.FileMediaPreview{}
	s.imageLoaded = false
	s.imageLoading = false
	s.imageErr = ""
	s.imageErrKind = contracts.PreviewErrorNone
	s.imageVersion++
	s.releaseMediaLocked()
	s.releasePDFLocked()
	s.releaseOfficeLocked()
	s.releasePresentationLocked()
	s.pptxRefPage, s.pptxRefFingerprint = 0, ""
	s.pptxRestorePage, s.pptxRestoreZoom = 0, 0
	s.pptxWatchReload, s.pptxRetryLeft = false, 0
	s.pdfRestorePage = 0
	s.pdfRestoreZoom = 0
}

// ClosePreview 释放一个文件的预览状态；评论与选区一并清空。
func (c *FilePreviewController) ClosePreview(scopeKey, path string) {
	c.CloseSource(scopeKey, "", path)
}

// CloseSource 释放指定来源的预览状态。
func (c *FilePreviewController) CloseSource(scopeKey string, sourceType contracts.PreviewSourceType, path string) {
	if c == nil {
		return
	}
	resolvedType := contracts.ResolvePreviewSourceType(sourceType, path)
	key := previewKey(scopeKey, resolvedType, contracts.NormalizePathKey(path))
	c.mu.Lock()
	state := c.previews[key]
	delete(c.previews, key)
	var previewID string
	if state != nil {
		state.generation++
		previewID = state.media.PreviewID
		state.releasePDFLocked()
		state.releaseOfficeLocked()
		state.releasePresentationLocked()
	}
	c.mu.Unlock()
	c.releaseMediaLease(previewID)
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
	var ids []string
	for key, state := range c.previews {
		if state.scope.Key() != scopeKey {
			continue
		}
		state.generation++
		if state.media.PreviewID != "" {
			ids = append(ids, state.media.PreviewID)
		}
		state.releasePDFLocked()
		state.releaseOfficeLocked()
		state.releasePresentationLocked()
		delete(c.previews, key)
		removed = true
	}
	c.mu.Unlock()
	for _, id := range ids {
		c.releaseMediaLease(id)
	}
	if removed {
		c.fireNotify()
	}
}

// Close 取消在途读取并释放媒体租约。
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
	var ids []string
	for _, state := range c.previews {
		state.generation++
		if state.media.PreviewID != "" {
			ids = append(ids, state.media.PreviewID)
		}
		state.releasePDFLocked()
		state.releaseOfficeLocked()
		state.releasePresentationLocked()
	}
	c.mu.Unlock()
	c.cancel()
	for _, id := range ids {
		c.releaseMediaLease(id)
	}
}

// Reload 强制重读当前文件；来源类型按路径推断。
func (c *FilePreviewController) Reload(scopeKey, path string) bool {
	return c.ReloadSource(scopeKey, "", path)
}

// ReloadSource 强制重读指定来源；PDF 重新打开后保留当前页与倍率。
func (c *FilePreviewController) ReloadSource(scopeKey string, sourceType contracts.PreviewSourceType, path string) bool {
	if c == nil {
		return false
	}
	resolvedType := contracts.ResolvePreviewSourceType(sourceType, path)
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, resolvedType, contracts.NormalizePathKey(path))]
	if state == nil || c.closed {
		c.mu.Unlock()
		return false
	}
	oldPreviewID := state.media.PreviewID
	restorePage, restoreZoom := 0, 0.0
	if state.sourceType == contracts.PreviewSourcePDF && state.pdfReady {
		restorePage, restoreZoom = state.pdfPage, state.pdfZoom
	}
	if state.sourceType == contracts.PreviewSourcePptx && state.presentation != nil && state.presentation.ready {
		state.pptxRestorePage = state.presentation.page
		state.pptxRestoreZoom = state.presentation.zoomPercent
	}
	state.releaseMediaLocked()
	state.releasePDFLocked()
	state.releaseOfficeLocked()
	state.releasePresentationLocked()
	state.pdfRestorePage = restorePage
	state.pdfRestoreZoom = restoreZoom
	c.mu.Unlock()
	c.releaseMediaLease(oldPreviewID)
	c.load(state, true)
	return true
}

func (c *FilePreviewController) load(state *filePreviewState, force bool) {
	if state == nil {
		return
	}
	switch state.sourceType {
	case contracts.PreviewSourceImage:
		c.loadImage(state, force)
	case contracts.PreviewSourceMedia:
		c.loadMedia(state, force)
	case contracts.PreviewSourcePDF:
		c.loadPDF(state, force)
	case contracts.PreviewSourceOffice:
		c.loadOffice(state, force)
	case contracts.PreviewSourcePptx:
		c.loadPresentation(state, force)
	case contracts.PreviewSourcePatch, contracts.PreviewSourceMultiFileDiff:
		c.fireNotify()
	default:
		c.loadText(state, force)
	}
}

// releaseMediaLease 异步释放 Host 预览租约；失败只记录，不改变本地状态。
func (c *FilePreviewController) releaseMediaLease(previewID string) {
	if previewID == "" || c.mediaSource == nil {
		return
	}
	go func() {
		_ = c.mediaSource.ReleaseMediaPreview(context.Background(), previewID)
	}()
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
