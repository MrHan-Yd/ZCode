package contracts

import "encoding/json"

// ND17 会话行模型：与 V4 conversationRowSchema 对齐的自包含判别联合。
//
// 行是投影的唯一副本：渲染任一行不需要读取其他行。装饰载荷（display/progress/
// outputPreview）解析失败只清空该载荷，不改变行本身与执行事实。

// ConversationRowKind 是会话行类型闭集。
type ConversationRowKind string

const (
	RowTurnHeader     ConversationRowKind = "turnHeader"
	RowUserInput      ConversationRowKind = "userInput"
	RowAssistantText  ConversationRowKind = "assistantText"
	RowReasoning      ConversationRowKind = "reasoning"
	RowToolCall       ConversationRowKind = "toolCall"
	RowArtifact       ConversationRowKind = "artifact"
	RowSubagent       ConversationRowKind = "subagent"
	RowHookInvocation ConversationRowKind = "hookInvocation"
	RowTimelineMarker ConversationRowKind = "timelineMarker"
)

var conversationRowKinds = map[ConversationRowKind]struct{}{
	RowTurnHeader: {}, RowUserInput: {}, RowAssistantText: {}, RowReasoning: {},
	RowToolCall: {}, RowArtifact: {}, RowSubagent: {}, RowHookInvocation: {}, RowTimelineMarker: {},
}

// IsValidConversationRowKind 报告 kind 是否属于协议闭集。
func IsValidConversationRowKind(kind ConversationRowKind) bool {
	_, ok := conversationRowKinds[kind]
	return ok
}

// RowActions 是行级可用动作；只下发 true 的键。
type RowActions struct {
	CanFork         bool
	CanEdit         bool
	CanRetry        bool
	CanRewindFiles  bool
	EditDisposition string
}

// ConversationRow 是九类行的联合投影；按 Kind 读取对应字段。
type ConversationRow struct {
	RowID         int64
	TurnID        string
	Kind          ConversationRowKind
	EntityID      string
	ProductTurnID string
	Visibility    string
	CreatedAt     float64
	CreatedAtSeq  int64
	Actions       RowActions

	// turnHeader
	Origin            string
	ExecutionKind     string
	SourceCommandID   string
	HistoryRoundCount int
	State             string
	StartedAt         *float64
	EndedAt           *float64
	ActiveMs          *float64
	FileChanges       *TurnFileChanges
	WorkSegments      []TurnWorkSegment
	// WorkflowLaunch 是启动轮/设置轮的工作流元数据；解析失败只丢卡，不拒行。
	WorkflowLaunch *WorkflowLaunchMeta

	// userInput
	Text                 string
	EpilogueStart        *int
	Guided               bool
	RootSourceCommandID  string
	ClientID             string
	OrchestrationEnabled bool
	Attachments          []UserInputAttachment

	// assistantText / reasoning
	AssistantResponseID string
	Model               string
	Feedback            string
	DurationMs          *float64

	// toolCall
	ToolCallID            string
	ToolName              string
	ToolStatus            string
	InputText             string
	Input                 json.RawMessage
	CUAApp                *CUAAppIdentity
	Output                *ToolOutput
	Display               *ToolDisplay
	Error                 *ToolError
	Progress              *ToolProgress
	OutputPreview         *ExecutionOutputPreview
	ApprovalInteractionID string
	Backgrounded          bool
	WorkID                string

	// artifact
	Artifact *ArtifactRowInfo

	// subagent
	ParentToolCallID string
	SubagentType     string
	SubagentStatus   string
	SummaryText      string
	ChildSessionID   string

	// hookInvocation
	HookInvocationID string
	HookEventName    string
	HookCount        int
	HookState        string
	HookLane         string
	AnchorToolCallID string
	HookExecutions   []HookExecutionInfo

	// timelineMarker
	Lane   string
	Marker *TimelineMarker
}

// BodyText 返回可显示正文：assistantText/reasoning 共用 text 字段。
func (r ConversationRow) BodyText() string {
	return r.Text
}

// TurnFileChanges 是轮级文件摘要的权威计数。
type TurnFileChanges struct {
	Additions int
	Deletions int
	Files     int
	State     string
}

// TurnWorkSegment 是 guide 产生的视觉工作段。
type TurnWorkSegment struct {
	SegmentID       string
	TriggerEntityID string
	StartedAt       float64
	EndedAt         *float64
	ActiveMs        *float64
}

// UserInputAttachment 是用户输入已发送附件的展示引用。
type UserInputAttachment struct {
	Ref        string
	FileName   string
	Mime       string
	Bytes      int64
	PreviewRef string
}

// CUAAppIdentity 是 Computer Use 目标应用身份。
type CUAAppIdentity struct {
	PID      int64
	Name     string
	BundleID string
}

// ToolOutput 是工具终态输出：文本、可选结构化 display 与截断引用。
type ToolOutput struct {
	Text      string
	Display   *ToolDisplay
	Truncated *ToolTruncation
}

// ToolTruncation 指明终态输出被截断后的完整内容引用。
type ToolTruncation struct {
	TotalBytes int64
	Ref        string
}

// ToolDisplay 是工具展示载荷的受控子集；未知 kind 只保留 Kind。
type ToolDisplay struct {
	Kind       string
	FilePath   string
	Additions  int
	Deletions  int
	Files      []ToolDisplayFile
	Output     string
	Truncated  bool
	OutputPath string
	// CausalityGraph 仅 create_workflow 工具行携带。
	CausalityGraph  *WorkflowCausalityGraph
	Status          string
	Message         string
	Error           string
	TaskID          string
	TaskType        string
	TaskStatus      string
	RetrievalStatus string
	ServerName      string
	ToolName        string
	Description     string
	AppKey          string
	AppDisplayName  string
	UnavailableCode string
}

// ToolDisplayFile 是 file_diffs 中的单个文件项。
type ToolDisplayFile struct {
	FilePath  string
	Additions int
	Deletions int
}

// ToolError 是 status=error 时的错误码与消息。
type ToolError struct {
	Code    string
	Message string
}

// ToolProgress 是 replayable 运行中的有界进度。
type ToolProgress struct {
	Bytes       int64
	PreviewLine string
	UpdatedAt   float64
}

// ExecutionOutputPreview 是运行中/后台 Bash 的有界输出。
type ExecutionOutputPreview struct {
	Text           string
	FullText       string
	TotalLines     int64
	TotalBytes     int64
	LinesEstimated bool
}

// ArtifactRowInfo 是分享结果物行的展示字段。
type ArtifactRowInfo struct {
	VersionID   string
	LogicalKey  string
	DisplayName string
	Type        string
	MimeType    string
	SizeBytes   int64
	Ref         string
}

// HookExecutionInfo 是单条 Hook 执行的 client-safe 摘要。
type HookExecutionInfo struct {
	HookRunID   string
	Index       int
	DidExecute  bool
	State       string
	Outcome     string
	BlockReason string
	DurationMs  *float64
	DisplayName string
	SourceKind  string
	PluginName  string
	ToolName    string
}

// TimelineMarker 是时间线 marker 的判别载荷。
type TimelineMarker struct {
	Type              string
	Origin            string
	Status            string
	TokensBefore      *int64
	TokensAfter       *int64
	SummaryRef        string
	ParentSessionID   string
	ParentRowID       int64
	ChildSessionID    string
	AtRowID           int64
	FromProvider      string
	FromModel         string
	ToProvider        string
	ToModel           string
	ToThought         string
	Objective         string
	PreviousObjective string
	Iteration         int64
	Outcome           string
	Detail            string
	Attempt           int64
	ReasonCode        string
	CheckpointID      string
}

var validRowStates = map[string]struct{}{
	"running": {}, "completedSuccess": {}, "completedInterrupted": {}, "failed": {},
}

var validTextStates = map[string]struct{}{
	"streaming": {}, "complete": {}, "interrupted": {}, "failed": {},
}

var validReasoningStates = map[string]struct{}{
	"streaming": {}, "complete": {}, "interrupted": {},
}

var validToolStatuses = map[string]struct{}{
	"inputStreaming": {}, "pendingApproval": {}, "running": {},
	"success": {}, "error": {}, "cancelled": {},
}

var validSubagentStatuses = map[string]struct{}{
	"running": {}, "success": {}, "failed": {}, "cancelled": {},
}

var validUserInputOrigins = map[string]struct{}{
	"realUser": {}, "backgroundResult": {}, "goalContinuation": {},
	"mailbox": {}, "synthetic": {}, "workflowLaunch": {},
}

var validTurnOrigins = map[string]struct{}{
	"userInput": {}, "backgroundResult": {}, "goalContinuation": {},
	"editRerun": {}, "workflowLaunch": {},
}

var validMarkerTypes = map[string]struct{}{
	"compact": {}, "forkNotice": {}, "forkCreated": {}, "modelChange": {},
	"goalSet": {}, "goalVerify": {}, "retryNotice": {}, "checkpointRestored": {},
}

var validMarkerLanes = map[string]struct{}{
	"assistantWork": {}, "turnTailBoundary": {}, "lightBoundary": {},
}

var validCompactOrigins = map[string]struct{}{"manual": {}, "auto": {}}

var validCompactStatuses = map[string]struct{}{
	"running": {}, "success": {}, "failed": {}, "noop": {}, "cancelled": {},
}

var validHookStates = map[string]struct{}{"running": {}, "completed": {}, "failed": {}}

var validHookEvents = map[string]struct{}{
	"SessionStart": {}, "UserPromptSubmit": {}, "PreToolUse": {}, "PermissionRequest": {},
	"PostToolUse": {}, "PostToolUseFailure": {}, "Stop": {},
}

func stateValid(set map[string]struct{}, value string) bool {
	_, ok := set[value]
	return ok
}
