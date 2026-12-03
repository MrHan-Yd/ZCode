package app

import (
	"zcode-native/internal/contracts"
)

// 本文件是 FilePreviewController 的三类异步加载：文本切片、图片字节与媒体准备。
// 每次加载都带 generation/version 守卫；迟到结果与已关闭状态一律丢弃。

func (c *FilePreviewController) loadText(state *filePreviewState, force bool) {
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
	state.errKind = contracts.PreviewErrorNone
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
			state.errKind = contracts.ClassifyPreviewError(err)
			state.text = contracts.FileTextSlice{}
			state.loaded = false
			c.mu.Unlock()
			c.fireNotify()
			return
		}
		state.text = slice
		state.loaded = true
		state.err = ""
		state.errKind = contracts.PreviewErrorNone
		state.clampSelectionLocked()
		c.mu.Unlock()
		c.fireNotify()
	}()
}

func (c *FilePreviewController) loadImage(state *filePreviewState, force bool) {
	c.mu.Lock()
	if c.closed || state == nil {
		c.mu.Unlock()
		return
	}
	if !force && state.imageLoading {
		c.mu.Unlock()
		return
	}
	generation := state.generation
	version := state.version + 1
	state.version = version
	state.imageLoading = true
	state.imageErr = ""
	state.imageErrKind = contracts.PreviewErrorNone
	state.imageVersion = version
	path := state.path
	c.mu.Unlock()
	c.fireNotify()

	go func() {
		preview, err := c.source.ReadMediaPreview(c.ctx, path, 0)

		c.mu.Lock()
		if c.closed || state.generation != generation || state.version != version {
			c.mu.Unlock()
			return
		}
		state.imageLoading = false
		if err != nil {
			state.imageErr = err.Error()
			state.imageErrKind = contracts.ClassifyPreviewError(err)
			state.image = contracts.FileMediaPreview{}
			state.imageLoaded = false
			c.mu.Unlock()
			c.fireNotify()
			return
		}
		if preview.MediaType == "" {
			preview.MediaType = contracts.InferImagePreviewMediaType(path)
		}
		state.image = preview
		state.imageLoaded = true
		state.imageErr = ""
		state.imageErrKind = contracts.PreviewErrorNone
		c.mu.Unlock()
		c.fireNotify()
	}()
}

func (c *FilePreviewController) loadMedia(state *filePreviewState, force bool) {
	c.mu.Lock()
	if c.closed || state == nil {
		c.mu.Unlock()
		return
	}
	if !force && state.mediaLoad {
		c.mu.Unlock()
		return
	}
	kind, _, ok := contracts.InferMediaPreviewFormat(state.path)
	if !ok {
		state.mediaErr = "不支持的媒体格式"
		state.mediaErrKind = contracts.PreviewErrorUnsupported
		state.mediaReady = false
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	state.mediaKind = kind
	if c.mediaSource == nil {
		state.mediaErr = "媒体预览未接线"
		state.mediaErrKind = contracts.PreviewErrorUnsupported
		state.mediaReady = false
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	generation := state.generation
	state.mediaLoad = true
	state.mediaErr = ""
	state.mediaErrKind = contracts.PreviewErrorNone
	path := state.path
	c.mu.Unlock()
	c.fireNotify()

	go func() {
		preparation, err := c.mediaSource.PrepareMediaPreview(c.ctx, path, kind)

		c.mu.Lock()
		if c.closed || state.generation != generation {
			c.mu.Unlock()
			return
		}
		state.mediaLoad = false
		if err != nil {
			state.mediaErr = err.Error()
			state.mediaErrKind = contracts.ClassifyPreviewError(err)
			state.media = contracts.MediaPreviewPreparation{}
			state.mediaReady = false
			c.mu.Unlock()
			c.fireNotify()
			return
		}
		if validationErr := preparation.Validate(); validationErr != nil {
			state.mediaErr = validationErr.Error()
			state.mediaErrKind = contracts.PreviewErrorFailed
			state.media = contracts.MediaPreviewPreparation{}
			state.mediaReady = false
			c.mu.Unlock()
			c.fireNotify()
			return
		}
		if preparation.Kind == contracts.MediaPreviewHostRangeURL {
			// 远端媒体 URL 属于 ND45；这里明确失败，不把远端路径当本地文件播放。
			state.media = contracts.MediaPreviewPreparation{}
			state.mediaReady = false
			state.mediaErr = "远端媒体预览随 ND45"
			state.mediaErrKind = contracts.PreviewErrorUnsupported
			c.mu.Unlock()
			c.fireNotify()
			return
		}
		state.media = preparation
		state.mediaReady = true
		state.mediaErr = ""
		state.mediaErrKind = contracts.PreviewErrorNone
		c.mu.Unlock()
		c.fireNotify()
	}()
}

// releaseMediaLocked 清空媒体准备结果；租约释放由调用方异步执行。
func (s *filePreviewState) releaseMediaLocked() {
	s.media = contracts.MediaPreviewPreparation{}
	s.mediaReady = false
	s.mediaLoad = false
	s.mediaErr = ""
	s.mediaErrKind = contracts.PreviewErrorNone
}
