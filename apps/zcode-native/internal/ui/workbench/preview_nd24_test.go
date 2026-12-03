package workbench

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type testMediaPreviewSource struct {
	mu       sync.Mutex
	prepare  func(path string, kind contracts.PreviewMediaKind) (contracts.MediaPreviewPreparation, error)
	released []string
}

func (s *testMediaPreviewSource) PrepareMediaPreview(_ context.Context, path string,
	kind contracts.PreviewMediaKind) (contracts.MediaPreviewPreparation, error) {
	s.mu.Lock()
	fn := s.prepare
	s.mu.Unlock()
	if fn == nil {
		return contracts.MediaPreviewPreparation{}, errors.New("no such file: " + path)
	}
	return fn(path, kind)
}

func (s *testMediaPreviewSource) ReleaseMediaPreview(_ context.Context, previewID string) error {
	s.mu.Lock()
	s.released = append(s.released, previewID)
	s.mu.Unlock()
	return nil
}

type testMediaPlayer struct {
	kind     contracts.PreviewMediaKind
	playing  bool
	position time.Duration
	duration time.Duration
	volume   float64
	muted    bool
	closed   bool
	err      error
}

func (p *testMediaPlayer) Play()                   { p.playing = true }
func (p *testMediaPlayer) Pause()                  { p.playing = false }
func (p *testMediaPlayer) Playing() bool           { return p.playing }
func (p *testMediaPlayer) Position() time.Duration { return p.position }
func (p *testMediaPlayer) Duration() time.Duration { return p.duration }
func (p *testMediaPlayer) Seek(d time.Duration)    { p.position = d }
func (p *testMediaPlayer) SetVolume(v float64)     { p.volume = v }
func (p *testMediaPlayer) Volume() float64         { return p.volume }
func (p *testMediaPlayer) SetMuted(m bool)         { p.muted = m }
func (p *testMediaPlayer) Muted() bool             { return p.muted }
func (p *testMediaPlayer) Err() error              { return p.err }
func (p *testMediaPlayer) Size() (int, int)        { return 320, 180 }
func (p *testMediaPlayer) Close()                  { p.closed = true }
func (p *testMediaPlayer) VideoPlayer() *ui.VideoPlayer {
	return nil
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	picture := image.NewRGBA(image.Rect(0, 0, 4, 4))
	if err := png.Encode(&buffer, picture); err != nil {
		t.Fatalf("编码 PNG 失败: %v", err)
	}
	return buffer.Bytes()
}

func setupND24Preview(t *testing.T, media ports.MediaPreviewSource,
	configure func(*Deps)) (*View, *ui.Tester, contracts.WorkspaceScope, *fileBrowserTestSource, *app.FilePreviewController) {
	t.Helper()
	source := &fileBrowserTestSource{
		dirs:   map[string][]contracts.FileNode{},
		texts:  map[string]string{},
		images: map[string]contracts.FileMediaPreview{},
	}
	deps := testDeps()
	scope := contracts.WorkspaceScope{
		WorkspacePath:    draftTestWorkspace,
		WorkspacePurpose: contracts.WorkspacePurposeProject,
	}
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatalf("登记 workspace 失败: %v", err)
	}
	preview := app.NewFilePreviewController(source, media, nil, nil, nil)
	deps.Preview = preview
	if configure != nil {
		configure(&deps)
	}
	view := New(deps)
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	return view, tester, scope, source, preview
}

func TestPreviewOpensImageWithZoom(t *testing.T) {
	view, tester, scope, source, preview := setupND24Preview(t, nil, nil)
	defer preview.Close()
	path := scope.WorkspacePath + "/logo.png"
	source.images[path] = contracts.FileMediaPreview{
		Path: path, MediaType: "image/png", Data: testPNG(t), TotalBytes: 128,
	}
	view.openFilePreview(scope, path, 0)
	waitWorkbenchText(t, tester, "放大")
	tab := view.deps.Layout.SidePane(scope.Key()).Tabs[0]
	if tab.SourceType != contracts.PreviewSourceImage {
		t.Fatalf("tab source = %q", tab.SourceType)
	}
	if view.state.preview.images[tab.ID] == nil {
		t.Fatal("应建立图片解码缓存")
	}
	if err := tester.Click("放大"); err != nil {
		t.Fatalf("点击放大失败: %v", err)
	}
	tester.Frame()
	if zoom := view.state.preview.zoom[tab.ID]; zoom != 0.25 {
		t.Fatalf("缩放 = %v", zoom)
	}
	if err := tester.Click("适应"); err != nil {
		t.Fatalf("点击适应失败: %v", err)
	}
	tester.Frame()
	if zoom := view.state.preview.zoom[tab.ID]; zoom != 0 {
		t.Fatalf("适应后缩放 = %v", zoom)
	}
}

func TestPreviewImageDecodeFailure(t *testing.T) {
	view, tester, scope, source, preview := setupND24Preview(t, nil, nil)
	defer preview.Close()
	path := scope.WorkspacePath + "/broken.png"
	source.images[path] = contracts.FileMediaPreview{
		Path: path, MediaType: "image/png", Data: []byte("not-an-image"), TotalBytes: 12,
	}
	view.openFilePreview(scope, path, 0)
	waitWorkbenchText(t, tester, "图片解码失败")
}

func TestPreviewMarkdownPreviewAndSourceToggle(t *testing.T) {
	view, tester, scope, source, preview := setupND24Preview(t, nil, nil)
	defer preview.Close()
	path := scope.WorkspacePath + "/README.md"
	source.texts[path] = "# 标题\n\n正文\n"
	view.openFilePreview(scope, path, 0)
	waitWorkbenchText(t, tester, "标题")
	tab := view.deps.Layout.SidePane(scope.Key()).Tabs[0]
	if err := tester.Click("源码"); err != nil {
		t.Fatalf("切换源码失败: %v", err)
	}
	tester.Frame()
	if mode := view.state.preview.modes[tab.ID]; mode != 1 {
		t.Fatalf("源码模式 = %d", mode)
	}
	if err := tester.Click("预览"); err != nil {
		t.Fatalf("切换预览失败: %v", err)
	}
	tester.Frame()
	if mode := view.state.preview.modes[tab.ID]; mode != 0 {
		t.Fatalf("预览模式 = %d", mode)
	}
}

func TestPreviewMediaControlsAndFullscreen(t *testing.T) {
	path := draftTestWorkspace + "/clip.mp4"
	media := &testMediaPreviewSource{prepare: func(gotPath string, kind contracts.PreviewMediaKind) (contracts.MediaPreviewPreparation, error) {
		return contracts.MediaPreviewPreparation{
			Kind: contracts.MediaPreviewLocalURL, MediaType: "video/mp4",
			Path: gotPath, Size: 4096, URL: "zcode-media://clip",
		}, nil
	}}
	player := &testMediaPlayer{kind: contracts.PreviewMediaVideo, duration: 90 * time.Second, volume: 0.7}
	toggles := 0
	view, tester, scope, _, preview := setupND24Preview(t, media, func(deps *Deps) {
		deps.NewMediaPlayer = func(contracts.MediaPreviewPreparation, contracts.PreviewMediaKind) (MediaPlayer, error) {
			return player, nil
		}
		deps.ToggleFullscreen = func() { toggles++ }
	})
	defer preview.Close()
	view.openFilePreview(scope, path, 0)
	waitWorkbenchText(t, tester, "播放")
	tab := view.deps.Layout.SidePane(scope.Key()).Tabs[0]
	if err := tester.Click("播放"); err != nil {
		t.Fatalf("点击播放失败: %v", err)
	}
	tester.Frame()
	if !player.playing {
		t.Fatal("播放器应开始播放")
	}
	if err := tester.Click("暂停"); err != nil {
		t.Fatalf("点击暂停失败: %v", err)
	}
	tester.Frame()
	if player.playing {
		t.Fatal("播放器应暂停")
	}
	if err := tester.Click("全屏"); err != nil {
		t.Fatalf("点击全屏失败: %v", err)
	}
	tester.Frame()
	if !view.state.preview.immersive[tab.ID] || toggles != 1 {
		t.Fatalf("全屏状态 = %v, toggles = %d", view.state.preview.immersive[tab.ID], toggles)
	}
	if err := tester.Click("退出全屏"); err != nil {
		t.Fatalf("点击退出全屏失败: %v", err)
	}
	tester.Frame()
	if view.state.preview.immersive[tab.ID] || toggles != 2 {
		t.Fatalf("退出后 = %v, toggles = %d", view.state.preview.immersive[tab.ID], toggles)
	}
	view.closeSidePaneTab(scope.Key(), tab.ID, false)
	if !player.closed {
		t.Fatal("关闭标签应释放播放器")
	}
	if _, ok := view.state.preview.media[tab.ID]; ok {
		t.Fatal("关闭标签应移除媒体 runtime")
	}
}

func TestPreviewRoutesPendingSources(t *testing.T) {
	view, tester, scope, _, preview := setupND24Preview(t, nil, nil)
	defer preview.Close()
	// ND25 已实现 PDF；未注入引擎时给出明确的不可用状态，而不是占位文案。
	view.openFilePreview(scope, scope.WorkspacePath+"/doc.pdf", 0)
	waitWorkbenchText(t, tester, "该文件不支持此预览。")
	view.openFilePreview(scope, scope.WorkspacePath+"/deck.pptx", 0)
	waitWorkbenchText(t, tester, "PPTX 预览、元素引用与导出随 ND27。")
}

func TestPreviewSVGImageRenders(t *testing.T) {
	view, tester, scope, source, preview := setupND24Preview(t, nil, nil)
	defer preview.Close()
	path := scope.WorkspacePath + "/logo.svg"
	source.images[path] = contracts.FileMediaPreview{
		Path: path, MediaType: "image/svg+xml", TotalBytes: 64,
		Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`),
	}
	view.openFilePreview(scope, path, 0)
	waitWorkbenchText(t, tester, "缩放")
	if tester.HasText("图片解码失败") {
		t.Fatal("SVG 不应解码失败")
	}
	tab := view.deps.Layout.SidePane(scope.Key()).Tabs[0]
	runtime := view.previewImageRuntime(tab.ID, preview.ViewSource(scope.Key(),
		contracts.PreviewSourceImage, path))
	if runtime.err != "" || runtime.source == nil {
		t.Fatalf("SVG runtime = %+v", runtime)
	}
}

func TestPreviewCodeWrapAndFontSize(t *testing.T) {
	view, tester, scope, source, preview := setupND24Preview(t, nil, nil)
	defer preview.Close()
	path := scope.WorkspacePath + "/main.go"
	source.texts[path] = "package main\n\nfunc main() {}\n"
	view.openFilePreview(scope, path, 0)
	waitWorkbenchText(t, tester, "换行")
	// 异步加载完成后先稳定一帧，避免用标签刚出现时的旧坐标点击。
	tester.Frame()
	tab := view.deps.Layout.SidePane(scope.Key()).Tabs[0]
	if err := tester.Click("换行"); err != nil {
		t.Fatalf("点击换行失败: %v", err)
	}
	tester.Frame()
	if !view.state.preview.wrap[tab.ID] {
		t.Fatal("wrap 应打开")
	}
	if err := tester.Click("字号+"); err != nil {
		t.Fatalf("点击字号+失败: %v", err)
	}
	tester.Frame()
	if size := view.previewFontSize(tab.ID); size != 15 {
		t.Fatalf("字号 = %d", size)
	}
}
