package office

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// ND27：PPTX 与 Word/Excel 共用同一个受控 Chromium 内容进程，但使用独立的
// 文档租约与协议方法。这里只做严格解码与代际守卫，不解释渲染结果。

type presentationDocument struct {
	mu         sync.Mutex
	engine     *Engine
	id         string
	model      contracts.PptxModel
	closed     bool
	generation uint64
}

func (d *presentationDocument) Model() contracts.PptxModel { return d.model }

func (d *presentationDocument) RenderPage(ctx context.Context, index int, scale float64) (contracts.PptxPageRender, error) {
	return d.render(ctx, index, scale, true)
}

func (d *presentationDocument) RenderThumbnail(ctx context.Context, index int, scale float64) (contracts.PptxPageRender, error) {
	return d.render(ctx, index, scale, false)
}

func (d *presentationDocument) render(ctx context.Context, index int, scale float64, measure bool) (contracts.PptxPageRender, error) {
	d.mu.Lock()
	closed := d.closed
	d.mu.Unlock()
	if closed {
		return contracts.PptxPageRender{}, errors.New("PPTX 文档已关闭")
	}
	if index < 0 || index >= len(d.model.Pages) {
		return contracts.PptxPageRender{}, fmt.Errorf("PPTX 页面索引越界")
	}
	var result contracts.PptxPageRender
	err := d.engine.callGeneration(ctx, "renderPage", map[string]any{
		"documentId": d.id, "index": index, "scale": scale, "measure": measure,
	}, &result, d.generation, nil)
	if err != nil {
		return contracts.PptxPageRender{}, err
	}
	if result.Index != index {
		return contracts.PptxPageRender{}, fmt.Errorf("PPTX 渲染页身份不匹配")
	}
	if err := result.Validate(); err != nil {
		return contracts.PptxPageRender{}, err
	}
	if !measure && (len(result.Chars) != 0 || len(result.Links) != 0) {
		return contracts.PptxPageRender{}, fmt.Errorf("PPTX 缩略图不应携带字符/链接")
	}
	return result, nil
}

func (d *presentationDocument) ExportPDF(ctx context.Context) ([]byte, error) {
	d.mu.Lock()
	closed := d.closed
	d.mu.Unlock()
	if closed {
		return nil, errors.New("PPTX 文档已关闭")
	}
	var result struct {
		Data []byte `json:"data"`
	}
	if err := d.engine.callGeneration(ctx, "exportPdf",
		map[string]any{"documentId": d.id}, &result, d.generation, nil); err != nil {
		return nil, err
	}
	if len(result.Data) == 0 || !bytes.HasPrefix(result.Data, []byte("%PDF-")) {
		return nil, fmt.Errorf("PPTX PDF 导出结果无效")
	}
	return result.Data, nil
}

func (d *presentationDocument) Close() {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	d.closed = true
	d.mu.Unlock()
	d.engine.sendControlGeneration(map[string]any{"method": "close", "documentId": d.id}, d.generation)
}

// OpenPresentation 用授权字节打开一份 PPTX；空文件/超限/类型错误一律拒绝。
func (e *Engine) OpenPresentation(ctx context.Context, source ports.PresentationSource) (ports.PresentationDocument, error) {
	if len(source.Data) == 0 || len(source.Data) > contracts.PptxMaxFileBytes {
		return nil, fmt.Errorf("PPTX 文件为空或超过 25 MiB 上限")
	}
	var result struct {
		DocumentID string              `json:"documentId"`
		Model      contracts.PptxModel `json:"model"`
	}
	var generation uint64
	err := e.callGeneration(ctx, "open", map[string]any{
		"source": map[string]any{"path": source.Path, "kind": "pptx", "data": source.Data},
	}, &result, 0, &generation)
	if err != nil {
		if errors.Is(err, ports.ErrOfficeEngineUnavailable) ||
			strings.Contains(err.Error(), "内容引擎未安装") {
			return nil, ports.ErrPresentationEngineUnavailable
		}
		return nil, err
	}
	if result.DocumentID == "" {
		return nil, fmt.Errorf("PPTX 打开结果缺少租约")
	}
	doc := &presentationDocument{engine: e, id: result.DocumentID, model: result.Model, generation: generation}
	if !result.Model.HasValidKind() || result.Model.Validate() != nil {
		doc.Close()
		return nil, fmt.Errorf("PPTX 模型无效")
	}
	return doc, nil
}

var _ ports.PresentationEngine = (*Engine)(nil)
var _ ports.PresentationDocument = (*presentationDocument)(nil)
