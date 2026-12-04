package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ND17 行窗口解码：结构性字段严格校验，装饰载荷隔离失败。
//
// 规则来自 rows.ts / toolDisplay.ts / apply.ts：
// - kind 必须属于闭集，rowId 与 turnId 是行身份；
// - display / progress / outputPreview 解析失败只丢该子载荷，不拒整条 row；
// - timelineMarker 的 marker 是结构性载荷，缺失或未知 type 拒绝该行。

type conversationRowWire struct {
	RowID         int64           `json:"rowId"`
	TurnID        string          `json:"turnId"`
	Kind          string          `json:"kind"`
	EntityID      string          `json:"entityId"`
	ProductTurnID string          `json:"productTurnId"`
	Visibility    string          `json:"visibility"`
	CreatedAt     float64         `json:"createdAt"`
	CreatedAtSeq  int64           `json:"createdAtSeq"`
	Actions       *rowActionsWire `json:"actions"`

	Origin            string                `json:"origin"`
	ExecutionKind     string                `json:"executionKind"`
	SourceCommandID   string                `json:"sourceCommandId"`
	HistoryRoundCount int                   `json:"historyRoundCount"`
	State             string                `json:"state"`
	StartedAt         *float64              `json:"startedAt"`
	EndedAt           *float64              `json:"endedAt"`
	ActiveMs          *float64              `json:"activeMs"`
	FileChanges       *turnFileChangesWire  `json:"fileChanges"`
	WorkSegments      []turnWorkSegmentWire `json:"workSegments"`
	WorkflowLaunch    json.RawMessage       `json:"workflowLaunch"`

	Text                 string               `json:"text"`
	EpilogueStart        *int                 `json:"epilogueStart"`
	Guided               bool                 `json:"guided"`
	RootSourceCommandID  string               `json:"rootSourceCommandId"`
	ClientID             string               `json:"clientId"`
	OrchestrationEnabled bool                 `json:"orchestrationEnabled"`
	Attachments          []userAttachmentWire `json:"attachments"`

	AssistantResponseID string   `json:"assistantResponseId"`
	Model               string   `json:"model"`
	Feedback            string   `json:"feedback"`
	DurationMs          *float64 `json:"durationMs"`

	ToolCallID            string          `json:"toolCallId"`
	ToolName              string          `json:"toolName"`
	Status                string          `json:"status"`
	InputText             string          `json:"inputText"`
	Input                 json.RawMessage `json:"input"`
	CUAApp                *cuaAppWire     `json:"cuaApp"`
	Output                json.RawMessage `json:"output"`
	Display               json.RawMessage `json:"display"`
	Error                 *toolErrorWire  `json:"error"`
	Progress              json.RawMessage `json:"progress"`
	OutputPreview         json.RawMessage `json:"outputPreview"`
	ApprovalInteractionID string          `json:"approvalInteractionId"`
	Backgrounded          bool            `json:"backgrounded"`
	WorkID                string          `json:"workId"`

	ArtifactVersionID   string `json:"artifactVersionId"`
	LogicalArtifactKey  string `json:"logicalArtifactKey"`
	ArtifactDisplayName string `json:"displayName"`
	ArtifactType        string `json:"artifactType"`
	MimeType            string `json:"mimeType"`
	SizeBytes           int64  `json:"sizeBytes"`
	ArtifactRef         string `json:"ref"`

	ParentToolCallID string `json:"parentToolCallId"`
	SubagentType     string `json:"subagentType"`
	SummaryText      string `json:"summaryText"`
	ChildSessionID   string `json:"childSessionId"`

	HookInvocationID string              `json:"hookInvocationId"`
	HookEventName    string              `json:"hookEventName"`
	HookCount        int                 `json:"hookCount"`
	Lane             string              `json:"lane"`
	AnchorToolCallID string              `json:"anchorToolCallId"`
	HookExecutions   []hookExecutionWire `json:"executions"`

	Marker json.RawMessage `json:"marker"`
}

type rowActionsWire struct {
	CanFork         bool   `json:"canFork"`
	CanEdit         bool   `json:"canEdit"`
	CanRetry        bool   `json:"canRetry"`
	CanRewindFiles  bool   `json:"canRewindFiles"`
	EditDisposition string `json:"editDisposition"`
}

type turnFileChangesWire struct {
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Files     int    `json:"files"`
	State     string `json:"state"`
}

type turnWorkSegmentWire struct {
	SegmentID       string   `json:"segmentId"`
	TriggerEntityID string   `json:"triggerEntityId"`
	StartedAt       float64  `json:"startedAt"`
	EndedAt         *float64 `json:"endedAt"`
	ActiveMs        *float64 `json:"activeMs"`
}

type userAttachmentWire struct {
	Ref        string `json:"ref"`
	FileName   string `json:"fileName"`
	Mime       string `json:"mime"`
	Bytes      int64  `json:"bytes"`
	PreviewRef string `json:"previewRef"`
}

type cuaAppWire struct {
	PID      int64  `json:"pid"`
	Name     string `json:"name"`
	BundleID string `json:"bundleId"`
}

type toolErrorWire struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type toolOutputWire struct {
	Text      string              `json:"text"`
	Display   json.RawMessage     `json:"display"`
	Truncated *toolTruncationWire `json:"truncated"`
}

type toolTruncationWire struct {
	TotalBytes int64  `json:"totalBytes"`
	Ref        string `json:"ref"`
}

type toolProgressWire struct {
	Bytes       int64   `json:"bytes"`
	PreviewLine string  `json:"previewLine"`
	UpdatedAt   float64 `json:"updatedAt"`
}

type executionPreviewWire struct {
	Text           string `json:"text"`
	FullText       string `json:"fullText"`
	TotalLines     int64  `json:"totalLines"`
	TotalBytes     int64  `json:"totalBytes"`
	LinesEstimated bool   `json:"linesEstimated"`
}

type hookExecutionWire struct {
	HookRunID   string   `json:"hookRunId"`
	Index       int      `json:"hookIndex"`
	DidExecute  bool     `json:"didExecute"`
	State       string   `json:"state"`
	Outcome     string   `json:"outcome"`
	BlockReason string   `json:"blockReason"`
	DurationMs  *float64 `json:"durationMs"`
	DisplayName string   `json:"displayName"`
	SourceKind  string   `json:"sourceKind"`
	PluginName  string   `json:"pluginName"`
	ToolName    string   `json:"toolName"`
}

type toolDisplayWire struct {
	Kind            string            `json:"kind"`
	FilePath        string            `json:"filePath"`
	Additions       int               `json:"additions"`
	Deletions       int               `json:"deletions"`
	Files           []toolDisplayFile `json:"files"`
	Output          string            `json:"output"`
	Truncated       bool              `json:"truncated"`
	OutputPath      string            `json:"outputPath"`
	Status          string            `json:"status"`
	Message         string            `json:"message"`
	Error           string            `json:"error"`
	TaskID          string            `json:"taskId"`
	TaskType        string            `json:"taskType"`
	TaskStatus      string            `json:"taskStatus"`
	RetrievalStatus string            `json:"retrievalStatus"`
	ServerName      string            `json:"serverName"`
	ToolName        string            `json:"toolName"`
	Description     string            `json:"description"`
	App             *struct {
		AppKey      string `json:"appKey"`
		DisplayName string `json:"displayName"`
	} `json:"app"`
	Unavailable *struct {
		Code string `json:"code"`
	} `json:"unavailable"`
	CausalityGraph json.RawMessage `json:"causalityGraph"`
}

type toolDisplayFile struct {
	FilePath  string `json:"filePath"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
}

type timelineMarkerWire struct {
	Type              string `json:"type"`
	Origin            string `json:"origin"`
	Status            string `json:"status"`
	TokensBefore      *int64 `json:"tokensBefore"`
	TokensAfter       *int64 `json:"tokensAfter"`
	SummaryRef        string `json:"summaryRef"`
	ParentSessionID   string `json:"parentSessionId"`
	ParentRowID       int64  `json:"parentRowId"`
	ChildSessionID    string `json:"childSessionId"`
	AtRowID           int64  `json:"atRowId"`
	FromProvider      string `json:"fromProvider"`
	FromModel         string `json:"fromModel"`
	ToProvider        string `json:"toProvider"`
	ToModel           string `json:"toModel"`
	ToThought         string `json:"toThought"`
	Objective         string `json:"objective"`
	PreviousObjective string `json:"previousObjective"`
	Iteration         int64  `json:"iteration"`
	Outcome           string `json:"outcome"`
	Detail            string `json:"detail"`
	Attempt           int64  `json:"attempt"`
	ReasonCode        string `json:"reasonCode"`
	CheckpointID      string `json:"checkpointId"`
}

// DecodeConversationRows 严格解码 rows.window；任一行非法时整体失败。
func DecodeConversationRows(raw []json.RawMessage) ([]ConversationRow, error) {
	rows := make([]ConversationRow, 0, len(raw))
	for _, item := range raw {
		row, err := DecodeConversationRow(item)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// DecodeConversationRow 解码单行并校验结构字段。
func DecodeConversationRow(raw json.RawMessage) (ConversationRow, error) {
	if len(raw) == 0 {
		return ConversationRow{}, fmt.Errorf("会话行缺少内容")
	}
	var wire conversationRowWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return ConversationRow{}, fmt.Errorf("解析会话行失败: %w", err)
	}
	kind := ConversationRowKind(wire.Kind)
	if !IsValidConversationRowKind(kind) {
		return ConversationRow{}, fmt.Errorf("会话行类型非法 %q", wire.Kind)
	}
	if wire.RowID < 0 {
		return ConversationRow{}, fmt.Errorf("会话行 %d rowId 非法", wire.RowID)
	}
	if strings.TrimSpace(wire.TurnID) == "" {
		return ConversationRow{}, fmt.Errorf("会话行 %d 缺少 turnId", wire.RowID)
	}
	row := ConversationRow{
		RowID: wire.RowID, TurnID: wire.TurnID, Kind: kind,
		EntityID: wire.EntityID, ProductTurnID: wire.ProductTurnID,
		Visibility: wire.Visibility, CreatedAt: wire.CreatedAt, CreatedAtSeq: wire.CreatedAtSeq,
		Origin: wire.Origin, ExecutionKind: wire.ExecutionKind,
		SourceCommandID: wire.SourceCommandID, HistoryRoundCount: wire.HistoryRoundCount,
		State: wire.State, StartedAt: wire.StartedAt, EndedAt: wire.EndedAt, ActiveMs: wire.ActiveMs,
		Text: wire.Text, EpilogueStart: wire.EpilogueStart, Guided: wire.Guided,
		RootSourceCommandID: wire.RootSourceCommandID, ClientID: wire.ClientID,
		OrchestrationEnabled: wire.OrchestrationEnabled,
		AssistantResponseID:  wire.AssistantResponseID, Model: wire.Model,
		Feedback: wire.Feedback, DurationMs: wire.DurationMs,
		ToolCallID: wire.ToolCallID, ToolName: wire.ToolName, ToolStatus: wire.Status,
		InputText: wire.InputText, Input: wire.Input,
		ApprovalInteractionID: wire.ApprovalInteractionID,
		Backgrounded:          wire.Backgrounded, WorkID: wire.WorkID,
		ParentToolCallID: wire.ParentToolCallID, SubagentType: wire.SubagentType,
		SubagentStatus: wire.Status, SummaryText: wire.SummaryText,
		ChildSessionID:   wire.ChildSessionID,
		HookInvocationID: wire.HookInvocationID, HookEventName: wire.HookEventName,
		HookState: "", HookCount: wire.HookCount, HookLane: wire.Lane,
		AnchorToolCallID: wire.AnchorToolCallID, Lane: wire.Lane,
	}
	if wire.Actions != nil {
		row.Actions = RowActions{
			CanFork: wire.Actions.CanFork, CanEdit: wire.Actions.CanEdit,
			CanRetry: wire.Actions.CanRetry, CanRewindFiles: wire.Actions.CanRewindFiles,
			EditDisposition: wire.Actions.EditDisposition,
		}
	}
	row.Attachments = decodeAttachments(wire.Attachments)
	if wire.CUAApp != nil {
		row.CUAApp = &CUAAppIdentity{PID: wire.CUAApp.PID, Name: wire.CUAApp.Name, BundleID: wire.CUAApp.BundleID}
	}
	if wire.Error != nil {
		row.Error = &ToolError{Code: wire.Error.Code, Message: wire.Error.Message}
	}
	row.Output = decodeToolOutput(wire.Output)
	row.Display = parseToolDisplay(wire.Display)
	row.WorkflowLaunch = ParseWorkflowLaunch(wire.WorkflowLaunch)
	row.Progress = decodeToolProgress(wire.Progress)
	row.OutputPreview = decodeExecutionPreview(wire.OutputPreview)
	if wire.FileChanges != nil {
		row.FileChanges = &TurnFileChanges{
			Additions: wire.FileChanges.Additions, Deletions: wire.FileChanges.Deletions,
			Files: wire.FileChanges.Files, State: wire.FileChanges.State,
		}
	}
	for _, segment := range wire.WorkSegments {
		row.WorkSegments = append(row.WorkSegments, TurnWorkSegment{
			SegmentID: segment.SegmentID, TriggerEntityID: segment.TriggerEntityID,
			StartedAt: segment.StartedAt, EndedAt: segment.EndedAt, ActiveMs: segment.ActiveMs,
		})
	}
	for _, execution := range wire.HookExecutions {
		row.HookExecutions = append(row.HookExecutions, HookExecutionInfo{
			HookRunID: execution.HookRunID, Index: execution.Index, DidExecute: execution.DidExecute,
			State: execution.State, Outcome: execution.Outcome, BlockReason: execution.BlockReason,
			DurationMs: execution.DurationMs, DisplayName: execution.DisplayName,
			SourceKind: execution.SourceKind, PluginName: execution.PluginName, ToolName: execution.ToolName,
		})
	}
	if kind == RowArtifact {
		if strings.TrimSpace(wire.ArtifactDisplayName) == "" || strings.TrimSpace(wire.ArtifactType) == "" {
			return ConversationRow{}, fmt.Errorf("会话行 %d 产物字段非法", wire.RowID)
		}
		row.Artifact = &ArtifactRowInfo{
			VersionID: wire.ArtifactVersionID, LogicalKey: wire.LogicalArtifactKey,
			DisplayName: wire.ArtifactDisplayName, Type: wire.ArtifactType,
			MimeType: wire.MimeType, SizeBytes: wire.SizeBytes, Ref: wire.ArtifactRef,
		}
	}
	if kind == RowTimelineMarker {
		marker, err := parseTimelineMarker(wire.Marker)
		if err != nil {
			return ConversationRow{}, fmt.Errorf("会话行 %d: %w", wire.RowID, err)
		}
		row.Marker = marker
	}
	if kind == RowHookInvocation {
		row.HookState = wire.State
	}
	if err := validateRowState(row); err != nil {
		return ConversationRow{}, err
	}
	return row, nil
}

func validateRowState(row ConversationRow) error {
	switch row.Kind {
	case RowTurnHeader:
		if !stateValid(validTurnOrigins, row.Origin) || !stateValid(validRowStates, row.State) {
			return fmt.Errorf("会话行 %d 轮头状态非法", row.RowID)
		}
	case RowUserInput:
		if !stateValid(validUserInputOrigins, row.Origin) {
			return fmt.Errorf("会话行 %d 用户输入来源非法 %q", row.RowID, row.Origin)
		}
	case RowAssistantText:
		if !stateValid(validTextStates, row.State) {
			return fmt.Errorf("会话行 %d 助手文本状态非法 %q", row.RowID, row.State)
		}
	case RowReasoning:
		if !stateValid(validReasoningStates, row.State) {
			return fmt.Errorf("会话行 %d 推理状态非法 %q", row.RowID, row.State)
		}
	case RowToolCall:
		if !stateValid(validToolStatuses, row.ToolStatus) {
			return fmt.Errorf("会话行 %d 工具状态非法 %q", row.RowID, row.ToolStatus)
		}
		if row.ToolStatus == "error" && row.Error == nil {
			return fmt.Errorf("会话行 %d 失败工具缺少 error", row.RowID)
		}
	case RowSubagent:
		if !stateValid(validSubagentStatuses, row.SubagentStatus) {
			return fmt.Errorf("会话行 %d 子代理状态非法 %q", row.RowID, row.SubagentStatus)
		}
	case RowHookInvocation:
		if row.HookCount <= 0 || !stateValid(validHookStates, row.HookState) || !stateValid(validHookEvents, row.HookEventName) {
			return fmt.Errorf("会话行 %d Hook 行字段非法", row.RowID)
		}
	}
	if row.Kind == RowTimelineMarker && row.Lane != "" && !stateValid(validMarkerLanes, row.Lane) {
		return fmt.Errorf("会话行 %d marker lane 非法 %q", row.RowID, row.Lane)
	}
	return nil
}
