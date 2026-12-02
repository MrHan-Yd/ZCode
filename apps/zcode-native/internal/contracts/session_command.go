package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// 本文件是 ND15 命令信封与 payload 的纯模型，对应
// packages/shared/src/zcode-protocol-v4/command.ts。
// 只描述协议形状与静态约束；ID 生成、ACK 状态机与账本在 app 层。

// CommandType 是 ND15 使用的 V4 命令类型。
type CommandType string

const (
	// CommandCreateSession 创建会话；sessionId 必须为 null。
	CommandCreateSession CommandType = "createSession"
	// CommandSendText 发送普通输入。
	CommandSendText CommandType = "sendText"
	// CommandSendGoal 发送 /goal 目标。
	CommandSendGoal CommandType = "sendGoalCommand"
	// CommandStop 停止当前前台执行。
	CommandStop CommandType = "stop"
	// CommandDeleteQueueItem 删除队列项。
	CommandDeleteQueueItem CommandType = "deleteQueueItem"
	// CommandEditQueueItem 原地编辑队列项。
	CommandEditQueueItem CommandType = "editQueueItem"
	// CommandReorderQueueItem 重排队列项。
	CommandReorderQueueItem CommandType = "reorderQueueItem"
	// CommandSendQueuedNow 立即发送队列项。
	CommandSendQueuedNow CommandType = "sendQueuedNow"
	// CommandSetAutoDrain 恢复/暂停队列自动消费。
	CommandSetAutoDrain CommandType = "setAutoDrain"
	// CommandSetFollowupMode 设置后续输入默认投递方式。
	CommandSetFollowupMode CommandType = "setFollowupMode"
	// CommandResolveInteraction 提交阻塞交互应答（权限/问答/elicitation）。
	CommandResolveInteraction CommandType = "resolveInteraction"
	// CommandSnoozeInteractionAutoResolution 暂停 AskUserQuestion 本次自动结束。
	CommandSnoozeInteractionAutoResolution CommandType = "snoozeInteractionAutoResolution"
	// CommandRespondWorkspaceHookReview 提交 Hook 信任回执。
	CommandRespondWorkspaceHookReview CommandType = "respondWorkspaceHookReview"
	// CommandToggleWorkspaceHookReviewItem 启停审查项。
	CommandToggleWorkspaceHookReviewItem CommandType = "toggleWorkspaceHookReviewItem"
	// CommandRevokeWorkspaceHookTrust 撤销 Hook 信任。
	CommandRevokeWorkspaceHookTrust CommandType = "revokeWorkspaceHookTrust"
	// CommandRequestWorkspaceHookReview 按需打开 Hook 审核 flow。
	CommandRequestWorkspaceHookReview CommandType = "requestWorkspaceHookReview"
	// CommandForkAssistant 从稳定 assistant 行分叉新会话。
	CommandForkAssistant CommandType = "forkAssistant"
	// CommandEditUserQuery 用新文本替换该轮用户输入。
	CommandEditUserQuery CommandType = "editUserQuery"
	// CommandRetryTurn 重试目标轮次。
	CommandRetryTurn CommandType = "retryTurn"
	// CommandApplyFileRewind 按轮恢复/删除文件，不截断聊天历史。
	CommandApplyFileRewind CommandType = "applyFileRewind"
	// CommandSetAssistantFeedback 点赞/点踩稳定 assistant 行。
	CommandSetAssistantFeedback CommandType = "setAssistantFeedback"
)

// commandTypes 是 ND15 允许构造的命令集合。
var commandTypes = map[CommandType]struct{}{
	CommandCreateSession:    {},
	CommandSendText:         {},
	CommandSendGoal:         {},
	CommandStop:             {},
	CommandDeleteQueueItem:  {},
	CommandEditQueueItem:    {},
	CommandReorderQueueItem: {},
	CommandSendQueuedNow:    {},
	CommandSetAutoDrain:     {},
	CommandSetFollowupMode:  {},

	CommandResolveInteraction:              {},
	CommandSnoozeInteractionAutoResolution: {},
	CommandRespondWorkspaceHookReview:      {},
	CommandToggleWorkspaceHookReviewItem:   {},
	CommandRevokeWorkspaceHookTrust:        {},
	CommandRequestWorkspaceHookReview:      {},

	CommandForkAssistant:        {},
	CommandEditUserQuery:        {},
	CommandRetryTurn:            {},
	CommandApplyFileRewind:      {},
	CommandSetAssistantFeedback: {},
}

// casCommandTypes 是必须携带 baseRevision 的命令。
var casCommandTypes = map[CommandType]struct{}{
	CommandDeleteQueueItem:  {},
	CommandEditQueueItem:    {},
	CommandReorderQueueItem: {},
	CommandSendQueuedNow:    {},
	CommandSetAutoDrain:     {},
	CommandSetFollowupMode:  {},

	CommandForkAssistant:        {},
	CommandEditUserQuery:        {},
	CommandRetryTurn:            {},
	CommandApplyFileRewind:      {},
	CommandSetAssistantFeedback: {},
}

// rowTargetCommandTypes 是除 baseRevision 外还必须携带 baseLogEpoch 的行目标命令。
var rowTargetCommandTypes = map[CommandType]struct{}{
	CommandForkAssistant:        {},
	CommandEditUserQuery:        {},
	CommandRetryTurn:            {},
	CommandApplyFileRewind:      {},
	CommandSetAssistantFeedback: {},
}

// IsValidCommandType 判断类型是否属于 ND15 合同。
func IsValidCommandType(typ CommandType) bool {
	_, ok := commandTypes[typ]
	return ok
}

// CommandRequiresBaseRevision 判断命令是否走 CAS。
func CommandRequiresBaseRevision(typ CommandType) bool {
	_, ok := casCommandTypes[typ]
	return ok
}

// CommandRequiresBaseLogEpoch 判断行目标命令是否必须绑定日志纪元。
func CommandRequiresBaseLogEpoch(typ CommandType) bool {
	_, ok := rowTargetCommandTypes[typ]
	return ok
}

// Delivery 是输入投递方式。
type Delivery string

const (
	// DeliveryStartNow 立即开始新一轮执行。
	DeliveryStartNow Delivery = "startNow"
	// DeliveryQueue 进入队列等待。
	DeliveryQueue Delivery = "queue"
	// DeliveryGuide 指导当前正在执行的轮次。
	DeliveryGuide Delivery = "guide"
)

// IsValidDelivery 判断投递方式是否合法。
func IsValidDelivery(delivery Delivery) bool {
	switch delivery {
	case DeliveryStartNow, DeliveryQueue, DeliveryGuide:
		return true
	default:
		return false
	}
}

// HeldQueueDisposition 是 held 状态下的队列处置。
type HeldQueueDisposition string

const (
	// HeldQueueClear 先清空队列再发送。
	HeldQueueClear HeldQueueDisposition = "clearQueueAndSend"
	// HeldQueueKeep 保留队列并立即发送。
	HeldQueueKeep HeldQueueDisposition = "keepQueueAndSend"
)

// IsValidHeldQueueDisposition 判断处置值是否合法。
func IsValidHeldQueueDisposition(disposition HeldQueueDisposition) bool {
	return disposition == HeldQueueClear || disposition == HeldQueueKeep
}

// CommandModelSelection 是随提交冻结的完整模型选择。
//
// 只允许 options.reasoningLevel，与 modelSelectionSchema 一致。
type CommandModelSelection struct {
	ProviderID string                   `json:"providerId"`
	ModelID    string                   `json:"modelId"`
	Options    *CommandSelectionOptions `json:"options,omitempty"`
}

// CommandSelectionOptions 是模型选择中唯一允许的扩展。
type CommandSelectionOptions struct {
	ReasoningLevel string `json:"reasoningLevel,omitempty"`
}

// Validate 校验 provider/model 非空。
func (s CommandModelSelection) Validate() error {
	if strings.TrimSpace(s.ProviderID) == "" || strings.TrimSpace(s.ModelID) == "" {
		return fmt.Errorf("模型选择缺少 provider/model")
	}
	return nil
}

// CreateSessionPayload 是 createSession 的 payload。
type CreateSessionPayload struct {
	WorkspaceID string                   `json:"workspaceId"`
	FirstInput  *CreateSessionFirstInput `json:"firstInput,omitempty"`
	Config      *CreateSessionConfig     `json:"config,omitempty"`
}

// CreateSessionFirstInput 是创建时携带的首条输入。
type CreateSessionFirstInput struct {
	Text           string                 `json:"text"`
	Attachments    []AttachmentRef        `json:"attachments,omitempty"`
	ModelSelection *CommandModelSelection `json:"modelSelection,omitempty"`
	Mode           string                 `json:"mode,omitempty"`
	PlanEnabled    *bool                  `json:"planEnabled,omitempty"`
}

// CreateSessionConfig 是创建时请求覆盖的会话配置。
type CreateSessionConfig struct {
	ModelSelection *CommandModelSelection `json:"modelSelection,omitempty"`
	FollowupMode   string                 `json:"followupMode,omitempty"`
	Mode           string                 `json:"mode,omitempty"`
	PlanEnabled    *bool                  `json:"planEnabled,omitempty"`
}

// SendTextPayload 是 sendText 的 payload。
type SendTextPayload struct {
	Text                     string                 `json:"text"`
	Attachments              []AttachmentRef        `json:"attachments,omitempty"`
	RequestedDelivery        Delivery               `json:"requestedDelivery,omitempty"`
	HeldQueueDisposition     HeldQueueDisposition   `json:"heldQueueDisposition,omitempty"`
	ExpectedHeldQueueItemIDs []string               `json:"expectedHeldQueueItemIds,omitempty"`
	ModelSelection           *CommandModelSelection `json:"modelSelection,omitempty"`
	Mode                     string                 `json:"mode,omitempty"`
	PlanEnabled              *bool                  `json:"planEnabled,omitempty"`
}

// SendGoalPayload 是 sendGoalCommand 的 payload；held 面与 sendText 相同。
type SendGoalPayload struct {
	Text                     string                 `json:"text"`
	DisplayText              string                 `json:"displayText,omitempty"`
	ModelSelection           *CommandModelSelection `json:"modelSelection,omitempty"`
	Mode                     string                 `json:"mode,omitempty"`
	PlanEnabled              *bool                  `json:"planEnabled,omitempty"`
	HeldQueueDisposition     HeldQueueDisposition   `json:"heldQueueDisposition,omitempty"`
	ExpectedHeldQueueItemIDs []string               `json:"expectedHeldQueueItemIds,omitempty"`
}

// StopPayload 精确停止投影中看到的执行。
type StopPayload struct {
	ExpectedForegroundExecutionID string `json:"expectedForegroundExecutionId,omitempty"`
}

// DeleteQueueItemPayload 删除队列项。
type DeleteQueueItemPayload struct {
	QueueItemID string `json:"queueItemId"`
}

// EditQueueItemPayload 原地编辑队列项。
type EditQueueItemPayload struct {
	QueueItemID string `json:"queueItemId"`
	NewText     string `json:"newText"`
}

// ReorderQueueItemPayload 重排队列项；BeforeQueueItemID 为 nil 表示移到队尾。
type ReorderQueueItemPayload struct {
	QueueItemID       string  `json:"queueItemId"`
	BeforeQueueItemID *string `json:"beforeQueueItemId"`
}

// SendQueuedNowPayload 立即发送队列项。
type SendQueuedNowPayload struct {
	QueueItemID string `json:"queueItemId"`
}

// SetAutoDrainPayload 切换队列自动消费。
type SetAutoDrainPayload struct {
	AutoDrain bool `json:"autoDrain"`
}

// SetFollowupModePayload 设置后续输入默认投递方式。
type SetFollowupModePayload struct {
	Mode string `json:"mode"`
}

// RowTargetPayload 是 forkAssistant / retryTurn / applyFileRewind 的共同 payload。
type RowTargetPayload struct {
	Target ConversationRowTarget `json:"target"`
}

// EditUserQueryPayload 用新文本替换该轮用户输入。
//
// Attachments 为 nil 表示保留 canonical 原附件；显式空切片表示全部删除。
type EditUserQueryPayload struct {
	Target        ConversationRowTarget `json:"target"`
	NewText       string                `json:"newText"`
	Attachments   *[]AttachmentRef      `json:"attachments,omitempty"`
	WorkspaceMode string                `json:"workspaceMode,omitempty"`
}

// SetAssistantFeedbackPayload 点赞/点踩稳定 assistant 行；nil 表示取消。
type SetAssistantFeedbackPayload struct {
	Target   ConversationRowTarget `json:"target"`
	Feedback *string               `json:"feedback"`
}

// CommandEnvelopeInput 是构造信封所需的已冻结字段。
type CommandEnvelopeInput struct {
	CommandID    string
	ClientID     string
	SessionID    *string
	BaseRevision *int64
	BaseLogEpoch *string
	Type         CommandType
	Payload      any
	IssuedAt     int64
}

// CommandEnvelope 是 V4 命令信封。
//
// SessionID 为 nil 时序列化为 null（协议要求 createSession 显式 null）；
// BaseRevision/BaseLogEpoch 缺省时省略。
type CommandEnvelope struct {
	CommandID    string          `json:"commandId"`
	ClientID     string          `json:"clientId"`
	SessionID    *string         `json:"sessionId"`
	BaseRevision *int64          `json:"baseRevision,omitempty"`
	BaseLogEpoch *string         `json:"baseLogEpoch,omitempty"`
	Type         CommandType     `json:"type"`
	Payload      json.RawMessage `json:"payload"`
	IssuedAt     int64           `json:"issuedAt"`
}

// NewCommandEnvelope 序列化 payload 并校验信封约束。
func NewCommandEnvelope(input CommandEnvelopeInput) (CommandEnvelope, error) {
	if strings.TrimSpace(input.CommandID) == "" || strings.TrimSpace(input.ClientID) == "" {
		return CommandEnvelope{}, fmt.Errorf("信封缺少 commandId 或 clientId")
	}
	if input.Payload == nil {
		return CommandEnvelope{}, fmt.Errorf("信封缺少 payload")
	}
	raw, err := json.Marshal(input.Payload)
	if err != nil {
		return CommandEnvelope{}, fmt.Errorf("序列化命令 payload 失败: %w", err)
	}
	envelope := CommandEnvelope{
		CommandID:    input.CommandID,
		ClientID:     input.ClientID,
		SessionID:    input.SessionID,
		BaseRevision: input.BaseRevision,
		BaseLogEpoch: input.BaseLogEpoch,
		Type:         input.Type,
		Payload:      raw,
		IssuedAt:     input.IssuedAt,
	}
	if err := envelope.Validate(); err != nil {
		return CommandEnvelope{}, err
	}
	return envelope, nil
}

// Validate 校验命令类型、sessionId 与 CAS 约束。
func (e CommandEnvelope) Validate() error {
	if strings.TrimSpace(e.CommandID) == "" || strings.TrimSpace(e.ClientID) == "" {
		return fmt.Errorf("信封缺少 commandId 或 clientId")
	}
	if !IsValidCommandType(e.Type) {
		return fmt.Errorf("未知命令类型 %q", e.Type)
	}
	if e.IssuedAt < 0 {
		return fmt.Errorf("信封 issuedAt 不能为负")
	}
	if e.Type == CommandCreateSession {
		if e.SessionID != nil && strings.TrimSpace(*e.SessionID) != "" {
			return fmt.Errorf("createSession 的 sessionId 必须为 null")
		}
	} else if e.SessionID == nil || strings.TrimSpace(*e.SessionID) == "" {
		return fmt.Errorf("%s 需要 sessionId", e.Type)
	}
	if CommandRequiresBaseRevision(e.Type) && e.BaseRevision == nil {
		return fmt.Errorf("%s 是 CAS 命令，必须携带 baseRevision", e.Type)
	}
	if CommandRequiresBaseLogEpoch(e.Type) &&
		(e.BaseLogEpoch == nil || strings.TrimSpace(*e.BaseLogEpoch) == "") {
		return fmt.Errorf("%s 是行目标命令，必须携带 baseLogEpoch", e.Type)
	}
	if len(e.Payload) == 0 || !json.Valid(e.Payload) {
		return fmt.Errorf("命令 payload 不是有效 JSON")
	}
	return nil
}

// ValidateSendTextInput 校验正文或附件至少存在其一。
func ValidateSendTextInput(text string, attachments []AttachmentRef) error {
	if strings.TrimSpace(text) == "" && len(attachments) == 0 {
		return fmt.Errorf("发送内容不能为空")
	}
	for _, attachment := range attachments {
		if err := attachment.Validate(); err != nil {
			return err
		}
	}
	return nil
}
