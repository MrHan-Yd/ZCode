package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// 本文件解析 V4 command ACK 与 commands/query 响应，对应
// packages/shared/src/zcode-protocol-v4/command.ts 的 commandAckSchema / commandsQueryResultSchema。
// 解析失败一律由调用方按“结果未知”处理，不推断成功或失败。

// CommandAckStatus 是命令裁决结果。
type CommandAckStatus string

const (
	// AckAccepted 表示命令已被接纳；不承诺跨进程存活。
	AckAccepted CommandAckStatus = "accepted"
	// AckRejected 表示被 guard 或校验拒绝。
	AckRejected CommandAckStatus = "rejected"
	// AckStale 表示 CAS/行目标已过期。
	AckStale CommandAckStatus = "stale"
	// AckDuplicate 回放既有结果。
	AckDuplicate CommandAckStatus = "duplicate"
	// AckNoop 表示晚到或幂等无操作。
	AckNoop CommandAckStatus = "noop"
	// AckFailed 是终态失败。
	AckFailed CommandAckStatus = "failed"
)

// 与 CLI guard 对齐的 held 队列 reasonCode。
const (
	ReasonHeldQueueDispositionRequired = "heldQueueDispositionRequired"
	ReasonHeldQueueConfirmationStale   = "guard.heldQueueConfirmationStale"
	ReasonInputDiscardedOnRestart      = "fault.command.inputDiscardedOnRestart"
	ReasonQueryUnavailable             = "fault.command.queryUnavailable"
)

// IsValidCommandAckStatus 判断状态是否属于协议。
func IsValidCommandAckStatus(status CommandAckStatus) bool {
	switch status {
	case AckAccepted, AckRejected, AckStale, AckDuplicate, AckNoop, AckFailed:
		return true
	default:
		return false
	}
}

// Accepted 判断 ACK 是否意味着命令已被接纳（含 duplicate 回放）。
func (a CommandAck) Accepted() bool {
	return a.Status == AckAccepted || a.Status == AckDuplicate
}

// NeedsHeldQueueConfirmation 判断是否要求客户端重新确认 held 队列。
func (a CommandAck) NeedsHeldQueueConfirmation() bool {
	return a.ReasonCode == ReasonHeldQueueDispositionRequired ||
		a.ReasonCode == ReasonHeldQueueConfirmationStale
}

// AcceptedInput 是 createSession/inputAccepted 结果中的输入接纳信息。
type AcceptedInput struct {
	Delivery  Delivery `json:"delivery"`
	InputID   string   `json:"inputId"`
	MessageID string   `json:"messageId,omitempty"`
}

// CommandResult 是 ACK 中的结果联合；只保留原生端需要读取的字段。
type CommandResult struct {
	Type        string         `json:"type"`
	SessionID   string         `json:"sessionId,omitempty"`
	Input       *AcceptedInput `json:"input,omitempty"`
	Delivery    Delivery       `json:"delivery,omitempty"`
	InputID     string         `json:"inputId,omitempty"`
	MessageID   string         `json:"messageId,omitempty"`
	Disposition string         `json:"disposition,omitempty"`
	Applied     bool           `json:"applied,omitempty"`
	Response    string         `json:"response,omitempty"`
	// ND29：工作流 run 的联接键与修订 lineage。
	RunID           string             `json:"runId,omitempty"`
	ToolCallID      string             `json:"toolCallId,omitempty"`
	SupersededRunID string             `json:"supersededRunId,omitempty"`
	Preview         *FileRewindPreview `json:"-"`
}

// InputDelivery 返回本次输入的实际投递方式。
func (r CommandResult) InputDelivery() Delivery {
	if r.Input != nil && r.Input.Delivery != "" {
		return r.Input.Delivery
	}
	return r.Delivery
}

// CommandAck 是命令裁决。
type CommandAck struct {
	CommandID          string           `json:"commandId"`
	Status             CommandAckStatus `json:"status"`
	ReasonCode         string           `json:"reasonCode,omitempty"`
	Message            string           `json:"message,omitempty"`
	RevisionAtDecision int64            `json:"revisionAtDecision"`
	MemoryEnabled      *bool            `json:"memoryEnabled,omitempty"`
	Result             *CommandResult   `json:"result,omitempty"`
}

type commandAckWire struct {
	CommandID          string           `json:"commandId"`
	Status             CommandAckStatus `json:"status"`
	ReasonCode         string           `json:"reasonCode,omitempty"`
	Message            string           `json:"message,omitempty"`
	RevisionAtDecision *int64           `json:"revisionAtDecision"`
	MemoryEnabled      *bool            `json:"memoryEnabled,omitempty"`
	Result             json.RawMessage  `json:"result"`
}

// ParseCommandAck 严格解析 ACK；rejected/stale/noop/failed 缺 reasonCode 视为非法。
func ParseCommandAck(raw []byte) (CommandAck, error) {
	var wire commandAckWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return CommandAck{}, fmt.Errorf("解析 ACK 失败: %w", err)
	}
	if strings.TrimSpace(wire.CommandID) == "" {
		return CommandAck{}, fmt.Errorf("ACK 缺少 commandId")
	}
	if !IsValidCommandAckStatus(wire.Status) {
		return CommandAck{}, fmt.Errorf("ACK 状态非法: %q", wire.Status)
	}
	if wire.RevisionAtDecision == nil {
		return CommandAck{}, fmt.Errorf("ACK 缺少 revisionAtDecision")
	}
	if wire.Status != AckAccepted && strings.TrimSpace(wire.ReasonCode) == "" {
		return CommandAck{}, fmt.Errorf("ACK %s 缺少 reasonCode", wire.Status)
	}
	ack := CommandAck{
		CommandID:          wire.CommandID,
		Status:             wire.Status,
		ReasonCode:         wire.ReasonCode,
		Message:            wire.Message,
		RevisionAtDecision: *wire.RevisionAtDecision,
		MemoryEnabled:      wire.MemoryEnabled,
	}
	if len(wire.Result) > 0 && string(wire.Result) != "null" {
		var result CommandResult
		if err := json.Unmarshal(wire.Result, &result); err != nil {
			return CommandAck{}, fmt.Errorf("解析 ACK result 失败: %w", err)
		}
		if strings.TrimSpace(result.Type) == "" {
			return CommandAck{}, fmt.Errorf("ACK result 缺少 type")
		}
		preview, err := resultPreview(wire.Result)
		if err != nil {
			return CommandAck{}, err
		}
		result.Preview = preview
		if err := result.validate(); err != nil {
			return CommandAck{}, err
		}
		ack.Result = &result
	}
	return ack, nil
}

func (r CommandResult) validate() error {
	switch r.Type {
	case "createSession", "createSelectionSideSession", "forkAssistant":
		if strings.TrimSpace(r.SessionID) == "" {
			return fmt.Errorf("ACK result %s 缺少 sessionId", r.Type)
		}
		if r.Input != nil && !IsValidDelivery(r.Input.Delivery) {
			return fmt.Errorf("ACK result %s 的 input.delivery 非法", r.Type)
		}
	case "inputAccepted":
		if !IsValidDelivery(r.Delivery) {
			return fmt.Errorf("inputAccepted 缺少合法 delivery")
		}
		if strings.TrimSpace(r.InputID) == "" {
			return fmt.Errorf("inputAccepted 缺少 inputId")
		}
	case "inputDisposition":
		if !IsValidDelivery(r.Delivery) {
			return fmt.Errorf("inputDisposition 缺少合法 delivery")
		}
	case "editUserQuery":
		switch r.Disposition {
		case "rewind", "fork", "blocked":
		default:
			return fmt.Errorf("editUserQuery 的 disposition 非法 %q", r.Disposition)
		}
		if strings.TrimSpace(r.SessionID) == "" {
			return fmt.Errorf("editUserQuery 缺少 sessionId")
		}
	case "applyFileRewind":
		if r.Preview == nil {
			return fmt.Errorf("applyFileRewind 缺少 preview")
		}
	case "startSavedWorkflow", "amendWorkflowRunSettings":
		if strings.TrimSpace(r.RunID) == "" || strings.TrimSpace(r.ToolCallID) == "" {
			return fmt.Errorf("ACK result %s 缺少 runId/toolCallId", r.Type)
		}
	}
	return nil
}

// resultPreview 从 ACK result 中解出文件回滚预检载荷。
func resultPreview(raw json.RawMessage) (*FileRewindPreview, error) {
	var wire struct {
		Preview json.RawMessage `json:"preview"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析 ACK result preview 失败: %w", err)
	}
	if len(wire.Preview) == 0 || string(wire.Preview) == "null" {
		return nil, nil
	}
	preview, err := ParseFileRewindPreview(wire.Preview)
	if err != nil {
		return nil, err
	}
	return &preview, nil
}

// CommandKey 是命令查询键；sessionId 为 nil 只属于 createSession 全局桶。
type CommandKey struct {
	SessionID *string `json:"sessionId"`
	CommandID string  `json:"commandId"`
}

// Validate 校验键形状。
func (k CommandKey) Validate() error {
	if strings.TrimSpace(k.CommandID) == "" {
		return fmt.Errorf("查询键缺少 commandId")
	}
	if k.SessionID != nil && strings.TrimSpace(*k.SessionID) == "" {
		return fmt.Errorf("查询键 sessionId 不能为空字符串")
	}
	return nil
}

// CommandsQueryParams 是 v4/commands/query 的入参；单批 1..64 条。
type CommandsQueryParams struct {
	Commands []CommandKey `json:"commands"`
	Clock    bool         `json:"clock,omitempty"`
}

// MaxCommandsQueryBatch 是协议上限。
const MaxCommandsQueryBatch = 64

// Validate 校验批次大小与键唯一性。
func (p CommandsQueryParams) Validate() error {
	if len(p.Commands) == 0 || len(p.Commands) > MaxCommandsQueryBatch {
		return fmt.Errorf("命令查询批次必须在 1..%d 之间", MaxCommandsQueryBatch)
	}
	seen := make(map[string]struct{}, len(p.Commands))
	for _, key := range p.Commands {
		if err := key.Validate(); err != nil {
			return err
		}
		session := "<global>"
		if key.SessionID != nil {
			session = *key.SessionID
		}
		bucket := session + "\x00" + key.CommandID
		if _, ok := seen[bucket]; ok {
			return fmt.Errorf("命令查询批次包含重复键")
		}
		seen[bucket] = struct{}{}
	}
	return nil
}

// CommandQueryItem 是一条查询结果：unknown 或 ACK。
type CommandQueryItem struct {
	Key     CommandKey
	Unknown bool
	Ack     *CommandAck
}

// CommandsQueryResult 是查询响应。
type CommandsQueryResult struct {
	Results []CommandQueryItem
}

// ParseCommandsQueryResult 解析 results[].result 的 "unknown" 字面量或 ACK。
func ParseCommandsQueryResult(raw []byte) (CommandsQueryResult, error) {
	var wire struct {
		Results []struct {
			Key    CommandKey      `json:"key"`
			Result json.RawMessage `json:"result"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return CommandsQueryResult{}, fmt.Errorf("解析命令查询结果失败: %w", err)
	}
	if len(wire.Results) == 0 || len(wire.Results) > MaxCommandsQueryBatch {
		return CommandsQueryResult{}, fmt.Errorf("命令查询结果数量必须在 1..%d 之间", MaxCommandsQueryBatch)
	}
	result := CommandsQueryResult{Results: make([]CommandQueryItem, 0, len(wire.Results))}
	for _, item := range wire.Results {
		if err := item.Key.Validate(); err != nil {
			return CommandsQueryResult{}, err
		}
		if string(item.Result) == `"unknown"` {
			result.Results = append(result.Results, CommandQueryItem{Key: item.Key, Unknown: true})
			continue
		}
		ack, err := ParseCommandAck(item.Result)
		if err != nil {
			return CommandsQueryResult{}, err
		}
		result.Results = append(result.Results, CommandQueryItem{Key: item.Key, Ack: &ack})
	}
	return result, nil
}
