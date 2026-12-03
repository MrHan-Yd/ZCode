package contracts

type OfficePageRender struct {
	Index  int    `json:"index"`
	PNG    []byte `json:"png"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type OfficePreviewView struct {
	Loading      bool
	Ready        bool
	Error        string
	ErrorKind    PreviewErrorKind
	Version      uint64
	Model        OfficeModel
	ActiveSheet  int
	Sheet        *OfficeSheet
	SheetLoading bool
	SheetError   string
	PageRenders  map[int]OfficePageRender
	PageErrors   map[int]string
}
