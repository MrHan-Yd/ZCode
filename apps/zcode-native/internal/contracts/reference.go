package contracts

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// 本文件是 ND13 结构化引用的纯模型：类型、目的地、元数据、token 对账与发送序列化。
// 引用身份只来自 destination/label 不参与匹配；token 由正文定位，删除后标 detached。

// ReferenceKind 是引用类型。
type ReferenceKind string

const (
	ReferenceKindFile             ReferenceKind = "file"
	ReferenceKindDirectory        ReferenceKind = "directory"
	ReferenceKindSkill            ReferenceKind = "skill"
	ReferenceKindSubagent         ReferenceKind = "subagent"
	ReferenceKindSession          ReferenceKind = "session"
	ReferenceKindPlugin           ReferenceKind = "plugin"
	ReferenceKindMCP              ReferenceKind = "mcp"
	ReferenceKindCommand          ReferenceKind = "command"
	ReferenceKindWhiteboard       ReferenceKind = "whiteboard"
	ReferenceKindPrompt           ReferenceKind = "prompt"
	ReferenceKindCodeComment      ReferenceKind = "code-comment"
	ReferenceKindWebElement       ReferenceKind = "web-element"
	ReferenceKindPptxElement      ReferenceKind = "pptx-element"
	ReferenceKindSessionSelection ReferenceKind = "session-selection"
)

// 引用规模上限；超限引用被丢弃，避免损坏文档造成无界内存。
const (
	MaxDraftReferences          = 32
	MaxReferenceFieldBytes      = 8 << 10
	MaxContextReferenceTextSize = 8000
	MaxContextReferenceCount    = 16
	MaxSessionSelectionTotal    = 16000
)

// ReferenceMetadata 是引用的作用域与来源信息；路径只用于展示/作用域，不是身份。
type ReferenceMetadata struct {
	WorkspacePath     string `json:"workspacePath,omitempty"`
	WorkspaceIdentity string `json:"workspaceIdentity,omitempty"`
	RemoteSessionID   string `json:"remoteSessionId,omitempty"`
	Source            string `json:"source,omitempty"`
	Detail            string `json:"detail,omitempty"`
}

// ReferenceContext 是四类上下文引用的结构化载荷；字段按 Kind 生效。
type ReferenceContext struct {
	SourcePath     string  `json:"sourcePath,omitempty"`
	StartLine      int     `json:"startLine,omitempty"`
	EndLine        int     `json:"endLine,omitempty"`
	SelectedText   string  `json:"selectedText,omitempty"`
	Comment        string  `json:"comment,omitempty"`
	PageURL        string  `json:"pageUrl,omitempty"`
	PageTitle      string  `json:"pageTitle,omitempty"`
	TagName        string  `json:"tagName,omitempty"`
	Role           string  `json:"role,omitempty"`
	AccessibleName string  `json:"accessibleName,omitempty"`
	Selector       string  `json:"selector,omitempty"`
	Text           string  `json:"text,omitempty"`
	SlideIndex     int     `json:"slideIndex,omitempty"`
	SlidePart      string  `json:"slidePart,omitempty"`
	ElementID      string  `json:"elementId,omitempty"`
	NodeName       string  `json:"nodeName,omitempty"`
	NodeType       string  `json:"nodeType,omitempty"`
	NodePath       string  `json:"nodePath,omitempty"`
	BoundsX        float64 `json:"boundsX,omitempty"`
	BoundsY        float64 `json:"boundsY,omitempty"`
	BoundsWidth    float64 `json:"boundsWidth,omitempty"`
	BoundsHeight   float64 `json:"boundsHeight,omitempty"`
	ZIndex         int     `json:"zIndex,omitempty"`
	RowIndex       int     `json:"rowIndex,omitempty"`
	CellIndex      int     `json:"cellIndex,omitempty"`
	// SourceFingerprint/TextFingerprint 用于反向打开时判断幻灯片是否已改变；
	// 二者都采用与上游一致的 sha256:<hex> 形式。
	SourceFingerprint string `json:"sourceFingerprint,omitempty"`
	TextFingerprint   string `json:"textFingerprint,omitempty"`
	SessionID         string `json:"sessionId,omitempty"`
	Path              string `json:"path,omitempty"`
	// SourceRowID 与 ContentType 只用于会话选区引用的定位与去重；
	// 发送尾块仍只序列化 text/path，与上游 userselect 合同一致。
	SourceRowID int64  `json:"sourceRowId,omitempty"`
	ContentType string `json:"contentType,omitempty"`
}

// DraftReference 是一个结构化引用。
type DraftReference struct {
	ID          string            `json:"id"`
	Kind        ReferenceKind     `json:"kind"`
	Label       string            `json:"label"`
	Destination string            `json:"destination,omitempty"`
	Token       string            `json:"token,omitempty"`
	Markdown    string            `json:"markdown,omitempty"`
	Metadata    ReferenceMetadata `json:"metadata,omitempty"`
	Context     *ReferenceContext `json:"context,omitempty"`
	Stale       bool              `json:"stale,omitempty"`
	Detached    bool              `json:"detached,omitempty"`
	CapturedAt  int64             `json:"capturedAt,omitempty"`
	TokenStart  int               `json:"-"`
	TokenEnd    int               `json:"-"`
}

// IsContextReferenceKind 判断引用是否属于四类上下文引用。
func IsContextReferenceKind(kind ReferenceKind) bool {
	switch kind {
	case ReferenceKindCodeComment, ReferenceKindWebElement,
		ReferenceKindPptxElement, ReferenceKindSessionSelection:
		return true
	default:
		return false
	}
}

// IsValidReferenceKind 判断引用类型是否属于当前协议。
func IsValidReferenceKind(kind ReferenceKind) bool {
	switch kind {
	case ReferenceKindFile, ReferenceKindDirectory, ReferenceKindSkill, ReferenceKindSubagent,
		ReferenceKindSession, ReferenceKindPlugin, ReferenceKindMCP, ReferenceKindCommand,
		ReferenceKindWhiteboard, ReferenceKindPrompt, ReferenceKindCodeComment,
		ReferenceKindWebElement, ReferenceKindPptxElement, ReferenceKindSessionSelection:
		return true
	default:
		return false
	}
}

// ReferenceScope 是解析/构造上下文引用时使用的作用域。
type ReferenceScope struct {
	WorkspacePath     string
	WorkspaceIdentity string
	RemoteSessionID   string
}

// referenceID 生成稳定的引用身份；空 ID 不依赖 label 顺序。
func referenceID(kind ReferenceKind, destination, label, detail string) string {
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte(string(kind)))
	_, _ = hasher.Write([]byte{0})
	_, _ = hasher.Write([]byte(destination))
	_, _ = hasher.Write([]byte{0})
	_, _ = hasher.Write([]byte(label))
	_, _ = hasher.Write([]byte{0})
	_, _ = hasher.Write([]byte(detail))
	return fmt.Sprintf("%s_%x", kind, hasher.Sum64())
}

// Validate 校验引用类型、目的地与上下文载荷。
func (r DraftReference) Validate() error {
	if !IsValidReferenceKind(r.Kind) {
		return fmt.Errorf("未知引用类型 %q", r.Kind)
	}
	for _, field := range []string{r.ID, r.Label, r.Destination, r.Token, r.Markdown,
		r.Metadata.WorkspacePath, r.Metadata.WorkspaceIdentity, r.Metadata.RemoteSessionID,
		r.Metadata.Source, r.Metadata.Detail} {
		if len(field) > MaxReferenceFieldBytes {
			return fmt.Errorf("引用字段超过长度上限")
		}
	}
	if IsContextReferenceKind(r.Kind) {
		return r.validateContext()
	}
	if strings.TrimSpace(r.Destination) == "" {
		// 技能与子代理允许只靠 label 表达；其余引用必须有独立目的地。
		if r.Kind != ReferenceKindSkill && r.Kind != ReferenceKindSubagent {
			return fmt.Errorf("引用缺少目的地")
		}
	}
	switch r.Kind {
	case ReferenceKindPlugin:
		if !ValidatePluginStableID(r.Destination) {
			return fmt.Errorf("plugin 引用身份非法")
		}
	case ReferenceKindMCP:
		if !IsValidMCPReferenceName(r.Destination) {
			return fmt.Errorf("mcp 引用身份非法")
		}
	}
	return nil
}

func (r DraftReference) validateContext() error {
	if r.Context == nil {
		return fmt.Errorf("上下文引用缺少载荷")
	}
	context := r.Context
	if context.SourcePath != "" && len(context.SourcePath) > MaxReferenceFieldBytes {
		return fmt.Errorf("上下文引用路径超过上限")
	}
	for _, field := range []string{context.SelectedText, context.Comment, context.PageURL,
		context.PageTitle, context.TagName, context.Role, context.AccessibleName,
		context.Selector, context.Text, context.SlidePart, context.ElementID, context.NodeName,
		context.NodeType, context.NodePath, context.SessionID, context.Path,
		context.SourceFingerprint, context.TextFingerprint} {
		if len(field) > MaxContextReferenceTextSize {
			return fmt.Errorf("上下文引用文本超过上限")
		}
	}
	switch r.Kind {
	case ReferenceKindCodeComment:
		if strings.TrimSpace(context.SourcePath) == "" || context.StartLine <= 0 ||
			context.EndLine < context.StartLine || strings.TrimSpace(context.SelectedText) == "" {
			return fmt.Errorf("代码评论引用缺少路径/行号/选段")
		}
	case ReferenceKindWebElement:
		if strings.TrimSpace(context.PageURL) == "" || strings.TrimSpace(context.TagName) == "" {
			return fmt.Errorf("Web 元素引用缺少 URL/Tag")
		}
	case ReferenceKindPptxElement:
		if strings.TrimSpace(context.SourcePath) == "" || strings.TrimSpace(context.ElementID) == "" {
			return fmt.Errorf("PPTX 元素引用缺少来源/元素")
		}
		if context.SlideIndex < 0 {
			return fmt.Errorf("PPTX 元素引用页索引非法")
		}
		if context.NodeType != "" && !IsValidPptxElementType(PptxElementType(context.NodeType)) {
			return fmt.Errorf("PPTX 元素引用类型非法")
		}
		if !pptxFinite(context.BoundsX, context.BoundsY, context.BoundsWidth, context.BoundsHeight) ||
			context.BoundsWidth < 0 || context.BoundsHeight < 0 {
			return fmt.Errorf("PPTX 元素引用矩形非法")
		}
		if context.ZIndex < 0 || context.RowIndex < 0 || context.CellIndex < 0 {
			return fmt.Errorf("PPTX 元素引用层级/单元格坐标非法")
		}
		if context.SourceFingerprint != "" && !isSHA256Fingerprint(context.SourceFingerprint) {
			return fmt.Errorf("PPTX 来源指纹非法")
		}
		if context.TextFingerprint != "" && !isSHA256Fingerprint(context.TextFingerprint) {
			return fmt.Errorf("PPTX 文本指纹非法")
		}
	case ReferenceKindSessionSelection:
		if strings.TrimSpace(context.Text) == "" {
			return fmt.Errorf("会话选区引用缺少文本")
		}
	}
	return nil
}

// Equal 按业务字段比较；token 位置是派生值，不参与。
func (r DraftReference) Equal(other DraftReference) bool {
	if r.ID != other.ID || r.Kind != other.Kind || r.Label != other.Label ||
		r.Destination != other.Destination || r.Token != other.Token ||
		r.Markdown != other.Markdown || r.Metadata != other.Metadata ||
		r.Stale != other.Stale || r.Detached != other.Detached || r.CapturedAt != other.CapturedAt {
		return false
	}
	if (r.Context == nil) != (other.Context == nil) {
		return false
	}
	return r.Context == nil || *r.Context == *other.Context
}

// Clone 返回可安全修改的副本。
func (r DraftReference) Clone() DraftReference {
	cloned := r
	if r.Context != nil {
		context := *r.Context
		cloned.Context = &context
	}
	return cloned
}

// ReferenceFromCandidate 把候选转成结构化引用；作用域由调用方补齐。
func ReferenceFromCandidate(candidate MentionCandidate) DraftReference {
	reference := DraftReference{
		ID:          candidate.ID,
		Kind:        candidate.ReferenceKind(),
		Label:       candidate.Label,
		Destination: candidate.ReferenceDestination(),
		Token:       candidate.InsertionText(),
		Markdown:    candidate.CanonicalMarkdown(),
		Metadata: ReferenceMetadata{
			Source: candidate.Source,
			Detail: candidate.RelativePath,
		},
	}
	if candidate.Category == MentionCategoryPrompts {
		reference.Token = ""
	}
	return reference
}

func fillReferenceDefaults(reference DraftReference) DraftReference {
	reference.Label = strings.TrimSpace(reference.Label)
	reference.Destination = strings.TrimSpace(reference.Destination)
	reference.Token = strings.TrimSpace(reference.Token)
	reference.Markdown = strings.TrimSpace(reference.Markdown)
	reference.Metadata.WorkspacePath = strings.TrimSpace(reference.Metadata.WorkspacePath)
	reference.Metadata.WorkspaceIdentity = strings.TrimSpace(reference.Metadata.WorkspaceIdentity)
	reference.Metadata.RemoteSessionID = strings.TrimSpace(reference.Metadata.RemoteSessionID)
	reference.Metadata.Source = strings.TrimSpace(reference.Metadata.Source)
	reference.Metadata.Detail = strings.TrimSpace(reference.Metadata.Detail)
	if reference.ID == "" {
		reference.ID = referenceID(reference.Kind, reference.Destination, reference.Label,
			reference.Metadata.Detail)
	}
	if IsContextReferenceKind(reference.Kind) {
		return reference
	}
	if reference.Token == "" {
		switch reference.Kind {
		case ReferenceKindFile, ReferenceKindDirectory, ReferenceKindSubagent,
			ReferenceKindWhiteboard:
			reference.Token = "@" + reference.Label
		case ReferenceKindSkill:
			reference.Token = "$" + reference.Label
		case ReferenceKindSession:
			reference.Token = "#" + reference.Destination
		case ReferenceKindPlugin, ReferenceKindMCP:
			reference.Token = "@" + reference.Label
		case ReferenceKindCommand:
			reference.Token = "/" + reference.Destination
		}
	}
	if reference.Markdown == "" {
		switch reference.Kind {
		case ReferenceKindFile:
			reference.Markdown = BuildFileMentionMarkdown(reference.Destination, reference.Label, "file")
		case ReferenceKindDirectory:
			reference.Markdown = BuildFileMentionMarkdown(reference.Destination, reference.Label, "directory")
		case ReferenceKindSkill:
			reference.Markdown = BuildSkillMentionMarkdown(reference.Label, reference.Destination)
		case ReferenceKindSubagent:
			reference.Markdown = BuildSubagentMentionMarkdown(reference.Label)
		case ReferenceKindSession:
			reference.Markdown = BuildSessionMentionMarkdown(reference.Destination, reference.Label)
		case ReferenceKindPlugin:
			reference.Markdown = BuildPluginMentionMarkdown(reference.Label, reference.Destination)
		case ReferenceKindMCP:
			reference.Markdown = BuildMCPMentionMarkdown(reference.Label, reference.Destination)
		case ReferenceKindCommand:
			reference.Markdown = BuildCommandMentionMarkdown(reference.Destination)
		default:
			reference.Markdown = reference.Token
		}
	}
	return reference
}

// isSHA256Fingerprint 判断 sha256:<64 位小写 hex> 形式的指纹。
func isSHA256Fingerprint(value string) bool {
	const prefix = "sha256:"
	if !strings.HasPrefix(value, prefix) || len(value) != len(prefix)+64 {
		return false
	}
	for _, r := range value[len(prefix):] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func referenceDedupeKey(reference DraftReference) string {
	if reference.Context != nil {
		context := reference.Context
		return strings.Join([]string{string(reference.Kind), context.SourcePath,
			fmt.Sprint(context.StartLine, context.EndLine), context.PageURL, context.ElementID,
			context.SessionID, context.Path, context.SelectedText, context.Text}, "\x00")
	}
	// mention 引用同一文件可以重复出现；ID 由 AddReference 保证每次插入唯一。
	return strings.Join([]string{string(reference.Kind), reference.ID, reference.Destination, reference.Label}, "\x00")
}
