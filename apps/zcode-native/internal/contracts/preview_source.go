package contracts

import (
	"fmt"
	"path/filepath"
	"strings"
)

// 本文件是 ND24 PreviewPane 的纯合同：source 判别、图片/媒体格式推断与媒体准备结果。
// 对应 packages/ui/src/lib/codeViewer.ts、packages/shared/src/media-preview.ts 与
// packages/services/src/media-preview/mediaPreview.ts。

// PreviewSourceType 是预览来源判别；与原版 CodeViewerSource.type 一致。
type PreviewSourceType string

const (
	PreviewSourceFile          PreviewSourceType = "file"
	PreviewSourceCodeReview    PreviewSourceType = "code-review"
	PreviewSourceText          PreviewSourceType = "text"
	PreviewSourcePatch         PreviewSourceType = "patch"
	PreviewSourceMultiFileDiff PreviewSourceType = "multi-file-diff"
	PreviewSourceImage         PreviewSourceType = "image"
	PreviewSourceMedia         PreviewSourceType = "media"
	PreviewSourcePDF           PreviewSourceType = "pdf"
	PreviewSourceOffice        PreviewSourceType = "office"
	PreviewSourcePptx          PreviewSourceType = "pptx"
)

// IsValidPreviewSourceType 判断来源类型是否属于当前合同。
func IsValidPreviewSourceType(sourceType PreviewSourceType) bool {
	switch sourceType {
	case PreviewSourceFile, PreviewSourceCodeReview, PreviewSourceText, PreviewSourcePatch,
		PreviewSourceMultiFileDiff, PreviewSourceImage, PreviewSourceMedia, PreviewSourcePDF,
		PreviewSourceOffice, PreviewSourcePptx:
		return true
	default:
		return false
	}
}

// IsTextualPreviewSource 判断该来源是否从路径读取文本切片。
//
// patch/multi-file-diff 的内容来自会话工具结果，不是磁盘文件，另行接线路由。
func IsTextualPreviewSource(sourceType PreviewSourceType) bool {
	switch sourceType {
	case PreviewSourceFile, PreviewSourceCodeReview, PreviewSourceText:
		return true
	default:
		return false
	}
}

// IsPendingPreviewSource 判断是否属于后续任务（ND27 PPTX）的专用预览。
func IsPendingPreviewSource(sourceType PreviewSourceType) bool {
	return sourceType == PreviewSourcePptx
}

// InferPreviewSourceType 按路径推断来源类型；未知路径按普通文件处理。
//
// .svg 属于图片来源（与原版 inferImageMediaType 一致）；Markdown 仍是 file 来源，
// 由渲染层按扩展名决定源码/预览。
func InferPreviewSourceType(path string) PreviewSourceType {
	if strings.TrimSpace(path) == "" {
		return PreviewSourceFile
	}
	if GetOfficePreviewKind(path) != "" {
		return PreviewSourceOffice
	}
	if IsPDFPreviewPath(path) {
		return PreviewSourcePDF
	}
	if IsPptxPreviewPath(path) {
		return PreviewSourcePptx
	}
	if InferImagePreviewMediaType(path) != "" {
		return PreviewSourceImage
	}
	if _, _, ok := InferMediaPreviewFormat(path); ok {
		return PreviewSourceMedia
	}
	return PreviewSourceFile
}

// ResolvePreviewSourceType 合并显式来源类型与路径推断；显式类型优先。
func ResolvePreviewSourceType(explicit PreviewSourceType, path string) PreviewSourceType {
	if IsValidPreviewSourceType(explicit) && explicit != PreviewSourceFile {
		return explicit
	}
	return InferPreviewSourceType(path)
}

// IsMarkdownPreviewPath 判断路径是否按 Markdown 渲染。
func IsMarkdownPreviewPath(path string) bool {
	switch strings.ToLower(filepath.Ext(PathLeaf(path))) {
	case ".md", ".markdown":
		return true
	default:
		return false
	}
}

// IsSVGPreviewPath 判断路径是否为 SVG。
func IsSVGPreviewPath(path string) bool {
	return strings.EqualFold(filepath.Ext(PathLeaf(path)), ".svg")
}

// IsPDFPreviewPath 判断路径是否为 PDF。
func IsPDFPreviewPath(path string) bool {
	return strings.EqualFold(filepath.Ext(PathLeaf(path)), ".pdf")
}

// IsPptxPreviewPath 判断路径是否为 PPTX。
func IsPptxPreviewPath(path string) bool {
	return strings.EqualFold(filepath.Ext(PathLeaf(path)), ".pptx")
}

// imageExtensionToMediaType 与原版图片扩展名映射保持一致。
var imageExtensionToMediaType = map[string]string{
	".apng": "image/apng",
	".avif": "image/avif",
	".bmp":  "image/bmp",
	".gif":  "image/gif",
	".ico":  "image/x-icon",
	".jpeg": "image/jpeg",
	".jpg":  "image/jpeg",
	".png":  "image/png",
	".svg":  "image/svg+xml",
	".webp": "image/webp",
}

// InferImagePreviewMediaType 按扩展名返回图片 MIME；非图片返回空串。
func InferImagePreviewMediaType(path string) string {
	return imageExtensionToMediaType[strings.ToLower(filepath.Ext(PathLeaf(path)))]
}

// PreviewMediaKind 是媒体播放类别。
type PreviewMediaKind string

const (
	PreviewMediaAudio PreviewMediaKind = "audio"
	PreviewMediaVideo PreviewMediaKind = "video"
)

// IsValidPreviewMediaKind 判断媒体类别是否有效。
func IsValidPreviewMediaKind(kind PreviewMediaKind) bool {
	return kind == PreviewMediaAudio || kind == PreviewMediaVideo
}

// previewMediaFormats 与 packages/shared/src/media-preview.ts 的格式表一致。
var previewMediaFormats = []struct {
	extension string
	kind      PreviewMediaKind
	mediaType string
}{
	{".mp4", PreviewMediaVideo, "video/mp4"},
	{".mov", PreviewMediaVideo, "video/quicktime"},
	{".webm", PreviewMediaVideo, "video/webm"},
	{".m4v", PreviewMediaVideo, "video/x-m4v"},
	{".mp3", PreviewMediaAudio, "audio/mpeg"},
	{".wav", PreviewMediaAudio, "audio/wav"},
	{".m4a", PreviewMediaAudio, "audio/mp4"},
	{".ogg", PreviewMediaAudio, "audio/ogg"},
	{".opus", PreviewMediaAudio, "audio/opus"},
	{".flac", PreviewMediaAudio, "audio/flac"},
	{".weba", PreviewMediaAudio, "audio/webm"},
}

// InferMediaPreviewFormat 返回媒体的类别与 MIME；非媒体返回 false。
//
// 使用后缀匹配而不是 filepath.Ext，保持与原版 endsWith 规则一致（含大小写归一）。
func InferMediaPreviewFormat(path string) (PreviewMediaKind, string, bool) {
	normalized := strings.ToLower(strings.ReplaceAll(path, "\\", "/"))
	for _, format := range previewMediaFormats {
		if strings.HasSuffix(normalized, format.extension) {
			return format.kind, format.mediaType, true
		}
	}
	return "", "", false
}

const (
	// MediaPreviewDefaultReadBytes 是 file.readMediaPreview 未指定上限时的默认值。
	MediaPreviewDefaultReadBytes = 4 << 20
	// MediaPreviewMaxBytes 是 file.readMediaPreview 允许的最大值。
	MediaPreviewMaxBytes = 8 << 20
)

// MediaPreviewPreparationKind 是媒体准备结果的三类形态。
type MediaPreviewPreparationKind string

const (
	MediaPreviewLocalURL     MediaPreviewPreparationKind = "local-url"
	MediaPreviewHostRangeURL MediaPreviewPreparationKind = "host-range-url"
	MediaPreviewInline       MediaPreviewPreparationKind = "inline"
)

// IsValidMediaPreviewPreparationKind 判断准备结果类型是否属于当前合同。
func IsValidMediaPreviewPreparationKind(kind MediaPreviewPreparationKind) bool {
	switch kind {
	case MediaPreviewLocalURL, MediaPreviewHostRangeURL, MediaPreviewInline:
		return true
	default:
		return false
	}
}

// MediaPreviewPreparation 是 media-preview.prepare 的严格解码结果。
type MediaPreviewPreparation struct {
	Kind         MediaPreviewPreparationKind `json:"kind"`
	MediaType    string                      `json:"mediaType"`
	Path         string                      `json:"path,omitempty"`
	Size         int64                       `json:"size,omitempty"`
	URL          string                      `json:"url,omitempty"`
	PreviewID    string                      `json:"previewId,omitempty"`
	URLExpiresAt int64                       `json:"urlExpiresAt,omitempty"`
	// Data 承载 inline 形态的字节；Host 字段名为 dataBase64，encoding/json 自动解码。
	Data []byte `json:"dataBase64,omitempty"`
}

// Validate 按 kind 校验必填字段，拒绝缺失或矛盾的结果。
func (p MediaPreviewPreparation) Validate() error {
	if !IsValidMediaPreviewPreparationKind(p.Kind) {
		return fmt.Errorf("未知媒体准备类型 %q", p.Kind)
	}
	if strings.TrimSpace(p.MediaType) == "" {
		return fmt.Errorf("媒体准备缺少 mediaType")
	}
	if p.Size < 0 {
		return fmt.Errorf("媒体大小不能为负")
	}
	switch p.Kind {
	case MediaPreviewLocalURL:
		if strings.TrimSpace(p.Path) == "" {
			return fmt.Errorf("本地媒体准备缺少授权路径")
		}
	case MediaPreviewHostRangeURL:
		if strings.TrimSpace(p.URL) == "" || strings.TrimSpace(p.PreviewID) == "" {
			return fmt.Errorf("远端媒体准备缺少 url 或 previewId")
		}
		if p.URLExpiresAt <= 0 {
			return fmt.Errorf("远端媒体准备缺少过期时间")
		}
	case MediaPreviewInline:
		if len(p.Data) == 0 {
			return fmt.Errorf("内联媒体准备缺少字节")
		}
	}
	return nil
}

// PreviewErrorKind 是预览失败的分类；UI 据此区分缺失、过大、不支持与普通失败。
type PreviewErrorKind string

const (
	PreviewErrorNone        PreviewErrorKind = ""
	PreviewErrorMissing     PreviewErrorKind = "missing"
	PreviewErrorTooLarge    PreviewErrorKind = "too-large"
	PreviewErrorUnsupported PreviewErrorKind = "unsupported"
	// PreviewErrorEngine 表示本机缺少 PDF 引擎或引擎加载失败。
	PreviewErrorEngine PreviewErrorKind = "engine-unavailable"
	PreviewErrorFailed PreviewErrorKind = "failed"
)

// ClassifyPreviewError 按 Host/平台错误文本归类；无法识别时按普通失败处理。
//
// Host 的 file/media-preview 服务没有稳定错误码，原版 UI 同样依靠文案判断
// “文件缺失/过大”。这里保持同一策略，只用于展示层文案，不改变重试行为。
func ClassifyPreviewError(err error) PreviewErrorKind {
	if err == nil {
		return PreviewErrorNone
	}
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "no such file"), strings.Contains(message, "not found"),
		strings.Contains(message, "enoent"), strings.Contains(message, "cannot find"),
		strings.Contains(message, "不存在"):
		return PreviewErrorMissing
	case strings.Contains(message, "too large"), strings.Contains(message, "过大"),
		strings.Contains(message, "exceeds"):
		return PreviewErrorTooLarge
	case strings.Contains(message, "unsupported"), strings.Contains(message, "not supported"),
		strings.Contains(message, "不支持"):
		return PreviewErrorUnsupported
	default:
		return PreviewErrorFailed
	}
}

// FileMediaPreview 是 file.readMediaPreview 的结果；Data 由 JSON base64 解码。
type FileMediaPreview struct {
	Path       string `json:"path"`
	MediaType  string `json:"mediaType"`
	Data       []byte `json:"dataBase64"`
	TotalBytes int64  `json:"totalBytes"`
}

// Validate 校验图片预览结果；空 MIME 或空字节直接拒绝。
func (p FileMediaPreview) Validate() error {
	if strings.TrimSpace(p.Path) == "" {
		return fmt.Errorf("图片预览缺少路径")
	}
	if strings.TrimSpace(p.MediaType) == "" {
		return fmt.Errorf("图片预览缺少 mediaType")
	}
	if len(p.Data) == 0 {
		return fmt.Errorf("图片预览缺少字节")
	}
	if p.TotalBytes < int64(len(p.Data)) {
		return fmt.Errorf("图片预览总大小小于实际字节")
	}
	return nil
}
