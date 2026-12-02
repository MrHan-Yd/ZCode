package app

import (
	"context"
	"errors"
	"fmt"

	"strings"
	"sync"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// SubmitStatus 是一次提交的结论。
type SubmitStatus string

const (
	// SubmitCreated 表示 createSession 被接纳并拿到 sessionId。
	SubmitCreated SubmitStatus = "created"
	// SubmitAccepted 表示 sendText 被接纳。
	SubmitAccepted SubmitStatus = "accepted"
	// SubmitRejected 表示命令被校验或 guard 拒绝。
	SubmitRejected SubmitStatus = "rejected"
	// SubmitStale 表示 CAS 已过期，未执行。
	SubmitStale SubmitStatus = "stale"
	// SubmitNoop 表示晚到/幂等无操作。
	SubmitNoop SubmitStatus = "noop"
	// SubmitFailed 表示命令终态失败。
	SubmitFailed SubmitStatus = "failed"
	// SubmitConfirmationRequired 表示 held 队列需要用户重新确认。
	SubmitConfirmationRequired SubmitStatus = "confirmationRequired"
	// SubmitUnknown 表示结果未知，必须查询对账。
	SubmitUnknown SubmitStatus = "unknown"
)

// 命令控制器错误。
var (
	// ErrCommandGatewayUnavailable 表示 Host 命令端口未装配。
	ErrCommandGatewayUnavailable = errors.New("命令网关不可用")
	// ErrSessionStateUnavailable 表示会话投影尚未就绪，无法安全裁决投递/CAS。
	ErrSessionStateUnavailable = errors.New("会话状态尚未就绪")
	// ErrPendingCommandNotFound 表示账本中没有对应命令。
	ErrPendingCommandNotFound = errors.New("待对账命令不存在")
	// ErrPendingCommandNotReplayable 表示命令没有可显式重放的快照。
	ErrPendingCommandNotReplayable = errors.New("命令不可重放")
)

// SubmitRequest 是一次 composer 提交的冻结输入。
type SubmitRequest struct {
	Target            contracts.AttachmentTarget
	Text              string
	Attachments       []contracts.AttachmentRef
	Intent            contracts.SubmissionIntent
	RequestedDelivery contracts.Delivery
	HeldQueue         *contracts.HeldQueueDecision
	// ContextRefs 是导入分享 handover；最多 1 条，正文由 runtime provenance 解析。
	ContextRefs []contracts.SharedContextRef
}

// SubmitOutcome 是提交结论；UI 只读该快照。
type SubmitOutcome struct {
	Status       SubmitStatus
	SessionID    string
	CommandID    string
	Delivery     contracts.Delivery
	ReasonCode   string
	Message      string
	QueueItemIDs []string
	Recovery     bool
	// Disposition 是 editUserQuery 的服务端裁决（rewind/fork/blocked）。
	Disposition string
	// Applied 是 applyFileRewind 是否已执行。
	Applied bool
	// Response 是 applyFileRewind 的人类可读结论。
	Response string
	// Preview 是回滚预检（applyFileRewind ACK 携带）。
	Preview *contracts.FileRewindPreview
}

// SessionCommandController 是窗口内命令提交与待对账账本的唯一 owner。
//
// 提交前先落账本，传输错误按结果未知处理；create 与 send 的 ACK 分开处理；
// 只有用户显式重发才消费 replay 并使用新 commandId。
type SessionCommandController struct {
	gateway    ports.CommandGateway
	queries    ports.ConversationQueryGateway
	store      ports.PendingCommandStore
	projection ports.ConversationProjectionSource
	notify     func()
	now        func() time.Time
	newID      func() string
	clientID   string
	onError    func(error)

	saveMu sync.Mutex

	mu          sync.Mutex
	states      map[string]contracts.SessionCommandState
	pending     map[string]contracts.PendingCommand
	projections map[string]*contracts.ConversationProjection
	watchers    map[string]context.CancelFunc
	last        map[string]SubmitOutcome
	closed      bool
}

// NewSessionCommandController 构造控制器；gateway/store 可为 nil（降级运行）。
func NewSessionCommandController(gateway ports.CommandGateway, store ports.PendingCommandStore, notify func()) *SessionCommandController {
	now := time.Now
	var queries ports.ConversationQueryGateway
	if candidate, ok := gateway.(ports.ConversationQueryGateway); ok {
		queries = candidate
	}
	return &SessionCommandController{
		gateway:     gateway,
		queries:     queries,
		store:       store,
		notify:      notify,
		now:         now,
		newID:       func() string { return newUUIDv7(now()) },
		clientID:    "client-" + newUUIDv7(now()),
		states:      make(map[string]contracts.SessionCommandState),
		pending:     make(map[string]contracts.PendingCommand),
		projections: make(map[string]*contracts.ConversationProjection),
		watchers:    make(map[string]context.CancelFunc),
		last:        make(map[string]SubmitOutcome),
	}
}

// SetNotify 替换重绘回调。
func (c *SessionCommandController) SetNotify(notify func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.notify = notify
	c.mu.Unlock()
}

// SetErrorHandler 记录账本持久化等可恢复错误。
func (c *SessionCommandController) SetErrorHandler(handler func(error)) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.onError = handler
	c.mu.Unlock()
}

// Load 从磁盘恢复账本并丢弃过期条目；损坏账本按空账本处理。
func (c *SessionCommandController) Load(ctx context.Context) error {
	if c == nil || c.store == nil {
		return nil
	}
	raw, err := c.store.Load(ctx)
	if err != nil {
		return err
	}
	entries, parseErr := contracts.ParsePendingCommands(raw)
	if parseErr != nil {
		c.reportError(parseErr)
		entries = nil
	}
	now := c.now()
	restored := make(map[string]contracts.PendingCommand, len(entries))
	for _, entry := range entries {
		if entry.Expired(now) {
			continue
		}
		restored[pendingKey(entry.WorkspacePath, entry.WorkspaceIdentity, entry.RemoteSessionID, entry.SessionID, entry.CommandID)] = entry
	}
	c.mu.Lock()
	c.pending = restored
	c.mu.Unlock()
	if len(restored) != len(entries) {
		c.persist()
	}
	return nil
}

// Close 标记控制器关闭并取消全部会话订阅；后续提交直接拒绝。
func (c *SessionCommandController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.closed = true
	for sessionID, cancel := range c.watchers {
		cancel()
		delete(c.watchers, sessionID)
	}
	c.mu.Unlock()
}

// SessionState 返回命令层会话状态快照。
func (c *SessionCommandController) SessionState(sessionID string) (contracts.SessionCommandState, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	state, ok := c.states[sessionID]
	return state, ok
}

// IngestSessionState 合并会话投影并结算账本中已被权威接收的命令。
func (c *SessionCommandController) IngestSessionState(state contracts.SessionCommandState) {
	if c == nil || state.Validate() != nil {
		return
	}
	c.mu.Lock()
	var current *contracts.SessionCommandState
	if existing, ok := c.states[state.SessionID]; ok {
		current = &existing
	}
	next := contracts.MergeSessionCommandState(current, state)
	c.states[state.SessionID] = next
	for _, commandID := range next.SettledCommandIDs() {
		c.settleSessionCommandLocked(state.SessionID, commandID)
	}
	c.mu.Unlock()
	c.persist()
	c.fireNotify()
}

// Submit 冻结输入并提交；新会话按“空创建 + sendText”或“createSession + firstInput”处理。
func (c *SessionCommandController) Submit(ctx context.Context, req SubmitRequest) (SubmitOutcome, error) {
	if c == nil || c.gateway == nil {
		return SubmitOutcome{}, ErrCommandGatewayUnavailable
	}
	target := req.Target
	scope, err := commandScope(target)
	if err != nil {
		return SubmitOutcome{}, err
	}
	if err := contracts.ValidateSendTextInput(req.Text, req.Attachments); err != nil {
		return SubmitOutcome{}, err
	}
	if err := req.Intent.ModelSelection.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	if req.RequestedDelivery != "" && !contracts.IsValidDelivery(req.RequestedDelivery) {
		return SubmitOutcome{}, fmt.Errorf("非法投递覆盖 %q", req.RequestedDelivery)
	}
	if req.HeldQueue != nil {
		if err := req.HeldQueue.ValidateShape(); err != nil {
			return SubmitOutcome{}, err
		}
	}
	if len(req.ContextRefs) > contracts.MaxSharedContextRefsPerMsg {
		return SubmitOutcome{}, fmt.Errorf("每次发送最多附加 1 条分享上下文")
	}
	for _, reference := range req.ContextRefs {
		if err := reference.Validate(); err != nil {
			return SubmitOutcome{}, err
		}
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return SubmitOutcome{}, fmt.Errorf("命令控制器已关闭")
	}
	var state *contracts.SessionCommandState
	if strings.TrimSpace(target.SessionID) != "" {
		current, ok := c.states[target.SessionID]
		if !ok {
			c.mu.Unlock()
			return SubmitOutcome{}, ErrSessionStateUnavailable
		}
		state = &current
	}
	queueSnapshot := []string(nil)
	if state != nil {
		queueSnapshot = state.Queue.QueueItemIDs()
		if err := contracts.ValidateHeldQueue(state.Routing, state.Queue.Items, req.HeldQueue); err != nil {
			outcome := SubmitOutcome{
				Status:       SubmitConfirmationRequired,
				SessionID:    target.SessionID,
				ReasonCode:   heldQueueReason(err),
				Message:      err.Error(),
				QueueItemIDs: queueSnapshot,
			}
			c.last[outcomeKey(scope, target.SessionID)] = outcome
			c.mu.Unlock()
			c.fireNotify()
			return outcome, nil
		}
	}
	c.mu.Unlock()

	if strings.TrimSpace(target.SessionID) == "" {
		return c.submitNewSession(ctx, scope, req), nil
	}
	delivery, deliveryErr := contracts.ResolveDelivery(state.Routing, state.FollowupMode, req.RequestedDelivery)
	if deliveryErr != nil {
		return SubmitOutcome{}, deliveryErr
	}
	return c.submitSendText(ctx, scope, req, delivery), nil
}

func commandScope(target contracts.AttachmentTarget) (string, error) {
	path := strings.TrimSpace(target.WorkspacePath)
	if path == "" {
		return "", fmt.Errorf("命令目标缺少 workspacePath")
	}
	return contracts.IdentityKey(target.WorkspaceIdentity, path), nil
}

func pendingKey(workspacePath, workspaceIdentity, remoteSessionID string, sessionID *string, commandID string) string {
	scope := contracts.IdentityKey(workspaceIdentity, workspacePath)
	session := ""
	if sessionID != nil {
		session = *sessionID
	}
	return scope + "\x00" + remoteSessionID + "\x00" + session + "\x00" + commandID
}

func (c *SessionCommandController) recordPending(envelope contracts.CommandEnvelope, target contracts.AttachmentTarget) {
	c.mu.Lock()
	key := pendingKey(target.WorkspacePath, target.WorkspaceIdentity, target.RemoteSessionID, envelope.SessionID, envelope.CommandID)
	entry := contracts.NewPendingCommand(envelope, target, c.now(), nil)
	c.pending[key] = entry
	c.mu.Unlock()
	c.persist()
}

func (c *SessionCommandController) settleSessionCommandLocked(sessionID, commandID string) {
	for key, entry := range c.pending {
		if entry.CommandID != commandID {
			continue
		}
		if entry.SessionID == nil || *entry.SessionID != sessionID {
			continue
		}
		delete(c.pending, key)
	}
}

func outcomeKey(scope, sessionID string) string {
	return scope + "\x00" + sessionID
}

func (c *SessionCommandController) remember(scope string, outcome SubmitOutcome) {
	c.mu.Lock()
	c.last[outcomeKey(scope, outcome.SessionID)] = outcome
	c.mu.Unlock()
}

func (c *SessionCommandController) persist() {
	if c == nil || c.store == nil {
		return
	}
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	c.mu.Lock()
	list := make([]contracts.PendingCommand, 0, len(c.pending))
	for _, entry := range c.pending {
		list = append(list, entry)
	}
	c.mu.Unlock()
	raw, err := contracts.MarshalPendingCommands(list)
	if err == nil {
		err = c.store.Save(context.Background(), raw)
	}
	if err != nil {
		c.reportError(err)
	}
}

func (c *SessionCommandController) reportError(err error) {
	if err == nil {
		return
	}
	c.mu.Lock()
	handler := c.onError
	c.mu.Unlock()
	if handler != nil {
		handler(err)
	}
}

func (c *SessionCommandController) fireNotify() {
	c.mu.Lock()
	notify := c.notify
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
}

func (c *SessionCommandController) notifyNow() {
	c.persist()
	c.fireNotify()
}
