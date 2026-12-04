package app

import (
	"context"
	"strings"

	"zcode-native/internal/contracts"
)

// LoadWorkspace 异步加载 workspace 节点清单。
func (c *WorkflowController) LoadWorkspace(target contracts.AttachmentTarget, runID string) {
	params := contracts.WorkflowRunWorkspaceParams{SessionID: target.SessionID, RunID: runID}
	if c == nil || params.Validate() != nil {
		return
	}
	key := workflowWorkspaceKey(params.SessionID, runID)
	if c.source == nil {
		c.setWorkspaceUnavailable(key)
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	state := c.workspace[key]
	if state == nil {
		state = &workflowWorkspaceState{}
		c.workspace[key] = state
	}
	if state.view.Loading {
		c.mu.Unlock()
		return
	}
	state.serial++
	serial := state.serial
	state.view.Loading, state.view.Error = true, ""
	c.mu.Unlock()
	c.redraw()
	go func() {
		result, err := c.source.WorkflowRunWorkspace(c.ctx, target, params)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.closed || serial != state.serial {
			return
		}
		state.view.Loading = false
		if err != nil {
			unavailable, message := workflowErr(err)
			state.view.Unavailable, state.view.Error = unavailable, message
			c.notifyLocked()
			return
		}
		state.view.Loaded, state.view.Unavailable, state.view.Error = true, false, ""
		state.view.Truncated, state.view.Nodes = result.Truncated, result.Nodes
		c.notifyLocked()
	}()
}

func (c *WorkflowController) setWorkspaceUnavailable(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.workspace[key]
	if state == nil {
		state = &workflowWorkspaceState{}
		c.workspace[key] = state
	}
	state.view.Unavailable = true
	state.view.Loading = false
}

// WorkspaceView 返回 workspace 节点快照。
func (c *WorkflowController) WorkspaceView(sessionID, runID string) WorkflowWorkspaceView {
	if c == nil {
		return WorkflowWorkspaceView{Unavailable: true}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.workspace[workflowWorkspaceKey(sessionID, runID)]
	if state == nil {
		return WorkflowWorkspaceView{}
	}
	return state.view
}

// LoadNodeResult 异步加载一个 workspace 节点正文。
func (c *WorkflowController) LoadNodeResult(target contracts.AttachmentTarget, runID, siteID string, ordinal int64) {
	params := contracts.WorkflowRunNodeResultParams{SessionID: target.SessionID, RunID: runID, SiteID: siteID, Ordinal: ordinal}
	if c == nil || params.Validate() != nil {
		return
	}
	key := workflowNodeResultKey(params.SessionID, runID, siteID, ordinal)
	if c.source == nil {
		c.setNodeResultUnavailable(key)
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	state := c.nodes[key]
	if state == nil {
		state = &workflowNodeResultState{}
		c.nodes[key] = state
	}
	if state.view.Loading || (state.view.Loaded && state.view.Result.Status != "running") {
		c.mu.Unlock()
		return
	}
	state.serial++
	serial := state.serial
	state.view.Loading, state.view.Error = true, ""
	c.mu.Unlock()
	c.redraw()
	go func() {
		result, err := c.source.WorkflowRunNodeResult(c.ctx, target, params)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.closed || serial != state.serial {
			return
		}
		state.view.Loading = false
		if err != nil {
			unavailable, message := workflowErr(err)
			state.view.Unavailable, state.view.Error = unavailable, message
			c.notifyLocked()
			return
		}
		state.view.Loaded, state.view.Unavailable, state.view.Error = true, false, ""
		state.view.Result = result
		c.notifyLocked()
	}()
}

func (c *WorkflowController) setNodeResultUnavailable(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.nodes[key]
	if state == nil {
		state = &workflowNodeResultState{}
		c.nodes[key] = state
	}
	state.view.Unavailable = true
	state.view.Loading = false
}

// NodeResultView 返回节点正文快照。
func (c *WorkflowController) NodeResultView(sessionID, runID, siteID string, ordinal int64) WorkflowNodeResultView {
	if c == nil {
		return WorkflowNodeResultView{Unavailable: true}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.nodes[workflowNodeResultKey(sessionID, runID, siteID, ordinal)]
	if state == nil {
		return WorkflowNodeResultView{}
	}
	return state.view
}

// QueryRunEvents 直接查询一页 journal 事件；UI 目前只用于诊断，不缓存。
func (c *WorkflowController) QueryRunEvents(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunEventsParams) (contracts.WorkflowRunEventsResult, error) {
	if c == nil || c.source == nil {
		return contracts.WorkflowRunEventsResult{}, ErrWorkflowUnavailable
	}
	return c.source.WorkflowRunEvents(ctx, target, params)
}

func workflowSessionID(target contracts.AttachmentTarget) string {
	return strings.TrimSpace(target.SessionID)
}
