package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// 本文件是 ND15 的待对账命令账本纯模型，对应
// packages/ui/src/v4/pendingCommandRegistry.ts 与 pendingCommandReplay.ts。
// 账本只保存客户端恢复线索，不构成权威事实，也绝不能据此自动重放。

// PendingCommandTTL 是账本条目从首次登记起算的存活时间。
const PendingCommandTTL = 24 * time.Hour

// RecoveryDiscarded 表示命令被 runtime 重启显式丢弃，需要用户决定是否重发。
const RecoveryDiscarded = "discarded"

// PendingReplay 是可显式重放的输入命令快照。
type PendingReplay struct {
	Kind         string          `json:"kind"`
	Type         CommandType     `json:"type"`
	Payload      json.RawMessage `json:"payload"`
	BaseRevision *int64          `json:"baseRevision,omitempty"`
}

// PendingCommand 是一条待对账命令。
//
// SessionID 为 nil 表示 createSession 全局桶；create 成功后按 result.sessionId 重映射。
// workspace 字段是客户端恢复线索（对应 renderer 的 clientContext.workspace），不进入协议信封。
type PendingCommand struct {
	CommandID         string         `json:"commandId"`
	ClientID          string         `json:"clientId"`
	Type              CommandType    `json:"type"`
	SessionID         *string        `json:"sessionId"`
	WorkspacePath     string         `json:"workspacePath"`
	WorkspaceIdentity string         `json:"workspaceIdentity,omitempty"`
	RemoteSessionID   string         `json:"remoteSessionId,omitempty"`
	IssuedAt          int64          `json:"issuedAt"`
	ExpiresAt         int64          `json:"expiresAt"`
	Replay            *PendingReplay `json:"replay,omitempty"`
	Recovery          string         `json:"recovery,omitempty"`
	RecoveryDismissed bool           `json:"recoveryDismissed,omitempty"`
}

// Key 返回账本键。
func (p PendingCommand) Key() CommandKey {
	return CommandKey{SessionID: p.SessionID, CommandID: p.CommandID}
}

// Recoverable 判断是否应展示恢复条。
func (p PendingCommand) Recoverable() bool {
	return p.Recovery == RecoveryDiscarded && !p.RecoveryDismissed
}

// Expired 判断条目是否过期。
func (p PendingCommand) Expired(now time.Time) bool {
	return p.ExpiresAt > 0 && p.ExpiresAt <= now.UnixMilli()
}

// ReplayForEnvelope 生成可重放快照；只有输入型命令且 createSession 带 firstInput 才可重放。
func ReplayForEnvelope(envelope CommandEnvelope) *PendingReplay {
	switch envelope.Type {
	case CommandSendText, CommandSendGoal:
		return &PendingReplay{
			Kind: "input", Type: envelope.Type,
			Payload:      append(json.RawMessage(nil), envelope.Payload...),
			BaseRevision: copyRevision(envelope.BaseRevision),
		}
	case CommandCreateSession:
		var payload CreateSessionPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil || payload.FirstInput == nil {
			return nil
		}
		return &PendingReplay{
			Kind:    "input",
			Type:    envelope.Type,
			Payload: append(json.RawMessage(nil), envelope.Payload...),
		}
	default:
		return nil
	}
}

// NewPendingCommand 首次登记条目；重复登记保持原 TTL，不续期。
func NewPendingCommand(envelope CommandEnvelope, target AttachmentTarget, now time.Time, existing *PendingCommand) PendingCommand {
	if existing != nil {
		return *existing
	}
	return PendingCommand{
		CommandID:         envelope.CommandID,
		ClientID:          envelope.ClientID,
		Type:              envelope.Type,
		SessionID:         copyString(envelope.SessionID),
		WorkspacePath:     target.WorkspacePath,
		WorkspaceIdentity: target.WorkspaceIdentity,
		RemoteSessionID:   target.RemoteSessionID,
		IssuedAt:          envelope.IssuedAt,
		ExpiresAt:         now.Add(PendingCommandTTL).UnixMilli(),
		Replay:            ReplayForEnvelope(envelope),
	}
}

// ApplyAck 按 ACK 更新条目。
//
// 返回 settle=true 表示命令已有终局，账本可删除；返回 sessionChanged=true 表示
// createSession 已把条目从全局桶重映射到新 session。
func (p *PendingCommand) ApplyAck(ack CommandAck) (settle bool, sessionChanged bool) {
	sessionChanged = p.remapCreatedSession(ack)
	switch {
	case ack.Accepted():
		p.Recovery = ""
		p.RecoveryDismissed = false
		return false, sessionChanged
	case ack.Status == AckFailed && ack.ReasonCode == ReasonInputDiscardedOnRestart:
		if ack.Result != nil && ack.Result.Type == "inputDisposition" &&
			(ack.Result.Delivery == DeliveryQueue || ack.Result.Delivery == DeliveryGuide) {
			// runtime-local queue/guide 被重启丢弃，不需要用户处理。
			return true, sessionChanged
		}
		p.Recovery = RecoveryDiscarded
		p.RecoveryDismissed = false
		return false, sessionChanged
	default:
		return true, sessionChanged
	}
}

// ApplyQueryItem 按查询结果更新条目；unknown 表示权威事实未命中，静默收口。
func (p *PendingCommand) ApplyQueryItem(item CommandQueryItem) (settle bool, sessionChanged bool) {
	if item.Unknown || item.Ack == nil {
		return true, false
	}
	ack := *item.Ack
	if ack.Status == AckFailed && ack.ReasonCode == ReasonQueryUnavailable {
		return false, false
	}
	return p.ApplyAck(ack)
}

func (p *PendingCommand) remapCreatedSession(ack CommandAck) bool {
	if p.Type != CommandCreateSession || !ack.Accepted() {
		return false
	}
	if ack.Result == nil || ack.Result.Type != "createSession" || ack.Result.SessionID == "" {
		return false
	}
	if p.SessionID != nil && *p.SessionID == ack.Result.SessionID {
		return false
	}
	p.SessionID = copyString(&ack.Result.SessionID)
	return true
}

// ParsePendingCommands 解析持久化账本并丢弃损坏条目；整体 JSON 损坏返回错误。
func ParsePendingCommands(raw []byte) ([]PendingCommand, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var wire []PendingCommand
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析待对账账本失败: %w", err)
	}
	commands := make([]PendingCommand, 0, len(wire))
	for _, entry := range wire {
		if entry.validate() != nil {
			continue
		}
		commands = append(commands, entry)
	}
	return commands, nil
}

// MarshalPendingCommands 序列化账本；空账本返回 nil 由存储层删除文件。
func MarshalPendingCommands(commands []PendingCommand) ([]byte, error) {
	if len(commands) == 0 {
		return nil, nil
	}
	return json.Marshal(commands)
}

func (p PendingCommand) validate() error {
	if strings.TrimSpace(p.CommandID) == "" || strings.TrimSpace(p.ClientID) == "" {
		return fmt.Errorf("账本条目缺少 id")
	}
	if !IsValidCommandType(p.Type) {
		return fmt.Errorf("账本条目命令类型非法")
	}
	if p.SessionID != nil && strings.TrimSpace(*p.SessionID) == "" {
		return fmt.Errorf("账本条目 sessionId 为空")
	}
	if strings.TrimSpace(p.WorkspacePath) == "" {
		return fmt.Errorf("账本条目缺少 workspacePath")
	}
	if p.IssuedAt <= 0 || p.ExpiresAt <= p.IssuedAt {
		return fmt.Errorf("账本条目时间戳非法")
	}
	if p.Recovery != "" && p.Recovery != RecoveryDiscarded {
		return fmt.Errorf("账本条目恢复状态非法")
	}
	if p.Replay != nil {
		if p.Replay.Kind != "input" || !IsValidCommandType(p.Replay.Type) {
			return fmt.Errorf("账本重放快照非法")
		}
		if len(p.Replay.Payload) == 0 || !json.Valid(p.Replay.Payload) {
			return fmt.Errorf("账本重放 payload 非法")
		}
		if p.Replay.Type == CommandCreateSession {
			var payload CreateSessionPayload
			if err := json.Unmarshal(p.Replay.Payload, &payload); err != nil || payload.FirstInput == nil {
				return fmt.Errorf("账本空创建不可重放")
			}
		}
	}
	return nil
}

func copyString(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func copyRevision(value *int64) *int64 {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}
