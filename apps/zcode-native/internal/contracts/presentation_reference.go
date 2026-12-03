package contracts

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// 本文件把 PPTX 元素转成 ND13 结构化上下文引用。
// 身份使用 slidePart + nodeId + 表格行列，与上游 pptxElementReference 的
// 去重键一致；sourceFingerprint 用于反向打开时检测源文件是否已改变。

// PptxElementReferenceInput 是构造一条元素引用所需的稳定事实。
type PptxElementReferenceInput struct {
	SourcePath        string
	SourceTitle       string
	SourceFingerprint string
	Element           PptxElement
	SelectedText      string
	Comment           string
}

// NewPptxElementReference 生成 pptx-element 引用；不静默截断超限文本。
func NewPptxElementReference(scope ReferenceScope, input PptxElementReferenceInput) (DraftReference, error) {
	element := input.Element
	sourcePath := NormalizePathKey(input.SourcePath)
	if sourcePath == "" {
		return DraftReference{}, fmt.Errorf("PPTX 元素引用缺少来源路径")
	}
	if err := element.Validate(element.SlideIndex); err != nil {
		return DraftReference{}, err
	}
	sourceFingerprint := strings.TrimSpace(input.SourceFingerprint)
	if sourceFingerprint != "" && !isSHA256Fingerprint(sourceFingerprint) {
		return DraftReference{}, fmt.Errorf("PPTX 来源指纹格式非法")
	}
	selectedText := strings.TrimSpace(input.SelectedText)
	comment := strings.TrimSpace(input.Comment)
	if len(selectedText) > MaxContextReferenceTextSize || len(comment) > MaxContextReferenceTextSize {
		return DraftReference{}, fmt.Errorf("PPTX 选段或评论超过上限")
	}
	textFingerprint := ""
	if text := strings.TrimSpace(element.Text); text != "" {
		sum := sha256.Sum256([]byte(text))
		textFingerprint = "sha256:" + hex.EncodeToString(sum[:])
	}
	title := strings.TrimSpace(input.SourceTitle)
	if title == "" {
		title = PathLeaf(sourcePath)
	}
	context := &ReferenceContext{
		SourcePath: sourcePath, SlideIndex: element.SlideIndex, SlidePart: element.SlidePart,
		ElementID: element.NodeID, NodeName: element.NodeName, NodeType: string(element.NodeType),
		NodePath: element.NodePath, Text: element.Text,
		BoundsX: element.Bounds.X, BoundsY: element.Bounds.Y,
		BoundsWidth: element.Bounds.Width, BoundsHeight: element.Bounds.Height,
		ZIndex: element.ZIndex, RowIndex: element.RowIndex, CellIndex: element.CellIndex,
		SourceFingerprint: sourceFingerprint, TextFingerprint: textFingerprint,
		SelectedText: selectedText, Comment: comment,
	}
	reference := DraftReference{
		Kind:        ReferenceKindPptxElement,
		Label:       title,
		Destination: sourcePath,
		Metadata: ReferenceMetadata{
			WorkspacePath:     strings.TrimSpace(scope.WorkspacePath),
			WorkspaceIdentity: strings.TrimSpace(scope.WorkspaceIdentity),
			RemoteSessionID:   strings.TrimSpace(scope.RemoteSessionID),
			Source:            "pptx-element",
			Detail:            fmt.Sprintf("slide %d · %s", element.SlideIndex+1, element.NodeType),
		},
		Context: context,
	}
	reference.ID = referenceID(reference.Kind, reference.Destination, reference.Label,
		strings.Join([]string{sourceFingerprint, element.SlidePart, element.NodeID,
			fmt.Sprint(element.RowIndex), fmt.Sprint(element.CellIndex)}, "\x00"))
	if err := reference.Validate(); err != nil {
		return DraftReference{}, err
	}
	return reference, nil
}
