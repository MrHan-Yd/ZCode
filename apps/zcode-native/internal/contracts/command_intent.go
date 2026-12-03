package contracts

import (
	"errors"
	"fmt"
	"strings"
)

// 本文件是 ND15 的提交意图、busy 投递、held 队列与队列投影的纯模型。
// 规则对应 projection-state.ts 的 computeInputRouting、session-flow.ts 的
// applyHeldQueueDisposition 与 ConversationQueuePanel 的拖拽锚点。

// ErrInputRejected 表示当前会话状态不接受新输入。
var ErrInputRejected = errors.New("当前会话状态拒绝新输入")

// ErrHeldQueueConfirmationRequired 表示 held 状态必须由用户选择队列处置。
var ErrHeldQueueConfirmationRequired = errors.New("held 队列需要用户确认")

// ErrHeldQueueConfirmationStale 表示确认后队列已被另一端改变。
var ErrHeldQueueConfirmationStale = errors.New("held 队列确认已过期")

// SubmissionIntent 是提交时冻结的模型/模式/plan 意图。
//
// 一旦构造即随命令进入 canonical intent；后续 UI 状态变化不得回读覆盖。
type SubmissionIntent struct {
	ModelSelection CommandModelSelection
	Mode           string
	PlanEnabled    bool
	// Orchestration 是新建会话时请求的编排配置；nil 表示经典模式。
	Orchestration *OrchestrationConfig
	// DynamicWorkflowEnabled 决定新建会话是否注册 dwf 工具。
	DynamicWorkflowEnabled bool
}

// Validate 校验随提交冻结的全部意图字段。
func (i SubmissionIntent) Validate() error {
	if err := i.ModelSelection.Validate(); err != nil {
		return err
	}
	if i.Orchestration != nil {
		if err := i.Orchestration.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// NewSubmissionIntent 校验并冻结提交意图。
//
// 模式与 Plan 是两个维度：plan 只作为旧格式读取边界，提交时归一为
// build + planEnabled=true；其余模式的 planEnabled 保留用户选择。
func NewSubmissionIntent(selection CommandModelSelection, mode string, planEnabled bool) (SubmissionIntent, error) {
	if err := selection.Validate(); err != nil {
		return SubmissionIntent{}, err
	}
	trimmed := strings.TrimSpace(mode)
	switch trimmed {
	case "build", "edit", "plan", "yolo":
	default:
		return SubmissionIntent{}, fmt.Errorf("提交模式非法: %q", mode)
	}
	if trimmed == "plan" {
		trimmed = "build"
		planEnabled = true
	}
	return SubmissionIntent{ModelSelection: selection, Mode: trimmed, PlanEnabled: planEnabled}, nil
}

// InputRoutingMode 是 CLI 投影给出的输入路由。
type InputRoutingMode string

const (
	// RoutingStartNow 空闲，可直接开始。
	RoutingStartNow InputRoutingMode = "startNow"
	// RoutingEnqueue 忙碌，进入队列。
	RoutingEnqueue InputRoutingMode = "enqueue"
	// RoutingGuide 忙碌且会话允许指导。
	RoutingGuide InputRoutingMode = "guide"
	// RoutingReject 当前状态拒绝输入。
	RoutingReject InputRoutingMode = "reject"
	// RoutingChoice held 队列需要用户选择处置。
	RoutingChoice InputRoutingMode = "choice"
)

// IsValidInputRoutingMode 判断路由值是否合法。
func IsValidInputRoutingMode(mode InputRoutingMode) bool {
	switch mode {
	case RoutingStartNow, RoutingEnqueue, RoutingGuide, RoutingReject, RoutingChoice:
		return true
	default:
		return false
	}
}

// FollowupMode 是会话后续输入默认投递方式。
type FollowupMode string

const (
	// FollowupQueue 后续输入默认入队。
	FollowupQueue FollowupMode = "queue"
	// FollowupGuide 后续输入默认指导当前轮。
	FollowupGuide FollowupMode = "guide"
)

// IsValidFollowupMode 判断 followup 值是否合法。
func IsValidFollowupMode(mode FollowupMode) bool {
	return mode == FollowupQueue || mode == FollowupGuide
}

// ResolveDelivery 复刻 computeInputRouting 与 composer 单次覆盖。
//
// 覆盖只表达用户本次选择；未覆盖时由 CLI 路由决定 queue/guide/startNow。
// choice 在处置完成后按 startNow 发送；reject 由调用方转为错误。
func ResolveDelivery(routing InputRoutingMode, followup FollowupMode, override Delivery) (Delivery, error) {
	if override != "" {
		if !IsValidDelivery(override) {
			return "", fmt.Errorf("非法投递覆盖 %q", override)
		}
		return override, nil
	}
	if !IsValidInputRoutingMode(routing) {
		return "", fmt.Errorf("非法输入路由 %q", routing)
	}
	switch routing {
	case RoutingEnqueue:
		return DeliveryQueue, nil
	case RoutingGuide:
		return DeliveryGuide, nil
	case RoutingReject:
		return "", ErrInputRejected
	default:
		return DeliveryStartNow, nil
	}
}

// HeldQueueDecision 是 held 确认框返回的处置与用户看到的队列快照。
type HeldQueueDecision struct {
	Disposition          HeldQueueDisposition
	ExpectedQueueItemIDs []string
}

// ValidateShape 校验处置值与期望集合去重。
func (d HeldQueueDecision) ValidateShape() error {
	if !IsValidHeldQueueDisposition(d.Disposition) {
		return fmt.Errorf("非法队列处置 %q", d.Disposition)
	}
	seen := make(map[string]struct{}, len(d.ExpectedQueueItemIDs))
	for _, id := range d.ExpectedQueueItemIDs {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("期望队列项 id 不能为空")
		}
		if _, ok := seen[id]; ok {
			return fmt.Errorf("期望队列项存在重复 id %s", id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

// ValidateHeldQueue 复刻 CLI 的 held 裁决：非 choice 忽略处置；choice 必须带决策，
// 期望集合必须与当前队列完全一致（数量、唯一性、每项仍存在）。
func ValidateHeldQueue(routing InputRoutingMode, queue []QueueItem, decision *HeldQueueDecision) error {
	if routing != RoutingChoice {
		return nil
	}
	if decision == nil {
		return ErrHeldQueueConfirmationRequired
	}
	if err := decision.ValidateShape(); err != nil {
		return err
	}
	expected := decision.ExpectedQueueItemIDs
	if len(expected) == 0 {
		return nil
	}
	if len(expected) != len(queue) {
		return ErrHeldQueueConfirmationStale
	}
	current := make(map[string]struct{}, len(queue))
	for _, item := range queue {
		current[item.QueueItemID] = struct{}{}
	}
	for _, id := range expected {
		if _, ok := current[id]; !ok {
			return ErrHeldQueueConfirmationStale
		}
	}
	return nil
}

// QueueDispatchState 是队列项的派发状态；非 queued 项不可编辑/拖动/立即发送。
type QueueDispatchState string

const (
	// QueueDispatchQueued 表示仍可操作。
	QueueDispatchQueued QueueDispatchState = "queued"
	// QueueDispatchReserved 表示已被立即发送预留。
	QueueDispatchReserved QueueDispatchState = "reserved"
)

// QueueItem 是会话队列中的一条待发送输入。
type QueueItem struct {
	QueueItemID     string
	SourceCommandID string
	Text            string
	Kind            string
	Delivery        Delivery
	AdmissionSeq    int64
	DispatchState   QueueDispatchState
}

// Operable 判断队列项是否允许编辑/拖动/立即发送。
func (i QueueItem) Operable() bool {
	return i.DispatchState == QueueDispatchQueued
}

// QueueState 是会话队列投影。
type QueueState struct {
	Items     []QueueItem
	AutoDrain bool
}

// QueueItemIDs 返回按当前顺序排列的队列项 id。
func (q QueueState) QueueItemIDs() []string {
	ids := make([]string, 0, len(q.Items))
	for _, item := range q.Items {
		ids = append(ids, item.QueueItemID)
	}
	return ids
}

// ResolveQueueReorderAnchor 复刻 UI 拖拽锚点：
// 向下拖时插到目标项之后（可能为队尾 nil），向上拖时插到目标项之前。
func ResolveQueueReorderAnchor(items []QueueItem, activeID, overID string) (*string, bool) {
	if activeID == overID {
		return nil, false
	}
	from, over := -1, -1
	for index, item := range items {
		switch item.QueueItemID {
		case activeID:
			from = index
		case overID:
			over = index
		}
	}
	if from < 0 || over < 0 || !items[from].Operable() {
		return nil, false
	}
	if from > over {
		before := items[over].QueueItemID
		return &before, true
	}
	remaining := make([]QueueItem, 0, len(items)-1)
	for _, item := range items {
		if item.QueueItemID != activeID {
			remaining = append(remaining, item)
		}
	}
	overAfter := -1
	for index, item := range remaining {
		if item.QueueItemID == overID {
			overAfter = index
			break
		}
	}
	if overAfter < 0 {
		return nil, false
	}
	if overAfter+1 >= len(remaining) {
		return nil, true
	}
	before := remaining[overAfter+1].QueueItemID
	return &before, true
}

// SessionCommandState 是命令层需要的会话投影最小面。
//
// Revision/LogEpoch 用于 CAS；Routing/Followup/Queue 决定投递与 held 处置；
// 三个 CommandIDs 面用于结算本地待对账账本。
type SessionCommandState struct {
	SessionID                     string
	Revision                      int64
	LogEpoch                      string
	Routing                       InputRoutingMode
	RoutingReasonCode             string
	FollowupMode                  FollowupMode
	CanStop                       bool
	Queue                         QueueState
	UserInputSourceCommandIDs     []string
	CompactMarkerSourceCommandIDs []string
}

// Validate 校验命令层状态的最小字段。
func (s SessionCommandState) Validate() error {
	if strings.TrimSpace(s.SessionID) == "" {
		return fmt.Errorf("会话状态缺少 sessionId")
	}
	if s.Revision < 0 {
		return fmt.Errorf("会话 revision 不能为负")
	}
	if s.Routing != "" && !IsValidInputRoutingMode(s.Routing) {
		return fmt.Errorf("非法输入路由 %q", s.Routing)
	}
	if s.FollowupMode != "" && !IsValidFollowupMode(s.FollowupMode) {
		return fmt.Errorf("非法 followup 模式 %q", s.FollowupMode)
	}
	return nil
}

// MergeSessionCommandState 合并投影补丁：换代整体替换，旧 revision 丢弃，
// 空路由/followup 继承当前值。
func MergeSessionCommandState(current *SessionCommandState, next SessionCommandState) SessionCommandState {
	if next.Validate() != nil {
		if current == nil {
			return SessionCommandState{}
		}
		return *current
	}
	if current == nil {
		return next
	}
	if next.LogEpoch != "" && current.LogEpoch == "" {
		// 创建 ACK 只给了 revision 骨架；首个真实快照即便 revision 更低也应接管。
		if next.Routing == "" {
			next.Routing = current.Routing
		}
		if next.FollowupMode == "" {
			next.FollowupMode = current.FollowupMode
		}
		return next
	}
	if next.LogEpoch != "" && current.LogEpoch != "" && next.LogEpoch != current.LogEpoch {
		return next
	}
	if next.Revision < current.Revision {
		return *current
	}
	if next.Routing == "" {
		next.Routing = current.Routing
	}
	if next.FollowupMode == "" {
		next.FollowupMode = current.FollowupMode
	}
	if next.Queue.Items == nil {
		next.Queue = current.Queue
	}
	return next
}

// SettledCommandIDs 返回投影中已出现、可结算的命令 id。
func (s SessionCommandState) SettledCommandIDs() []string {
	seen := make(map[string]struct{}, len(s.Queue.Items)+len(s.UserInputSourceCommandIDs))
	ids := make([]string, 0, len(s.Queue.Items)+len(s.UserInputSourceCommandIDs))
	add := func(id string) {
		if strings.TrimSpace(id) == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, item := range s.Queue.Items {
		add(item.SourceCommandID)
	}
	for _, id := range s.UserInputSourceCommandIDs {
		add(id)
	}
	for _, id := range s.CompactMarkerSourceCommandIDs {
		add(id)
	}
	return ids
}
