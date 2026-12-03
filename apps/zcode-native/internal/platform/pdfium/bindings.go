package pdfium

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
)

// bind 绑定 PDFium C API；缺失符号表示下载包版本不兼容。
func (l *library) bind() error {
	type binding struct {
		target any
		name   string
	}
	bindings := []binding{
		{&l.api.initLibrary, "FPDF_InitLibraryWithConfig"},
		{&l.api.destroyLibrary, "FPDF_DestroyLibrary"},
		{&l.api.loadMemDocument, "FPDF_LoadMemDocument64"},
		{&l.api.loadCustomDocument, "FPDF_LoadCustomDocument"},
		{&l.api.closeDocument, "FPDF_CloseDocument"},
		{&l.api.getLastError, "FPDF_GetLastError"},
		{&l.api.getPageCount, "FPDF_GetPageCount"},
		{&l.api.loadPage, "FPDF_LoadPage"},
		{&l.api.closePage, "FPDF_ClosePage"},
		{&l.api.getPageWidthF, "FPDF_GetPageWidthF"},
		{&l.api.getPageHeightF, "FPDF_GetPageHeightF"},
		{&l.api.pageGetRotation, "FPDFPage_GetRotation"},
		{&l.api.renderPageBitmap, "FPDF_RenderPageBitmap"},
		{&l.api.bitmapCreate, "FPDFBitmap_Create"},
		{&l.api.bitmapFillRect, "FPDFBitmap_FillRect"},
		{&l.api.bitmapGetBuffer, "FPDFBitmap_GetBuffer"},
		{&l.api.bitmapGetStride, "FPDFBitmap_GetStride"},
		{&l.api.bitmapDestroy, "FPDFBitmap_Destroy"},
		{&l.api.textLoadPage, "FPDFText_LoadPage"},
		{&l.api.textClosePage, "FPDFText_ClosePage"},
		{&l.api.textCountChars, "FPDFText_CountChars"},
		{&l.api.textGetUnicode, "FPDFText_GetUnicode"},
		{&l.api.textGetCharBox, "FPDFText_GetCharBox"},
		{&l.api.linkLoadWebLinks, "FPDFLink_LoadWebLinks"},
		{&l.api.linkCloseWebLinks, "FPDFLink_CloseWebLinks"},
		{&l.api.linkCountWebLinks, "FPDFLink_CountWebLinks"},
		{&l.api.linkGetURL, "FPDFLink_GetURL"},
		{&l.api.linkCountRects, "FPDFLink_CountRects"},
		{&l.api.linkGetRect, "FPDFLink_GetRect"},
		{&l.api.linkGetTextRange, "FPDFLink_GetTextRange"},
		{&l.api.linkEnumerate, "FPDFLink_Enumerate"},
		{&l.api.linkGetAnnotRect, "FPDFLink_GetAnnotRect"},
		{&l.api.linkGetAction, "FPDFLink_GetAction"},
		{&l.api.linkGetDest, "FPDFLink_GetDest"},
		{&l.api.actionGetType, "FPDFAction_GetType"},
		{&l.api.actionGetURIPath, "FPDFAction_GetURIPath"},
		{&l.api.destGetDestPageIdx, "FPDFDest_GetDestPageIndex"},
	}
	var firstErr error
	for _, item := range bindings {
		if err := registerLibFunc(item.target, l.shared.symbolFn, item.name); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// registerLibFunc 解析符号并绑定；缺失符号转成错误，避免击穿进程。
func registerLibFunc(target any, lookup func(string) (uintptr, error), name string) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("绑定 %s 失败: %v", name, recovered)
		}
	}()
	address, err := lookup(name)
	if err != nil {
		return fmt.Errorf("绑定 %s 失败: %v", name, err)
	}
	purego.RegisterFunc(target, address)
	return nil
}

// utf16ToString 把以 0 结尾的 UTF-16LE 缓冲区转成 Go 字符串。
func utf16ToString(values []uint16) string {
	runes := make([]rune, 0, len(values))
	for i := 0; i < len(values); i++ {
		value := values[i]
		if value == 0 {
			break
		}
		r := rune(value)
		if value >= 0xD800 && value <= 0xDBFF && i+1 < len(values) {
			low := values[i+1]
			if low >= 0xDC00 && low <= 0xDFFF {
				r = (rune(value-0xD800) << 10) + rune(low-0xDC00) + 0x10000
				i++
			}
		}
		runes = append(runes, r)
	}
	return string(runes)
}

// readWideString 调用“先问长度、再取内容”的 UTF-16 API。
func readWideString(read func(buffer *uint16, length int32) int32) string {
	length := read(nil, 0)
	if length <= 1 {
		return ""
	}
	buffer := make([]uint16, length)
	read(&buffer[0], length)
	return utf16ToString(buffer)
}

// readByteString 读取 FPDFAction_GetURIPath 的缓冲区；该 API 历史上混用
// ASCII 与 UTF-8，先按 UTF-8 解释，失败时回退 Latin-1。
func readByteString(read func(buffer unsafe.Pointer, length uintptr) uintptr) string {
	length := read(nil, 0)
	if length <= 1 || length > 1<<20 {
		return ""
	}
	buffer := make([]byte, int(length))
	read(unsafe.Pointer(&buffer[0]), length)
	for i, value := range buffer {
		if value == 0 {
			buffer = buffer[:i]
			break
		}
	}
	return string(buffer)
}
