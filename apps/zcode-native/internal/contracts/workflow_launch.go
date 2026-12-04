package contracts

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ND30 工作流启动/设置轮元数据与因果图，对应
// packages/shared/src/zcode-protocol-v4/{workflow-row-meta,create-workflow-display}.ts。
//
// 这些载荷是工具行/轮头的装饰：解析失败只丢图或元数据，不拒绝整行；
// runId/toolCallId 是唯一的关联键，不能按工具名或文本猜测。

// WorkflowCreateDisplay 是 create_workflow 的工具卡 display。
type WorkflowCreateDisplay struct {
	Kind       string                  `json:"kind"`
	OK         bool                    `json:"ok"`
	ErrorCount int64                   `json:"errorCount"`
	Graph      *WorkflowCausalityGraph `json:"causalityGraph,omitempty"`
	Truncated  bool                    `json:"truncated,omitempty"`
}

// WorkflowSettingChange 是一项设置改动；任一端缺席即该端为默认值。
type WorkflowSettingChange struct {
	Field   string `json:"field"`
	Label   string `json:"label"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	HasFrom bool   `json:"hasFrom"`
	HasTo   bool   `json:"hasTo"`
}

// WorkflowSettingsAmendMeta 是设置轮的改动记录。
type WorkflowSettingsAmendMeta struct {
	PredecessorRunID string                 `json:"predecessorRunId,omitempty"`
	SubagentModel    *WorkflowModelSetting  `json:"subagentModel,omitempty"`
	MaxConcurrency   *WorkflowNumberSetting `json:"maxConcurrency,omitempty"`
	Ceiling          *int64                 `json:"ceiling,omitempty"`
}

// WorkflowModelSetting 是模型名 from/to；缺席端是会话默认模型。
type WorkflowModelSetting struct {
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// WorkflowNumberSetting 是并发上限 from/to；缺席端是本机默认上限。
type WorkflowNumberSetting struct {
	From *int64 `json:"from,omitempty"`
	To   *int64 `json:"to,omitempty"`
}

// WorkflowLaunchMeta 是轮头/用户输入的启动元数据。
type WorkflowLaunchMeta struct {
	RunID       string                     `json:"runId"`
	ToolCallID  string                     `json:"toolCallId"`
	Name        string                     `json:"name,omitempty"`
	Scope       string                     `json:"scope,omitempty"`
	Path        string                     `json:"path,omitempty"`
	Args        map[string]json.RawMessage `json:"args,omitempty"`
	Description string                     `json:"description,omitempty"`
	Display     *WorkflowCreateDisplay     `json:"display,omitempty"`
	Script      string                     `json:"script,omitempty"`
	Amend       *WorkflowSettingsAmendMeta `json:"amend,omitempty"`
}

// IsSettingsAmendment 报告这是否是设置轮（没有新卡，只修订已有 run）。
func (m *WorkflowLaunchMeta) IsSettingsAmendment() bool {
	return m != nil && m.Amend != nil
}

// SettingChanges 把设置轮改动展开为展示行；缺席端按默认值处理。
func (m *WorkflowLaunchMeta) SettingChanges() []WorkflowSettingChange {
	if m == nil || m.Amend == nil {
		return nil
	}
	var changes []WorkflowSettingChange
	if value := m.Amend.SubagentModel; value != nil {
		changes = append(changes, WorkflowSettingChange{
			Field: "subagentModel", Label: "子代理模型",
			From: value.From, To: value.To, HasFrom: value.From != "", HasTo: value.To != "",
		})
	}
	if value := m.Amend.MaxConcurrency; value != nil {
		change := WorkflowSettingChange{Field: "maxConcurrency", Label: "并发上限"}
		if value.From != nil {
			change.From, change.HasFrom = strconv.FormatInt(*value.From, 10), true
		}
		if value.To != nil {
			change.To, change.HasTo = strconv.FormatInt(*value.To, 10), true
		}
		changes = append(changes, change)
	}
	return changes
}

// ParseWorkflowLaunch 尽力解析启动元数据；身份缺失或越界返回 nil。
func ParseWorkflowLaunch(raw json.RawMessage) *WorkflowLaunchMeta {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var wire struct {
		RunID       string                     `json:"runId"`
		ToolCallID  string                     `json:"toolCallId"`
		Name        string                     `json:"name"`
		Scope       string                     `json:"scope"`
		Path        string                     `json:"path"`
		Args        map[string]json.RawMessage `json:"args"`
		Description string                     `json:"description"`
		Display     json.RawMessage            `json:"display"`
		Script      string                     `json:"script"`
		Amend       *WorkflowSettingsAmendMeta `json:"amend"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil
	}
	if strings.TrimSpace(wire.RunID) == "" || len(wire.RunID) > WorkflowRunsMaxRunIDLength ||
		strings.TrimSpace(wire.ToolCallID) == "" || len(wire.ToolCallID) > WorkflowRunsMaxRunIDLength {
		return nil
	}
	if len(wire.Name) > 200 || len(wire.Path) > 1024 || len(wire.Description) > 500 ||
		len(wire.Script) > 256000 {
		return nil
	}
	if wire.Scope != "" && wire.Scope != "project" && wire.Scope != "global" {
		return nil
	}
	if wire.Args != nil {
		encoded, err := json.Marshal(wire.Args)
		if err != nil || len(encoded) > 4096 {
			return nil
		}
	}
	meta := &WorkflowLaunchMeta{
		RunID: wire.RunID, ToolCallID: wire.ToolCallID, Name: wire.Name,
		Scope: wire.Scope, Path: wire.Path, Args: wire.Args,
		Description: wire.Description, Script: wire.Script, Amend: wire.Amend,
	}
	if display, ok := ParseWorkflowCreateDisplay(wire.Display); ok {
		meta.Display = display
	}
	return meta
}

// ParseWorkflowCreateDisplay 解析 create_workflow display；图解析失败只丢图。
func ParseWorkflowCreateDisplay(raw json.RawMessage) (*WorkflowCreateDisplay, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, false
	}
	var wire struct {
		Kind       string          `json:"kind"`
		OK         bool            `json:"ok"`
		ErrorCount int64           `json:"errorCount"`
		Causality  json.RawMessage `json:"causalityGraph"`
		Truncated  bool            `json:"truncated"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil || wire.Kind != "create_workflow" {
		return nil, false
	}
	display := &WorkflowCreateDisplay{Kind: wire.Kind, OK: wire.OK, ErrorCount: wire.ErrorCount, Truncated: wire.Truncated}
	if graph := ParseWorkflowCausalityGraph(wire.Causality); graph != nil {
		display.Graph = graph
	}
	return display, true
}

// FormatWorkflowArgs 把启动实参渲染成有界键值文本。
func FormatWorkflowArgs(args map[string]json.RawMessage) [][2]string {
	if len(args) == 0 {
		return nil
	}
	keys := make([]string, 0, len(args))
	for key := range args {
		keys = append(keys, key)
	}
	sortStrings(keys)
	rows := make([][2]string, 0, len(keys))
	for _, key := range keys {
		value := artifactFormatValue(rawToValue(args[key]))
		rows = append(rows, [2]string{key, value})
	}
	return rows
}

func rawToValue(raw json.RawMessage) any {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return string(raw)
	}
	return value
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// FormatWorkflowSettingChange 渲染 from → to（缺席端显示默认）。
func FormatWorkflowSettingChange(change WorkflowSettingChange) string {
	from, to := change.From, change.To
	if !change.HasFrom {
		from = "默认"
	}
	if !change.HasTo {
		to = "默认"
	}
	return from + " → " + to
}

// WorkflowConcurrencyLabel 渲染并发 chip；达到本机上限时不显示。
func WorkflowConcurrencyLabel(run *WorkflowRunState) string {
	if run == nil || run.Concurrency == nil {
		return ""
	}
	concurrency := run.Concurrency
	effective := concurrency.Cap
	if concurrency.Limit != nil && *concurrency.Limit < effective {
		effective = *concurrency.Limit
	}
	ceiling := concurrency.Ceiling
	if run.ConcurrencyCeiling != nil {
		ceiling = *run.ConcurrencyCeiling
	}
	if ceiling > 0 && effective >= ceiling {
		return ""
	}
	return "并发 " + strconv.FormatInt(effective, 10)
}

// WorkflowStopReasonLabel 返回停止原因的展示词。
func WorkflowStopReasonLabel(reason string) string {
	switch reason {
	case "user":
		return "用户取消"
	case "model":
		return "模型停止"
	case "provider":
		return "供应商中断"
	case "interrupted":
		return "进程中断"
	case "superseded":
		return "已被新 run 替代"
	default:
		return ""
	}
}

// WorkflowRunStepCounts 返回含未列出节点的总/已结算步数。
func WorkflowRunStepCounts(run *WorkflowRunState) (total, settled int64) {
	if run == nil {
		return 0, 0
	}
	total = int64(len(run.Nodes)) + run.Usage.NodesUnlisted
	for _, node := range run.Nodes {
		if node.Phase == "settled" {
			settled++
		}
	}
	settled += run.Usage.NodesUnlistedSettled
	return total, settled
}

// WorkflowRunTruncatedNotice 在展示数小于总数时返回“仅显示 N/M 步”。
func WorkflowRunTruncatedNotice(run *WorkflowRunState) string {
	if run == nil || !run.Truncated {
		return ""
	}
	total, _ := WorkflowRunStepCounts(run)
	if int64(len(run.Nodes)) >= total {
		return ""
	}
	return fmt.Sprintf("仅显示 %d/%d 步", len(run.Nodes), total)
}
