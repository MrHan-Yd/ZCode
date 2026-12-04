package app

import (
	"encoding/json"

	"zcode-native/internal/contracts"
)

// ND30 产物数据分页与内容字节分块。
//
// 分页游标是 journal sequence；字节按 512KiB 分块，最多 96 块。
// 两者都只在查询缓存内累积，不写回 journal，也不把整个文件无界读入内存。

// LoadArtifactData 从头加载一个看板的条目并构建 preset 模型。
func (c *WorkflowController) LoadArtifactData(target contracts.AttachmentTarget, runID, artifactID, kind string, spec json.RawMessage) {
	c.loadArtifactData(target, runID, artifactID, kind, spec, true)
}

// LoadMoreArtifactData 从已加载游标继续取下一页；没有更多时 no-op。
func (c *WorkflowController) LoadMoreArtifactData(target contracts.AttachmentTarget, runID, artifactID, kind string, spec json.RawMessage) {
	c.loadArtifactData(target, runID, artifactID, kind, spec, false)
}

func (c *WorkflowController) loadArtifactData(target contracts.AttachmentTarget, runID, artifactID, kind string, spec json.RawMessage, reset bool) {
	params := contracts.WorkflowRunArtifactDataParams{
		SessionID: target.SessionID, RunID: runID, ArtifactID: artifactID,
	}
	if c == nil || params.Validate() != nil {
		return
	}
	key := workflowArtifactDataKey(params.SessionID, runID, artifactID)
	if c.source == nil {
		c.mu.Lock()
		state := c.data[key]
		if state == nil {
			state = &workflowArtifactDataState{}
			c.data[key] = state
		}
		state.view.Unavailable = true
		state.view.Loading, state.view.LoadingMore = false, false
		c.mu.Unlock()
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	state := c.data[key]
	if state == nil {
		state = &workflowArtifactDataState{}
		c.data[key] = state
		reset = true
	}
	if state.view.Loading || state.view.LoadingMore {
		c.mu.Unlock()
		return
	}
	if !reset && state.view.Loaded && !state.view.HasMore {
		c.mu.Unlock()
		return
	}
	startItems := []contracts.WorkflowRunArtifactDataItem(nil)
	var after *int64
	if !reset {
		startItems = state.view.Items
		if len(startItems) > 0 {
			last := startItems[len(startItems)-1].Sequence
			after = &last
		}
	}
	state.serial++
	serial := state.serial
	state.kind = kind
	state.spec = append(json.RawMessage(nil), spec...)
	if reset {
		state.view = WorkflowArtifactDataView{}
		state.view.Loading = true
	} else {
		state.view.LoadingMore = true
	}
	state.view.Error = ""
	c.mu.Unlock()
	c.redraw()
	go func() {
		items := append([]contracts.WorkflowRunArtifactDataItem(nil), startItems...)
		hasMore, truncated := false, false
		pages := 0
		for pages < workflowArtifactDrainPages {
			pageParams := params
			pageParams.AfterSequence = after
			limit := workflowArtifactPageSize
			pageParams.Limit = &limit
			result, err := c.source.WorkflowRunArtifactData(c.ctx, target, pageParams)
			if err != nil {
				unavailable, message := workflowErr(err)
				c.mu.Lock()
				if !c.closed && serial == state.serial {
					state.view.Loading, state.view.LoadingMore = false, false
					state.view.Unavailable, state.view.Error = unavailable, message
					c.notifyLocked()
				}
				c.mu.Unlock()
				return
			}
			items = append(items, result.Items...)
			pages++
			if len(items) >= workflowArtifactUIItemCap {
				items = items[:workflowArtifactUIItemCap]
				truncated = true
				hasMore = result.HasMore || len(result.Items) > 0
				break
			}
			if !result.HasMore || len(result.Items) == 0 {
				hasMore = false
				break
			}
			hasMore = true
			last := result.Items[len(result.Items)-1].Sequence
			after = &last
		}
		// 本轮到页上限仍有更多时保留 HasMore，交给后续 LoadMore；它不是数据上限。
		model := contracts.BuildArtifactPreset(kind, spec, items)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.closed || serial != state.serial {
			return
		}
		state.view.Loaded = true
		state.view.Loading, state.view.LoadingMore = false, false
		state.view.Unavailable, state.view.Error = false, ""
		state.view.Items = items
		state.view.HasMore = hasMore
		state.view.Truncated = truncated
		state.view.Model = model
		c.notifyLocked()
	}()
}

// ArtifactDataView 返回看板条目与模型快照。
func (c *WorkflowController) ArtifactDataView(sessionID, runID, artifactID string) WorkflowArtifactDataView {
	if c == nil {
		return WorkflowArtifactDataView{Unavailable: true}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.data[workflowArtifactDataKey(sessionID, runID, artifactID)]
	if state == nil {
		return WorkflowArtifactDataView{}
	}
	return state.view
}

// LoadArtifactBytes 从 offset 0 逐块读取一个内容产物版本，直到 EOF 或 96 块上限。
func (c *WorkflowController) LoadArtifactBytes(target contracts.AttachmentTarget, runID, artifactID string, version int64) {
	params := contracts.WorkflowRunArtifactReadParams{
		SessionID: target.SessionID, RunID: runID, ArtifactID: artifactID, Version: version,
		Offset: 0, Limit: workflowArtifactReadChunk,
	}
	if c == nil || params.Validate() != nil {
		return
	}
	key := workflowArtifactBytesKey(params.SessionID, runID, artifactID, version)
	if c.source == nil {
		c.mu.Lock()
		state := c.bytes[key]
		if state == nil {
			state = &workflowArtifactBytesState{}
			c.bytes[key] = state
		}
		state.view.Unavailable = true
		state.view.Loading = false
		c.mu.Unlock()
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	state := c.bytes[key]
	if state == nil {
		state = &workflowArtifactBytesState{}
		c.bytes[key] = state
	}
	if state.view.Loading || (state.view.Loaded && state.view.Version == version) {
		c.mu.Unlock()
		return
	}
	state.serial++
	serial := state.serial
	state.view = WorkflowArtifactBytesView{Loading: true, Version: version}
	c.mu.Unlock()
	c.redraw()
	go func() {
		data := make([]byte, 0, workflowArtifactReadChunk)
		mediaType := ""
		var totalBytes int64
		truncated := false
		offset := int64(0)
		for chunkIndex := 0; chunkIndex < workflowArtifactReadMaxLoop; chunkIndex++ {
			pageParams := params
			pageParams.Offset = offset
			pageParams.Limit = workflowArtifactReadChunk
			result, err := c.source.WorkflowRunArtifactRead(c.ctx, target, pageParams)
			if err != nil {
				unavailable, message := workflowErr(err)
				c.mu.Lock()
				if !c.closed && serial == state.serial {
					state.view.Loading = false
					state.view.Unavailable, state.view.Error = unavailable, message
					c.notifyLocked()
				}
				c.mu.Unlock()
				return
			}
			if result.MediaType != "" {
				mediaType = result.MediaType
			}
			totalBytes = result.TotalBytes
			data = append(data, result.Data...)
			if result.NextOffset == nil {
				offset = totalBytes
				break
			}
			offset = *result.NextOffset
			if chunkIndex == workflowArtifactReadMaxLoop-1 {
				truncated = true
			}
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.closed || serial != state.serial {
			return
		}
		state.view.Loaded = true
		state.view.Loading = false
		state.view.Unavailable, state.view.Error = false, ""
		state.view.Version = version
		state.view.Data = data
		state.view.MediaType = mediaType
		state.view.TotalBytes = totalBytes
		state.view.Truncated = truncated
		c.notifyLocked()
	}()
}

// ArtifactBytesView 返回内容产物字节快照。
func (c *WorkflowController) ArtifactBytesView(sessionID, runID, artifactID string, version int64) WorkflowArtifactBytesView {
	if c == nil {
		return WorkflowArtifactBytesView{Unavailable: true}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.bytes[workflowArtifactBytesKey(sessionID, runID, artifactID, version)]
	if state == nil {
		return WorkflowArtifactBytesView{Version: version}
	}
	return state.view
}
