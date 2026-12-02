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
	LineAnchor   int
	// SelectionStart/End 是 1-based 闭区间；0 表示未选择。
	SelectionStart int
	SelectionEnd   int
	Comments       []CodeComment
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
