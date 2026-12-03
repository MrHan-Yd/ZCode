package pdfium

import (
	"context"
	"fmt"
	"strings"
	"unsafe"

	"zcode-native/internal/contracts"
)

// PageLinks 解析页面外链与内页跳转；注释链接优先，网页链接按行拆分矩形。
func (d *document) PageLinks(ctx context.Context, page int) ([]contracts.PDFLink, error) {
	if err := d.check(ctx, page); err != nil {
		return nil, err
	}
	pdfMu.Lock()
	defer pdfMu.Unlock()
	if err := d.validLocked(page); err != nil {
		return nil, err
	}
	handle, err := d.pageHandle(page)
	if err != nil {
		return nil, err
	}
	defer d.lib.api.closePage(handle)
	widthPoints := float64(d.lib.api.getPageWidthF(handle))
	heightPoints := float64(d.lib.api.getPageHeightF(handle))
	rotation := rotationDegrees(d.lib.api.pageGetRotation(handle))
	pageWidth, pageHeight := unrotatedSize(widthPoints, heightPoints, rotation)
	links := make([]contracts.PDFLink, 0, 8)
	links = append(links, d.annotationLinks(handle, pageWidth, pageHeight, rotation)...)
	textPage := d.lib.api.textLoadPage(handle)
	if textPage != 0 {
		defer d.lib.api.textClosePage(textPage)
		links = append(links, d.webLinks(textPage, pageWidth, pageHeight, rotation)...)
	}
	links = dedupeLinks(links)
	if len(links) > contracts.PDFMaxLinks {
		return nil, fmt.Errorf("PDF 单页链接数超过上限: %d", len(links))
	}
	for _, link := range links {
		if err := link.Validate(); err != nil {
			return nil, err
		}
	}
	return links, nil
}

func (d *document) annotationLinks(page uintptr, pageWidth, pageHeight float64, rotation int) []contracts.PDFLink {
	var links []contracts.PDFLink
	var start int32
	for {
		var link uintptr
		if d.lib.api.linkEnumerate(page, &start, &link) == 0 || link == 0 {
			break
		}
		var rect fsRectF
		if d.lib.api.linkGetAnnotRect(link, &rect) == 0 {
			continue
		}
		box := displayRect(float64(rect.Left), float64(rect.Right), float64(rect.Bottom), float64(rect.Top),
			pageWidth, pageHeight, rotation)
		target := contracts.PDFLink{Left: box.Left, Top: box.Top, Right: box.Right, Bottom: box.Bottom, PageIndex: -1}
		if action := d.lib.api.linkGetAction(link); action != 0 && d.lib.api.actionGetType(action) == uint32(pdfActionURI) {
			target.URI = readByteString(func(buffer unsafe.Pointer, length uintptr) uintptr {
				return d.lib.api.actionGetURIPath(d.handle, action, buffer, length)
			})
		}
		if target.URI == "" {
			if dest := d.lib.api.linkGetDest(d.handle, link); dest != 0 {
				if index := int(d.lib.api.destGetDestPageIdx(d.handle, dest)); index >= 0 {
					target.PageIndex = index
				}
			}
		}
		if target.URI == "" && target.PageIndex < 0 {
			continue
		}
		if target.URI != "" && !contracts.IsSafePDFLink(target.URI) && target.PageIndex < 0 {
			continue
		}
		links = append(links, target)
	}
	return links
}

func (d *document) webLinks(textPage uintptr, pageWidth, pageHeight float64, rotation int) []contracts.PDFLink {
	linkPage := d.lib.api.linkLoadWebLinks(textPage)
	if linkPage == 0 {
		return nil
	}
	defer d.lib.api.linkCloseWebLinks(linkPage)
	count := int(d.lib.api.linkCountWebLinks(linkPage))
	if count <= 0 {
		return nil
	}
	links := make([]contracts.PDFLink, 0, count)
	charsCache := []contracts.PDFCharBox(nil)
	for i := 0; i < count; i++ {
		uri := readWideString(func(buffer *uint16, length int32) int32 {
			return d.lib.api.linkGetURL(linkPage, int32(i), buffer, length)
		})
		if uri == "" || !contracts.IsSafePDFLink(uri) {
			continue
		}
		var start, length int32
		if d.lib.api.linkGetTextRange(linkPage, int32(i), &start, &length) == 0 || length <= 0 {
			continue
		}
		if charsCache == nil {
			charsCache = d.pageChars(textPage, pageWidth, pageHeight, rotation)
		}
		end := int(start + length - 1)
		if end >= len(charsCache) {
			end = len(charsCache) - 1
		}
		rects := contracts.PDFSelectionRects(charsCache, int(start), end)
		for _, rect := range rects {
			links = append(links, contracts.PDFLink{
				Left: rect[0], Top: rect[1], Right: rect[2], Bottom: rect[3], PageIndex: -1, URI: uri,
			})
		}
	}
	return links
}

// pageChars 读取整页字符框，仅用于网页链接的文本范围定位。
func (d *document) pageChars(textPage uintptr, pageWidth, pageHeight float64, rotation int) []contracts.PDFCharBox {
	count := int(d.lib.api.textCountChars(textPage))
	if count <= 0 || count > contracts.PDFMaxTextChars {
		return nil
	}
	chars := make([]contracts.PDFCharBox, 0, count)
	for i := 0; i < count; i++ {
		var left, right, bottom, top float64
		if d.lib.api.textGetCharBox(textPage, int32(i), &left, &right, &bottom, &top) == 0 {
			continue
		}
		box := displayRect(left, right, bottom, top, pageWidth, pageHeight, rotation)
		box.Rune = 'x'
		chars = append(chars, box)
	}
	return chars
}

func dedupeLinks(links []contracts.PDFLink) []contracts.PDFLink {
	seen := make(map[string]struct{}, len(links))
	kept := links[:0]
	for _, link := range links {
		key := strings.Join([]string{
			link.URI,
			fmt.Sprintf("%d", link.PageIndex),
			fmt.Sprintf("%.1f", link.Left),
			fmt.Sprintf("%.1f", link.Top),
			fmt.Sprintf("%.1f", link.Right),
			fmt.Sprintf("%.1f", link.Bottom),
		}, "|")
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		kept = append(kept, link)
	}
	return kept
}
