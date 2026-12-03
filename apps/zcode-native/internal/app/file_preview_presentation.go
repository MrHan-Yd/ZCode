package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// ND27 PPTX 预览：文档句柄、页/倍率、渲染代际、缩略图、watch 与 PDF 导出全部由
// FilePreviewController 唯一拥有；UI 只读快照并持有 tab 局部选区/滚动状态。

type presentationPreviewState struct {
	ctx    context.Context
	cancel context.CancelFunc

	document          ports.PresentationDocument
	model             contracts.PptxModel
	loading           bool
	ready             bool
	err               string
	errKind           contracts.PreviewErrorKind
	version           uint64
	sourceFingerprint string

	page        int
	zoomPercent int

	rendering     bool
	renderSeq     uint64
	renderTimer   *time.Timer
	renderErr     string
	pageRender    contracts.PptxPageRender
	renderVersion uint64

	thumbs       map[int]contracts.PptxPageRender
	thumbLoading map[int]bool
	thumbErrors  map[int]string

	exportSeq    uint64
	exporting    bool
	exportErr    string
	exportNotice string

	referencePage    int
	referenceChanged bool

	watchID      string
	watchCancel  context.CancelFunc
	watchUnwatch func()
	watchTimer   *time.Timer
}

// SetPresentationEngine 只在组装或测试时注入 PPTX 内容引擎。
func (c *FilePreviewController) SetPresentationEngine(engine ports.PresentationEngine) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.presentationEngine = engine
}

// SetPresentationPDFSaver 注入平台保存端口；缺失时导出显示不可用。
func (c *FilePreviewController) SetPresentationPDFSaver(saver ports.PresentationPDFSaver) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.presentationSaver = saver
}

// SetFileWatcher 注入目录级 watcher；用于 PPTX 源文件变更后自动重读。
func (c *FilePreviewController) SetFileWatcher(watcher ports.FileTreeWatcher) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fileWatcher = watcher
}

func newPresentationState(ctx context.Context, cancel context.CancelFunc, version uint64) *presentationPreviewState {
	return &presentationPreviewState{
		ctx: ctx, cancel: cancel, loading: true, version: version, page: 1, zoomPercent: 100,
		thumbs: map[int]contracts.PptxPageRender{}, thumbLoading: map[int]bool{},
		thumbErrors: map[int]string{}, referencePage: 0,
	}
}

func (s *filePreviewState) releasePresentationLocked() {
	old := s.presentation
	s.presentation = nil
	if old == nil {
		return
	}
	if old.renderTimer != nil {
		old.renderTimer.Stop()
		old.renderTimer = nil
	}
	stopPresentationWatchLocked(old)
	if old.cancel != nil {
		old.cancel()
	}
	if old.document != nil {
		go old.document.Close()
	}
}

// stopPresentationWatchLocked 只停止本地定时器与订阅；Unwatch 放到后台，避免持锁调用网络。
func stopPresentationWatchLocked(p *presentationPreviewState) {
	if p.watchTimer != nil {
		p.watchTimer.Stop()
		p.watchTimer = nil
	}
	if p.watchCancel != nil {
		p.watchCancel()
		p.watchCancel = nil
	}
	p.watchID = ""
	if p.watchUnwatch != nil {
		go p.watchUnwatch()
		p.watchUnwatch = nil
	}
}

func (c *FilePreviewController) loadPresentation(state *filePreviewState, force bool) {
	c.mu.Lock()
	if c.closed || state == nil || c.previews[previewKey(state.scope.Key(), state.sourceType, state.path)] != state {
		c.mu.Unlock()
		return
	}
	if !force && state.presentation != nil &&
		(state.presentation.ready || state.presentation.loading || state.presentation.err != "") {
		c.mu.Unlock()
		return
	}
	restorePage, restoreZoom := state.pptxRestorePage, state.pptxRestoreZoom
	if state.presentation != nil {
		if state.presentation.ready {
			restorePage, restoreZoom = state.presentation.page, state.presentation.zoomPercent
		}
		state.releasePresentationLocked()
	}
	state.pptxRestorePage, state.pptxRestoreZoom = 0, 0
	state.generation++
	state.version++
	generation := state.generation
	watchReload := state.pptxWatchReload
	retryLeft := state.pptxRetryLeft
	state.pptxWatchReload = false
	ctx, cancel := context.WithCancel(c.ctx)
	presentation := newPresentationState(ctx, cancel, state.version)
	if restorePage > 0 {
		presentation.page = restorePage
	}
	if restoreZoom > 0 {
		presentation.zoomPercent = contracts.ClampPptxZoomPercent(restoreZoom)
	}
	state.presentation = presentation
	engine, filePath, scope := c.presentationEngine, state.path, state.scope
	c.mu.Unlock()
	c.fireNotify()

	go func() {
		document, model, fingerprint, err := c.openPresentationDocument(ctx, scope, filePath, engine)

		c.mu.Lock()
		if c.closed || state.generation != generation || state.presentation != presentation || ctx.Err() != nil {
			c.mu.Unlock()
			if document != nil {
				go document.Close()
			}
			return
		}
		presentation.loading = false
		if err != nil {
			presentation.err, presentation.errKind = err.Error(), classifyOfficeError(err)
			if watchReload && retryLeft > 0 {
				state.pptxWatchReload = true
				state.pptxRetryLeft = retryLeft - 1
				c.mu.Unlock()
				if document != nil {
					go document.Close()
				}
				c.schedulePresentationRetry(state, generation)
				return
			}
			state.pptxRetryLeft = 0
			c.mu.Unlock()
			if document != nil {
				go document.Close()
			}
			c.fireNotify()
			return
		}
		referencePage, referenceFingerprint := state.pptxRefPage, state.pptxRefFingerprint
		state.pptxRefPage, state.pptxRefFingerprint = 0, ""
		state.pptxRetryLeft, state.pptxWatchReload = 0, false
		old := presentation.document
		presentation.document, presentation.model, presentation.ready = document, model, true
		presentation.sourceFingerprint = fingerprint
		if referencePage > 0 {
			presentation.page = contracts.ClampPptxPageNumber(referencePage, len(model.Pages))
			presentation.referencePage = referencePage
			presentation.referenceChanged = referenceFingerprint != "" && fingerprint != referenceFingerprint
		} else {
			presentation.page = contracts.ClampPptxPageNumber(presentation.page, len(model.Pages))
		}
		c.mu.Unlock()
		if old != nil {
			go old.Close()
		}
		c.fireNotify()
		c.renderPresentationPage(state, generation, true)
		c.startPresentationWatch(state, generation)
	}()
}

func (c *FilePreviewController) openPresentationDocument(ctx context.Context, scope contracts.WorkspaceScope,
	filePath string, engine ports.PresentationEngine) (ports.PresentationDocument, contracts.PptxModel, string, error) {
	if engine == nil {
		return nil, contracts.PptxModel{}, "", ports.ErrPresentationEngineUnavailable
	}
	stat, err := c.source.StatFile(ctx, filePath)
	if err != nil {
		return nil, contracts.PptxModel{}, "", err
	}
	if stat.IsDirectory() || stat.Size <= 0 {
		return nil, contracts.PptxModel{}, "", fmt.Errorf("PPTX 文件为空或不是文件")
	}
	if stat.Size > contracts.PptxMaxFileBytes {
		return nil, contracts.PptxModel{}, "", fmt.Errorf("PPTX 文件超过 25 MiB 上限")
	}
	ranges, ok := c.source.(ports.FileRangeSource)
	if !ok {
		return nil, contracts.PptxModel{}, "", fmt.Errorf("PPTX 文件读取未接线")
	}
	data := make([]byte, 0, int(stat.Size))
	for int64(len(data)) < stat.Size {
		if err := ctx.Err(); err != nil {
			return nil, contracts.PptxModel{}, "", err
		}
		length := min(contracts.PDFRangeChunkBytes, int(stat.Size)-len(data))
		chunk, readErr := ranges.ReadFileRange(ctx, filePath, int64(len(data)), length)
		if readErr != nil {
			return nil, contracts.PptxModel{}, "", readErr
		}
		if len(chunk) == 0 || len(chunk) > length {
			return nil, contracts.PptxModel{}, "", fmt.Errorf("PPTX 文件读取不完整或内容已改变")
		}
		data = append(data, chunk...)
	}
	if err := ctx.Err(); err != nil {
		return nil, contracts.PptxModel{}, "", err
	}
	current, statErr := c.source.StatFile(ctx, filePath)
	if statErr == nil && current.Size != stat.Size {
		return nil, contracts.PptxModel{}, "", fmt.Errorf("PPTX 文件在读取过程中发生变化")
	}
	sum := sha256.Sum256(data)
	fingerprint := "sha256:" + hex.EncodeToString(sum[:])
	document, err := engine.OpenPresentation(ctx, ports.PresentationSource{Path: filePath, Data: data})
	if err != nil {
		return nil, contracts.PptxModel{}, "", err
	}
	model := document.Model()
	if model.Validate() != nil {
		go document.Close()
		return nil, contracts.PptxModel{}, "", fmt.Errorf("PPTX 模型无效")
	}
	return document, model, fingerprint, nil
}

// SetPresentationPage 切到 1-based 页；越界收敛，切页立即重新渲染。
