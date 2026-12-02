package contracts

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// 本文件是 ND21 代码评论的纯合同，对应
// packages/ui/src/lib/codeCommentContext.ts 与 reference_context.go 的尾块格式。

// CodeComment 是一条按行范围选中的代码评论；发送时转成 code-comment 引用。
type CodeComment struct {
	ID                string
	WorkspacePath     string
	WorkspaceIdentity string
	RemoteSessionID   string
	SourcePath        string
	SourceTitle       string
	StartLine         int
	EndLine           int
	SelectedText      string
	Comment           string
}

// Validate 校验评论范围与正文；空选段/空评论/非法行号直接拒绝。
func (c CodeComment) Validate() error {
	if strings.TrimSpace(c.SourcePath) == "" {
		return fmt.Errorf("代码评论缺少来源路径")
	}
	if c.StartLine <= 0 || c.EndLine < c.StartLine {
		return fmt.Errorf("代码评论行号非法")
	}
	if strings.TrimSpace(c.SelectedText) == "" {
		return fmt.Errorf("代码评论缺少选中的代码")
	}
	if strings.TrimSpace(c.Comment) == "" {
		return fmt.Errorf("代码评论缺少正文")
	}
	if len(c.SelectedText) > MaxContextReferenceTextSize || len(c.Comment) > MaxContextReferenceTextSize {
		return fmt.Errorf("代码评论超过长度上限")
	}
	return nil
}

// LineLabel 返回显示用的行范围。
func (c CodeComment) LineLabel() string {
	if c.EndLine == c.StartLine {
		return fmt.Sprintf("%d", c.StartLine)
	}
	return fmt.Sprintf("%d-%d", c.StartLine, c.EndLine)
}

// BuildCodeCommentMarkdown 生成与原版一致的单条评论块（不含编号）。
func (c CodeComment) BuildCodeCommentMarkdown() string {
	return fmt.Sprintf(
		"## Comment\nFile: %s\nSide: R\nLines: %s\nSelected text:\n```\n%s\n```\nComment:\n%s\n",
		strings.TrimSpace(c.SourcePath), c.LineLabel(),
		strings.TrimSpace(c.SelectedText), strings.TrimSpace(c.Comment))
}

// NewCodeCommentReference 把一条评论转成 code-comment 上下文引用。
//
// 评论正文与选段共享 8000 字符上限；超限返回错误，由调用方提示而不是静默截断。
func NewCodeCommentReference(scope ReferenceScope, comment CodeComment) (DraftReference, error) {
	comment.SourcePath = strings.TrimSpace(comment.SourcePath)
	if comment.SourceTitle == "" {
		comment.SourceTitle = PathLeaf(comment.SourcePath)
	}
	if err := comment.Validate(); err != nil {
		return DraftReference{}, err
	}
	reference := DraftReference{
		Kind:        ReferenceKindCodeComment,
		Label:       "代码评论 · " + comment.LineLabel(),
		Destination: NormalizePathKey(comment.SourcePath),
		Metadata: ReferenceMetadata{
			WorkspacePath:     firstNonEmpty(comment.WorkspacePath, scope.WorkspacePath),
			WorkspaceIdentity: firstNonEmpty(comment.WorkspaceIdentity, scope.WorkspaceIdentity),
			RemoteSessionID:   firstNonEmpty(comment.RemoteSessionID, scope.RemoteSessionID),
			Source:            "code-comment",
			Detail:            comment.LineLabel(),
		},
		Context: &ReferenceContext{
			SourcePath:   comment.SourcePath,
			StartLine:    comment.StartLine,
			EndLine:      comment.EndLine,
			SelectedText: strings.TrimSpace(comment.SelectedText),
			Comment:      strings.TrimSpace(comment.Comment),
			Path:         comment.SourcePath,
		},
	}
	if comment.ID != "" {
		reference.ID = "code-comment_" + comment.ID
	} else {
		reference.ID = referenceID(reference.Kind, reference.Destination, reference.Destination,
			comment.LineLabel()+"\x00"+reference.Context.SelectedText+"\x00"+reference.Context.Comment)
	}
	return reference, nil
}

// NewCodeComment 构造一条评论并为内容生成稳定 ID；同一选段重复添加由草稿层去重。
func NewCodeComment(scope ReferenceScope, sourcePath string, startLine, endLine int,
	selectedText, comment string) CodeComment {
	result := CodeComment{
		WorkspacePath:     scope.WorkspacePath,
		WorkspaceIdentity: scope.WorkspaceIdentity,
		RemoteSessionID:   scope.RemoteSessionID,
		SourcePath:        NormalizePathKey(sourcePath),
		SourceTitle:       PathLeaf(sourcePath),
		StartLine:         startLine,
		EndLine:           endLine,
		SelectedText:      strings.TrimSpace(selectedText),
		Comment:           strings.TrimSpace(comment),
	}
	hasher := fnv.New64a()
	for _, part := range []string{result.WorkspacePath, result.WorkspaceIdentity,
		result.SourcePath, result.LineLabel(), result.SelectedText, result.Comment} {
		_, _ = hasher.Write([]byte(part))
		_, _ = hasher.Write([]byte{0})
	}
	result.ID = fmt.Sprintf("%x", hasher.Sum64())
	return result
}
