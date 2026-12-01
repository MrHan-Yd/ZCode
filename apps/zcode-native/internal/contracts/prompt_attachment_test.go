package contracts

import (
	"strings"
	"testing"
	"time"
)

func TestInferAttachmentMIMEAndKind(t *testing.T) {
	cases := map[string]string{
		"a.md": "text/markdown", "a.json": "application/json", "a.csv": "text/csv",
		"a.txt": "text/plain", "a.log": "text/plain", "a.png": "image/png",
		"a.jpg": "image/jpeg", "a.jpeg": "image/jpeg", "a.gif": "image/gif",
		"a.webp": "image/webp", "a.svg": "image/svg+xml", "a.mp4": "video/mp4",
		"a.mov": "video/quicktime", "a.pdf": "application/pdf", "a.bin": "application/octet-stream",
	}
	for name, want := range cases {
		if got := InferAttachmentMIME(name); got != want {
			t.Fatalf("%s MIME = %q, want %q", name, got, want)
		}
	}
	if got := NormalizeAttachmentMIME("application/pdf; charset=binary"); got != PDFMIMEType {
		t.Fatalf("PDF MIME 应归一: %q", got)
	}
	if got := AttachmentKindForMIME("image/png; x=1"); got != AttachmentKindImage {
		t.Fatalf("图片 kind = %q", got)
	}
	if got := AttachmentKindForMIME("application/pdf"); got != AttachmentKindPDF {
		t.Fatalf("PDF kind = %q", got)
	}
	if got := AttachmentKindForMIME("video/mp4"); got != AttachmentKindVideo {
		t.Fatalf("视频 kind = %q", got)
	}
	if got := AttachmentKindForMIME("text/plain"); got != AttachmentKindFile {
		t.Fatalf("普通文件 kind = %q", got)
	}
}

func TestPlanPromptAttachment(t *testing.T) {
	base := ComposerAttachment{ID: "a", FileName: "a.bin", MIMEType: "application/octet-stream"}
	// 有路径一律零拷贝。
	local := base
	local.LocalPath = "/w/a.bin"
	plan, err := PlanPromptAttachment(local, true)
	if err != nil || !plan.ZeroCopy {
		t.Fatalf("有路径应零拷贝: %+v %v", plan, err)
	}
	// 大图片有路径且无 File 时仍零拷贝。
	image := ComposerAttachment{
		ID: "i", FileName: "a.png", MIMEType: "image/png",
		SizeBytes: InlineImageAttachmentMaxBytes + 1, LocalPath: "/w/a.png",
	}
	if plan, err := PlanPromptAttachment(image, false); err != nil || !plan.ZeroCopy {
		t.Fatalf("超大图片有路径应零拷贝: %+v %v", plan, err)
	}
	// 无路径大图片直接超限。
	image.LocalPath = ""
	image.SizeBytes = InlineImageAttachmentMaxBytes + 1
	if _, err := PlanPromptAttachment(image, true); err == nil {
		t.Fatal("无路径超大图片应超限")
	}
	// 无路径视频超限。
	video := ComposerAttachment{ID: "v", FileName: "a.mp4", MIMEType: "video/mp4", SizeBytes: InlineVideoAttachmentMaxBytes + 1}
	if _, err := PlanPromptAttachment(video, true); err == nil {
		t.Fatal("无路径超大视频应超限")
	}
	// 无路径 PDF 超限。
	pdf := ComposerAttachment{ID: "p", FileName: "a.pdf", MIMEType: "application/pdf", SizeBytes: InlinePDFAttachmentMaxBytes + 1}
	if _, err := PlanPromptAttachment(pdf, true); err == nil {
		t.Fatal("无路径超大 PDF 应超限")
	}
	// 无路径文本类回退 textContent。
	text := ComposerAttachment{ID: "t", FileName: "a.txt", MIMEType: "text/plain"}
	if plan, err := PlanPromptAttachment(text, true); err != nil || !plan.NeedsText {
		t.Fatalf("文本类应回退 textContent: %+v %v", plan, err)
	}
	// 无路径二进制既无内容可发。
	binary := ComposerAttachment{ID: "b", FileName: "a.bin", MIMEType: "application/octet-stream"}
	if plan, err := PlanPromptAttachment(binary, true); err != nil || !plan.Drop {
		t.Fatalf("无路径二进制应丢弃: %+v %v", plan, err)
	}
}

func TestClipboardAttachmentRules(t *testing.T) {
	shortText := strings.Repeat("a", ClipboardTextAttachmentThreshold-1)
	longText := strings.Repeat("a", ClipboardTextAttachmentThreshold)
	if ShouldCreateClipboardTextAttachment(shortText) {
		t.Fatal("短文本不应转附件")
	}
	if !ShouldCreateClipboardTextAttachment(longText) {
		t.Fatal("长文本应转附件")
	}
	if !ShouldPreferSpreadsheetClipboardText("a\tb", "") {
		t.Fatal("制表符文本应优先")
	}
	if !ShouldPreferSpreadsheetClipboardText("x", "<TABLE><tr><td>1</td></tr></TABLE>") {
		t.Fatal("Excel HTML 应优先")
	}
	if ShouldPreferSpreadsheetClipboardText("", "<table>") {
		t.Fatal("空文本不应优先")
	}
	if got := CountClipboardTextLines("a\r\nb\rc\n"); got != 4 {
		t.Fatalf("行数 = %d, want 4", got)
	}
	filename := ClipboardTextAttachmentFilename(time.Date(2026, 12, 1, 9, 8, 7, 0, time.UTC))
	if filename != "pasted-text-20261201-090807.txt" {
		t.Fatalf("文件名 = %q", filename)
	}
	if got := BasenameFromPath("/w/src/a.ts"); got != "a.ts" {
		t.Fatalf("basename = %q", got)
	}
	truncated := TruncateInlineAttachmentText(strings.Repeat("字", InlineTextAttachmentMaxChars+1))
	if !strings.Contains(truncated, "已截断") || len([]rune(truncated)) <= InlineTextAttachmentMaxChars {
		t.Fatal("超长文本应截断并注明")
	}
}

func TestComposerAttachmentValidate(t *testing.T) {
	valid := ComposerAttachment{ID: "a", FileName: "a.txt", MIMEType: "text/plain"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法附件校验失败: %v", err)
	}
	invalid := []ComposerAttachment{
		{FileName: "a", MIMEType: "text/plain"},
		{ID: "a", MIMEType: "text/plain"},
		{ID: "a", FileName: "a"},
		{ID: "a", FileName: "a", MIMEType: "text/plain", SizeBytes: -1},
		{ID: "a", FileName: "a", MIMEType: "text/plain", SourceKind: "bogus"},
	}
	for _, attachment := range invalid {
		if err := attachment.Validate(); err == nil {
			t.Fatalf("非法附件应失败: %+v", attachment)
		}
	}
}
