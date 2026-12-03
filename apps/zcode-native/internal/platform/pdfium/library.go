package pdfium

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"zcode-native/internal/ports"
)

// 本文件负责 PDFium 动态库的查找、初始化与函数绑定。
//
// 库文件不入库：scripts/native/fetch-pdfium.sh 下载固定版本到
// apps/zcode-native/.deps；运行时也可用 ZCODE_PDFIUM_PATH 指向 DLL/so/dylib。

type libraryConfig struct {
	Version      int32
	_            int32
	FontPaths    uintptr
	Isolate      uintptr
	EmbedderSlot uint32
	_            uint32
}

// fileAccess 对应 FPDF_FILEACCESS；m_FileLen 是 unsigned long（size_t 宽度），
// m_GetBlock 为纯 Go 回调地址。
type fileAccess struct {
	FileLen  uintptr
	GetBlock uintptr
	Param    uintptr
}

type fsRectF struct {
	Left   float32
	Top    float32
	Right  float32
	Bottom float32
}

type api struct {
	initLibrary        func(config *libraryConfig)
	destroyLibrary     func()
	loadMemDocument    func(data unsafe.Pointer, size uintptr, password *byte) uintptr
	loadCustomDocument func(access *fileAccess, password *byte) uintptr
	closeDocument      func(document uintptr)
	getLastError       func() uintptr

	getPageCount     func(document uintptr) int32
	loadPage         func(document uintptr, index int32) uintptr
	closePage        func(page uintptr)
	getPageWidthF    func(page uintptr) float32
	getPageHeightF   func(page uintptr) float32
	pageGetRotation  func(page uintptr) int32
	renderPageBitmap func(bitmap, page uintptr, x, y, width, height, rotate, flags int32)

	bitmapCreate    func(width, height, alpha int32) uintptr
	bitmapFillRect  func(bitmap uintptr, left, top, width, height int32, color uint32) int32
	bitmapGetBuffer func(bitmap uintptr) unsafe.Pointer
	bitmapGetStride func(bitmap uintptr) int32
	bitmapDestroy   func(bitmap uintptr)

	textLoadPage   func(page uintptr) uintptr
	textClosePage  func(textPage uintptr)
	textCountChars func(textPage uintptr) int32
	textGetUnicode func(textPage uintptr, index int32) uint32
	textGetCharBox func(textPage uintptr, index int32, left, right, bottom, top *float64) int32

	linkLoadWebLinks   func(textPage uintptr) uintptr
	linkCloseWebLinks  func(linkPage uintptr)
	linkCountWebLinks  func(linkPage uintptr) int32
	linkGetURL         func(linkPage uintptr, index int32, buffer *uint16, length int32) int32
	linkCountRects     func(linkPage uintptr, index int32) int32
	linkGetRect        func(linkPage uintptr, index, rect int32, left, top, right, bottom *float64) int32
	linkGetTextRange   func(linkPage uintptr, index int32, start, length *int32) int32
	linkEnumerate      func(page uintptr, start *int32, link *uintptr) int32
	linkGetAnnotRect   func(link uintptr, rect *fsRectF) int32
	linkGetAction      func(link uintptr) uintptr
	linkGetDest        func(document, link uintptr) uintptr
	actionGetType      func(action uintptr) uint32
	actionGetURIPath   func(document, action uintptr, buffer unsafe.Pointer, length uintptr) uintptr
	destGetDestPageIdx func(document, dest uintptr) int32
}

const (
	fpdfAnnot      int32 = 0x01
	fpdfBitmapBGRx int32 = 3
	pdfActionURI   int32 = 3
	pdfActionGoto  int32 = 1
)

var (
	loadOnce sync.Once
	loaded   *library
	loadErr  error

	// pdfMu 串行化所有 PDFium 调用。PDFium 不是全 API 线程安全的；
	// 单用户预览场景下串行渲染可以避免跨文档竞态。
	pdfMu sync.Mutex
)

// sharedLib 抽象各平台动态库句柄、符号查找与释放。
type sharedLib struct {
	handle   uintptr
	closeFn  func() error
	symbolFn func(string) (uintptr, error)
}

type library struct {
	shared       *sharedLib
	api          api
	fonts        [][]byte
	fontPathPtrs []uintptr
	config       libraryConfig
}

// Engine 是 ports.PDFEngine 的 PDFium 实现。
type Engine struct {
	mu     sync.Mutex
	closed bool
	refs   int
}

// NewEngine 构造引擎；库在首次 Open 时加载，缺失时返回 ErrEngineUnavailable。
func NewEngine() *Engine { return &Engine{} }

// Available 报告本机是否能加载 PDFium；不触发渲染。
func (e *Engine) Available() bool {
	lib, err := ensureLibrary()
	return err == nil && lib != nil
}

// Close 标记引擎不再接受新文档。PDFium 全局库只在进程内初始化一次，
// 不随单个 Engine 释放：销毁后无法用 sync.Once 重新加载，且进程退出时
// 由操作系统回收更安全。
func (e *Engine) Close() {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.closed = true
	e.mu.Unlock()
}

func ensureLibrary() (*library, error) {
	loadOnce.Do(func() {
		loaded, loadErr = loadLibrary()
	})
	return loaded, loadErr
}

func loadLibrary() (*library, error) {
	path, err := findLibraryPath()
	if err != nil {
		return nil, err
	}
	shared, err := openLibrary(path)
	if err != nil {
		return nil, fmt.Errorf("%w: 加载 %s 失败: %v", ports.ErrPDFEngineUnavailable, path, err)
	}
	lib := &library{shared: shared}
	if err := lib.bind(); err != nil {
		_ = shared.closeFn()
		return nil, fmt.Errorf("%w: %v", ports.ErrPDFEngineUnavailable, err)
	}
	lib.initFontPaths()
	pdfMu.Lock()
	lib.api.initLibrary(&lib.config)
	pdfMu.Unlock()
	return lib, nil
}

// initFontPaths 把系统字体目录传给 PDFium，改善未嵌入 CJK 字体的回退。
func (l *library) initFontPaths() {
	dirs := defaultFontDirs()
	if len(dirs) == 0 {
		return
	}
	pointers := make([]uintptr, len(dirs)+1)
	l.fonts = make([][]byte, len(dirs))
	for i, dir := range dirs {
		value := append([]byte(dir), 0)
		l.fonts[i] = value
		pointers[i] = uintptr(unsafe.Pointer(&value[0]))
	}
	l.fontPathPtrs = pointers
	l.config = libraryConfig{Version: 2, FontPaths: uintptr(unsafe.Pointer(&pointers[0]))}
}

func defaultFontDirs() []string {
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		if root := os.Getenv("WINDIR"); root != "" {
			candidates = append(candidates, filepath.Join(root, "Fonts"))
		}
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			candidates = append(candidates, filepath.Join(local, "Microsoft", "Windows", "Fonts"))
		}
	case "darwin":
		home, _ := os.UserHomeDir()
		candidates = []string{"/System/Library/Fonts", "/Library/Fonts"}
		if home != "" {
			candidates = append(candidates, filepath.Join(home, "Library", "Fonts"))
		}
	default:
		home, _ := os.UserHomeDir()
		candidates = []string{"/usr/share/fonts", "/usr/local/share/fonts"}
		if home != "" {
			candidates = append(candidates, filepath.Join(home, ".fonts"), filepath.Join(home, ".local", "share", "fonts"))
		}
	}
	dirs := candidates[:0]
	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func libraryName() string {
	switch runtime.GOOS {
	case "windows":
		return "pdfium.dll"
	case "darwin":
		return "libpdfium.dylib"
	default:
		return "libpdfium.so"
	}
}

// findLibraryPath 按环境变量、可执行文件目录、当前目录向上查找 .deps。
func findLibraryPath() (string, error) {
	name := libraryName()
	if configured := strings.TrimSpace(os.Getenv("ZCODE_PDFIUM_PATH")); configured != "" {
		if info, err := os.Stat(configured); err == nil && info.IsDir() {
			candidate := filepath.Join(configured, name)
			if _, err := os.Stat(candidate); err == nil {
				return filepath.Abs(candidate)
			}
		}
		if _, err := os.Stat(configured); err == nil {
			return filepath.Abs(configured)
		}
		return "", fmt.Errorf("%w: ZCODE_PDFIUM_PATH 指向的文件不存在: %s", ports.ErrPDFEngineUnavailable, configured)
	}
	var roots []string
	if executable, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(executable))
	}
	if cwd, err := os.Getwd(); err == nil {
		roots = append(roots, cwd)
	}
	seen := map[string]struct{}{}
	for _, root := range roots {
		dir := root
		for depth := 0; depth < 8 && dir != ""; depth++ {
			if _, ok := seen[dir]; ok {
				break
			}
			seen[dir] = struct{}{}
			if candidate := filepath.Join(dir, name); fileExists(candidate) {
				return filepath.Abs(candidate)
			}
			if candidate := findVersionedPDFium(filepath.Join(dir, ".deps", "pdfium"), name); candidate != "" {
				return filepath.Abs(candidate)
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", fmt.Errorf("%w: 未找到 %s；请先运行 scripts/native/fetch-pdfium.sh", ports.ErrPDFEngineUnavailable, name)
}

func findVersionedPDFium(root, name string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	versions := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			versions = append(versions, entry.Name())
		}
	}
	sort.Slice(versions, func(i, j int) bool {
		a, aErr := strconv.Atoi(versions[i])
		b, bErr := strconv.Atoi(versions[j])
		if aErr == nil && bErr == nil {
			return a > b
		}
		return versions[i] > versions[j]
	})
	for _, version := range versions {
		for _, rel := range []string{filepath.Join("bin", name), name} {
			candidate := filepath.Join(root, version, rel)
			if fileExists(candidate) {
				return candidate
			}
		}
	}
	return ""
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func pdfiumError(code uintptr) error {
	switch code {
	case 0:
		return nil
	case 2:
		return errors.New("PDF 文件无法打开")
	case 3:
		return errors.New("PDF 文件损坏或格式无效")
	case 4:
		return errors.New("PDF 需要密码")
	case 5:
		return errors.New("PDF 使用了不支持的安全方案")
	case 6:
		return errors.New("PDF 页面不存在或内容损坏")
	default:
		return fmt.Errorf("PDF 引擎错误码 %d", code)
	}
}
