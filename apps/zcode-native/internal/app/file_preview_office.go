package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type officePreviewState struct {
	ctx          context.Context
	cancel       context.CancelFunc
	document     ports.OfficeDocument
	model        contracts.OfficeModel
	loading      bool
	ready        bool
	err          string
	errKind      contracts.PreviewErrorKind
	version      uint64
	activeSheet  int
	sheet        *contracts.OfficeSheet
	sheetLoading bool
	sheetError   string
	sheetSeq     uint64
	pages        map[int]contracts.OfficePageRender
	pageLoading  map[int]bool
	pageErrors   map[int]string
}

// SetOfficeEngine 只在组装或测试时注入内容引擎，不改变预览状态的所有者。
func (c *FilePreviewController) SetOfficeEngine(engine ports.OfficeEngine) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.officeEngine = engine
}

func (s *filePreviewState) releaseOfficeLocked() {
	old := s.office
	s.office = nil
	if old == nil {
		return
	}
	if old.cancel != nil {
		old.cancel()
	}
	if old.document != nil {
		go old.document.Close()
	}
}

func (c *FilePreviewController) loadOffice(state *filePreviewState, force bool) {
	c.mu.Lock()
	if c.closed || state == nil || c.previews[previewKey(state.scope.Key(), state.sourceType, state.path)] != state {
		c.mu.Unlock()
		return
	}
	if !force && state.office != nil && (state.office.ready || state.office.loading || state.office.err != "") {
		c.mu.Unlock()
		return
	}
	state.releaseOfficeLocked()
	state.generation++
	state.version++
	generation := state.generation
	ctx, cancel := context.WithCancel(c.ctx)
	office := &officePreviewState{ctx: ctx, cancel: cancel, loading: true, activeSheet: 0, version: state.version,
		pages: map[int]contracts.OfficePageRender{}, pageLoading: map[int]bool{}, pageErrors: map[int]string{}}
	state.office = office
	engine, path, scope := c.officeEngine, state.path, state.scope
	c.mu.Unlock()
	c.fireNotify()
	go func() {
		document, err := c.openOfficeDocument(ctx, scope, path, engine)
		var model contracts.OfficeModel
		if err == nil {
			model = document.Model()
			err = model.Validate()
		}
		c.mu.Lock()
		if c.closed || state.generation != generation || state.office != office || ctx.Err() != nil {
			c.mu.Unlock()
			if document != nil {
				document.Close()
			}
			return
		}
		office.loading = false
		if err != nil {
			office.err, office.errKind = err.Error(), classifyOfficeError(err)
			c.mu.Unlock()
			if document != nil {
				document.Close()
			}
			c.fireNotify()
			return
		}
		office.document, office.model, office.ready = document, model, true
		c.mu.Unlock()
		c.fireNotify()
		if model.Kind == contracts.OfficeExcel {
			c.SetOfficeSheet(scope.Key(), path, 0)
		}
	}()
}

func (c *FilePreviewController) openOfficeDocument(ctx context.Context, scope contracts.WorkspaceScope,
	path string, engine ports.OfficeEngine) (ports.OfficeDocument, error) {
	if engine == nil {
		return nil, ports.ErrOfficeEngineUnavailable
	}
	kind := contracts.GetOfficePreviewKind(path)
	if kind == "" {
		return nil, fmt.Errorf("不支持的 Office 格式")
	}
	stat, err := c.source.StatFile(ctx, path)
	if err != nil {
		return nil, err
	}
	if stat.IsDirectory() || stat.Size <= 0 {
		return nil, fmt.Errorf("Office 文件为空或不是文件")
	}
	if stat.Size > contracts.OfficeMaxFileBytes {
		return nil, fmt.Errorf("Office 文件超过 25 MiB 上限")
	}
	ranges, ok := c.source.(ports.FileRangeSource)
	if !ok {
		return nil, fmt.Errorf("Office 文件读取未接线")
	}
	data := make([]byte, 0, int(stat.Size))
	for int64(len(data)) < stat.Size {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		length := min(contracts.PDFRangeChunkBytes, int(stat.Size)-len(data))
		chunk, err := ranges.ReadFileRange(ctx, path, int64(len(data)), length)
		if err != nil {
			return nil, err
		}
		if len(chunk) == 0 || len(chunk) > length {
			return nil, fmt.Errorf("Office 文件读取不完整或内容已改变")
		}
		data = append(data, chunk...)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return engine.Open(ctx, ports.OfficeSource{Path: path, Kind: kind, Data: data})
}

func classifyOfficeError(err error) contracts.PreviewErrorKind {
	if errors.Is(err, ports.ErrOfficeEngineUnavailable) ||
		errors.Is(err, ports.ErrPresentationEngineUnavailable) {
		return contracts.PreviewErrorEngine
	}
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "超过") || strings.Contains(message, "limit") {
		return contracts.PreviewErrorTooLarge
	}
	if strings.Contains(message, "远端") || strings.Contains(message, "不支持") || strings.Contains(message, "未接线") {
		return contracts.PreviewErrorUnsupported
	}
	if strings.Contains(message, "no such file") || strings.Contains(message, "enoent") || strings.Contains(message, "not found") {
		return contracts.PreviewErrorMissing
	}
	return contracts.PreviewErrorFailed
}

func (s *filePreviewState) officeViewLocked() contracts.OfficePreviewView {
	o := s.office
	if o == nil {
		return contracts.OfficePreviewView{}
	}
	pages := make(map[int]contracts.OfficePageRender, len(o.pages))
	for key, page := range o.pages {
		pages[key] = page
	}
	errors := make(map[int]string, len(o.pageErrors))
	for key, err := range o.pageErrors {
		errors[key] = err
	}
	return contracts.OfficePreviewView{Loading: o.loading, Ready: o.ready, Error: o.err, ErrorKind: o.errKind,
		Version: o.version, Model: o.model, ActiveSheet: o.activeSheet, Sheet: o.sheet, SheetLoading: o.sheetLoading,
		SheetError: o.sheetError, PageRenders: pages, PageErrors: errors}
}
