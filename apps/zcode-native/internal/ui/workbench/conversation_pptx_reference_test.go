package workbench

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

func TestConversationPptxReferenceChipOpensSource(t *testing.T) {
	scope := contracts.WorkspaceScope{
		WorkspacePath:    "/tmp/nd27-reference",
		WorkspacePurpose: contracts.WorkspacePurposeProject,
	}
	deckPath := scope.WorkspacePath + "/deck.pptx"
	source := &fileBrowserTestSource{pdfs: map[string][]byte{deckPath: []byte("pptx")}}
	controller := app.NewSessionCommandController(nil, nil, nil)
	deps := testDeps()
	deps.Commands = controller
	deps.Shortcuts = app.NewShortcutControllerForPlatform(nil, false)
	preview := app.NewFilePreviewController(source, nil, nil, nil, nil)
	t.Cleanup(preview.Close)
	deps.Preview = preview
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatal(err)
	}
	view := New(deps)
	if !deps.Layout.BindDraftLeafSession(contracts.PrimaryPaneID,
		contracts.PaneWorkspaceScope{WorkspacePath: scope.WorkspacePath}, "s1") {
		t.Fatal("绑定会话失败")
	}
	fingerprint := "sha256:" + strings.Repeat("a", 64)
	payload := `[{"id":"ref-1","workspacePath":"` + scope.WorkspacePath + `","sourcePath":"` + deckPath + `",` +
		`"sourceTitle":"deck.pptx","slideIndex":1,"slidePart":"ppt/slides/slide2.xml","nodeId":"2",` +
		`"nodeName":"Title","nodeType":"shape","text":"第二页","bounds":{"x":0,"y":0,"width":120,"height":60},` +
		`"zIndex":0,"sourceFingerprint":"` + fingerprint + `","capturedAt":1}]`
	text := "请修改这个元素\n\n# Presentation element comments:\n\n" +
		"Each item below is an independent comment on one presentation element. " +
		"Treat every non-empty `comment` as the user's instruction for that element, process all of " +
		"them, and never apply one item's comment to another reference.\n\n```json\n" + payload + "\n```"
	textJSON, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	rows := nd17ConversationFrame(`{"rowId":1,"turnId":"t1","kind":"turnHeader","origin":"userInput",` +
		`"state":"completedSuccess"},{"rowId":2,"turnId":"t1","kind":"userInput","origin":"realUser",` +
		`"text":` + string(textJSON) + `}`)
	if !controller.IngestConversationFrame("s1", rows) {
		t.Fatal("会话帧未生效")
	}
	tester := ui.NewTester(view.Content, 1400, 2000)
	tester.Frame()
	if tester.HasText("# Presentation element comments:") {
		t.Fatal("引用尾块不应作为正文显示")
	}
	if err := tester.Click("演示元素 · deck.pptx · 第 2 页"); err != nil {
		t.Fatalf("引用 chip 不可点击: %v text=%v", err, tester.Texts())
	}
	tester.Frame()
	tabs := deps.Layout.SidePane(scope.Key()).Tabs
	found := false
	for _, tab := range tabs {
		if tab.SourceType == contracts.PreviewSourcePptx && tab.SourcePath == deckPath {
			found = true
		}
	}
	if !found {
		t.Fatalf("引用未打开 PPTX 侧栏标签: %+v", tabs)
	}
}
