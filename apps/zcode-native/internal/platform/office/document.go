package office

import (
	"context"
	"errors"
	"sync"

	"zcode-native/internal/contracts"
)

type document struct {
	mu         sync.Mutex
	engine     *Engine
	id         string
	model      contracts.OfficeModel
	closed     bool
	generation uint64
}

func (d *document) Model() contracts.OfficeModel { return d.model }

func (d *document) RenderPage(ctx context.Context, index int) (contracts.OfficePageRender, error) {
	d.mu.Lock()
	closed := d.closed
	d.mu.Unlock()
	if closed {
		return contracts.OfficePageRender{}, errors.New("Office 文档已关闭")
	}
	var result contracts.OfficePageRender
	err := d.engine.callGeneration(ctx, "renderPage", map[string]any{"documentId": d.id, "index": index}, &result, d.generation, nil)
	return result, err
}

func (d *document) ReadSheet(ctx context.Context, index int) (contracts.OfficeSheet, error) {
	d.mu.Lock()
	closed := d.closed
	d.mu.Unlock()
	if closed {
		return contracts.OfficeSheet{}, errors.New("Office 文档已关闭")
	}
	var result contracts.OfficeSheet
	err := d.engine.callGeneration(ctx, "readSheet", map[string]any{"documentId": d.id, "index": index}, &result, d.generation, nil)
	return result, err
}

func (d *document) Close() {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	d.closed = true
	d.mu.Unlock()
	d.engine.sendControlGeneration(map[string]any{"method": "close", "documentId": d.id}, d.generation)
}
