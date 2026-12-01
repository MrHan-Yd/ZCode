package contracts

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// 本文件是 ND14 composer 附件的纯模型：采集字段、MIME/kind 规则、数量与大小边界、
// 剪贴板文本规则与发送前序列化计划。对应
// packages/ui/src/lib/chatAttachments.ts 与 chatAttachmentMetadata.ts。
// 只依赖标准库；文件读取、上传与临时文件属于 app/ports。

// 附件数量与大小边界；与共享协议和 React composer 保持一致。
const (
	// MaxChatAttachments 是一个 composer scope 的附件上限。
	MaxChatAttachments = 8
	// ClipboardTextAttachmentThreshold 是长文本转临时文件附件的字符阈值。
	ClipboardTextAttachmentThreshold = 15 * 1024
	// InlineImageAttachmentMaxBytes 是无本地路径图片的内联上限。
	InlineImageAttachmentMaxBytes = 20 * 1024 * 1024
	// InlineVideoAttachmentMaxBytes 取 VIDEO_INPUT_MAX_BYTES 与协议上限的较小值。
	InlineVideoAttachmentMaxBytes = 20 * 1024 * 1024
	// InlinePDFAttachmentMaxBytes 是无本地路径 PDF 的内联上限。
	InlinePDFAttachmentMaxBytes = 20 * 1024 * 1024
	// InlineTextAttachmentMaxChars 是无路径文本回退内容的字符上限。
	InlineTextAttachmentMaxChars = 64 * 1024
	// MaxAttachmentFieldBytes 是单个展示/路径字段的字节上限。
	MaxAttachmentFieldBytes = 8 << 10
)

// PDFMIMEType 是归一后的 PDF MIME。
const PDFMIMEType = "application/pdf"

// AttachmentKind 是附件在协议中的大类。
type AttachmentKind string

const (
	// AttachmentKindImage 是图片附件。
	AttachmentKindImage AttachmentKind = "image"
	// AttachmentKindVideo 是视频附件。
	AttachmentKindVideo AttachmentKind = "video"
	// AttachmentKindPDF 是 PDF 附件。
	AttachmentKindPDF AttachmentKind = "pdf"
	// AttachmentKindFile 是普通文件附件。
	AttachmentKindFile AttachmentKind = "file"
)

// AttachmentSourceKind 标记附件来源；clipboard-text 表示长文本落盘。
type AttachmentSourceKind string

const (
	// AttachmentSourceFile 是普通文件或路径。
	AttachmentSourceFile AttachmentSourceKind = "file"
	// AttachmentSourceClipboardText 是由剪贴板长文本生成的临时文件。
	AttachmentSourceClipboardText AttachmentSourceKind = "clipboard-text"
	// AttachmentSourceClipboardImage 是由剪贴板图片生成的临时文件。
	AttachmentSourceClipboardImage AttachmentSourceKind = "clipboard-image"
)

// ComposerAttachment 是一条 composer 附件的展示与来源信息。
type ComposerAttachment struct {
	ID         string
	FileName   string
	MIMEType   string
	SizeBytes  int64
	LocalPath  string
	SourceKind AttachmentSourceKind
	LineCount  int
	CharCount  int
}

// Kind 返回附件的协议大类。
func (a ComposerAttachment) Kind() AttachmentKind {
	return AttachmentKindForMIME(a.MIMEType)
}

// Validate 校验必填字段与字段长度；不检查文件是否真实存在。
func (a ComposerAttachment) Validate() error {
	if strings.TrimSpace(a.ID) == "" {
		return fmt.Errorf("附件缺少 id")
	}
	if strings.TrimSpace(a.FileName) == "" {
		return fmt.Errorf("附件缺少文件名")
	}
	if strings.TrimSpace(a.MIMEType) == "" {
		return fmt.Errorf("附件缺少 MIME 类型")
	}
	if a.SizeBytes < 0 {
		return fmt.Errorf("附件大小不能为负")
	}
	for _, field := range []string{a.ID, a.FileName, a.MIMEType, a.LocalPath} {
		if len(field) > MaxAttachmentFieldBytes {
			return fmt.Errorf("附件字段超过长度上限")
		}
	}
	switch a.SourceKind {
	case "", AttachmentSourceFile, AttachmentSourceClipboardText, AttachmentSourceClipboardImage:
		return nil
	default:
		return fmt.Errorf("未知附件来源 %q", a.SourceKind)
	}
}

// NormalizeAttachmentMIME 去掉 MIME 参数并把 PDF 归一为固定值；其他类型保留原值。
func NormalizeAttachmentMIME(mime string) string {
	base := strings.TrimSpace(strings.SplitN(mime, ";", 2)[0])
	if strings.EqualFold(base, PDFMIMEType) {
		return PDFMIMEType
	}
	return strings.TrimSpace(mime)
}

// AttachmentKindForMIME 按 MIME 前缀判断协议大类。
func AttachmentKindForMIME(mime string) AttachmentKind {
	lower := strings.ToLower(NormalizeAttachmentMIME(mime))
	switch {
	case strings.HasPrefix(lower, "image/"):
		return AttachmentKindImage
	case strings.HasPrefix(lower, "video/"):
		return AttachmentKindVideo
	case lower == PDFMIMEType:
		return AttachmentKindPDF
	default:
		return AttachmentKindFile
	}
}

// InferAttachmentMIME 按扩展名推断常见 MIME；未知返回 application/octet-stream。
func InferAttachmentMIME(filename string) string {
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	switch extension {
	case "md":
		return "text/markdown"
	case "json":
		return "application/json"
	case "csv":
		return "text/csv"
	case "txt", "log":
		return "text/plain"
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "webp":
		return "image/webp"
	case "svg":
		return "image/svg+xml"
	case "mp4":
		return "video/mp4"
	case "m4v":
		return "video/x-m4v"
	case "mov":
		return "video/quicktime"
	case "webm":
		return "video/webm"
	case "mkv":
		return "video/x-matroska"
	case "avi":
		return "video/x-msvideo"
	case "pdf":
		return PDFMIMEType
	default:
		return "application/octet-stream"
	}
}

// IsTextLikeAttachment 判断附件是否按文本读取内联内容。
func IsTextLikeAttachment(filename, mime string) bool {
	if mime == "" {
		mime = InferAttachmentMIME(filename)
	}
	if strings.HasPrefix(strings.ToLower(NormalizeAttachmentMIME(mime)), "text/") {
		return true
	}
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), ".")) {
	case "cjs", "conf", "cpp", "cs", "css", "csv", "go", "h", "hpp", "html", "ini",
		"java", "js", "json", "jsx", "log", "md", "mjs", "py", "rs", "sh", "sql",
		"toml", "ts", "tsx", "txt", "xml", "yaml", "yml":
		return true
	default:
		return false
	}
}

// ShouldCreateClipboardTextAttachment 判断粘贴文本是否应转为临时文件附件。
func ShouldCreateClipboardTextAttachment(text string) bool {
	return len([]rune(text)) >= ClipboardTextAttachmentThreshold
}

var spreadsheetClipboardHTMLMarkers = []string{
	"<table", "urn:schemas-microsoft-com:office:excel", "excel.sheet",
	"microsoft excel", "mso-number-format", "mso-displayed-decimal-separator",
}

// ShouldPreferSpreadsheetClipboardText 判断 Excel 剪贴板是否应让文本获胜。
//
// 制表符覆盖多列复制；HTML 标记覆盖单单元格和单列复制。
func ShouldPreferSpreadsheetClipboardText(text, html string) bool {
	if text == "" {
		return false
	}
	if strings.Contains(text, "\t") {
		return true
	}
	lower := strings.ToLower(html)
	for _, marker := range spreadsheetClipboardHTMLMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// CountClipboardTextLines 统计剪贴板文本行数；CRLF 视为一行。
func CountClipboardTextLines(text string) int {
	if text == "" {
		return 0
	}
	lines := 1
	runes := []rune(text)
	for index := 0; index < len(runes); index++ {
		switch runes[index] {
		case '\n':
			lines++
		case '\r':
			lines++
			if index+1 < len(runes) && runes[index+1] == '\n' {
				index++
			}
		}
	}
	return lines
}

// ClipboardTextAttachmentFilename 生成 pasted-text-YYYYMMDD-HHMMSS.txt。
func ClipboardTextAttachmentFilename(now time.Time) string {
	return fmt.Sprintf("pasted-text-%s-%s.txt",
		now.Format("20060102"), now.Format("150405"))
}

// BasenameFromPath 取路径最后一段；无分隔符时返回原值。
func BasenameFromPath(path string) string {
	cleaned := strings.TrimSpace(path)
	if cleaned == "" {
		return ""
	}
	if base := filepath.Base(cleaned); base != "." && base != string(filepath.Separator) {
		return base
	}
	return cleaned
}

// AttachmentLimitError 是附件超限或缺少内容的可展示错误。
type AttachmentLimitError struct {
	Code      string
	FileName  string
	SizeBytes int64
	MaxBytes  int64
	Detail    string
}

func (e *AttachmentLimitError) Error() string {
	if e.Detail != "" {
		return e.Detail
	}
	return fmt.Sprintf("附件 %s 超过大小上限", e.FileName)
}

// PromptAttachmentPlan 描述一条附件在发送前的处理方式。
type PromptAttachmentPlan struct {
	Kind AttachmentKind
	// ZeroCopy 表示只传本地路径，不读取文件内容。
	ZeroCopy bool
	// NeedsBytes 表示需要读取文件字节并做 base64 内联/上传。
	NeedsBytes bool
	// NeedsText 表示无路径文本回退，需要读取截断后的文本。
	NeedsText bool
	// Drop 表示既无路径也无内容可发，应丢弃并告警。
	Drop bool
}

// PlanPromptAttachment 按 MIME/路径/大小决定附件的发送方式。
//
// 与 React 序列化边界一致：有路径优先零拷贝；大图片/视频/PDF 无路径直接报超限；
// 普通文件无路径时只有文本类才回退 textContent。
func PlanPromptAttachment(attachment ComposerAttachment, hasFile bool) (PromptAttachmentPlan, error) {
	kind := attachment.Kind()
	hasPath := strings.TrimSpace(attachment.LocalPath) != ""
	plan := PromptAttachmentPlan{Kind: kind}
	switch kind {
	case AttachmentKindImage:
		if hasPath && (!hasFile || attachment.SizeBytes > InlineImageAttachmentMaxBytes) {
			plan.ZeroCopy = true
			return plan, nil
		}
		if !hasPath && attachment.SizeBytes > InlineImageAttachmentMaxBytes {
			return plan, &AttachmentLimitError{
				Code: "attachment.oversizedInlineImage", FileName: attachment.FileName,
				SizeBytes: attachment.SizeBytes, MaxBytes: InlineImageAttachmentMaxBytes,
			}
		}
		plan.NeedsBytes = true
		return plan, nil
	case AttachmentKindVideo:
		if hasPath {
			plan.ZeroCopy = true
			return plan, nil
		}
		if attachment.SizeBytes > InlineVideoAttachmentMaxBytes {
			return plan, &AttachmentLimitError{
				Code: "attachment.oversizedInlineVideo", FileName: attachment.FileName,
				SizeBytes: attachment.SizeBytes, MaxBytes: InlineVideoAttachmentMaxBytes,
			}
		}
		plan.NeedsBytes = true
		return plan, nil
	case AttachmentKindPDF:
		if hasPath {
			plan.ZeroCopy = true
			return plan, nil
		}
		if attachment.SizeBytes > InlinePDFAttachmentMaxBytes {
			return plan, &AttachmentLimitError{
				Code: "attachment.oversizedInlinePdf", FileName: attachment.FileName,
				SizeBytes: attachment.SizeBytes, MaxBytes: InlinePDFAttachmentMaxBytes,
			}
		}
		plan.NeedsBytes = true
		return plan, nil
	default:
		if hasPath {
			plan.ZeroCopy = true
			return plan, nil
		}
		if hasFile && IsTextLikeAttachment(attachment.FileName, attachment.MIMEType) {
			plan.NeedsText = true
			return plan, nil
		}
		plan.Drop = true
		return plan, nil
	}
}

// PromptAttachment 是发送时交给 Agent 的附件载荷；内容本体与引用元数据分开。
//
// JSON 字段与 packages/shared 的 ZCodePromptAttachment union 对齐。
type PromptAttachment struct {
	Kind        AttachmentKind       `json:"kind"`
	FileName    string               `json:"filename"`
	MIMEType    string               `json:"mimeType"`
	SizeBytes   int64                `json:"sizeBytes,omitempty"`
	LocalPath   string               `json:"localPath,omitempty"`
	DataBase64  string               `json:"dataBase64,omitempty"`
	TextContent string               `json:"textContent,omitempty"`
	SourceKind  AttachmentSourceKind `json:"sourceKind,omitempty"`
}

// Validate 校验载荷至少携带一种内容来源。
func (p PromptAttachment) Validate() error {
	if strings.TrimSpace(p.FileName) == "" || strings.TrimSpace(p.MIMEType) == "" {
		return fmt.Errorf("附件载荷缺少文件名或 MIME")
	}
	if p.LocalPath == "" && p.DataBase64 == "" && p.TextContent == "" {
		return fmt.Errorf("附件载荷没有可发送内容")
	}
	return nil
}

// TruncateInlineAttachmentText 按字符上限截断无路径文本，并追加截断标记。
func TruncateInlineAttachmentText(text string) string {
	runes := []rune(text)
	if len(runes) <= InlineTextAttachmentMaxChars {
		return text
	}
	return string(runes[:InlineTextAttachmentMaxChars]) + "\n\n[内容过长，已截断]"
}
