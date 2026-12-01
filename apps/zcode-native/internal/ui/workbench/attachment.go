package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// 本文件是 ND14 composer 附件界面：附件入口、chip、拖放、粘贴路由与发送门禁。
// 状态与上传归 app.AttachmentController；视图只读快照并调用动作。

// ClipboardPayload 是平台剪贴板中与附件相关的部分。
type ClipboardPayload struct {
	Paths     []string
	Image     []byte
	ImageMIME string
}

type attachmentViewState struct {
	error    string
	dragOver bool
}

// attachmentToolbar 渲染附件入口与数量。
func (v *View) attachmentToolbar(c *ui.Context, palette theme.Palette, scope contracts.DraftScope) {
	if v.deps.Attachments == nil {
		return
	}
	items := v.deps.Attachments.Snapshot(scope)
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		if controls.Button(c, controls.ButtonOptions{
			Label: "附件", Name: "添加附件", Tooltip: "选择文件作为附件",
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.pickAttachments(scope)
		}
		ui.Column(c).Fill()
		ui.Text(c, fmt.Sprintf("%d/%d", len(items), contracts.MaxChatAttachments)).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
	})
}

// pickAttachments 打开原生多选文件框；选择与上传不在 UI 线程阻塞。
func (v *View) pickAttachments(scope contracts.DraftScope) {
	if v.deps.Attachments == nil || v.deps.OpenFiles == nil {
		return
	}
	go func() {
		paths, ok := v.deps.OpenFiles()
		if !ok || len(paths) == 0 {
			return
		}
		v.deps.Attachments.AddPaths(scope, paths, contracts.AttachmentSourceFile)
	}()
}

// attachmentChips 渲染当前 scope 的附件；支持失败重试与移除。
func (v *View) attachmentChips(c *ui.Context, palette theme.Palette, scope contracts.DraftScope) {
	if v.deps.Attachments == nil {
		return
	}
	items := v.deps.Attachments.Snapshot(scope)
	if len(items) == 0 {
		if v.state.attachment.error != "" {
			v.hint(c, palette, v.state.attachment.error)
		}
		return
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		v.sectionTitle(c, palette, "附件")
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: "全部移除", Name: "移除全部附件",
			ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			v.deps.Attachments.Clear(scope, nil)
			v.state.attachment.error = ""
		}
	})
	for _, item := range items {
		v.attachmentRow(c, palette, scope, item)
	}
	if v.state.attachment.error != "" {
		v.hint(c, palette, v.state.attachment.error)
	}
}

func (v *View) attachmentRow(c *ui.Context, palette theme.Palette, scope contracts.DraftScope, item app.AttachmentItem) {
	label := item.FileName
	if size := attachmentSizeLabel(item.SizeBytes); size != "" {
		label += " · " + size
	}
	label += " · " + attachmentStatusLabel(item)
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		ui.Text(c, label).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle)).
			Tooltip(attachmentDescription(item))
		ui.Column(c).Fill()
		if item.Status == app.AttachmentStatusFailed &&
			item.ReferenceOwnership == app.AttachmentOwnershipComposer {
			if controls.Button(c, controls.ButtonOptions{
				Label: "重试", Name: "重试附件 " + item.FileName,
				ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				v.deps.Attachments.Retry(scope, item.ID)
			}
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "移除", Name: "移除附件 " + item.FileName,
			ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			v.deps.Attachments.Remove(scope, item.ID)
		}
	})
	if item.Error != "" {
		v.hint(c, palette, item.Error)
	}
}

func attachmentDescription(item app.AttachmentItem) string {
	parts := []string{item.MIMEType, string(item.ReferenceOwnership)}
	if item.LocalZeroCopy {
		parts = append(parts, "zero-copy")
	}
	if item.Ref != nil {
		parts = append(parts, item.Ref.Ref)
	}
	return strings.Join(parts, " · ")
}

func attachmentStatusLabel(item app.AttachmentItem) string {
	switch item.Status {
	case app.AttachmentStatusWaitingSession:
		return "等待会话"
	case app.AttachmentStatusQueued:
		return "排队中"
	case app.AttachmentStatusUploading:
		return fmt.Sprintf("上传中 %d%%", item.Progress)
	case app.AttachmentStatusCommitting:
		return "正在提交"
	case app.AttachmentStatusReady:
		return "就绪"
	case app.AttachmentStatusFailed:
		return "失败"
	default:
		return string(item.Status)
	}
}

func attachmentSizeLabel(sizeBytes int64) string {
	if sizeBytes <= 0 {
		return ""
	}
	mib := float64(sizeBytes) / (1024 * 1024)
	if mib >= 1 {
		return fmt.Sprintf("%.1f MB", mib)
	}
	return fmt.Sprintf("%d KB", (sizeBytes+1023)/1024)
}

// attachmentPasteShortcut 在 Ctrl/Cmd+V 时优先读取剪贴板文件与图片。
//
// 只有纯文本时返回 false，让编辑器走正常粘贴与 OnPaste 长文本规则。
func (v *View) attachmentPasteShortcut(scope contracts.DraftScope, event ui.InputEvent) bool {
	if v.deps.Attachments == nil || v.deps.ReadClipboard == nil {
		return false
	}
	if event.Kind != ui.InputKeyDown || event.Repeat || event.Key != ui.KeyV || event.Mods != ui.Cmd {
		return false
	}
	payload := v.deps.ReadClipboard()
	if len(payload.Paths) > 0 {
		if _, limited := v.deps.Attachments.AddPaths(scope, payload.Paths, contracts.AttachmentSourceFile); limited {
			v.state.attachment.error = fmt.Sprintf("最多添加 %d 个附件", contracts.MaxChatAttachments)
		}
		return true
	}
	if len(payload.Image) > 0 {
		if err := v.deps.Attachments.AddClipboardImage(scope, payload.Image, payload.ImageMIME); err != nil {
			v.state.attachment.error = err.Error()
		}
		return true
	}
	return false
}

// attachmentPasteText 处理长文本粘贴：达到阈值时落为临时文件附件。
func (v *View) attachmentPasteText(scope contracts.DraftScope, text string) bool {
	if v.deps.Attachments == nil || !contracts.ShouldCreateClipboardTextAttachment(text) {
		return false
	}
	if err := v.deps.Attachments.AddClipboardText(scope, text); err != nil {
		v.state.attachment.error = err.Error()
		return false
	}
	v.state.attachment.error = ""
	return true
}

// attachmentSendGate 是发送前门禁；未就绪时保留草稿。
func (v *View) attachmentSendGate(scope contracts.DraftScope) bool {
	if v.deps.Attachments == nil {
		return true
	}
	if _, ok := v.deps.Attachments.PrepareForSend(scope); !ok {
		v.state.attachment.error = "附件尚未就绪，等待上传完成后再发送"
		return false
	}
	v.state.attachment.error = ""
	return true
}

// attachmentIDs 收集当前附件 id；发送成功后按此清空。
func (v *View) attachmentIDs(scope contracts.DraftScope) []string {
	if v.deps.Attachments == nil {
		return nil
	}
	items := v.deps.Attachments.Snapshot(scope)
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids
}

// consumeAttachmentDrops 在帧构建后接收拖入文件并更新拖放提示。
func (v *View) consumeAttachmentDrops(element ui.Element, scope contracts.DraftScope) {
	if v.deps.Attachments == nil {
		return
	}
	if dropped := element.DroppedFiles(); len(dropped) > 0 {
		v.deps.Attachments.AddPaths(scope, dropped, contracts.AttachmentSourceFile)
	}
	v.state.attachment.dragOver = element.FileDragOver()
}
