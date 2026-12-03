package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// 本文件是 ND25 PDF 的打开、分页、缩放与渲染。文档与渲染结果由控制器唯一拥有；

// releasePDFLocked 清空 PDF 文档与渲染结果，并在后台关闭句柄。
func (s *filePreviewState) releasePDFLocked() {
	if s.pdfTimer != nil {
		s.pdfTimer.Stop()
		s.pdfTimer = nil
	}
	document := s.pdfDoc
	s.pdfDoc = nil
	s.pdfLoading = false
	s.pdfReady = false
	s.pdfErr = ""
	s.pdfErrKind = contracts.PreviewErrorNone
	s.pdfPageCount = 0
	s.pdfPage = 0
	s.pdfZoom = 0
	s.pdfInfo = contracts.PDFPageInfo{}
	s.pdfRendering = false
	s.pdfRenderSeq++
	s.pdfRenderErr = ""
	s.pdfBitmap = contracts.PDFPageBitmap{}
	s.pdfBitmapVersion++
	s.pdfText = contracts.PDFTextPage{}
	s.pdfTextErr = ""
	s.pdfLinks = nil
	s.pdfLinkErr = ""
	if document != nil {
		go document.Close()
	}
}

// 每次打开/渲染都有代际守卫，关闭后迟到结果一律丢弃。

// pdfRangeReader 把 Host 的 file.readFileRange 适配为 PDFium 的懒加载。
type pdfRangeReader struct {
	source ports.FileRangeSource
	path   string
}

func (r pdfRangeReader) ReadRange(ctx context.Context, offset int64, length int) ([]byte, error) {
	return r.source.ReadFileRange(ctx, r.path, offset, length)
}

func (c *FilePreviewController) loadPDF(state *filePreviewState, force bool) {
	c.mu.Lock()
	if c.closed || state == nil {
		c.mu.Unlock()
		return
	}
	if !force && state.pdfLoading {
		c.mu.Unlock()
		return
	}
	if c.pdfEngine == nil {
		state.pdfLoading = false
		state.pdfReady = false
		state.pdfErr = "PDF 预览未接线"
		state.pdfErrKind = contracts.PreviewErrorUnsupported
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	generation := state.generation
	state.version++
	state.pdfLoading = true
	state.pdfReady = false
	state.pdfErr = ""
	state.pdfErrKind = contracts.PreviewErrorNone
	path := state.path
	c.mu.Unlock()
	c.fireNotify()

	go func() {
		doc, pageCount, info, err := c.openPDFDocument(c.ctx, path)

		c.mu.Lock()
		if c.closed || state.generation != generation {
			c.mu.Unlock()
			if doc != nil {
				go doc.Close()
			}
			return
		}
		state.pdfLoading = false
		if err != nil {
			state.pdfDoc = nil
			state.pdfReady = false
			state.pdfErr = err.Error()
			state.pdfErrKind = classifyPDFError(err)
			c.mu.Unlock()
			c.fireNotify()
			return
		}
		old := state.pdfDoc
		state.pdfDoc = doc
		state.pdfPageCount = pageCount
		state.pdfPage = 1
		state.pdfZoom = 1
		if state.pdfRestorePage > 0 {
			state.pdfPage = min(state.pdfRestorePage, pageCount)
		}
		if state.pdfRestoreZoom > 0 {
			state.pdfZoom = contracts.ClampPDFZoom(state.pdfRestoreZoom)
		}
		state.pdfRestorePage, state.pdfRestoreZoom = 0, 0
		state.pdfInfo = info
		state.pdfReady = true
		state.pdfBitmap = contracts.PDFPageBitmap{}
		state.pdfBitmapVersion++
		state.pdfText = contracts.PDFTextPage{}
		state.pdfTextErr = ""
		state.pdfLinks = nil
		state.pdfLinkErr = ""
		state.pdfRenderSeq++
		c.mu.Unlock()
		if old != nil {
			go old.Close()
		}
		c.fireNotify()
		c.renderPDF(state, generation, true)
	}()
}

// openPDFDocument 读取文件并打开引擎；小文件整档读取，大文件走 range。
func (c *FilePreviewController) openPDFDocument(ctx context.Context, path string) (
	ports.PDFDocument, int, contracts.PDFPageInfo, error) {
	stat, err := c.source.StatFile(ctx, path)
	if err != nil {
		return nil, 0, contracts.PDFPageInfo{}, err
	}
	if stat.IsDirectory() {
		return nil, 0, contracts.PDFPageInfo{}, fmt.Errorf("PDF 路径不是文件: %s", path)
	}
	if stat.Size <= 0 {
		return nil, 0, contracts.PDFPageInfo{}, fmt.Errorf("PDF 文件为空或大小不可用")
	}
	ranges, hasRanges := c.source.(ports.FileRangeSource)
	var source ports.PDFSource
	if stat.Size <= contracts.PDFFullReadMaxBytes {
		if !hasRanges {
			return nil, 0, contracts.PDFPageInfo{}, fmt.Errorf("文件范围读取未接线")
		}
		data, readErr := c.readPDFAll(ctx, ranges, path, stat.Size)
		if readErr != nil {
			return nil, 0, contracts.PDFPageInfo{}, readErr
		}
		source = ports.PDFSource{Path: path, Size: stat.Size, Data: data}
	} else {
		if !hasRanges {
			return nil, 0, contracts.PDFPageInfo{}, fmt.Errorf("大 PDF 需要文件范围读取")
		}
		source = ports.PDFSource{Path: path, Size: stat.Size, Reader: pdfRangeReader{source: ranges, path: path}}
	}
	doc, err := c.pdfEngine.Open(ctx, source)
	if err != nil {
		return nil, 0, contracts.PDFPageInfo{}, err
	}
	pageCount := doc.PageCount()
	if pageCount <= 0 {
		doc.Close()
		return nil, 0, contracts.PDFPageInfo{}, fmt.Errorf("PDF 没有可显示的页面")
	}
	info, err := doc.PageInfo(ctx, 0)
	if err != nil {
		doc.Close()
		return nil, 0, contracts.PDFPageInfo{}, err
	}
	return doc, pageCount, info, nil
}

func (c *FilePreviewController) readPDFAll(ctx context.Context, ranges ports.FileRangeSource,
	path string, size int64) ([]byte, error) {
	if size > int64(contracts.PDFFullReadMaxBytes) {
		return nil, fmt.Errorf("PDF 整档读取超过阈值")
	}
	data := make([]byte, 0, int(size))
	for int64(len(data)) < size {
		chunk, err := ranges.ReadFileRange(ctx, path, int64(len(data)), contracts.PDFRangeChunkBytes)
		if err != nil {
			return nil, err
		}
		if len(chunk) == 0 {
			break
		}
		data = append(data, chunk...)
		if len(data) > int(size) {
			data = data[:int(size)]
		}
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("PDF 文件读取为空")
	}
	return data, nil
}

// SetPDFPage 切到 1-based 页；越界自动收敛。返回是否已处理。
func (c *FilePreviewController) SetPDFPage(scopeKey string, sourceType contracts.PreviewSourceType,
	path string, page int) bool {
	if c == nil {
		return false
	}
	resolved := contracts.ResolvePreviewSourceType(sourceType, path)
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, resolved, contracts.NormalizePathKey(path))]
	if state == nil || c.closed || state.pdfPageCount <= 0 {
		c.mu.Unlock()
		return false
	}
	if page < 1 {
		page = 1
	}
	if page > state.pdfPageCount {
		page = state.pdfPageCount
	}
	if page == state.pdfPage {
		c.mu.Unlock()
		return true
	}
	state.pdfPage = page
	state.pdfBitmap = contracts.PDFPageBitmap{}
	state.pdfBitmapVersion++
	state.pdfText = contracts.PDFTextPage{}
	state.pdfTextErr = ""
	state.pdfLinks = nil
	state.pdfLinkErr = ""
	state.pdfRenderErr = ""
	state.pdfRenderSeq++
	if state.pdfTimer != nil {
		state.pdfTimer.Stop()
		state.pdfTimer = nil
	}
	generation := state.generation
	c.mu.Unlock()
	c.renderPDF(state, generation, true)
	return true
}

// SetPDFZoom 设置倍率（25%–400%）；连续变化在停顿后提交渲染。
func (c *FilePreviewController) SetPDFZoom(scopeKey string, sourceType contracts.PreviewSourceType,
	path string, zoom float64) bool {
	if c == nil {
		return false
	}
	resolved := contracts.ResolvePreviewSourceType(sourceType, path)
	zoom = contracts.ClampPDFZoom(zoom)
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, resolved, contracts.NormalizePathKey(path))]
	if state == nil || c.closed || state.pdfPageCount <= 0 {
		c.mu.Unlock()
		return false
	}
	if state.pdfZoom == zoom {
		c.mu.Unlock()
		return true
	}
	state.pdfZoom = zoom
	state.pdfRenderSeq++
	generation := state.generation
	immediate := len(state.pdfBitmap.Pix) == 0
	c.mu.Unlock()
	c.renderPDF(state, generation, immediate)
	return true
}

// renderPDF 请求一次当前页渲染；delayed 为 true 时按缩放停顿合并。
func (c *FilePreviewController) renderPDF(state *filePreviewState, generation uint64, immediate bool) {
	if c == nil || state == nil {
		return
	}
	c.mu.Lock()
	if c.closed || state.generation != generation || state.pdfDoc == nil || !state.pdfReady {
		c.mu.Unlock()
		return
	}
	if state.pdfTimer != nil {
		state.pdfTimer.Stop()
		state.pdfTimer = nil
	}
	state.pdfRenderSeq++
	seq := state.pdfRenderSeq
	state.pdfRendering = true
	state.pdfRenderErr = ""
	doc := state.pdfDoc
	page := state.pdfPage - 1
	zoom := state.pdfZoom
	c.mu.Unlock()
	c.fireNotify()

	run := func() {
		c.runPDFRender(state, generation, seq, doc, page, zoom)
	}
	if immediate {
		go run()
		return
	}
	c.mu.Lock()
	if c.closed || state.generation != generation || state.pdfRenderSeq != seq {
		c.mu.Unlock()
		return
	}
	state.pdfTimer = time.AfterFunc(time.Duration(contracts.PDFZoomDelayMs)*time.Millisecond, run)
	c.mu.Unlock()
}

func (c *FilePreviewController) runPDFRender(state *filePreviewState, generation, seq uint64,
	doc ports.PDFDocument, page int, zoom float64) {
	info, err := doc.PageInfo(c.ctx, page)
	if err != nil {
		c.applyPDFRenderFailure(state, generation, seq, err)
		return
	}
	scale := contracts.PDFPixelScale(zoom, info.WidthPoints, info.HeightPoints)
	bitmap, err := doc.RenderPage(c.ctx, page, scale)
	if err != nil {
		c.applyPDFRenderFailure(state, generation, seq, err)
		return
	}
	text, textErr := doc.PageText(c.ctx, page)
	links, linkErr := doc.PageLinks(c.ctx, page)

	c.mu.Lock()
	if c.closed || state.generation != generation || state.pdfRenderSeq != seq {
		c.mu.Unlock()
		return
	}
	state.pdfRendering = false
	state.pdfInfo = info
	state.pdfBitmap = bitmap
	state.pdfBitmapVersion = seq
	state.pdfRenderErr = ""
	if textErr != nil {
		state.pdfTextErr = textErr.Error()
		state.pdfText = contracts.PDFTextPage{}
	} else {
		state.pdfTextErr = ""
		state.pdfText = text
	}
	if linkErr != nil {
		state.pdfLinkErr = linkErr.Error()
		state.pdfLinks = nil
	} else {
		state.pdfLinkErr = ""
		state.pdfLinks = links
	}
	c.mu.Unlock()
	c.fireNotify()
}

func (c *FilePreviewController) applyPDFRenderFailure(state *filePreviewState, generation, seq uint64, err error) {
	c.mu.Lock()
	if c.closed || state.generation != generation || state.pdfRenderSeq != seq {
		c.mu.Unlock()
		return
	}
	state.pdfRendering = false
	state.pdfRenderErr = err.Error()
	state.pdfBitmap = contracts.PDFPageBitmap{}
	state.pdfBitmapVersion++
	c.mu.Unlock()
	c.fireNotify()
}

// classifyPDFError 区分引擎缺失、文件问题与普通解析失败。
func classifyPDFError(err error) contracts.PreviewErrorKind {
	if err == nil {
		return contracts.PreviewErrorNone
	}
	if errors.Is(err, ports.ErrPDFEngineUnavailable) {
		return contracts.PreviewErrorEngine
	}
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "密码") || strings.Contains(message, "password") ||
		strings.Contains(message, "安全方案") {
		return contracts.PreviewErrorUnsupported
	}
	return contracts.ClassifyPreviewError(err)
}
