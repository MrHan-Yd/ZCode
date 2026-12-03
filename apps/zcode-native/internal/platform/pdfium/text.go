package pdfium

import (
	"context"
	"fmt"
	"math"

	"zcode-native/internal/contracts"
)

// PageText 提取页面字符框；坐标转换为显示空间（左上原点，PDF 点）。
func (d *document) PageText(ctx context.Context, page int) (contracts.PDFTextPage, error) {
	if err := d.check(ctx, page); err != nil {
		return contracts.PDFTextPage{}, err
	}
	pdfMu.Lock()
	defer pdfMu.Unlock()
	if err := d.validLocked(page); err != nil {
		return contracts.PDFTextPage{}, err
	}
	handle, err := d.pageHandle(page)
	if err != nil {
		return contracts.PDFTextPage{}, err
	}
	defer d.lib.api.closePage(handle)
	widthPoints := float64(d.lib.api.getPageWidthF(handle))
	heightPoints := float64(d.lib.api.getPageHeightF(handle))
	rotation := rotationDegrees(d.lib.api.pageGetRotation(handle))
	pageWidth, pageHeight := unrotatedSize(widthPoints, heightPoints, rotation)
	textPage := d.lib.api.textLoadPage(handle)
	if textPage == 0 {
		return contracts.PDFTextPage{Page: page}, nil
	}
	defer d.lib.api.textClosePage(textPage)
	count := int(d.lib.api.textCountChars(textPage))
	if count > contracts.PDFMaxTextChars {
		return contracts.PDFTextPage{}, fmt.Errorf("PDF 单页字符数超过上限: %d", count)
	}
	chars := make([]contracts.PDFCharBox, 0, count)
	for i := 0; i < count; i++ {
		var left, right, bottom, top float64
		if d.lib.api.textGetCharBox(textPage, int32(i), &left, &right, &bottom, &top) == 0 {
			continue
		}
		if math.IsNaN(left) || math.IsNaN(right) || math.IsNaN(bottom) || math.IsNaN(top) {
			continue
		}
		if math.IsInf(left, 0) || math.IsInf(right, 0) || math.IsInf(bottom, 0) || math.IsInf(top, 0) {
			continue
		}
		box := displayRect(left, right, bottom, top, pageWidth, pageHeight, rotation)
		value := d.lib.api.textGetUnicode(textPage, int32(i))
		if value == 0xFFFF || value == 0 {
			box.Rune = 0
		} else {
			box.Rune = rune(value)
		}
		chars = append(chars, box)
	}
	result := contracts.PDFTextPage{Page: page, Chars: chars}
	if err := result.Validate(); err != nil {
		return contracts.PDFTextPage{}, err
	}
	return result, nil
}
