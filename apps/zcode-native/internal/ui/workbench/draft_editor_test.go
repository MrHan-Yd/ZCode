package workbench

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

func TestDraftSelectionAndEmojiUndoRedo(t *testing.T) {
	var submitted string
	view, tester, _ := setupDraftView(t, func(deps *Deps) {
		deps.SubmitDraft = func(draft contracts.ComposerDraft) error {
			submitted = draft.Text
			return nil
		}
	})
	tester.Type("abc")
	tester.Frame()
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("中文😀")
	tester.Frame()
	if got := draftSnapshot(view.deps, contracts.WorkspaceScope{WorkspacePath: draftTestWorkspace}).Text; got != "中文😀" {
		t.Fatalf("全选替换应保留 emoji 与中文: %q", got)
	}
	tester.Command("undo")
	tester.Frame()
	if got := draftSnapshot(view.deps, contracts.WorkspaceScope{WorkspacePath: draftTestWorkspace}).Text; got != "abc" {
		t.Fatalf("撤销应恢复替换前文本: %q", got)
	}
	tester.Command("redo")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if submitted != "中文😀" {
		t.Fatalf("重做后发送内容错误: %q", submitted)
	}
}

func TestDraftPasteNormalizesAndRejectsOversize(t *testing.T) {
	view, tester, scope := setupDraftView(t, nil)
	tester.SetClipboard("line1\r\nline2")
	tester.Command("paste")
	tester.Frame()
	if got := draftSnapshot(view.deps, scope).Text; got != "line1\nline2" {
		t.Fatalf("粘贴应把 CRLF 规范为 LF: %q", got)
	}
	tester.SetClipboard(strings.Repeat("a", contracts.MaxDraftTextBytes+1))
	tester.Command("paste")
	if got := draftSnapshot(view.deps, scope).Text; got != "line1\nline2" {
		t.Fatalf("超限粘贴不应写入: %q", got)
	}
	if !tester.HasText("粘贴内容超过草稿上限") {
		t.Fatal("超限粘贴应显示提示")
	}
}

func TestDraftInputGrowsThenScrollsAtMaxLines(t *testing.T) {
	_, tester, _ := setupDraftView(t, nil)
	for i := 0; i < 5; i++ {
		tester.Type("line\n")
	}
	tester.Frame()
	five := draftInputBounds(tester)[0]
	for i := 0; i < 15; i++ {
		tester.Type("line\n")
	}
	tester.Frame()
	twenty := draftInputBounds(tester)[0]
	if twenty.H <= five.H {
		t.Fatalf("自动高度应随内容增长: 5 行 %v，20 行 %v", five.H, twenty.H)
	}
	for i := 0; i < 20; i++ {
		tester.Type("line\n")
	}
	tester.Frame()
	forty := draftInputBounds(tester)[0]
	if forty.H != twenty.H {
		t.Fatalf("超过最大行数后应滚动而不是继续增长: 20 行 %v，40 行 %v", twenty.H, forty.H)
	}
}
