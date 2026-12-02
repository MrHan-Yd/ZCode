package contracts

import "testing"

func TestInferPreviewSourceType(t *testing.T) {
	cases := []struct {
		path string
		want PreviewSourceType
	}{
		{"", PreviewSourceFile},
		{"/w/a.go", PreviewSourceFile},
		{"/w/a.md", PreviewSourceFile},
		{"/w/a.png", PreviewSourceImage},
		{"/w/a.PNG", PreviewSourceImage},
		{"/w/logo.svg", PreviewSourceImage},
		{"/w/clip.mp4", PreviewSourceMedia},
		{"/w/voice.MP3", PreviewSourceMedia},
		{"/w/doc.pdf", PreviewSourcePDF},
		{"/w/deck.PPTX", PreviewSourcePptx},
	}
	for _, testCase := range cases {
		if got := InferPreviewSourceType(testCase.path); got != testCase.want {
			t.Fatalf("InferPreviewSourceType(%q) = %q, want %q", testCase.path, got, testCase.want)
		}
	}
}

func TestResolvePreviewSourceTypePrefersExplicit(t *testing.T) {
	if got := ResolvePreviewSourceType(PreviewSourceText, "/w/a.png"); got != PreviewSourceText {
		t.Fatalf("显式 text 应优先: %q", got)
	}
	if got := ResolvePreviewSourceType(PreviewSourceFile, "/w/a.png"); got != PreviewSourceImage {
		t.Fatalf("file 应按路径提升为 image: %q", got)
	}
	if got := ResolvePreviewSourceType("bogus", "/w/a.mp4"); got != PreviewSourceMedia {
		t.Fatalf("非法显式类型应回退路径推断: %q", got)
	}
}

func TestPreviewPathHelpers(t *testing.T) {
	if !IsMarkdownPreviewPath("/w/README.MD") || IsMarkdownPreviewPath("/w/a.txt") {
		t.Fatal("Markdown 判定错误")
	}
	if !IsSVGPreviewPath("/w/a.SVG") || IsSVGPreviewPath("/w/a.png") {
		t.Fatal("SVG 判定错误")
	}
	if !IsPDFPreviewPath("/w/a.pdf") || !IsPptxPreviewPath("/w/a.pptx") {
		t.Fatal("PDF/PPTX 判定错误")
	}
	if InferImagePreviewMediaType("/w/a.jpeg") != "image/jpeg" ||
		InferImagePreviewMediaType("/w/a.svg") != "image/svg+xml" ||
		InferImagePreviewMediaType("/w/a.bin") != "" {
		t.Fatal("图片 MIME 推断错误")
	}
}

func TestInferMediaPreviewFormat(t *testing.T) {
	cases := []struct {
		path string
		kind PreviewMediaKind
		mime string
		ok   bool
	}{
		{"/w/a.mp4", PreviewMediaVideo, "video/mp4", true},
		{"/w/a.MOV", PreviewMediaVideo, "video/quicktime", true},
		{"/w/a.webm", PreviewMediaVideo, "video/webm", true},
		{"/w/a.m4v", PreviewMediaVideo, "video/x-m4v", true},
		{"/w/a.mp3", PreviewMediaAudio, "audio/mpeg", true},
		{"/w/a.WAV", PreviewMediaAudio, "audio/wav", true},
		{"/w/a.opus", PreviewMediaAudio, "audio/opus", true},
		{"/w/a.txt", "", "", false},
	}
	for _, testCase := range cases {
		kind, mime, ok := InferMediaPreviewFormat(testCase.path)
		if kind != testCase.kind || mime != testCase.mime || ok != testCase.ok {
			t.Fatalf("InferMediaPreviewFormat(%q) = %q/%q/%v", testCase.path, kind, mime, ok)
		}
	}
}

func TestPreviewSourceClassification(t *testing.T) {
	for _, sourceType := range []PreviewSourceType{PreviewSourceFile, PreviewSourceCodeReview, PreviewSourceText} {
		if !IsTextualPreviewSource(sourceType) {
			t.Fatalf("%q 应走文本加载", sourceType)
		}
	}
	for _, sourceType := range []PreviewSourceType{PreviewSourceImage, PreviewSourceMedia, PreviewSourcePDF,
		PreviewSourcePptx, PreviewSourcePatch, PreviewSourceMultiFileDiff} {
		if IsTextualPreviewSource(sourceType) {
			t.Fatalf("%q 不应从磁盘读取文本", sourceType)
		}
	}
	if !IsPendingPreviewSource(PreviewSourcePDF) || !IsPendingPreviewSource(PreviewSourcePptx) ||
		IsPendingPreviewSource(PreviewSourceFile) {
		t.Fatal("后续任务判别错误")
	}
}

func TestMediaPreviewPreparationValidate(t *testing.T) {
	valid := []MediaPreviewPreparation{
		{Kind: MediaPreviewLocalURL, MediaType: "video/mp4", Path: "/w/a.mp4", Size: 2},
		{Kind: MediaPreviewHostRangeURL, MediaType: "video/mp4", URL: "https://x", PreviewID: "p", URLExpiresAt: 1},
		{Kind: MediaPreviewInline, MediaType: "audio/mpeg", Data: []byte("a"), Size: 1},
	}
	for _, preparation := range valid {
		if err := preparation.Validate(); err != nil {
			t.Fatalf("有效准备被拒绝: %+v, %v", preparation, err)
		}
	}
	invalid := []MediaPreviewPreparation{
		{Kind: "remote", MediaType: "video/mp4"},
		{Kind: MediaPreviewLocalURL, MediaType: "", Path: "/w/a.mp4"},
		{Kind: MediaPreviewLocalURL, MediaType: "video/mp4"},
		{Kind: MediaPreviewHostRangeURL, MediaType: "video/mp4", PreviewID: "p", URL: "https://x"},
		{Kind: MediaPreviewInline, MediaType: "audio/mpeg"},
		{Kind: MediaPreviewInline, MediaType: "audio/mpeg", Data: []byte("a"), Size: -1},
	}
	for _, preparation := range invalid {
		if err := preparation.Validate(); err == nil {
			t.Fatalf("无效准备应被拒绝: %+v", preparation)
		}
	}
}

func TestFileMediaPreviewValidate(t *testing.T) {
	valid := FileMediaPreview{Path: "/w/a.png", MediaType: "image/png", Data: []byte("png"), TotalBytes: 3}
	if err := valid.Validate(); err != nil {
		t.Fatalf("有效图片预览被拒绝: %v", err)
	}
	for _, invalid := range []FileMediaPreview{
		{MediaType: "image/png", Data: []byte("png"), TotalBytes: 3},
		{Path: "/w/a.png", Data: []byte("png"), TotalBytes: 3},
		{Path: "/w/a.png", MediaType: "image/png", TotalBytes: 3},
		{Path: "/w/a.png", MediaType: "image/png", Data: []byte("png"), TotalBytes: 2},
	} {
		if err := invalid.Validate(); err == nil {
			t.Fatalf("无效图片预览应被拒绝: %+v", invalid)
		}
	}
}

func TestClassifyPreviewError(t *testing.T) {
	cases := []struct {
		message string
		want    PreviewErrorKind
	}{
		{"no such file: /w/a.png", PreviewErrorMissing},
		{"File is too large to preview: /w/a.png", PreviewErrorTooLarge},
		{"Unsupported media preview format", PreviewErrorUnsupported},
		{"boom", PreviewErrorFailed},
		{"", PreviewErrorNone},
	}
	for _, testCase := range cases {
		var err error
		if testCase.message != "" {
			err = &staticError{message: testCase.message}
		}
		if got := ClassifyPreviewError(err); got != testCase.want {
			t.Fatalf("ClassifyPreviewError(%q) = %q, want %q", testCase.message, got, testCase.want)
		}
	}
}

type staticError struct{ message string }

func (e *staticError) Error() string { return e.message }
