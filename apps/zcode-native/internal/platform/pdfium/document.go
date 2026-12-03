package pdfium

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// document 是打开的 PDFium 文档。同一文档的调用在 pdfMu 下串行执行；
// abort 让 range 回调在关闭/回收后立刻失败，不再发起新的 Host 读取。

type document struct {
	lib    *library
	handle uintptr
	pages  int

	engine *Engine
	keep   []byte
	custom *customSource

	callback uintptr
	access   fileAccess

	abort     atomic.Bool
	cancel    context.CancelFunc
	closeOnce sync.Once
}

type customSource struct {
	id     uint64
	ctx    context.Context
	cancel context.CancelFunc
	reader ports.PDFRangeReader
	doc    *document
}

var (
	customMu    sync.RWMutex
	customByID  = map[uint64]*customSource{}
	customNext  atomic.Uint64
	callbackPtr uintptr
	callbackOne sync.Once
)

// Open 打开 PDF；Data 非空走内存，否则用 range 回调懒加载。
func (e *Engine) Open(ctx context.Context, source ports.PDFSource) (ports.PDFDocument, error) {
	if e == nil {
		return nil, ports.ErrPDFEngineUnavailable
	}
	e.mu.Lock()
	closed := e.closed
	e.mu.Unlock()
	if closed {
		return nil, fmt.Errorf("PDF 引擎已关闭")
	}
	lib, err := ensureLibrary()
	if err != nil {
		return nil, err
	}
	if !source.Valid() {
		return nil, fmt.Errorf("PDF 来源为空")
	}
	if len(source.Data) > math.MaxInt32 {
		return nil, fmt.Errorf("PDF 内联字节超过引擎上限")
	}
	if source.Reader != nil && source.Size > math.MaxUint32 {
		return nil, fmt.Errorf("PDF 文件超过 4 GiB，range 读取不支持")
	}
	if len(source.Data) > 0 && !bytes.HasPrefix(source.Data, []byte("%PDF-")) {
		// 先做文件头检查，避免把任意二进制交给解析器，并给出稳定的损坏文案。
		return nil, fmt.Errorf("PDF 文件损坏或格式无效")
	}
	doc := &document{lib: lib, engine: e, pages: 0}
	pdfMu.Lock()
	defer pdfMu.Unlock()
	if len(source.Data) > 0 {
		doc.keep = source.Data
		doc.handle = lib.api.loadMemDocument(unsafe.Pointer(&source.Data[0]), uintptr(len(source.Data)), nil)
	} else {
		if err := doc.attachRange(ctx, source); err != nil {
			return nil, err
		}
		doc.handle = lib.api.loadCustomDocument(&doc.access, nil)
	}
	if doc.handle == 0 {
		doc.release()
		if err := pdfiumError(lib.api.getLastError()); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("PDF 无法打开")
	}
	pages := int(lib.api.getPageCount(doc.handle))
	if pages <= 0 {
		doc.release()
		if err := pdfiumError(lib.api.getLastError()); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("PDF 没有可显示的页面")
	}
	doc.pages = pages
	return doc, nil
}

// attachRange 注册 GetBlock 回调；回调参数只传注册 id，不把 Go 指针交给 PDFium。
func (d *document) attachRange(ctx context.Context, source ports.PDFSource) error {
	callbackOne.Do(func() {
		callbackPtr = purego.NewCallback(getBlock)
	})
	rangeCtx, cancel := context.WithCancel(ctx)
	d.cancel = cancel
	id := customNext.Add(1)
	custom := &customSource{id: id, ctx: rangeCtx, cancel: cancel, reader: source.Reader, doc: d}
	customMu.Lock()
	customByID[id] = custom
	customMu.Unlock()
	d.custom = custom
	d.callback = callbackPtr
	d.access = fileAccess{
		FileLen:  uintptr(source.Size),
		GetBlock: callbackPtr,
		Param:    uintptr(id),
	}
	return nil
}

// getBlock 对应 FPDF_FILEACCESS.m_GetBlock；返回非 0 表示成功。
// Windows 的 syscall.NewCallback 只接受 uintptr 宽的参数与返回值，
// 32 位 unsigned long 由低 32 位承载。
func getBlock(param, position uintptr, buffer *byte, size uintptr) uintptr {
	customMu.RLock()
	custom := customByID[uint64(param)]
	customMu.RUnlock()
	if custom == nil || size == 0 || custom.doc.abort.Load() {
		return 0
	}
	if err := custom.ctx.Err(); err != nil {
		return 0
	}
	data, err := custom.reader.ReadRange(custom.ctx, int64(position), int(size))
	if err != nil || len(data) != int(size) {
		return 0
	}
	copy(unsafe.Slice(buffer, size), data)
	return 1
}

// PageCount 返回总页数。
func (d *document) PageCount() int {
	if d == nil {
		return 0
	}
	return d.pages
}

// PageInfo 返回页面的显示尺寸与旋转角。
func (d *document) PageInfo(ctx context.Context, page int) (contracts.PDFPageInfo, error) {
	if err := d.check(ctx, page); err != nil {
		return contracts.PDFPageInfo{}, err
	}
	pdfMu.Lock()
	defer pdfMu.Unlock()
	if err := d.validLocked(page); err != nil {
		return contracts.PDFPageInfo{}, err
	}
	handle, err := d.pageHandle(page)
	if err != nil {
		return contracts.PDFPageInfo{}, err
	}
	defer d.lib.api.closePage(handle)
	width := float64(d.lib.api.getPageWidthF(handle))
	height := float64(d.lib.api.getPageHeightF(handle))
	rotation := rotationDegrees(d.lib.api.pageGetRotation(handle))
	// PDFium 的 GetPageWidthF/HeightF 已包含 /Rotate，返回显示尺寸；
	// 字符框仍使用未旋转的用户空间，转换时再按 rotation 处理。
	info := contracts.PDFPageInfo{Index: page, WidthPoints: width, HeightPoints: height, Rotation: rotation}
	if err := info.Validate(); err != nil {
		return contracts.PDFPageInfo{}, err
	}
	return info, nil
}

// RenderPage 渲染整页 RGBA 位图。
func (d *document) RenderPage(ctx context.Context, page int, scale float64) (contracts.PDFPageBitmap, error) {
	if scale <= 0 {
		return contracts.PDFPageBitmap{}, fmt.Errorf("PDF 渲染倍率无效")
	}
	if err := d.check(ctx, page); err != nil {
		return contracts.PDFPageBitmap{}, err
	}
	pdfMu.Lock()
	defer pdfMu.Unlock()
	if err := d.validLocked(page); err != nil {
		return contracts.PDFPageBitmap{}, err
	}
	handle, err := d.pageHandle(page)
	if err != nil {
		return contracts.PDFPageBitmap{}, err
	}
	defer d.lib.api.closePage(handle)
	widthPoints := float64(d.lib.api.getPageWidthF(handle))
	heightPoints := float64(d.lib.api.getPageHeightF(handle))
	displayWidth, displayHeight := widthPoints, heightPoints
	pixelWidth := int(displayWidth*scale + 0.5)
	pixelHeight := int(displayHeight*scale + 0.5)
	pixelWidth = max(pixelWidth, 1)
	pixelHeight = max(pixelHeight, 1)
	if int64(pixelWidth)*int64(pixelHeight) > contracts.PDFMaxRenderPixels ||
		pixelWidth > contracts.PDFMaxRenderSide || pixelHeight > contracts.PDFMaxRenderSide {
		return contracts.PDFPageBitmap{}, fmt.Errorf("PDF 渲染尺寸超过上限")
	}
	bitmap := d.lib.api.bitmapCreate(int32(pixelWidth), int32(pixelHeight), 0)
	if bitmap == 0 {
		return contracts.PDFPageBitmap{}, fmt.Errorf("PDF 位图创建失败")
	}
	defer d.lib.api.bitmapDestroy(bitmap)
	d.lib.api.bitmapFillRect(bitmap, 0, 0, int32(pixelWidth), int32(pixelHeight), 0xFFFFFFFF)
	d.lib.api.renderPageBitmap(bitmap, handle, 0, 0, int32(pixelWidth), int32(pixelHeight), 0, 0)
	buffer := d.lib.api.bitmapGetBuffer(bitmap)
	stride := int(d.lib.api.bitmapGetStride(bitmap))
	if buffer == nil || stride < pixelWidth*4 {
		return contracts.PDFPageBitmap{}, fmt.Errorf("PDF 位图缓冲区不可用")
	}
	source := unsafe.Slice((*byte)(buffer), stride*pixelHeight)
	pixels := make([]byte, pixelWidth*pixelHeight*4)
	for row := 0; row < pixelHeight; row++ {
		src := source[row*stride : row*stride+pixelWidth*4]
		dst := pixels[row*pixelWidth*4 : (row+1)*pixelWidth*4]
		for x := 0; x < pixelWidth; x++ {
			dst[x*4] = src[x*4+2]
			dst[x*4+1] = src[x*4+1]
			dst[x*4+2] = src[x*4]
			dst[x*4+3] = 0xFF
		}
	}
	result := contracts.PDFPageBitmap{
		Page: page, Width: pixelWidth, Height: pixelHeight, Stride: pixelWidth * 4,
		Pix: pixels, Scale: scale,
	}
	if err := result.Validate(); err != nil {
		return contracts.PDFPageBitmap{}, err
	}
	return result, nil
}

// Close 中止 range 读取并释放文档；重复调用无副作用。
func (d *document) Close() {
	if d == nil {
		return
	}
	d.closeOnce.Do(func() {
		d.abort.Store(true)
		if d.cancel != nil {
			d.cancel()
		}
		pdfMu.Lock()
		d.release()
		pdfMu.Unlock()
	})
}

func (d *document) release() {
	if d.handle != 0 {
		d.lib.api.closeDocument(d.handle)
		d.handle = 0
	}
	if d.custom != nil {
		customMu.Lock()
		delete(customByID, d.custom.id)
		customMu.Unlock()
		d.custom = nil
	}
	d.keep = nil
}

func (d *document) check(ctx context.Context, page int) error {
	if d == nil || d.handle == 0 || d.abort.Load() {
		return fmt.Errorf("PDF 文档已关闭")
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if page < 0 || page >= d.pages {
		return fmt.Errorf("PDF 页不存在: %d", page)
	}
	return nil
}

// validLocked 在持有 pdfMu 时再次确认文档仍可调用，避免 Close 与渲染交错。
func (d *document) validLocked(page int) error {
	if d.handle == 0 || d.abort.Load() {
		return fmt.Errorf("PDF 文档已关闭")
	}
	if page < 0 || page >= d.pages {
		return fmt.Errorf("PDF 页不存在: %d", page)
	}
	return nil
}

func (d *document) pageHandle(page int) (uintptr, error) {
	handle := d.lib.api.loadPage(d.handle, int32(page))
	if handle == 0 {
		return 0, fmt.Errorf("PDF 页加载失败: %d", page)
	}
	return handle, nil
}

func rotationDegrees(rotation int32) int {
	switch rotation & 3 {
	case 1:
		return 90
	case 2:
		return 180
	case 3:
		return 270
	default:
		return 0
	}
}

// unrotatedSize 把显示尺寸还原为字符框所在的 PDF 用户空间尺寸。
func unrotatedSize(displayWidth, displayHeight float64, rotation int) (float64, float64) {
	if rotation == 90 || rotation == 270 {
		return displayHeight, displayWidth
	}
	return displayWidth, displayHeight
}

// displayRect 把 PDF 用户空间矩形（y 向上）转成显示坐标（左上原点）。
func displayRect(left, right, bottom, top, pageWidth, pageHeight float64, rotation int) contracts.PDFCharBox {
	var x0, y0, x1, y1 float64
	switch rotation {
	case 90:
		x0, y0, x1, y1 = bottom, left, top, right
	case 180:
		x0, y0, x1, y1 = pageWidth-right, pageHeight-top, pageWidth-left, pageHeight-bottom
	case 270:
		x0, y0, x1, y1 = pageHeight-top, pageWidth-right, pageHeight-bottom, pageWidth-left
	default:
		x0, y0, x1, y1 = left, pageHeight-top, right, pageHeight-bottom
	}
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	return contracts.PDFCharBox{Left: x0, Top: y0, Right: x1, Bottom: y1}
}
