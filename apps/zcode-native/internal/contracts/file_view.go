package contracts

// 本文件是 ND21 文件树与预览的 UI 投影；不持有写入路径。

// FileTreeView 是一个 workspace 的文件视图快照。
type FileTreeView struct {
	RootPath     string
	RootLoading  bool
	RootError    string
	Rows         []FileTreeRow
	Selected     string
	SearchQuery  string
	SearchRows   []FileTreeRow
	Searching    bool
	SearchError  string
	OnlyChanged  bool
	GitAvailable bool
	GitLoading   bool
	GitError     string
	GitRevision  uint64
}

// FilePreviewView 是一个文件的只读预览快照。
type FilePreviewView struct {
	Path         string
	Title        string
	Language     string
	RelativePath string
	Breadcrumbs  []string
	Slice        FileTextSlice
	Loaded       bool
	Loading      bool
	Error        string
	ErrorKind    PreviewErrorKind
	LineAnchor   int
	// SourceType 是 ND24 路由后的来源判别；图片/媒体不填充文本切片。
	SourceType PreviewSourceType
	// 图片状态：ImageVersion 随每次重新加载推进，UI 据此失效解码缓存。
	ImageLoaded     bool
	ImageLoading    bool
	ImageError      string
	ImageErrKind    PreviewErrorKind
	ImageMediaType  string
	ImageTotalBytes int64
	ImageVersion    uint64
	ImageData       []byte
	// 媒体状态：MediaPreparation 只保存 Host 返回的授权路径或字节。
	MediaKind        PreviewMediaKind
	MediaReady       bool
	MediaLoading     bool
	MediaError       string
	MediaErrKind     PreviewErrorKind
	MediaVersion     uint64
	MediaPreparation MediaPreviewPreparation
	// SelectionStart/End 是 1-based 闭区间；0 表示未选择。
	SelectionStart int
	SelectionEnd   int
	Comments       []CodeComment
	// ND25 PDF：页信息、位图、字符框与链接；位图版本随每次渲染推进。
	PDFLoading       bool
	PDFReady         bool
	PDFError         string
	PDFErrKind       PreviewErrorKind
	PDFVersion       uint64
	PDFPageCount     int
	PDFPage          int
	PDFZoom          float64
	PDFPageInfo      PDFPageInfo
	PDFRendering     bool
	PDFRenderError   string
	PDFBitmap        PDFPageBitmap
	PDFBitmapVersion uint64
	PDFText          PDFTextPage
	PDFTextError     string
	PDFLinks         []PDFLink
	PDFLinkError     string
	Office           OfficePreviewView
	Presentation     PptxPreviewView
}

// IsImage 判断快照是否走图片渲染。
func (v FilePreviewView) IsImage() bool {
	return v.SourceType == PreviewSourceImage
}

// IsMedia 判断快照是否走媒体渲染。
func (v FilePreviewView) IsMedia() bool {
	return v.SourceType == PreviewSourceMedia
}

// HasSelection 判断当前是否选中了行范围。
func (v FilePreviewView) HasSelection() bool {
	return v.SelectionStart > 0 && v.SelectionEnd >= v.SelectionStart
}

// SelectedCode 返回选中行的文本；越界行被忽略。
func (v FilePreviewView) SelectedCode() string {
	if !v.HasSelection() || v.Slice.IsBinary {
		return ""
	}
	lines := v.Slice.Lines()
	start := v.SelectionStart - 1
	end := v.SelectionEnd
	if start < 0 {
		start = 0
	}
	if end > len(lines) {
		end = len(lines)
	}
	if start >= end {
		return ""
	}
	joined := ""
	for index := start; index < end; index++ {
		if index > start {
			joined += "\n"
		}
		joined += lines[index]
	}
	return joined
}
