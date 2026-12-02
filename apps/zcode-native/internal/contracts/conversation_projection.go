package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// 本文件把 V4 conversation topic 帧解码为命令层需要的会话投影最小面。
// 消息/工具/审批等完整投影属于 ND16/ND17；这里只解析 revision、routing、queue 与结算 id。

// ConversationProjection 维护一个会话的增量水位与命令层状态。
type ConversationProjection struct {
	State SessionCommandState
	Seq   int64
	// Interactions 是阻塞交互（权限/问答/Hook 审查）的权威快照。
	Interactions []PendingInteraction
	// HookAdmission 是软门禁提示条状态；nil 表示无需提示。
	HookAdmission *WorkspaceHookAdmission
	// Rows 是已加载的会话行窗口（rowId 升序）；消息与工具渲染的唯一副本。
	Rows []ConversationRow
	// RowsTotalCount 是当前全序行数；RowsFirstRowID 是全序首行，用于分页锚点。
	RowsTotalCount int64
	RowsFirstRowID *int64
	// SharedContextImport 是导入分享的脱敏 provenance；nil 表示普通会话。
	SharedContextImport *SharedContextImport
	// Config 是会话运行配置；UI 只读，下一次提交意图在草稿。
	Config SessionConfig
	// Availability 是目标/配置动作的可用性。
	Availability Availability
	// Goal/Plan 是目标与 TodoWrite 投影；nil 表示当前无。
	Goal *GoalState
	Plan *PlanState
	// Subagents 是运行中子代理与历史总数；nil 表示旧投影缺省。
	Subagents *SubagentProjection
	// Usage 是上下文与累计 token 统计。
	Usage Usage
	// ActiveWorks 是前台执行事实；stop 的 expectedForegroundExecutionId 来源。
	ActiveWorks []ActiveWork
}

type conversationFrameWire struct {
	Topic          string `json:"topic"`
	SubscriptionID string `json:"subscriptionId"`
	FromSeq        int64  `json:"fromSeq"`
	ToSeq          int64  `json:"toSeq"`
	Payload        struct {
		Kind     string            `json:"kind"`
		Snapshot json.RawMessage   `json:"snapshot"`
		Deltas   []json.RawMessage `json:"deltas"`
	} `json:"payload"`
}

type conversationSnapshotWire struct {
	ProtocolVersion int    `json:"protocolVersion"`
	SessionID       string `json:"sessionId"`
	LogEpoch        string `json:"logEpoch"`
	Seq             int64  `json:"seq"`
	Revision        int64  `json:"revision"`
	Control         struct {
		CanStop     bool            `json:"canStop"`
		ActiveWorks json.RawMessage `json:"activeWorks"`
	} `json:"control"`
	InputRouting struct {
		Mode       string `json:"mode"`
		ReasonCode string `json:"reasonCode"`
	} `json:"inputRouting"`
	Config       json.RawMessage `json:"config"`
	Availability json.RawMessage `json:"availability"`
	Usage        json.RawMessage `json:"usage"`
	Goal         json.RawMessage `json:"goal"`
	Plan         json.RawMessage `json:"plan"`
	Subagents    json.RawMessage `json:"subagents"`
	Queue        queueWire       `json:"queue"`
	Rows         struct {
		Window     []json.RawMessage `json:"window"`
		TotalCount int64             `json:"totalCount"`
		FirstRowID *int64            `json:"firstRowId"`
	} `json:"rows"`
	PendingInteractions    json.RawMessage `json:"pendingInteractions"`
	WorkspaceHookAdmission json.RawMessage `json:"workspaceHookAdmission"`
	SharedContextImport    json.RawMessage `json:"sharedContextImport"`
}

type conversationDeltaWire struct {
	Op  string          `json:"op"`
	Row json.RawMessage `json:"row"`
	// row.removed：删除 rowId >= FromRowID 的已加载行。
	FromRowID *int64 `json:"fromRowId"`
	// row.delta：仅允许四条流式路径。
	RowID  *int64 `json:"rowId"`
	Path   string `json:"path"`
	Append string `json:"append"`
	Patch  *struct {
		Revision *int64 `json:"revision"`
		Control  *struct {
			CanStop     bool            `json:"canStop"`
			ActiveWorks json.RawMessage `json:"activeWorks"`
		} `json:"control"`
		InputRouting *struct {
			Mode       string `json:"mode"`
			ReasonCode string `json:"reasonCode"`
		} `json:"inputRouting"`
		Config                 json.RawMessage `json:"config"`
		Availability           json.RawMessage `json:"availability"`
		Usage                  json.RawMessage `json:"usage"`
		Goal                   json.RawMessage `json:"goal"`
		Plan                   json.RawMessage `json:"plan"`
		Subagents              json.RawMessage `json:"subagents"`
		Queue                  *queueWire      `json:"queue"`
		PendingInteractions    json.RawMessage `json:"pendingInteractions"`
		WorkspaceHookAdmission json.RawMessage `json:"workspaceHookAdmission"`
		SharedContextImport    json.RawMessage `json:"sharedContextImport"`
	} `json:"patch"`
}

// ApplyFrame 应用一个逻辑帧；返回是否改变了命令层状态。
//
// snapshot 整体替换；deltas 只在 toSeq 前进时应用。损坏帧返回错误且不修改状态。
func (p *ConversationProjection) ApplyFrame(raw []byte) (bool, error) {
	var frame conversationFrameWire
	if err := json.Unmarshal(raw, &frame); err != nil {
		return false, fmt.Errorf("解析会话帧失败: %w", err)
	}
	switch frame.Payload.Kind {
	case "snapshot":
		return p.applySnapshot(frame.Payload.Snapshot, frame.ToSeq)
	case "deltas":
		if frame.ToSeq <= p.Seq {
			return false, nil
		}
		if p.State.SessionID == "" {
			return false, fmt.Errorf("增量帧缺少 snapshot 基线")
		}
		changed := false
		for _, rawDelta := range frame.Payload.Deltas {
			applied, err := p.applyDelta(rawDelta)
			if err != nil {
				return false, err
			}
			changed = changed || applied
		}
		p.Seq = frame.ToSeq
		return changed, nil
	default:
		return false, fmt.Errorf("未知会话帧 payload kind %q", frame.Payload.Kind)
	}
}

func (p *ConversationProjection) applySnapshot(raw json.RawMessage, toSeq int64) (bool, error) {
	if len(raw) == 0 {
		return false, fmt.Errorf("snapshot 帧缺少内容")
	}
	var snapshot conversationSnapshotWire
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return false, fmt.Errorf("解析会话 snapshot 失败: %w", err)
	}
	if snapshot.ProtocolVersion != 1 || strings.TrimSpace(snapshot.SessionID) == "" {
		return false, fmt.Errorf("会话 snapshot 版本或 sessionId 非法")
	}
	config, err := parseSessionConfig(snapshot.Config)
	if err != nil {
		return false, err
	}
	state := SessionCommandState{
		SessionID:         snapshot.SessionID,
		Revision:          snapshot.Revision,
		LogEpoch:          snapshot.LogEpoch,
		Routing:           InputRoutingMode(snapshot.InputRouting.Mode),
		RoutingReasonCode: snapshot.InputRouting.ReasonCode,
		FollowupMode:      config.FollowupMode,
		CanStop:           snapshot.Control.CanStop,
		Queue:             queueStateOf(snapshot.Queue),
	}
	rows, totalCount, firstRowID, err := decodeRowsWindow(
		snapshot.Rows.Window, snapshot.Rows.TotalCount, snapshot.Rows.FirstRowID)
	if err != nil {
		return false, err
	}
	state.UserInputSourceCommandIDs, state.CompactMarkerSourceCommandIDs = rowCommandIDsOf(rows)
	merged := MergeSessionCommandState(nil, state)
	if merged.SessionID == "" {
		return false, fmt.Errorf("会话 snapshot 字段非法")
	}
	interactions, err := ParsePendingInteractions(snapshot.PendingInteractions)
	if err != nil {
		return false, err
	}
	admission, err := ParseWorkspaceHookAdmission(snapshot.WorkspaceHookAdmission)
	if err != nil {
		return false, err
	}
	sharedContext, err := ParseSharedContextImport(snapshot.SharedContextImport)
	if err != nil {
		return false, err
	}
	availability, err := parseAvailability(snapshot.Availability)
	if err != nil {
		return false, err
	}
	goal, err := parseGoalState(snapshot.Goal)
	if err != nil {
		return false, err
	}
	plan, err := parsePlanState(snapshot.Plan)
	if err != nil {
		return false, err
	}
	subagents, err := parseSubagents(snapshot.Subagents)
	if err != nil {
		return false, err
	}
	usage, err := parseUsage(snapshot.Usage)
	if err != nil {
		return false, err
	}
	activeWorks, err := parseActiveWorks(snapshot.Control.ActiveWorks)
	if err != nil {
		return false, err
	}
	p.State = merged
	p.Interactions = interactions
	p.HookAdmission = admission
	p.SharedContextImport = sharedContext
	p.Config = config
	p.Availability = availability
	p.Goal = goal
	p.Plan = plan
	p.Subagents = subagents
	p.Usage = usage
	p.ActiveWorks = activeWorks
	p.Rows = rows
	p.RowsTotalCount = totalCount
	p.RowsFirstRowID = firstRowID
	p.Seq = toSeq
	return true, nil
}

func (p *ConversationProjection) applyDelta(raw json.RawMessage) (bool, error) {
	var delta conversationDeltaWire
	if err := json.Unmarshal(raw, &delta); err != nil {
		return false, fmt.Errorf("解析会话增量失败: %w", err)
	}
	switch delta.Op {
	case "state.updated":
		if delta.Patch == nil {
			return false, nil
		}
		next := p.State
		changed := false
		if delta.Patch.Revision != nil {
			next.Revision = *delta.Patch.Revision
			changed = true
		}
		if delta.Patch.Control != nil {
			next.CanStop = delta.Patch.Control.CanStop
			if len(delta.Patch.Control.ActiveWorks) > 0 {
				works, err := parseActiveWorks(delta.Patch.Control.ActiveWorks)
				if err != nil {
					return false, err
				}
				p.ActiveWorks = works
			}
			changed = true
		}
		if delta.Patch.InputRouting != nil {
			next.Routing = InputRoutingMode(delta.Patch.InputRouting.Mode)
			next.RoutingReasonCode = delta.Patch.InputRouting.ReasonCode
			changed = true
		}
		if len(delta.Patch.Config) > 0 {
			config, err := parseSessionConfig(delta.Patch.Config)
			if err != nil {
				return false, err
			}
			p.Config = config
			next.FollowupMode = config.FollowupMode
			changed = true
		}
		if len(delta.Patch.Availability) > 0 {
			availability, err := parseAvailability(delta.Patch.Availability)
			if err != nil {
				return false, err
			}
			p.Availability = availability
			changed = true
		}
		if len(delta.Patch.Usage) > 0 {
			usage, err := parseUsage(delta.Patch.Usage)
			if err != nil {
				return false, err
			}
			p.Usage = usage
			changed = true
		}
		if len(delta.Patch.Goal) > 0 {
			goal, err := parseGoalState(delta.Patch.Goal)
			if err != nil {
				return false, err
			}
			p.Goal = goal
			changed = true
		}
		if len(delta.Patch.Plan) > 0 {
			plan, err := parsePlanState(delta.Patch.Plan)
			if err != nil {
				return false, err
			}
			p.Plan = plan
			changed = true
		}
		if len(delta.Patch.Subagents) > 0 {
			subagents, err := parseSubagents(delta.Patch.Subagents)
			if err != nil {
				return false, err
			}
			p.Subagents = subagents
			changed = true
		}
		if delta.Patch.Queue != nil {
			next.Queue = queueStateOf(*delta.Patch.Queue)
			changed = true
		}
		if delta.Patch.PendingInteractions != nil {
			interactions, err := ParsePendingInteractions(delta.Patch.PendingInteractions)
			if err != nil {
				return false, err
			}
			p.Interactions = interactions
			changed = true
		}
		if delta.Patch.WorkspaceHookAdmission != nil {
			admission, err := ParseWorkspaceHookAdmission(delta.Patch.WorkspaceHookAdmission)
			if err != nil {
				return false, err
			}
			p.HookAdmission = admission
			changed = true
		}
		if delta.Patch.SharedContextImport != nil {
			sharedContext, err := ParseSharedContextImport(delta.Patch.SharedContextImport)
			if err != nil {
				return false, err
			}
			p.SharedContextImport = sharedContext
			changed = true
		}
		if !changed {
			return false, nil
		}
		p.State = MergeSessionCommandState(&p.State, next)
		return true, nil
	case "row.appended":
		if len(delta.Row) == 0 {
			return false, nil
		}
		return p.applyRowAppended(delta.Row)
	case "row.upserted":
		if len(delta.Row) == 0 {
			return false, nil
		}
		return p.applyRowUpserted(delta.Row)
	case "row.removed":
		if delta.FromRowID == nil {
			return false, nil
		}
		return p.applyRowRemoved(*delta.FromRowID), nil
	case "row.delta":
		if delta.RowID == nil {
			return false, nil
		}
		if !isStreamablePath(delta.Path) {
			return false, fmt.Errorf("行增量路径非法 %q", delta.Path)
		}
		return p.applyRowDelta(*delta.RowID, delta.Path, delta.Append), nil
	default:
		return false, nil
	}
}
