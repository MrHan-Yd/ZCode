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
		CanStop bool `json:"canStop"`
	} `json:"control"`
	InputRouting struct {
		Mode       string `json:"mode"`
		ReasonCode string `json:"reasonCode"`
	} `json:"inputRouting"`
	Config struct {
		FollowupMode string `json:"followupMode"`
	} `json:"config"`
	Queue queueWire `json:"queue"`
	Rows  struct {
		Window []rowWire `json:"window"`
	} `json:"rows"`
	PendingInteractions    json.RawMessage `json:"pendingInteractions"`
	WorkspaceHookAdmission json.RawMessage `json:"workspaceHookAdmission"`
}

type queueWire struct {
	Items []struct {
		QueueItemID     string `json:"queueItemId"`
		SourceCommandID string `json:"sourceCommandId"`
		Text            string `json:"text"`
		Kind            string `json:"kind"`
		Delivery        struct {
			Admitted string `json:"admitted"`
		} `json:"delivery"`
		Order struct {
			AdmissionSeq int64 `json:"admissionSeq"`
		} `json:"order"`
		Dispatch struct {
			State string `json:"state"`
		} `json:"dispatch"`
	} `json:"items"`
	AutoDrain bool `json:"autoDrain"`
}

type rowWire struct {
	Kind            string `json:"kind"`
	SourceCommandID string `json:"sourceCommandId"`
	Marker          struct {
		Type string `json:"type"`
	} `json:"marker"`
}

type conversationDeltaWire struct {
	Op    string          `json:"op"`
	Row   json.RawMessage `json:"row"`
	Patch *struct {
		Revision *int64 `json:"revision"`
		Control  *struct {
			CanStop bool `json:"canStop"`
		} `json:"control"`
		InputRouting *struct {
			Mode       string `json:"mode"`
			ReasonCode string `json:"reasonCode"`
		} `json:"inputRouting"`
		Config *struct {
			FollowupMode string `json:"followupMode"`
		} `json:"config"`
		Queue                  *queueWire      `json:"queue"`
		PendingInteractions    json.RawMessage `json:"pendingInteractions"`
		WorkspaceHookAdmission json.RawMessage `json:"workspaceHookAdmission"`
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
	state := SessionCommandState{
		SessionID:         snapshot.SessionID,
		Revision:          snapshot.Revision,
		LogEpoch:          snapshot.LogEpoch,
		Routing:           InputRoutingMode(snapshot.InputRouting.Mode),
		RoutingReasonCode: snapshot.InputRouting.ReasonCode,
		FollowupMode:      FollowupMode(snapshot.Config.FollowupMode),
		CanStop:           snapshot.Control.CanStop,
		Queue:             queueStateOf(snapshot.Queue),
	}
	state.UserInputSourceCommandIDs, state.CompactMarkerSourceCommandIDs = rowCommandIDs(snapshot.Rows.Window)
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
	p.State = merged
	p.Interactions = interactions
	p.HookAdmission = admission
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
			changed = true
		}
		if delta.Patch.InputRouting != nil {
			next.Routing = InputRoutingMode(delta.Patch.InputRouting.Mode)
			next.RoutingReasonCode = delta.Patch.InputRouting.ReasonCode
			changed = true
		}
		if delta.Patch.Config != nil {
			next.FollowupMode = FollowupMode(delta.Patch.Config.FollowupMode)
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
		if !changed {
			return false, nil
		}
		p.State = MergeSessionCommandState(&p.State, next)
		return true, nil
	case "row.appended", "row.upserted":
		if len(delta.Row) == 0 {
			return false, nil
		}
		var row rowWire
		if err := json.Unmarshal(delta.Row, &row); err != nil {
			return false, fmt.Errorf("解析会话行失败: %w", err)
		}
		return p.addRow(row), nil
	default:
		return false, nil
	}
}

func (p *ConversationProjection) addRow(row rowWire) bool {
	if strings.TrimSpace(row.SourceCommandID) == "" {
		return false
	}
	switch row.Kind {
	case "userInput":
		if containsString(p.State.UserInputSourceCommandIDs, row.SourceCommandID) {
			return false
		}
		p.State.UserInputSourceCommandIDs = append(p.State.UserInputSourceCommandIDs, row.SourceCommandID)
		return true
	case "timelineMarker":
		if row.Marker.Type != "compact" {
			return false
		}
		if containsString(p.State.CompactMarkerSourceCommandIDs, row.SourceCommandID) {
			return false
		}
		p.State.CompactMarkerSourceCommandIDs = append(p.State.CompactMarkerSourceCommandIDs, row.SourceCommandID)
		return true
	default:
		return false
	}
}

func queueStateOf(wire queueWire) QueueState {
	state := QueueState{AutoDrain: wire.AutoDrain, Items: make([]QueueItem, 0, len(wire.Items))}
	for _, item := range wire.Items {
		state.Items = append(state.Items, QueueItem{
			QueueItemID:     item.QueueItemID,
			SourceCommandID: item.SourceCommandID,
			Text:            item.Text,
			Kind:            item.Kind,
			Delivery:        Delivery(item.Delivery.Admitted),
			AdmissionSeq:    item.Order.AdmissionSeq,
			DispatchState:   QueueDispatchState(item.Dispatch.State),
		})
	}
	return state
}

func rowCommandIDs(rows []rowWire) (userInputs, compactMarkers []string) {
	for _, row := range rows {
		if strings.TrimSpace(row.SourceCommandID) == "" {
			continue
		}
		switch row.Kind {
		case "userInput":
			userInputs = append(userInputs, row.SourceCommandID)
		case "timelineMarker":
			if row.Marker.Type == "compact" {
				compactMarkers = append(compactMarkers, row.SourceCommandID)
			}
		}
	}
	return userInputs, compactMarkers
}
