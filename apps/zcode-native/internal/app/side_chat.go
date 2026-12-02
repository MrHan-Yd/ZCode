package app

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"zcode-native/internal/contracts"
)

// 本文件是 ND19 选区侧聊的唯一 owner：同一个用户手势在 pending 期间只创建一次，
// 创建完成后立即释放 key，下一次点击可以创建新的 child；不退化成一个父会话永久一个 child。

// SideChatRequest 是一次选区侧聊打开请求。
type SideChatRequest struct {
	// Target 指向父会话；WorkspacePath/Identity/Remote 与父会话一致。
	Target          contracts.AttachmentTarget
	ParentSessionID string
	WorkspaceKey    string
	OwnerTaskID     string
	// Reference 可选；写入 child 草稿，不随创建命令发送。
	Reference *contracts.DraftReference
}

// SideChatResult 是一次打开结论。
type SideChatResult struct {
	SessionID string
	Created   bool
	Reused    bool
	Message   string
}

type sideChatPending struct {
	done      chan struct{}
	sessionID string
	err       error
}

// SideChatController 管理选区侧聊的创建去重与标签绑定。
type SideChatController struct {
	commands *SessionCommandController
	layout   *LayoutController
	drafts   *DraftController
	notify   func()

	mu      sync.Mutex
	pending map[string]*sideChatPending
	// onWait 仅测试使用：观察第二个并发调用已加入等待。
	onWait func()
}

// NewSideChatController 构造侧聊控制器；commands 可为 nil（降级）。
func NewSideChatController(commands *SessionCommandController, layout *LayoutController, drafts *DraftController, notify func()) *SideChatController {
	return &SideChatController{
		commands: commands,
		layout:   layout,
		drafts:   drafts,
		notify:   notify,
		pending:  map[string]*sideChatPending{},
	}
}

// Open 创建或复用一次在途侧聊 child，并绑定到右侧面板。
func (c *SideChatController) Open(ctx context.Context, req SideChatRequest) (SideChatResult, error) {
	if c == nil || c.commands == nil {
		return SideChatResult{}, fmt.Errorf("侧聊未接线")
	}
	parentID := strings.TrimSpace(req.ParentSessionID)
	if parentID == "" {
		return SideChatResult{}, fmt.Errorf("侧聊缺少父会话 sessionId")
	}
	key := sideChatKey(req, parentID)
	c.mu.Lock()
	if existing := c.pending[key]; existing != nil {
		onWait := c.onWait
		c.mu.Unlock()
		if onWait != nil {
			onWait()
		}
		select {
		case <-existing.done:
		case <-ctx.Done():
			return SideChatResult{}, ctx.Err()
		}
		if existing.err != nil {
			return SideChatResult{}, existing.err
		}
		return SideChatResult{SessionID: existing.sessionID, Reused: true}, nil
	}
	pending := &sideChatPending{done: make(chan struct{})}
	c.pending[key] = pending
	c.mu.Unlock()

	sessionID, err := c.create(ctx, req, parentID)
	c.mu.Lock()
	pending.sessionID = sessionID
	pending.err = err
	delete(c.pending, key)
	close(pending.done)
	c.mu.Unlock()
	if err != nil {
		return SideChatResult{}, err
	}
	c.fireNotify()
	return SideChatResult{SessionID: sessionID, Created: true}, nil
}

func (c *SideChatController) create(ctx context.Context, req SideChatRequest, parentID string) (string, error) {
	target := req.Target
	target.SessionID = parentID
	outcome, err := c.commands.CreateSelectionSideSession(ctx, target,
		contracts.CreateSelectionSideSessionPayload{})
	if err != nil {
		return "", err
	}
	switch outcome.Status {
	case SubmitCreated, SubmitAccepted:
	default:
		message := strings.TrimSpace(outcome.Message)
		if message == "" {
			message = "创建侧聊被拒绝"
		}
		return "", fmt.Errorf("%s", message)
	}
	sessionID := strings.TrimSpace(outcome.SessionID)
	if sessionID == "" || sessionID == parentID {
		return "", fmt.Errorf("侧聊 ACK 未返回 child sessionId")
	}
	c.openTab(req, parentID, sessionID)
	if req.Reference != nil && c.drafts != nil {
		scope := contracts.NewDraftScope(contracts.PaneWorkspaceScope{
			WorkspacePath:     req.Target.WorkspacePath,
			WorkspaceIdentity: req.Target.WorkspaceIdentity,
			RemoteSessionID:   req.Target.RemoteSessionID,
		}, sessionID)
		c.drafts.AddReference(scope, *req.Reference)
	}
	childTarget := target
	childTarget.SessionID = sessionID
	_ = c.commands.WatchSession(context.Background(), childTarget)
	return sessionID, nil
}

func (c *SideChatController) openTab(req SideChatRequest, parentID, childID string) {
	if c == nil || c.layout == nil {
		return
	}
	workspaceKey := strings.TrimSpace(req.WorkspaceKey)
	if workspaceKey == "" {
		workspaceKey = contracts.IdentityKey(req.Target.WorkspaceIdentity, req.Target.WorkspacePath)
	}
	ordinal := 1
	if state := c.layout.SidePane(workspaceKey); state != nil {
		for _, tab := range state.Tabs {
			if tab.Type == contracts.SidePaneSelectionSideChat &&
				tab.ParentSessionID == parentID && tab.Ordinal >= ordinal {
				ordinal = tab.Ordinal + 1
			}
		}
	}
	tab := contracts.SidePaneTab{
		ID:              fmt.Sprintf("selection-side-chat:%s:%d", parentID, ordinal),
		Type:            contracts.SidePaneSelectionSideChat,
		OwnerTaskID:     req.OwnerTaskID,
		WorkspaceKey:    workspaceKey,
		RemoteSessionID: req.Target.RemoteSessionID,
		SessionID:       childID,
		RootSessionID:   parentID,
		ParentSessionID: parentID,
		Title:           "选区侧聊",
		Ordinal:         ordinal,
	}
	c.layout.OpenSidePaneTab(workspaceKey, tab)
}

func (c *SideChatController) fireNotify() {
	if c != nil && c.notify != nil {
		c.notify()
	}
}

func sideChatKey(req SideChatRequest, parentID string) string {
	workspaceKey := strings.TrimSpace(req.WorkspaceKey)
	if workspaceKey == "" {
		workspaceKey = contracts.IdentityKey(req.Target.WorkspaceIdentity, req.Target.WorkspacePath)
	}
	return workspaceKey + "\x00" + parentID
}
