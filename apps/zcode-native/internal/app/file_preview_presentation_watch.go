package app

import (
	"context"
	"encoding/json"
	"path"
	"strings"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func (c *FilePreviewController) OpenPresentationReference(scope contracts.WorkspaceScope, filePath string,
	slideIndex int, fingerprint string) bool {
	normalized := contracts.NormalizePathKey(filePath)
	if normalized == "" || slideIndex < 0 || slideIndex >= contracts.PptxMaxPages {
		return false
	}
	resolved := contracts.PreviewSourcePptx
	key := previewKey(scope.Key(), resolved, normalized)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	state := c.previews[key]
	created := false
	if state == nil {
		state = &filePreviewState{scope: scope, path: normalized, sourceType: resolved, generation: 1}
		c.previews[key] = state
		created = true
	}
	state.pptxRefPage = slideIndex + 1
	state.pptxRefFingerprint = strings.TrimSpace(fingerprint)
	presentation := state.presentation
	if presentation != nil && presentation.ready {
		presentation.page = contracts.ClampPptxPageNumber(slideIndex+1, len(presentation.model.Pages))
		presentation.referencePage = slideIndex + 1
		presentation.referenceChanged = state.pptxRefFingerprint != "" &&
			presentation.sourceFingerprint != state.pptxRefFingerprint
		state.pptxRefPage, state.pptxRefFingerprint = 0, ""
		presentation.pageRender = contracts.PptxPageRender{}
		presentation.renderVersion++
		generation := state.generation
		c.mu.Unlock()
		c.renderPresentationPage(state, generation, true)
		return true
	}
	needLoad := created || state.presentation == nil ||
		(!state.presentation.ready && !state.presentation.loading)
	c.mu.Unlock()
	if needLoad {
		c.load(state, true)
	} else {
		c.fireNotify()
	}
	return true
}

func (c *FilePreviewController) schedulePresentationRetry(state *filePreviewState, generation uint64) {
	c.mu.Lock()
	if c.closed || state.generation != generation || state.presentation == nil {
		c.mu.Unlock()
		return
	}
	presentation := state.presentation
	if presentation.watchTimer != nil {
		presentation.watchTimer.Stop()
	}
	presentation.watchTimer = time.AfterFunc(300*time.Millisecond, func() {
		c.mu.Lock()
		current := !c.closed && state.generation == generation && state.presentation == presentation
		c.mu.Unlock()
		if current {
			c.loadPresentation(state, true)
		}
	})
	c.mu.Unlock()
	c.fireNotify()
}

func (c *FilePreviewController) startPresentationWatch(state *filePreviewState, generation uint64) {
	watcher := c.fileWatcher
	if watcher == nil {
		return
	}
	c.mu.Lock()
	if c.closed || state.generation != generation || state.presentation == nil || !state.presentation.ready {
		c.mu.Unlock()
		return
	}
	presentation := state.presentation
	filePath := state.path
	ctx, cancel := context.WithCancel(c.ctx)
	presentation.watchCancel = cancel
	c.mu.Unlock()

	directory := path.Dir(filePath)
	if directory == "." || directory == "" {
		cancel()
		return
	}
	go func() {
		defer cancel()
		id, err := watcher.Watch(ctx, directory, false)
		if err != nil {
			return
		}
		c.mu.Lock()
		if c.closed || state.generation != generation || state.presentation != presentation || ctx.Err() != nil {
			c.mu.Unlock()
			_ = watcher.Unwatch(context.Background(), id)
			return
		}
		presentation.watchID = id
		presentation.watchUnwatch = func() { _ = watcher.Unwatch(context.Background(), id) }
		c.mu.Unlock()
		stream, err := watcher.WatchEvents(ctx, id)
		if err != nil {
			_ = watcher.Unwatch(context.Background(), id)
			return
		}
		defer stream.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-stream.Events():
				if !ok {
					return
				}
				if !presentationWatchEventMatches(event, filePath) {
					continue
				}
				c.schedulePresentationReload(state, generation, presentation)
			}
		}
	}()
}

func presentationWatchEventMatches(event ports.Event, filePath string) bool {
	if len(event.Data) == 0 {
		return true
	}
	var payload struct {
		ChangedPath string `json:"changedPath"`
	}
	if json.Unmarshal(event.Data, &payload) != nil || strings.TrimSpace(payload.ChangedPath) == "" {
		// 兼容没有 changedPath 的旧 Host：目录内任意事件都触发一次有界重读。
		return true
	}
	return contracts.NormalizePathKey(payload.ChangedPath) == contracts.NormalizePathKey(filePath)
}

func (c *FilePreviewController) schedulePresentationReload(state *filePreviewState, generation uint64,
	presentation *presentationPreviewState) {
	c.mu.Lock()
	if c.closed || state.generation != generation || state.presentation != presentation ||
		!presentation.ready {
		c.mu.Unlock()
		return
	}
	if presentation.watchTimer != nil {
		presentation.watchTimer.Stop()
	}
	state.pptxWatchReload = true
	state.pptxRetryLeft = 2
	// 同一文件的多次写入事件合并为一次重读，避免读到半写入版本。
	presentation.watchTimer = time.AfterFunc(200*time.Millisecond, func() {
		c.mu.Lock()
		current := !c.closed && state.generation == generation && state.presentation == presentation
		c.mu.Unlock()
		if current {
			c.loadPresentation(state, true)
		}
	})
	c.mu.Unlock()
}

func (s *filePreviewState) presentationViewLocked() contracts.PptxPreviewView {
	p := s.presentation
	if p == nil {
		return contracts.PptxPreviewView{}
	}
	thumbs := make(map[int]contracts.PptxPageRender, len(p.thumbs))
	for key, render := range p.thumbs {
		thumbs[key] = render
	}
	errors := make(map[int]string, len(p.thumbErrors))
	for key, message := range p.thumbErrors {
		errors[key] = message
	}
	return contracts.PptxPreviewView{
		Loading: p.loading, Ready: p.ready, Error: p.err, ErrorKind: p.errKind, Version: p.version,
		Model: p.model, Page: p.page, ZoomPercent: p.zoomPercent, Rendering: p.rendering,
		RenderError: p.renderErr, PageRender: p.pageRender, RenderVersion: p.renderVersion,
		Thumbnails: thumbs, ThumbErrors: errors, SourceFingerprint: p.sourceFingerprint,
		ReferencePage: p.referencePage, ReferenceChanged: p.referenceChanged,
		Exporting: p.exporting, ExportError: p.exportErr, ExportNotice: p.exportNotice,
	}
}
