package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ND30 journal 查询结果：事件、run 枚举、workspace 节点与节点正文。
// 只保留协议字段；payload/item/result 保持原始 JSON，由视图模型按需解释。

// WorkflowRunEvent 是一条 journal 事件。
type WorkflowRunEvent struct {
	Sequence  int64                      `json:"sequence"`
	Type      string                     `json:"type"`
	Payload   map[string]json.RawMessage `json:"payload"`
	Truncated bool                       `json:"truncated,omitempty"`
}

// WorkflowRunEventsResult 是一页 journal 事件。
type WorkflowRunEventsResult struct {
	Events  []WorkflowRunEvent `json:"events"`
	HasMore bool               `json:"hasMore"`
}

// WorkflowRunSummary 是 journal 枚举出的一条 run 摘要。
type WorkflowRunSummary struct {
	RunID          string `json:"runId"`
	ToolCallID     string `json:"toolCallId,omitempty"`
	Label          string `json:"label,omitempty"`
	UpdatedAt      *int64 `json:"updatedAt,omitempty"`
	Status         string `json:"status"`
	StopReason     string `json:"stopReason,omitempty"`
	ResumedFrom    string `json:"resumedFrom,omitempty"`
	SupersededBy   string `json:"supersededBy,omitempty"`
	FailureCode    string `json:"failureCode,omitempty"`
	FailureMessage string `json:"failureMessage,omitempty"`
	Resumable      bool   `json:"resumable"`
}

// WorkflowRunsQueryResult 是 workflowRuns 枚举结果。
type WorkflowRunsQueryResult struct {
	Runs []WorkflowRunSummary `json:"runs"`
}

// WorkflowRunWorkspaceError 是 workspace 节点的结构化失败。
type WorkflowRunWorkspaceError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// WorkflowRunWorkspaceSummary 是清单行上的有界摘要。
type WorkflowRunWorkspaceSummary struct {
	ResultBytes int64  `json:"resultBytes"`
	ResultCount *int64 `json:"resultCount,omitempty"`
	ExitCode    *int64 `json:"exitCode,omitempty"`
	StdoutBytes *int64 `json:"stdoutBytes,omitempty"`
	StderrBytes *int64 `json:"stderrBytes,omitempty"`
}

// WorkflowRunWorkspaceNode 是 workspace transcript 的一行。
type WorkflowRunWorkspaceNode struct {
	SiteID         string                       `json:"siteId"`
	Ordinal        int64                        `json:"ordinal"`
	Kind           string                       `json:"kind"`
	Op             string                       `json:"op,omitempty"`
	Args           []json.RawMessage            `json:"args,omitempty"`
	InputTruncated bool                         `json:"inputTruncated,omitempty"`
	Status         string                       `json:"status"`
	Error          *WorkflowRunWorkspaceError   `json:"error,omitempty"`
	Summary        *WorkflowRunWorkspaceSummary `json:"summary,omitempty"`
	CreatedAt      int64                        `json:"createdAt"`
	UpdatedAt      int64                        `json:"updatedAt"`
}

// WorkflowRunWorkspaceResult 是 workspace 节点清单。
type WorkflowRunWorkspaceResult struct {
	Nodes     []WorkflowRunWorkspaceNode `json:"nodes"`
	Truncated bool                       `json:"truncated,omitempty"`
}

// WorkflowRunNodeResult 是单个 workspace 节点的正文。
type WorkflowRunNodeResult struct {
	Status     string                     `json:"status"`
	Result     json.RawMessage            `json:"result,omitempty"`
	Error      *WorkflowRunWorkspaceError `json:"error,omitempty"`
	Truncated  bool                       `json:"truncated"`
	TotalBytes int64                      `json:"totalBytes"`
}

// ParseWorkflowRunEventsResult 严格解析事件页。
func ParseWorkflowRunEventsResult(raw []byte) (WorkflowRunEventsResult, error) {
	var wire struct {
		Events []struct {
			Sequence  int64                      `json:"sequence"`
			Type      string                     `json:"type"`
			Payload   map[string]json.RawMessage `json:"payload"`
			Truncated bool                       `json:"truncated"`
		} `json:"events"`
		HasMore bool `json:"hasMore"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return WorkflowRunEventsResult{}, fmt.Errorf("解析工作流事件失败: %w", err)
	}
	if len(wire.Events) > WorkflowJournalMaxEvents {
		return WorkflowRunEventsResult{}, fmt.Errorf("工作流事件超过 %d 条", WorkflowJournalMaxEvents)
	}
	result := WorkflowRunEventsResult{Events: make([]WorkflowRunEvent, 0, len(wire.Events)), HasMore: wire.HasMore}
	seen := make(map[int64]struct{}, len(wire.Events))
	for _, item := range wire.Events {
		if item.Sequence < 0 {
			return WorkflowRunEventsResult{}, fmt.Errorf("工作流事件 sequence 不能为负")
		}
		if strings.TrimSpace(item.Type) == "" || len(item.Type) > 64 {
			return WorkflowRunEventsResult{}, fmt.Errorf("工作流事件缺少合法 type")
		}
		if _, ok := seen[item.Sequence]; ok {
			return WorkflowRunEventsResult{}, fmt.Errorf("工作流事件 sequence 重复 %d", item.Sequence)
		}
		seen[item.Sequence] = struct{}{}
		result.Events = append(result.Events, WorkflowRunEvent{
			Sequence: item.Sequence, Type: item.Type, Payload: item.Payload, Truncated: item.Truncated,
		})
	}
	return result, nil
}

// ParseWorkflowRunsQueryResult 严格解析 journal run 枚举。
func ParseWorkflowRunsQueryResult(raw []byte) (WorkflowRunsQueryResult, error) {
	var wire struct {
		Runs []WorkflowRunSummary `json:"runs"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return WorkflowRunsQueryResult{}, fmt.Errorf("解析工作流目录失败: %w", err)
	}
	if len(wire.Runs) > WorkflowRunsQueryMax {
		return WorkflowRunsQueryResult{}, fmt.Errorf("工作流目录超过 %d 条", WorkflowRunsQueryMax)
	}
	seen := make(map[string]struct{}, len(wire.Runs))
	for _, run := range wire.Runs {
		if err := run.validate(); err != nil {
			return WorkflowRunsQueryResult{}, err
		}
		if _, ok := seen[run.RunID]; ok {
			return WorkflowRunsQueryResult{}, fmt.Errorf("工作流目录重复 runId %s", run.RunID)
		}
		seen[run.RunID] = struct{}{}
	}
	return WorkflowRunsQueryResult{Runs: wire.Runs}, nil
}

func (s WorkflowRunSummary) validate() error {
	if strings.TrimSpace(s.RunID) == "" || len(s.RunID) > WorkflowRunsMaxRunIDLength {
		return fmt.Errorf("工作流摘要缺少合法 runId")
	}
	if !isValidWorkflowRunStatus(s.Status) {
		return fmt.Errorf("工作流摘要 %s 状态非法 %q", s.RunID, s.Status)
	}
	switch s.StopReason {
	case "", "user", "model", "provider", "interrupted", "superseded":
	default:
		return fmt.Errorf("工作流摘要 %s stopReason 非法 %q", s.RunID, s.StopReason)
	}
	if len(s.Label) > WorkflowRunsSummaryLabel {
		return fmt.Errorf("工作流摘要 %s label 超过上限", s.RunID)
	}
	if s.UpdatedAt != nil && *s.UpdatedAt < 0 {
		return fmt.Errorf("工作流摘要 %s updatedAt 不能为负", s.RunID)
	}
	if len(s.FailureMessage) > WorkflowRunsMaxErrorLength || len(s.FailureCode) > 64 {
		return fmt.Errorf("工作流摘要 %s 失败信息超过上限", s.RunID)
	}
	return nil
}

// ParseWorkflowRunWorkspaceResult 严格解析 workspace 节点清单。
func ParseWorkflowRunWorkspaceResult(raw []byte) (WorkflowRunWorkspaceResult, error) {
	var wire struct {
		Nodes     []WorkflowRunWorkspaceNode `json:"nodes"`
		Truncated bool                       `json:"truncated"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return WorkflowRunWorkspaceResult{}, fmt.Errorf("解析工作区清单失败: %w", err)
	}
	if len(wire.Nodes) > WorkflowWorkspaceMaxNodes {
		return WorkflowRunWorkspaceResult{}, fmt.Errorf("工作区清单超过 %d 行", WorkflowWorkspaceMaxNodes)
	}
	seen := make(map[string]struct{}, len(wire.Nodes))
	for index := range wire.Nodes {
		node := &wire.Nodes[index]
		if err := node.validate(); err != nil {
			return WorkflowRunWorkspaceResult{}, err
		}
		key := actorKey(node.SiteID, node.Ordinal)
		if _, ok := seen[key]; ok {
			return WorkflowRunWorkspaceResult{}, fmt.Errorf("工作区清单重复节点 %s", key)
		}
		seen[key] = struct{}{}
	}
	return WorkflowRunWorkspaceResult{Nodes: wire.Nodes, Truncated: wire.Truncated}, nil
}

func (n *WorkflowRunWorkspaceNode) validate() error {
	if strings.TrimSpace(n.SiteID) == "" || len(n.SiteID) > WorkflowRunsMaxSiteIDLength {
		return fmt.Errorf("工作区节点缺少合法 siteId")
	}
	if n.Ordinal < 0 {
		return fmt.Errorf("工作区节点 %s ordinal 不能为负", n.SiteID)
	}
	switch n.Kind {
	case "world-read", "world-run":
	default:
		return fmt.Errorf("工作区节点 %s kind 非法 %q", n.SiteID, n.Kind)
	}
	switch n.Status {
	case "running", "completed", "failed":
	default:
		return fmt.Errorf("工作区节点 %s 状态非法 %q", n.SiteID, n.Status)
	}
	if len(n.Op) > WorkflowWorkspaceMaxOpLength {
		return fmt.Errorf("工作区节点 %s op 超过上限", n.SiteID)
	}
	if len(n.Args) > WorkflowWorkspaceMaxArgs {
		return fmt.Errorf("工作区节点 %s args 超过上限", n.SiteID)
	}
	if n.CreatedAt < 0 || n.UpdatedAt < 0 || n.UpdatedAt < n.CreatedAt {
		return fmt.Errorf("工作区节点 %s 时刻非法", n.SiteID)
	}
	if n.Error != nil {
		if strings.TrimSpace(n.Error.Code) == "" || len(n.Error.Code) > 64 ||
			len(n.Error.Message) > WorkflowWorkspaceMaxErrorMessage {
			return fmt.Errorf("工作区节点 %s 错误字段非法", n.SiteID)
		}
	}
	if n.Summary != nil {
		if n.Summary.ResultBytes < 0 {
			return fmt.Errorf("工作区节点 %s resultBytes 不能为负", n.SiteID)
		}
		for _, value := range []*int64{n.Summary.ResultCount, n.Summary.StdoutBytes, n.Summary.StderrBytes} {
			if value != nil && *value < 0 {
				return fmt.Errorf("工作区节点 %s 摘要数值不能为负", n.SiteID)
			}
		}
	}
	return nil
}

// ParseWorkflowRunNodeResult 严格解析节点正文。
func ParseWorkflowRunNodeResult(raw []byte) (WorkflowRunNodeResult, error) {
	var wire struct {
		Status     string                     `json:"status"`
		Result     json.RawMessage            `json:"result"`
		Error      *WorkflowRunWorkspaceError `json:"error"`
		Truncated  bool                       `json:"truncated"`
		TotalBytes int64                      `json:"totalBytes"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return WorkflowRunNodeResult{}, fmt.Errorf("解析节点正文失败: %w", err)
	}
	switch wire.Status {
	case "running", "completed", "failed":
	default:
		return WorkflowRunNodeResult{}, fmt.Errorf("节点正文状态非法 %q", wire.Status)
	}
	if wire.TotalBytes < 0 {
		return WorkflowRunNodeResult{}, fmt.Errorf("节点正文 totalBytes 不能为负")
	}
	result := WorkflowRunNodeResult{
		Status: wire.Status, Error: wire.Error, Truncated: wire.Truncated, TotalBytes: wire.TotalBytes,
	}
	if len(wire.Result) > 0 && string(wire.Result) != "null" {
		result.Result = wire.Result
	}
	return result, nil
}

// CloneWorkflowRunEventsResult 复制事件页，避免查询缓存与 UI 读取竞争。
func CloneWorkflowRunEventsResult(result WorkflowRunEventsResult) WorkflowRunEventsResult {
	clone := WorkflowRunEventsResult{Events: make([]WorkflowRunEvent, len(result.Events)), HasMore: result.HasMore}
	for index, event := range result.Events {
		clone.Events[index] = event
		if event.Payload != nil {
			payload := make(map[string]json.RawMessage, len(event.Payload))
			for key, value := range event.Payload {
				payload[key] = value
			}
			clone.Events[index].Payload = payload
		}
	}
	return clone
}

// CloneWorkflowRunsQueryResult 复制目录结果。
func CloneWorkflowRunsQueryResult(result WorkflowRunsQueryResult) WorkflowRunsQueryResult {
	clone := WorkflowRunsQueryResult{Runs: make([]WorkflowRunSummary, len(result.Runs))}
	copy(clone.Runs, result.Runs)
	for index := range clone.Runs {
		if result.Runs[index].UpdatedAt != nil {
			value := *result.Runs[index].UpdatedAt
			clone.Runs[index].UpdatedAt = &value
		}
	}
	return clone
}

// CloneWorkflowRunWorkspaceResult 复制 workspace 清单。
func CloneWorkflowRunWorkspaceResult(result WorkflowRunWorkspaceResult) WorkflowRunWorkspaceResult {
	clone := WorkflowRunWorkspaceResult{Nodes: make([]WorkflowRunWorkspaceNode, len(result.Nodes)), Truncated: result.Truncated}
	for index, node := range result.Nodes {
		clone.Nodes[index] = node
		clone.Nodes[index].Args = append([]json.RawMessage(nil), node.Args...)
		if node.Error != nil {
			value := *node.Error
			clone.Nodes[index].Error = &value
		}
		if node.Summary != nil {
			value := *node.Summary
			for _, target := range []struct {
				src *int64
				dst **int64
			}{
				{node.Summary.ResultCount, &value.ResultCount},
				{node.Summary.ExitCode, &value.ExitCode},
				{node.Summary.StdoutBytes, &value.StdoutBytes},
				{node.Summary.StderrBytes, &value.StderrBytes},
			} {
				if target.src != nil {
					copied := *target.src
					*target.dst = &copied
				}
			}
			clone.Nodes[index].Summary = &value
		}
	}
	return clone
}

// CloneWorkflowRunNodeResult 复制节点正文。
func CloneWorkflowRunNodeResult(result WorkflowRunNodeResult) WorkflowRunNodeResult {
	clone := result
	clone.Result = append(json.RawMessage(nil), result.Result...)
	if result.Error != nil {
		value := *result.Error
		clone.Error = &value
	}
	return clone
}
