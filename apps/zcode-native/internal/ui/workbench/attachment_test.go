package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

func attachmentDraftScope(scope contracts.WorkspaceScope) contracts.DraftScope {
	return contracts.NewDraftScope(contracts.PaneWorkspaceScope{WorkspacePath: scope.WorkspacePath}, "")
}

func TestDraftAttachmentChipAndRemove(t *testing.T) {
	ctrl := app.NewAttachmentController(nil, nil, nil)
	defer ctrl.Close()
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.Attachments = ctrl
	})
	_ = view
	draftScope := attachmentDraftScope(scope)
	ctrl.AddPaths(draftScope, []string{"/tmp/nd14/a.txt"}, contracts.AttachmentSourceFile)
	tester.Frame()
	if !tester.HasText("a.txt") || !tester.HasText("就绪") {
		t.Fatalf("附件 chip 未显示: %v", tester.Texts())
	}
	if err := tester.Click("移除"); err != nil {
		t.Fatalf("点击移除失败: %v", err)
	}
	tester.Frame()
	if len(ctrl.Snapshot(draftScope)) != 0 {
		t.Fatal("移除后附件仍存在")
	}
}

func TestDraftAttachmentSendGateBlocksEnter(t *testing.T) {
	ctrl := app.NewAttachmentController(nil, nil, nil)
	defer ctrl.Close()
	var submitted []string
	_, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.Attachments = ctrl
		deps.SubmitDraft = func(draft contracts.ComposerDraft) error {
			submitted = append(submitted, draft.Text)
			return nil
		}
	})
	draftScope := attachmentDraftScope(scope)
	if _, err := ctrl.AddInline(draftScope, "a.png", "image/png", []byte("data")); err != nil {
		t.Fatalf("内联附件失败: %v", err)
	}
	tester.Frame()
	tester.Type("发送内容")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if len(submitted) != 0 {
		t.Fatalf("附件未就绪时不应发送: %v", submitted)
	}
	if !tester.HasText("附件尚未就绪") {
		t.Fatalf("应提示附件未就绪: %v", tester.Texts())
	}
}

func TestDraftAttachmentClipboardPasteShortcut(t *testing.T) {
	ctrl := app.NewAttachmentController(nil, nil, nil)
	defer ctrl.Close()
	_, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.Attachments = ctrl
		deps.ReadClipboard = func() ClipboardPayload {
			return ClipboardPayload{Paths: []string{"/tmp/nd14/paste.txt"}}
		}
	})
	tester.Key(ui.Cmd, ui.KeyV)
	tester.Frame()
	draftScope := attachmentDraftScope(scope)
	if items := ctrl.Snapshot(draftScope); len(items) != 1 || items[0].FileName != "paste.txt" {
		t.Fatalf("剪贴板文件未加入附件: %+v", items)
	}
}

func TestDraftAttachmentDropFiles(t *testing.T) {
	ctrl := app.NewAttachmentController(nil, nil, nil)
	defer ctrl.Close()
	_, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.Attachments = ctrl
	})
	bounds := draftInputBounds(tester)
	if len(bounds) == 0 {
		t.Fatal("找不到草稿输入")
	}
	box := bounds[0]
	if !tester.DropFiles(box.X+box.W/2, box.Y+box.H/2, "/tmp/nd14/drop.txt") {
		t.Fatal("草稿区未接收拖入文件")
	}
	tester.Frame()
	tester.Frame()
	draftScope := attachmentDraftScope(scope)
	if items := ctrl.Snapshot(draftScope); len(items) != 1 || items[0].FileName != "drop.txt" {
		t.Fatalf("拖入文件未加入附件: %+v", items)
	}
}
