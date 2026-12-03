package app

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"path"
	"strings"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func (c *FilePreviewController) SetPresentationPage(scopeKey, filePath string, page int) bool {
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, contracts.PreviewSourcePptx, contracts.NormalizePathKey(filePath))]
	if state == nil || c.closed || state.presentation == nil || !state.presentation.ready {
		c.mu.Unlock()
		return false
	}
	presentation := state.presentation
	page = contracts.ClampPptxPageNumber(page, len(presentation.model.Pages))
	if page == presentation.page {
		c.mu.Unlock()
		return true
	}
	presentation.page = page
	presentation.pageRender = contracts.PptxPageRender{}
	presentation.renderVersion++
	presentation.renderErr = ""
	presentation.renderSeq++
	if presentation.renderTimer != nil {
		presentation.renderTimer.Stop()
		presentation.renderTimer = nil
	}
	generation := state.generation
	c.mu.Unlock()
	c.renderPresentationPage(state, generation, true)
	return true
}

// SetPresentationZoom 设置 25%–300% 缩放；连续变化在停顿后提交渲染。
func (c *FilePreviewController) SetPresentationZoom(scopeKey, filePath string, percent int) bool {
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, contracts.PreviewSourcePptx, contracts.NormalizePathKey(filePath))]
	if state == nil || c.closed || state.presentation == nil || !state.presentation.ready {
		c.mu.Unlock()
		return false
	}
	presentation := state.presentation
	percent = contracts.ClampPptxZoomPercent(percent)
	if presentation.zoomPercent == percent {
		c.mu.Unlock()
		return true
	}
	presentation.zoomPercent = percent
	presentation.renderSeq++
	generation := state.generation
	immediate := len(presentation.pageRender.PNG) == 0
	c.mu.Unlock()
	c.renderPresentationPage(state, generation, immediate)
	return true
}

func (c *FilePreviewController) renderPresentationPage(state *filePreviewState, generation uint64, immediate bool) {
	c.mu.Lock()
	if c.closed || state.generation != generation || state.presentation == nil ||
		state.presentation.document == nil || !state.presentation.ready {
		c.mu.Unlock()
		return
	}
	presentation := state.presentation
	if presentation.renderTimer != nil {
		presentation.renderTimer.Stop()
		presentation.renderTimer = nil
	}
	presentation.renderSeq++
	seq := presentation.renderSeq
	presentation.rendering = true
	presentation.renderErr = ""
	document := presentation.document
	renderCtx := presentation.ctx
	page := presentation.page - 1
	zoom := presentation.zoomPercent
	width, height := presentation.model.Width, presentation.model.Height
	c.mu.Unlock()
	c.fireNotify()

	run := func() {
		c.runPresentationRender(state, generation, seq, renderCtx, document, page, zoom, width, height)
	}
	if immediate {
		go run()
		return
	}
	c.mu.Lock()
	if c.closed || state.generation != generation || presentation.renderSeq != seq {
		c.mu.Unlock()
		return
	}
	presentation.renderTimer = time.AfterFunc(time.Duration(contracts.PptxZoomDelayMs)*time.Millisecond, run)
	c.mu.Unlock()
}

func (c *FilePreviewController) runPresentationRender(state *filePreviewState, generation, seq uint64,
	ctx context.Context, document ports.PresentationDocument, page, zoom int, width, height float64) {
	scale := contracts.PptxPixelScale(zoom, width, height)
	render, err := document.RenderPage(ctx, page, scale)
	if err == nil {
		if render.Index != page {
			err = fmt.Errorf("PPTX 页面身份不匹配")
		} else if err = render.Validate(); err == nil {
			config, decodeErr := png.DecodeConfig(bytes.NewReader(render.PNG))
			if decodeErr != nil || config.Width != render.Width || config.Height != render.Height {
				err = fmt.Errorf("PPTX 页面位图无效")
			}
		}
	}
	c.mu.Lock()
	if c.closed || state.generation != generation || state.presentation == nil || state.presentation.renderSeq != seq {
		c.mu.Unlock()
		return
	}
	presentation := state.presentation
	presentation.rendering = false
	if err != nil {
		presentation.renderErr = err.Error()
		presentation.pageRender = contracts.PptxPageRender{}
		presentation.renderVersion++
	} else {
		presentation.pageRender = render
		presentation.renderVersion = seq
		presentation.renderErr = ""
	}
	c.mu.Unlock()
	c.fireNotify()
}

// RequestPresentationThumbnail 只渲染当前可见缩略图；每个 tab 最多缓存 24 张。
func (c *FilePreviewController) RequestPresentationThumbnail(scopeKey, filePath string, index int, scale float64) bool {
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, contracts.PreviewSourcePptx, contracts.NormalizePathKey(filePath))]
	if state == nil || c.closed || state.presentation == nil || !state.presentation.ready {
		c.mu.Unlock()
		return false
	}
	presentation := state.presentation
	if index < 0 || index >= len(presentation.model.Pages) {
		c.mu.Unlock()
		return false
	}
	if _, ok := presentation.thumbs[index]; ok || presentation.thumbLoading[index] ||
		presentation.thumbErrors[index] != "" {
		c.mu.Unlock()
		return true
	}
	if scale <= 0 || scale > 4 {
		c.mu.Unlock()
		return false
	}
	if len(presentation.thumbs) >= 24 {
		farthest, distance := -1, -1
		for cached := range presentation.thumbs {
			d := cached - index
			if d < 0 {
				d = -d
			}
			if d > distance {
				farthest, distance = cached, d
			}
		}
		delete(presentation.thumbs, farthest)
	}
	presentation.thumbLoading[index] = true
	document, ctx, generation := presentation.document, presentation.ctx, state.generation
	c.mu.Unlock()

	go func() {
		render, err := document.RenderThumbnail(ctx, index, scale)
		if err == nil {
			if render.Index != index {
				err = fmt.Errorf("PPTX 缩略图身份不匹配")
			} else if err = render.Validate(); err == nil {
				config, decodeErr := png.DecodeConfig(bytes.NewReader(render.PNG))
				if decodeErr != nil || config.Width != render.Width || config.Height != render.Height {
					err = fmt.Errorf("PPTX 缩略图无效")
				}
			}
		}
		c.mu.Lock()
		if c.closed || state.generation != generation || state.presentation != presentation || ctx.Err() != nil {
			c.mu.Unlock()
			return
		}
		delete(presentation.thumbLoading, index)
		if err != nil {
			presentation.thumbErrors[index] = err.Error()
		} else {
			presentation.thumbs[index] = render
		}
		c.mu.Unlock()
		c.fireNotify()
	}()
	return true
}

// ExportPresentationPDF 在内容引擎中排版全部可见页，再交给平台保存端口。
func (c *FilePreviewController) ExportPresentationPDF(scopeKey, filePath string) bool {
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, contracts.PreviewSourcePptx, contracts.NormalizePathKey(filePath))]
	if state == nil || c.closed || state.presentation == nil || !state.presentation.ready ||
		state.presentation.exporting {
		c.mu.Unlock()
		return false
	}
	saver := c.presentationSaver
	presentation := state.presentation
	if saver == nil {
		presentation.exportErr = "保存对话框不可用"
		presentation.exportNotice = ""
		c.mu.Unlock()
		c.fireNotify()
		return false
	}
	presentation.exporting = true
	presentation.exportErr = ""
	presentation.exportNotice = ""
	presentation.exportSeq++
	seq := presentation.exportSeq
	document, ctx, generation := presentation.document, presentation.ctx, state.generation
	suggested := presentationPDFName(state.path)
	c.mu.Unlock()
	c.fireNotify()

	go func() {
		data, err := document.ExportPDF(ctx)
		var savedPath string
		var canceled bool
		if err == nil {
			savedPath, canceled, err = saver.SavePDF(ctx, suggested, data)
		}
		c.mu.Lock()
		if c.closed || state.generation != generation || state.presentation != presentation ||
			presentation.exportSeq != seq {
			c.mu.Unlock()
			return
		}
		presentation.exporting = false
		switch {
		case err != nil:
			presentation.exportErr = err.Error()
		case canceled:
		case strings.TrimSpace(savedPath) != "":
			presentation.exportNotice = "已导出 " + savedPath
		}
		c.mu.Unlock()
		c.fireNotify()
	}()
	return true
}

func presentationPDFName(filePath string) string {
	base := path.Base(contracts.NormalizePathKey(filePath))
	if base == "" || base == "." || base == "/" {
		return "presentation.pdf"
	}
	lower := strings.ToLower(base)
	for _, extension := range []string{".pptx", ".ppsx", ".potx", ".ppt", ".pps", ".pot"} {
		if strings.HasSuffix(lower, extension) {
			return base[:len(base)-len(extension)] + ".pdf"
		}
	}
	return base + ".pdf"
}

// OpenPresentationReference 打开引用来源并定位到指定 slide；fingerprint 不匹配时提示源已变化。
