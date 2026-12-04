package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

func decodeAttachments(wire []userAttachmentWire) []UserInputAttachment {
	if len(wire) == 0 {
		return nil
	}
	result := make([]UserInputAttachment, 0, len(wire))
	for _, item := range wire {
		result = append(result, UserInputAttachment{
			Ref: item.Ref, FileName: item.FileName, Mime: item.Mime,
			Bytes: item.Bytes, PreviewRef: item.PreviewRef,
		})
	}
	return result
}

func decodeToolOutput(raw json.RawMessage) *ToolOutput {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var wire toolOutputWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil
	}
	output := &ToolOutput{Text: wire.Text, Display: parseToolDisplay(wire.Display)}
	if wire.Truncated != nil {
		output.Truncated = &ToolTruncation{TotalBytes: wire.Truncated.TotalBytes, Ref: wire.Truncated.Ref}
	}
	return output
}

func parseToolDisplay(raw json.RawMessage) *ToolDisplay {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var wire toolDisplayWire
	if err := json.Unmarshal(raw, &wire); err != nil || strings.TrimSpace(wire.Kind) == "" {
		return nil
	}
	display := &ToolDisplay{
		Kind: wire.Kind, FilePath: wire.FilePath, Additions: wire.Additions, Deletions: wire.Deletions,
		Output: wire.Output, Truncated: wire.Truncated, OutputPath: wire.OutputPath,
		Status: wire.Status, Message: wire.Message, Error: wire.Error,
		TaskID: wire.TaskID, TaskType: wire.TaskType, TaskStatus: wire.TaskStatus,
		RetrievalStatus: wire.RetrievalStatus, ServerName: wire.ServerName,
		ToolName: wire.ToolName, Description: wire.Description,
	}
	if wire.App != nil {
		display.AppKey, display.AppDisplayName = wire.App.AppKey, wire.App.DisplayName
	}
	if wire.Unavailable != nil {
		display.UnavailableCode = wire.Unavailable.Code
	}
	if wire.Kind == "create_workflow" {
		display.CausalityGraph = ParseWorkflowCausalityGraph(wire.CausalityGraph)
	}
	for _, file := range wire.Files {
		display.Files = append(display.Files, ToolDisplayFile{
			FilePath: file.FilePath, Additions: file.Additions, Deletions: file.Deletions,
		})
	}
	return display
}

func decodeToolProgress(raw json.RawMessage) *ToolProgress {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var wire toolProgressWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil
	}
	return &ToolProgress{Bytes: wire.Bytes, PreviewLine: wire.PreviewLine, UpdatedAt: wire.UpdatedAt}
}

func decodeExecutionPreview(raw json.RawMessage) *ExecutionOutputPreview {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var wire executionPreviewWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil
	}
	return &ExecutionOutputPreview{
		Text: wire.Text, FullText: wire.FullText, TotalLines: wire.TotalLines,
		TotalBytes: wire.TotalBytes, LinesEstimated: wire.LinesEstimated,
	}
}

func parseTimelineMarker(raw json.RawMessage) (*TimelineMarker, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("时间线 marker 缺少载荷")
	}
	var wire timelineMarkerWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析时间线 marker 失败: %w", err)
	}
	if !stateValid(validMarkerTypes, wire.Type) {
		return nil, fmt.Errorf("时间线 marker 类型非法 %q", wire.Type)
	}
	marker := &TimelineMarker{
		Type: wire.Type, Origin: wire.Origin, Status: wire.Status,
		TokensBefore: wire.TokensBefore, TokensAfter: wire.TokensAfter,
		SummaryRef: wire.SummaryRef, ParentSessionID: wire.ParentSessionID, ParentRowID: wire.ParentRowID,
		ChildSessionID: wire.ChildSessionID, AtRowID: wire.AtRowID,
		FromProvider: wire.FromProvider, FromModel: wire.FromModel,
		ToProvider: wire.ToProvider, ToModel: wire.ToModel, ToThought: wire.ToThought,
		Objective: wire.Objective, PreviousObjective: wire.PreviousObjective,
		Iteration: wire.Iteration, Outcome: wire.Outcome, Detail: wire.Detail,
		Attempt: wire.Attempt, ReasonCode: wire.ReasonCode, CheckpointID: wire.CheckpointID,
	}
	switch wire.Type {
	case "compact":
		if !stateValid(validCompactOrigins, wire.Origin) || !stateValid(validCompactStatuses, wire.Status) {
			return nil, fmt.Errorf("compact marker 字段非法")
		}
	case "modelChange":
		if strings.TrimSpace(wire.ToProvider) == "" || strings.TrimSpace(wire.ToModel) == "" {
			return nil, fmt.Errorf("modelChange marker 缺少目标模型")
		}
	case "retryNotice":
		if wire.Attempt <= 0 || strings.TrimSpace(wire.ReasonCode) == "" {
			return nil, fmt.Errorf("retryNotice marker 字段非法")
		}
	}
	return marker, nil
}
