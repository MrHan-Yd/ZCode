package app

import (
	"context"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

// 本文件是 FilePreviewController 的视图投影、行选区、评论与平台动作。

// View 返回预览快照；来源类型按路径推断。
func (c *FilePreviewController) View(scopeKey, path string) contracts.FilePreviewView {
	return c.ViewSource(scopeKey, "", path)
}

// ViewSource 返回指定来源的预览快照；未打开时返回空视图。
func (c *FilePreviewController) ViewSource(scopeKey string, sourceType contracts.PreviewSourceType,
	path string) contracts.FilePreviewView {
	resolvedType := contracts.ResolvePreviewSourceType(sourceType, path)
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.previews[previewKey(scopeKey, resolvedType, contracts.NormalizePathKey(path))]
	if state == nil {
		return contracts.FilePreviewView{SourceType: resolvedType}
	}
	return contracts.FilePreviewView{
		Path:             state.path,
		Title:            contracts.PathLeaf(state.path),
		Language:         contracts.InferFileLanguage(state.path),
		RelativePath:     contracts.WorkspaceRelativePath(state.scope.WorkspacePath, state.path),
		Breadcrumbs:      contracts.Breadcrumbs(state.scope.WorkspacePath, state.path),
		Slice:            state.text,
		Loaded:           state.loaded,
		Loading:          state.loading,
		Error:            state.err,
		ErrorKind:        state.errKind,
		LineAnchor:       state.lineAnchor,
		SourceType:       state.sourceType,
		ImageLoaded:      state.imageLoaded,
		ImageLoading:     state.imageLoading,
		ImageError:       state.imageErr,
		ImageErrKind:     state.imageErrKind,
		ImageMediaType:   state.image.MediaType,
		ImageTotalBytes:  state.image.TotalBytes,
		ImageVersion:     state.imageVersion,
		ImageData:        state.image.Data,
		MediaKind:        state.mediaKind,
		MediaReady:       state.mediaReady,
		MediaLoading:     state.mediaLoad,
		MediaError:       state.mediaErr,
		MediaErrKind:     state.mediaErrKind,
		MediaVersion:     state.version,
		MediaPreparation: state.media,
		SelectionStart:   state.selectionStart,
		SelectionEnd:     state.selectionEnd,
		Comments:         append([]contracts.CodeComment(nil), state.comments...),
		PDFLoading:       state.pdfLoading,
		PDFReady:         state.pdfReady,
		PDFError:         state.pdfErr,
		PDFErrKind:       state.pdfErrKind,
		PDFVersion:       state.version,
		PDFPageCount:     state.pdfPageCount,
		PDFPage:          state.pdfPage,
		PDFZoom:          state.pdfZoom,
		PDFPageInfo:      state.pdfInfo,
		PDFRendering:     state.pdfRendering,
		PDFRenderError:   state.pdfRenderErr,
		PDFBitmap:        state.pdfBitmap,
		PDFBitmapVersion: state.pdfBitmapVersion,
		PDFText:          state.pdfText,
		PDFTextError:     state.pdfTextErr,
		PDFLinks:         append([]contracts.PDFLink(nil), state.pdfLinks...),
		PDFLinkError:     state.pdfLinkErr,
		Office:           state.officeViewLocked(),
		Presentation:     state.presentationViewLocked(),
	}
}

// SelectLines 设置 1-based 行选区；来源类型按路径推断。
func (c *FilePreviewController) SelectLines(scopeKey, path string, start, end int) bool {
	return c.SelectLinesSource(scopeKey, "", path, start, end)
}

// SelectLinesSource 设置指定来源的行选区；非文本来源返回 false。
func (c *FilePreviewController) SelectLinesSource(scopeKey string, sourceType contracts.PreviewSourceType,
	path string, start, end int) bool {
	resolvedType := contracts.ResolvePreviewSourceType(sourceType, path)
	if !contracts.IsTextualPreviewSource(resolvedType) {
		return false
	}
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, resolvedType, contracts.NormalizePathKey(path))]
	if state == nil || c.closed {
		c.mu.Unlock()
		return false
	}
	if start <= 0 {
		state.selectionStart, state.selectionEnd = 0, 0
		c.mu.Unlock()
		c.fireNotify()
		return true
	}
	if end < start {
		start, end = end, start
	}
	state.selectionStart, state.selectionEnd = start, end
	state.clampSelectionLocked()
	c.mu.Unlock()
	c.fireNotify()
	return true
}

// AddComment 把当前行选区写成代码评论；来源类型按路径推断。
func (c *FilePreviewController) AddComment(scopeKey, path, comment string) (contracts.CodeComment, error) {
	return c.AddCommentSource(scopeKey, "", path, comment)
}

// AddCommentSource 把指定来源的选区写成代码评论；需要已加载文本与有效选区。
func (c *FilePreviewController) AddCommentSource(scopeKey string, sourceType contracts.PreviewSourceType,
	path, comment string) (contracts.CodeComment, error) {
	normalized := contracts.NormalizePathKey(path)
	resolvedType := contracts.ResolvePreviewSourceType(sourceType, normalized)
	if !contracts.IsTextualPreviewSource(resolvedType) {
		return contracts.CodeComment{}, fmt.Errorf("当前来源不支持代码评论")
	}
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, resolvedType, normalized)]
	if state == nil || c.closed {
		c.mu.Unlock()
		return contracts.CodeComment{}, fmt.Errorf("文件预览未打开")
	}
	if !state.loaded || state.text.IsBinary {
		c.mu.Unlock()
		return contracts.CodeComment{}, fmt.Errorf("当前文件没有可评论的文本")
	}
	start, end := state.selectionStart, state.selectionEnd
	scope := state.scope
	sourcePath := state.path
	slice := state.text
	c.mu.Unlock()

	if start <= 0 {
		return contracts.CodeComment{}, fmt.Errorf("请先选择行范围")
	}
	lines := slice.Lines()
	if start > len(lines) {
		start = len(lines)
	}
	if end > len(lines) {
		end = len(lines)
	}
	if start <= 0 || end < start {
		return contracts.CodeComment{}, fmt.Errorf("行范围已失效，请重新选择")
	}
	selected := strings.Join(lines[start-1:end], "\n")
	record := contracts.NewCodeComment(contracts.ReferenceScope{
		WorkspacePath:     scope.WorkspacePath,
		WorkspaceIdentity: scope.WorkspaceIdentity,
	}, sourcePath, start, end, selected, comment)
	if err := record.Validate(); err != nil {
		return contracts.CodeComment{}, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return contracts.CodeComment{}, fmt.Errorf("预览已关闭")
	}
	for _, existing := range state.comments {
		if existing.ID == record.ID {
			return record, nil
		}
	}
	state.comments = append(state.comments, record)
	return record, nil
}

// RemoveComment 删除一条评论；返回是否确有删除。
func (c *FilePreviewController) RemoveComment(scopeKey, path, id string) bool {
	return c.RemoveCommentSource(scopeKey, "", path, id)
}

// RemoveCommentSource 删除指定来源的一条评论。
func (c *FilePreviewController) RemoveCommentSource(scopeKey string, sourceType contracts.PreviewSourceType,
	path, id string) bool {
	if c == nil || strings.TrimSpace(id) == "" {
		return false
	}
	resolvedType := contracts.ResolvePreviewSourceType(sourceType, path)
	c.mu.Lock()
	state := c.previews[previewKey(scopeKey, resolvedType, contracts.NormalizePathKey(path))]
	if state == nil {
		c.mu.Unlock()
		return false
	}
	kept := state.comments[:0]
	removed := false
	for _, comment := range state.comments {
		if comment.ID == id {
			removed = true
			continue
		}
		kept = append(kept, comment)
	}
	state.comments = kept
	c.mu.Unlock()
	if removed {
		c.fireNotify()
	}
	return removed
}

// OpenInEditor 通过平台端口打开文件；未配置编辑器时返回错误。
func (c *FilePreviewController) OpenInEditor(ctx context.Context, editorID, path string) error {
	if c == nil || c.opener == nil {
		return fmt.Errorf("外部编辑器不可用")
	}
	return c.opener.OpenInEditor(ctx, editorID, path)
}

// RevealInFileSystem 在系统文件管理器中定位文件。
func (c *FilePreviewController) RevealInFileSystem(ctx context.Context, path string) error {
	if c == nil || c.opener == nil {
		return fmt.Errorf("文件管理器不可用")
	}
	return c.opener.RevealInFileSystem(ctx, path)
}

// Editors 返回平台探测到的编辑器列表；失败时由 UI 显示真实错误。
func (c *FilePreviewController) Editors(ctx context.Context) ([]contracts.EditorInfo, error) {
	if c == nil || c.opener == nil {
		return nil, fmt.Errorf("外部编辑器不可用")
	}
	return c.opener.InstalledEditors(ctx)
}
