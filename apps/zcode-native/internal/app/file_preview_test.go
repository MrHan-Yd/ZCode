package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

func TestFilePreviewLoadsTextAndBuildsView(t *testing.T) {
	source := &fakeFileBrowser{readTextFn: func(path string, offset, length int) (contracts.FileTextSlice, error) {
		if offset != 0 || length != contracts.FileViewerMaxTextBytes {
			t.Fatalf("默认读取参数 = offset %d length %d", offset, length)
		}
		return contracts.FileTextSlice{
			Path: path, Content: "package main\n\nfunc main() {}\n",
			BytesRead: 32, TotalBytes: 32, Truncated: false,
		}, nil
	}}
	controller := NewFilePreviewController(source, nil, nil, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	if !controller.Open(scope, "/w/main.go", 0) {
		t.Fatal("Open 失败")
	}
	waitFileTree(t, func() bool {
		return controller.View(scope.Key(), "/w/main.go").Loaded
	}, "预览加载")
	view := controller.View(scope.Key(), "/w/main.go")
	if view.Title != "main.go" || view.Language != "go" {
		t.Fatalf("view 元信息 = %+v", view)
	}
	if got := view.Slice.LineCount(); got != 3 {
		t.Fatalf("行数 = %d", got)
	}
	if len(view.Breadcrumbs) != 1 || view.Breadcrumbs[0] != "main.go" {
		t.Fatalf("breadcrumbs = %#v", view.Breadcrumbs)
	}
}

func TestFilePreviewBinaryAndTruncatedState(t *testing.T) {
	source := &fakeFileBrowser{readTextFn: func(path string, _, _ int) (contracts.FileTextSlice, error) {
		if strings.HasSuffix(path, "image.bin") {
			return contracts.FileTextSlice{Path: path, IsBinary: true, TotalBytes: 4096}, nil
		}
		return contracts.FileTextSlice{Path: path, Content: "head", TotalBytes: 900000, Truncated: true}, nil
	}}
	controller := NewFilePreviewController(source, nil, nil, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	controller.Open(scope, "/w/image.bin", 0)
	waitFileTree(t, func() bool { return controller.View(scope.Key(), "/w/image.bin").Loaded }, "二进制加载")
	if view := controller.View(scope.Key(), "/w/image.bin"); !view.Slice.IsBinary || view.Slice.LineCount() != 0 {
		t.Fatalf("二进制视图 = %+v", view)
	}
	controller.Open(scope, "/w/big.txt", 0)
	waitFileTree(t, func() bool { return controller.View(scope.Key(), "/w/big.txt").Loaded }, "大文件加载")
	if view := controller.View(scope.Key(), "/w/big.txt"); !view.Slice.Truncated {
		t.Fatalf("截断标记丢失: %+v", view)
	}
}

func TestFilePreviewSelectLinesAndClamp(t *testing.T) {
	source := &fakeFileBrowser{readTextFn: func(path string, _, _ int) (contracts.FileTextSlice, error) {
		return contracts.FileTextSlice{Path: path, Content: "one\ntwo\nthree\n"}, nil
	}}
	controller := NewFilePreviewController(source, nil, nil, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	controller.Open(scope, "/w/a.txt", 0)
	waitFileTree(t, func() bool { return controller.View(scope.Key(), "/w/a.txt").Loaded }, "加载")
	controller.SelectLines(scope.Key(), "/w/a.txt", 3, 1)
	view := controller.View(scope.Key(), "/w/a.txt")
	if view.SelectionStart != 1 || view.SelectionEnd != 3 {
		t.Fatalf("倒序选区应交换: %+v", view)
	}
	if got := view.SelectedCode(); got != "one\ntwo\nthree" {
		t.Fatalf("选中代码 = %q", got)
	}
	controller.SelectLines(scope.Key(), "/w/a.txt", 2, 99)
	view = controller.View(scope.Key(), "/w/a.txt")
	if view.SelectionEnd != 3 {
		t.Fatalf("越界行应裁剪: %+v", view)
	}
	controller.SelectLines(scope.Key(), "/w/a.txt", 0, 0)
	if controller.View(scope.Key(), "/w/a.txt").HasSelection() {
		t.Fatal("start<=0 应清空选区")
	}
}

func TestFilePreviewAddAndRemoveComment(t *testing.T) {
	source := &fakeFileBrowser{readTextFn: func(path string, _, _ int) (contracts.FileTextSlice, error) {
		return contracts.FileTextSlice{Path: path, Content: "alpha\nbeta\ngamma\n"}, nil
	}}
	controller := NewFilePreviewController(source, nil, nil, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	controller.Open(scope, "/w/a.go", 0)
	waitFileTree(t, func() bool { return controller.View(scope.Key(), "/w/a.go").Loaded }, "加载")
	if _, err := controller.AddComment(scope.Key(), "/w/a.go", "还没选区"); err == nil {
		t.Fatal("无选区时应拒绝评论")
	}
	controller.SelectLines(scope.Key(), "/w/a.go", 2, 3)
	comment, err := controller.AddComment(scope.Key(), "/w/a.go", "  需要确认  ")
	if err != nil {
		t.Fatalf("添加评论失败: %v", err)
	}
	if comment.SelectedText != "beta\ngamma" || comment.Comment != "需要确认" || comment.StartLine != 2 {
		t.Fatalf("评论 = %+v", comment)
	}
	// 同一内容重复添加只保留一条。
	if _, err := controller.AddComment(scope.Key(), "/w/a.go", "需要确认"); err != nil {
		t.Fatalf("重复添加不应报错: %v", err)
	}
	if comments := controller.View(scope.Key(), "/w/a.go").Comments; len(comments) != 1 {
		t.Fatalf("评论去重失败: %#v", comments)
	}
	if !controller.RemoveComment(scope.Key(), "/w/a.go", comment.ID) {
		t.Fatal("移除评论失败")
	}
	if comments := controller.View(scope.Key(), "/w/a.go").Comments; len(comments) != 0 {
		t.Fatalf("评论未移除: %#v", comments)
	}
}

func TestFilePreviewRejectsOversizedSelection(t *testing.T) {
	bigLine := strings.Repeat("x", 9000)
	source := &fakeFileBrowser{readTextFn: func(path string, _, _ int) (contracts.FileTextSlice, error) {
		return contracts.FileTextSlice{Path: path, Content: bigLine + "\n"}, nil
	}}
	controller := NewFilePreviewController(source, nil, nil, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	controller.Open(scope, "/w/big.go", 0)
	waitFileTree(t, func() bool { return controller.View(scope.Key(), "/w/big.go").Loaded }, "加载")
	controller.SelectLines(scope.Key(), "/w/big.go", 1, 1)
	if _, err := controller.AddComment(scope.Key(), "/w/big.go", "评论"); err == nil {
		t.Fatal("超过 8000 字符的选段应被拒绝")
	}
}

func TestFilePreviewDropsStaleReload(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	source := &fakeFileBrowser{readTextFn: func(path string, _, _ int) (contracts.FileTextSlice, error) {
		mu.Lock()
		calls++
		call := calls
		mu.Unlock()
		if call == 1 {
			close(firstStarted)
			<-releaseFirst
			return contracts.FileTextSlice{Path: path, Content: "old"}, nil
		}
		return contracts.FileTextSlice{Path: path, Content: "fresh"}, nil
	}}
	controller := NewFilePreviewController(source, nil, nil, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	controller.Open(scope, "/w/a.txt", 0)
	<-firstStarted
	controller.Reload(scope.Key(), "/w/a.txt")
	waitFileTree(t, func() bool {
		view := controller.View(scope.Key(), "/w/a.txt")
		return view.Loaded && view.Slice.Content == "fresh"
	}, "重载后的新内容")
	close(releaseFirst)
	time.Sleep(50 * time.Millisecond)
	if content := controller.View(scope.Key(), "/w/a.txt").Slice.Content; content != "fresh" {
		t.Fatalf("迟到读取不得覆盖新内容: %q", content)
	}
}

type fakeOpener struct {
	editorCalls []string
	revealCalls []string
	editors     []contracts.EditorInfo
	err         error
}

func (f *fakeOpener) InstalledEditors(context.Context) ([]contracts.EditorInfo, error) {
	return f.editors, f.err
}

func (f *fakeOpener) OpenInEditor(_ context.Context, editorID, path string) error {
	f.editorCalls = append(f.editorCalls, editorID+":"+path)
	return f.err
}

func (f *fakeOpener) RevealInFileSystem(_ context.Context, path string) error {
	f.revealCalls = append(f.revealCalls, path)
	return f.err
}

func TestFilePreviewDelegatesOpeners(t *testing.T) {
	opener := &fakeOpener{editors: []contracts.EditorInfo{{ID: "vscode", Name: "VS Code"}}}
	controller := NewFilePreviewController(&fakeFileBrowser{}, nil, nil, opener, nil)
	defer controller.Close()
	editors, err := controller.Editors(context.Background())
	if err != nil || len(editors) != 1 || editors[0].ID != "vscode" {
		t.Fatalf("editors = %#v err = %v", editors, err)
	}
	if err := controller.OpenInEditor(context.Background(), "vscode", "/w/a.go"); err != nil {
		t.Fatalf("打开编辑器失败: %v", err)
	}
	if err := controller.RevealInFileSystem(context.Background(), "/w/a.go"); err != nil {
		t.Fatalf("reveal 失败: %v", err)
	}
	if len(opener.editorCalls) != 1 || opener.editorCalls[0] != "vscode:/w/a.go" {
		t.Fatalf("editor 调用 = %#v", opener.editorCalls)
	}
	if len(opener.revealCalls) != 1 || opener.revealCalls[0] != "/w/a.go" {
		t.Fatalf("reveal 调用 = %#v", opener.revealCalls)
	}
}

type fakeMediaPreviewSource struct {
	mu       sync.Mutex
	prepare  func(path string, kind contracts.PreviewMediaKind) (contracts.MediaPreviewPreparation, error)
	released []string
}

func (f *fakeMediaPreviewSource) PrepareMediaPreview(_ context.Context, path string,
	kind contracts.PreviewMediaKind) (contracts.MediaPreviewPreparation, error) {
	f.mu.Lock()
	fn := f.prepare
	f.mu.Unlock()
	if fn == nil {
		return contracts.MediaPreviewPreparation{}, errors.New("no such file: " + path)
	}
	return fn(path, kind)
}

func (f *fakeMediaPreviewSource) ReleaseMediaPreview(_ context.Context, previewID string) error {
	f.mu.Lock()
	f.released = append(f.released, previewID)
	f.mu.Unlock()
	return nil
}

func (f *fakeMediaPreviewSource) releaseCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.released)
}

func TestFilePreviewRoutesImageByPath(t *testing.T) {
	source := &fakeFileBrowser{readMediaFn: func(path string, maxBytes int) (contracts.FileMediaPreview, error) {
		if maxBytes != 0 {
			t.Fatalf("图片预览默认上限应为 0，实际 %d", maxBytes)
		}
		return contracts.FileMediaPreview{
			Path: path, MediaType: "image/png", Data: []byte("png-bytes"), TotalBytes: 9,
		}, nil
	}}
	controller := NewFilePreviewController(source, nil, nil, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	controller.Open(scope, "/w/logo.png", 0)
	waitFileTree(t, func() bool { return controller.View(scope.Key(), "/w/logo.png").ImageLoaded }, "图片加载")
	view := controller.View(scope.Key(), "/w/logo.png")
	if view.SourceType != contracts.PreviewSourceImage {
		t.Fatalf("source = %q", view.SourceType)
	}
	if view.ImageMediaType != "image/png" || len(view.ImageData) != 9 || view.ImageTotalBytes != 9 {
		t.Fatalf("图片视图 = %+v", view)
	}
	if view.Loaded {
		t.Fatal("图片不应触发文本加载")
	}
}

func TestFilePreviewClassifiesImageErrors(t *testing.T) {
	cases := []struct {
		message string
		kind    contracts.PreviewErrorKind
	}{
		{"File is too large to preview: /w/big.png", contracts.PreviewErrorTooLarge},
		{"no such file: /w/missing.png", contracts.PreviewErrorMissing},
	}
	for _, testCase := range cases {
		source := &fakeFileBrowser{readMediaFn: func(string, int) (contracts.FileMediaPreview, error) {
			return contracts.FileMediaPreview{}, errors.New(testCase.message)
		}}
		controller := NewFilePreviewController(source, nil, nil, nil, nil)
		scope := fileTreeTestScope()
		controller.Open(scope, "/w/logo.png", 0)
		waitFileTree(t, func() bool { return controller.View(scope.Key(), "/w/logo.png").ImageError != "" }, "图片错误")
		view := controller.View(scope.Key(), "/w/logo.png")
		if view.ImageErrKind != testCase.kind {
			t.Fatalf("错误分类 = %q, want %q", view.ImageErrKind, testCase.kind)
		}
		controller.Close()
	}
}

func TestFilePreviewRoutesMediaAndRejectsRemote(t *testing.T) {
	media := &fakeMediaPreviewSource{prepare: func(path string, kind contracts.PreviewMediaKind) (contracts.MediaPreviewPreparation, error) {
		if kind != contracts.PreviewMediaVideo {
			t.Fatalf("媒体类别 = %q", kind)
		}
		return contracts.MediaPreviewPreparation{
			Kind: contracts.MediaPreviewLocalURL, MediaType: "video/mp4",
			Path: path, Size: 2048, URL: "zcode-media://x", PreviewID: "lease-1",
		}, nil
	}}
	source := &fakeFileBrowser{}
	controller := NewFilePreviewController(source, media, nil, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	controller.Open(scope, "/w/clip.mp4", 0)
	waitFileTree(t, func() bool { return controller.View(scope.Key(), "/w/clip.mp4").MediaReady }, "媒体准备")
	view := controller.View(scope.Key(), "/w/clip.mp4")
	if view.SourceType != contracts.PreviewSourceMedia || view.MediaKind != contracts.PreviewMediaVideo {
		t.Fatalf("媒体视图 = %+v", view)
	}
	if view.MediaPreparation.Kind != contracts.MediaPreviewLocalURL || view.MediaPreparation.Path != "/w/clip.mp4" {
		t.Fatalf("媒体准备 = %+v", view.MediaPreparation)
	}
	controller.CloseSource(scope.Key(), contracts.PreviewSourceMedia, "/w/clip.mp4")
	waitFileTree(t, func() bool { return media.releaseCount() == 1 }, "媒体租约释放")

	remote := &fakeMediaPreviewSource{prepare: func(string, contracts.PreviewMediaKind) (contracts.MediaPreviewPreparation, error) {
		return contracts.MediaPreviewPreparation{
			Kind: contracts.MediaPreviewHostRangeURL, MediaType: "video/mp4",
			URL: "https://example.invalid/x", PreviewID: "lease-2", URLExpiresAt: 1,
		}, nil
	}}
	remoteController := NewFilePreviewController(&fakeFileBrowser{}, remote, nil, nil, nil)
	defer remoteController.Close()
	remoteController.Open(scope, "/w/remote.mp4", 0)
	waitFileTree(t, func() bool { return remoteController.View(scope.Key(), "/w/remote.mp4").MediaError != "" }, "远端拒绝")
	remoteView := remoteController.View(scope.Key(), "/w/remote.mp4")
	if remoteView.MediaReady || remoteView.MediaErrKind != contracts.PreviewErrorUnsupported {
		t.Fatalf("远端媒体应明确失败: %+v", remoteView)
	}
}

func TestFilePreviewDropsLateImageAfterClose(t *testing.T) {
	gate := make(chan struct{})
	source := &fakeFileBrowser{readMediaFn: func(string, int) (contracts.FileMediaPreview, error) {
		<-gate
		return contracts.FileMediaPreview{Path: "/w/logo.png", MediaType: "image/png",
			Data: []byte("png"), TotalBytes: 3}, nil
	}}
	controller := NewFilePreviewController(source, nil, nil, nil, nil)
	defer controller.Close()
	scope := fileTreeTestScope()
	controller.Open(scope, "/w/logo.png", 0)
	controller.ClosePreview(scope.Key(), "/w/logo.png")
	close(gate)
	time.Sleep(20 * time.Millisecond)
	if view := controller.View(scope.Key(), "/w/logo.png"); view.Path != "" || view.ImageLoaded {
		t.Fatalf("关闭后不应写回迟到图片: %+v", view)
	}
}
