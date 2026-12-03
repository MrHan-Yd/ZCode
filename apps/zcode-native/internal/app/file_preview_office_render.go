package app

import (
	"bytes"
	"fmt"
	"image/png"

	"zcode-native/internal/contracts"
)

// RequestOfficePage 仅请求可见页面；重复请求复用同一文档代际的已接纳结果。
func (c *FilePreviewController) RequestOfficePage(scopeKey, path string, index int) bool {
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, contracts.PreviewSourceOffice, contracts.NormalizePathKey(path))]
	if c.closed || state == nil || state.office == nil || !state.office.ready {
		c.mu.Unlock()
		return false
	}
	o := state.office
	if o.model.Kind == contracts.OfficeExcel || index < 0 || index >= len(o.model.Pages) {
		c.mu.Unlock()
		return false
	}
	if _, ok := o.pages[index]; ok || o.pageLoading[index] || o.pageErrors[index] != "" {
		c.mu.Unlock()
		return true
	}
	o.pageLoading[index] = true
	doc, ctx, generation := o.document, o.ctx, state.generation
	c.mu.Unlock()
	go func() {
		render, err := doc.RenderPage(ctx, index)
		if err == nil {
			if render.Index != index || render.Width <= 0 || render.Height <= 0 || render.Width > contracts.OfficeMaxPageSide || render.Height > contracts.OfficeMaxPageSide || int64(render.Width)*int64(render.Height) > contracts.OfficeMaxPagePixels {
				err = fmt.Errorf("Word 页面位图超过上限或无效")
			} else {
				config, decodeErr := png.DecodeConfig(bytes.NewReader(render.PNG))
				if decodeErr != nil || config.Width != render.Width || config.Height != render.Height {
					err = fmt.Errorf("Word 页面位图无效")
				}
			}
		}
		c.mu.Lock()
		if c.closed || state.generation != generation || state.office != o || ctx.Err() != nil {
			c.mu.Unlock()
			return
		}
		delete(o.pageLoading, index)
		if err != nil {
			o.pageErrors[index] = err.Error()
		} else {
			// 只缓存近期阅读页；隐藏标签不发新请求，不为长文档持有全部位图。
			if len(o.pages) >= 6 {
				farthest, distance := -1, -1
				for cached := range o.pages {
					d := cached - index
					if d < 0 {
						d = -d
					}
					if d > distance {
						farthest, distance = cached, d
					}
				}
				delete(o.pages, farthest)
			}
			o.pages[index] = render
		}
		c.mu.Unlock()
		c.fireNotify()
	}()
	return true
}

// SetOfficeSheet 的选择事实归预览 owner；UI 保留的选区/滚动不写入该事实。
func (c *FilePreviewController) SetOfficeSheet(scopeKey, path string, index int) bool {
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, contracts.PreviewSourceOffice, contracts.NormalizePathKey(path))]
	if c.closed || state == nil || state.office == nil || !state.office.ready {
		c.mu.Unlock()
		return false
	}
	o := state.office
	if o.model.Kind != contracts.OfficeExcel || index < 0 || index >= len(o.model.Sheets) {
		c.mu.Unlock()
		return false
	}
	if o.activeSheet == index && (o.sheetLoading || o.sheet != nil) {
		c.mu.Unlock()
		return true
	}
	o.activeSheet = index
	o.sheet = nil
	o.sheetError = ""
	o.sheetLoading = true
	o.sheetSeq++
	seq, generation, doc, ctx := o.sheetSeq, state.generation, o.document, o.ctx
	c.mu.Unlock()
	c.fireNotify()
	go func() {
		sheet, err := doc.ReadSheet(ctx, index)
		if err == nil {
			if sheet.Index != index {
				err = fmt.Errorf("Excel 工作表身份不匹配")
			} else {
				err = sheet.Validate()
			}
		}
		c.mu.Lock()
		if c.closed || state.generation != generation || state.office != o || o.sheetSeq != seq || ctx.Err() != nil {
			c.mu.Unlock()
			return
		}
		o.sheetLoading = false
		if err != nil {
			o.sheetError = err.Error()
		} else {
			o.sheet = &sheet
		}
		c.mu.Unlock()
		c.fireNotify()
	}()
	return true
}
