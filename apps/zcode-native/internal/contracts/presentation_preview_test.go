package contracts

import (
	"strings"
	"testing"
)

func pptxTestModel() PptxModel {
	return PptxModel{
		Width: 960, Height: 540,
		Pages: []PptxPageInfo{
			{Index: 0, SlidePart: "ppt/slides/slide1.xml", Elements: []PptxElement{
				{SlideIndex: 0, SlidePart: "ppt/slides/slide1.xml", NodeID: "2", NodeName: "Title",
					NodeType: PptxElementShape, Text: "标题", Bounds: PptxBounds{X: 10, Y: 20, Width: 200, Height: 40}, ZIndex: 0},
				{SlideIndex: 0, SlidePart: "ppt/slides/slide1.xml", NodeID: "3", NodeName: "Table",
					NodeType: PptxElementTable, Bounds: PptxBounds{X: 10, Y: 80, Width: 200, Height: 100}, ZIndex: 1},
				{SlideIndex: 0, SlidePart: "ppt/slides/slide1.xml", NodeID: "3", NodeName: "Table",
					NodeType: PptxElementTableCell, Text: "A1", Bounds: PptxBounds{X: 10, Y: 80, Width: 100, Height: 50},
					ZIndex: 1, RowIndex: 0, CellIndex: 0},
			}},
			{Index: 1, SlidePart: "ppt/slides/slide2.xml", Hidden: true, Elements: []PptxElement{
				{SlideIndex: 1, SlidePart: "ppt/slides/slide2.xml", NodeID: "2", NodeName: "Title",
					NodeType: PptxElementShape, Text: "第二页", Bounds: PptxBounds{X: 0, Y: 0, Width: 100, Height: 20}, ZIndex: 0},
			}},
		},
	}
}

func TestPptxModelValidatesPagesAndElements(t *testing.T) {
	model := pptxTestModel()
	if err := model.Validate(); err != nil {
		t.Fatalf("合法模型被拒绝: %v", err)
	}
	bad := model
	bad.Pages = append([]PptxPageInfo(nil), model.Pages...)
	bad.Pages[1] = model.Pages[1]
	bad.Pages[1].Index = 0
	if err := bad.Validate(); err == nil {
		t.Fatal("页顺序错误未被拒绝")
	}
	element := model.Pages[0].Elements[0]
	element.SlideIndex = 9
	if err := element.Validate(0); err == nil {
		t.Fatal("元素页索引不一致未被拒绝")
	}
	element = model.Pages[0].Elements[2]
	element.RowIndex = -1
	if err := element.Validate(0); err == nil {
		t.Fatal("表格单元格缺少行列未被拒绝")
	}
	element = model.Pages[0].Elements[0]
	element.Bounds.Width = -1
	if err := element.Validate(0); err == nil {
		t.Fatal("负宽高未被拒绝")
	}
	element = model.Pages[0].Elements[0]
	element.SlidePart = "ppt/notes/notes1.xml"
	if err := element.Validate(0); err == nil {
		t.Fatal("非幻灯片部件未被拒绝")
	}
}

func TestPptxRenderValidatesBitmapCharsAndLinks(t *testing.T) {
	index := 1
	render := PptxPageRender{
		Index: 0, Width: 100, Height: 50, Scale: 1, PNG: []byte{1},
		Chars: []PDFCharBox{{Rune: 'a', Left: 0, Top: 0, Right: 4, Bottom: 8}},
		Links: []PptxLink{{Left: 0, Top: 0, Right: 10, Bottom: 10, TargetSlide: &index}},
	}
	if err := render.Validate(); err != nil {
		t.Fatalf("合法渲染被拒绝: %v", err)
	}
	render.Links[0].Href = "https://example.com"
	if err := render.Validate(); err == nil {
		t.Fatal("链接目标二义未被拒绝")
	}
	render.Links[0].Href = ""
	render.Links[0].TargetSlide = nil
	if err := render.Validate(); err == nil {
		t.Fatal("空链接目标未被拒绝")
	}
	render.Links[0].Href = "javascript:alert(1)"
	if err := render.Validate(); err == nil {
		t.Fatal("危险 scheme 未被拒绝")
	}
	render.Links = nil
	render.Width = PptxMaxRenderSide + 1
	if err := render.Validate(); err == nil {
		t.Fatal("超限位图未被拒绝")
	}
}

func TestPptxZoomAndPageClamp(t *testing.T) {
	cases := map[int]int{-10: 25, 10: 25, 100: 100, 300: 300, 1000: 300}
	for input, want := range cases {
		if got := ClampPptxZoomPercent(input); got != want {
			t.Fatalf("zoom %d => %d, want %d", input, got, want)
		}
	}
	if got := ClampPptxPageNumber(0, 5); got != 1 {
		t.Fatalf("page 0 => %d", got)
	}
	if got := ClampPptxPageNumber(9, 5); got != 5 {
		t.Fatalf("page 9 => %d", got)
	}
	if got := ClampPptxPageNumber(3, 0); got != 1 {
		t.Fatalf("empty page => %d", got)
	}
}

func TestPptxPixelScaleHonorsCaps(t *testing.T) {
	if got := PptxPixelScale(100, 960, 540); got != 2 {
		t.Fatalf("100%% scale = %v", got)
	}
	got := PptxPixelScale(300, 8000, 4500)
	if got <= 0 || 8000*got > PptxMaxRenderSide+0.001 {
		t.Fatalf("超限页面未收敛: %v", got)
	}
}

func TestPptxElementHitTestPrefersCellsAndZIndex(t *testing.T) {
	elements := []PptxElement{
		{NodeID: "a", NodeType: PptxElementShape, Bounds: PptxBounds{X: 0, Y: 0, Width: 100, Height: 100}, ZIndex: 0},
		{NodeID: "b", NodeType: PptxElementShape, Bounds: PptxBounds{X: 0, Y: 0, Width: 100, Height: 100}, ZIndex: 3},
		{NodeID: "cell", NodeType: PptxElementTableCell, Bounds: PptxBounds{X: 0, Y: 0, Width: 50, Height: 50}, ZIndex: 1, RowIndex: 0, CellIndex: 0},
	}
	hit, ok := PptxElementAt(elements, 10, 10)
	if !ok || hit.NodeID != "cell" {
		t.Fatalf("未优先命中表格单元格: %#v", hit)
	}
	hit, ok = PptxElementAt(elements, 80, 80)
	if !ok || hit.NodeID != "b" {
		t.Fatalf("未按层级命中: %#v", hit)
	}
	if _, ok := PptxElementAt(elements, 200, 200); ok {
		t.Fatal("界外点命中")
	}
}

func TestPptxLinkHitAndSanitize(t *testing.T) {
	index := 2
	links := []PptxLink{
		{Left: 0, Top: 0, Right: 10, Bottom: 10, Href: "https://example.com"},
		{Left: 0, Top: 0, Right: 10, Bottom: 10, TargetSlide: &index},
	}
	link, ok := PptxLinkAt(links, 5, 5)
	if !ok || link.TargetSlide == nil || *link.TargetSlide != 2 {
		t.Fatalf("后绘制链接未优先: %#v", link)
	}
	if links[0].IsExternal() != true || links[1].IsExternal() != false {
		t.Fatal("外链判定错误")
	}
	if SanitizeOfficeHref("file:///etc/passwd") != "" {
		t.Fatal("本地协议未被拒绝")
	}
}

func TestPptxReferenceSerializationRoundTrip(t *testing.T) {
	scope := ReferenceScope{WorkspacePath: "/w", RemoteSessionID: "remote"}
	element := pptxTestModel().Pages[0].Elements[0]
	reference, err := NewPptxElementReference(scope, PptxElementReferenceInput{
		SourcePath: "/w/deck.pptx", SourceTitle: "deck.pptx",
		SourceFingerprint: "sha256:" + strings.Repeat("a", 64),
		Element:           element, SelectedText: "标", Comment: "改标题",
	})
	if err != nil {
		t.Fatal(err)
	}
	block := BuildPromptWithContextReferences("正文", []DraftReference{reference})
	for _, want := range []string{"# Presentation element comments:", "slidePart", "nodeType", "sourceFingerprint", "bounds", "改标题"} {
		if !strings.Contains(block, want) {
			t.Fatalf("尾块缺少 %q:\n%s", want, block)
		}
	}
	visible, parsed := ParseContextReferenceBlocks(block, scope)
	if visible != "正文" || len(parsed) != 1 {
		t.Fatalf("解析失败 visible=%q refs=%d", visible, len(parsed))
	}
	if parsed[0].Context.ElementID != element.NodeID || parsed[0].Context.SourceFingerprint != reference.Context.SourceFingerprint {
		t.Fatalf("往返丢失元素身份: %#v", parsed[0].Context)
	}
	if parsed[0].Context.BoundsX != element.Bounds.X || parsed[0].Context.NodeType != string(element.NodeType) {
		t.Fatalf("往返丢失几何/类型: %#v", parsed[0].Context)
	}
}
