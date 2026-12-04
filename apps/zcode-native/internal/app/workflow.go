package app

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// WorkflowController 是 ND30 工作流 journal 查询的唯一 owner。
//
// 它只缓存只读查询结果（目录、产物元数据、看板条目、字节、workspace、节点正文），
// 不推进 conversation revision，不写 workflowRuns 投影，也不执行/重试命令。
// 视图拿到的是发布后不再修改的快照，可在渲染线程直接读取。

// ErrWorkflowUnavailable 表示旧 runtime 缺少工作流查询方法。
var ErrWorkflowUnavailable = errors.New("工作流查询能力不可用")

const (
	workflowArtifactUIItemCap   = 5000
	workflowArtifactDrainPages  = 16
	workflowArtifactPageSize    = contracts.WorkflowArtifactDefaultItemsPerPage
	workflowArtifactReadChunk   = contracts.WorkflowArtifactMaxReadChunk
	workflowArtifactReadMaxLoop = contracts.WorkflowArtifactMaxReadChunks
)

// WorkflowRunsView 是目录查询快照。
type WorkflowRunsView struct {
	Loaded      bool
	Loading     bool
	Unavailable bool
	Error       string
	Runs        []contracts.WorkflowRunSummary
}

// WorkflowArtifactsView 是产物清单快照。
type WorkflowArtifactsView struct {
	Loaded      bool
	Loading     bool
	Unavailable bool
	Error       string
	Artifacts   []contracts.WorkflowRunArtifact
}

// WorkflowArtifactDataView 是看板条目与投影模型快照。
type WorkflowArtifactDataView struct {
	Loaded      bool
	Loading     bool
	LoadingMore bool
	Unavailable bool
	Truncated   bool
	HasMore     bool
	Error       string
	Items       []contracts.WorkflowRunArtifactDataItem
	Model       contracts.ArtifactPresetModel
}

// WorkflowArtifactBytesView 是内容产物字节快照。
type WorkflowArtifactBytesView struct {
	Loaded      bool
	Loading     bool
	Unavailable bool
	Truncated   bool
	Error       string
	Version     int64
	Data        []byte
	MediaType   string
	TotalBytes  int64
}

// WorkflowWorkspaceView 是 workspace 节点清单快照。
type WorkflowWorkspaceView struct {
	Loaded      bool
	Loading     bool
	Unavailable bool
	Truncated   bool
	Error       string
	Nodes       []contracts.WorkflowRunWorkspaceNode
}

// WorkflowNodeResultView 是节点正文快照。
type WorkflowNodeResultView struct {
	Loaded      bool
	Loading     bool
	Unavailable bool
	Error       string
	Result      contracts.WorkflowRunNodeResult
}

type workflowRunsState struct {
	view   WorkflowRunsView
	serial uint64
}

type workflowArtifactsState struct {
	view   WorkflowArtifactsView
	serial uint64
}

type workflowArtifactDataState struct {
	view   WorkflowArtifactDataView
	serial uint64
	kind   string
	spec   json.RawMessage
}

type workflowArtifactBytesState struct {
	view   WorkflowArtifactBytesView
	serial uint64
}

type workflowWorkspaceState struct {
	view   WorkflowWorkspaceView
	serial uint64
}

type workflowNodeResultState struct {
	view   WorkflowNodeResultView
	serial uint64
}

// WorkflowController 持有所有工作流查询缓存。
type WorkflowController struct {
	source ports.WorkflowQueryGateway
	notify func()
	ctx    context.Context
	cancel context.CancelFunc

	mu        sync.Mutex
	runs      map[string]*workflowRunsState
	artifacts map[string]*workflowArtifactsState
	data      map[string]*workflowArtifactDataState
	bytes     map[string]*workflowArtifactBytesState
	workspace map[string]*workflowWorkspaceState
	nodes     map[string]*workflowNodeResultState
	closed    bool
}

// NewWorkflowController 构造查询控制器；source 为 nil 时统一报告能力缺席。
func NewWorkflowController(source ports.WorkflowQueryGateway, notify func()) *WorkflowController {
	ctx, cancel := context.WithCancel(context.Background())
	return &WorkflowController{
		source: source, notify: notify, ctx: ctx, cancel: cancel,
		runs: map[string]*workflowRunsState{}, artifacts: map[string]*workflowArtifactsState{},
		data: map[string]*workflowArtifactDataState{}, bytes: map[string]*workflowArtifactBytesState{},
		workspace: map[string]*workflowWorkspaceState{}, nodes: map[string]*workflowNodeResultState{},
	}
}

// SetNotify 替换重绘回调。
func (c *WorkflowController) SetNotify(notify func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.notify = notify
	c.mu.Unlock()
}

// Close 取消在途查询。
func (c *WorkflowController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()
	c.cancel()
}

func (c *WorkflowController) redraw() {
	c.mu.Lock()
	notify := c.notify
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
}

func workflowErr(err error) (bool, string) {
	var bridgeErr *contracts.BridgeError
	if errors.As(err, &bridgeErr) && bridgeErr.Code == contracts.ProtocolErrorMethodNotFound {
		return true, ""
	}
	return false, err.Error()
}

// LoadRuns 异步加载 journal run 目录；同一会话只保留最后一次结果。
func (c *WorkflowController) LoadRuns(target contracts.AttachmentTarget, limit *int) {
	params := contracts.WorkflowRunsQueryParams{SessionID: target.SessionID, Limit: limit}
	if c == nil || params.Validate() != nil {
		return
	}
	if c.source == nil {
		c.setRunsUnavailable(params.SessionID)
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	state := c.runs[params.SessionID]
	if state == nil {
		state = &workflowRunsState{}
		c.runs[params.SessionID] = state
	}
	if state.view.Loading {
		c.mu.Unlock()
		return
	}
	state.serial++
	serial := state.serial
	state.view.Loading = true
	state.view.Error = ""
	c.mu.Unlock()
	c.redraw()
	go func() {
		result, err := c.source.WorkflowRunsQuery(c.ctx, target, params)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.closed || serial != state.serial {
			return
		}
		state.view.Loading = false
		if err != nil {
			unavailable, message := workflowErr(err)
			state.view.Unavailable = unavailable
			state.view.Error = message
			c.notifyLocked()
			return
		}
		state.view.Loaded, state.view.Unavailable, state.view.Error = true, false, ""
		state.view.Runs = result.Runs
		c.notifyLocked()
	}()
}

var ErrWorkflowControllerClosed = errors.New("工作流查询控制器已关闭")

func (c *WorkflowController) notifyLocked() {
	if c.notify != nil {
		c.notify()
	}
}

func (c *WorkflowController) setRunsUnavailable(sessionID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	state := c.runs[sessionID]
	if state == nil {
		state = &workflowRunsState{}
		c.runs[sessionID] = state
	}
	state.view.Unavailable = true
	state.view.Loading = false
}

// RunsView 返回目录快照。
func (c *WorkflowController) RunsView(sessionID string) WorkflowRunsView {
	if c == nil {
		return WorkflowRunsView{Unavailable: true}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.runs[sessionID]
	if state == nil {
		return WorkflowRunsView{}
	}
	return state.view
}

// LoadArtifacts 异步加载一个 run 的产物全量元数据。
func (c *WorkflowController) LoadArtifacts(target contracts.AttachmentTarget, runID string) {
	params := contracts.WorkflowRunArtifactsParams{SessionID: target.SessionID, RunID: runID}
	if c == nil || params.Validate() != nil {
		return
	}
	key := workflowArtifactsKey(params.SessionID, runID)
	if c.source == nil {
		c.mu.Lock()
		state := c.artifacts[key]
		if state == nil {
			state = &workflowArtifactsState{}
			c.artifacts[key] = state
		}
		state.view.Unavailable = true
		c.mu.Unlock()
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	state := c.artifacts[key]
	if state == nil {
		state = &workflowArtifactsState{}
		c.artifacts[key] = state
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
		result, err := c.source.WorkflowRunArtifacts(c.ctx, target, params)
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
		state.view.Artifacts = result.Artifacts
		c.notifyLocked()
	}()
}

// ArtifactsView 返回产物清单快照。
func (c *WorkflowController) ArtifactsView(sessionID, runID string) WorkflowArtifactsView {
	if c == nil {
		return WorkflowArtifactsView{Unavailable: true}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.artifacts[workflowArtifactsKey(sessionID, runID)]
	if state == nil {
		return WorkflowArtifactsView{}
	}
	return state.view
}

func workflowArtifactsKey(sessionID, runID string) string {
	return sessionID + "\x00" + runID
}

func workflowArtifactDataKey(sessionID, runID, artifactID string) string {
	return sessionID + "\x00" + runID + "\x00" + artifactID
}

func workflowArtifactBytesKey(sessionID, runID, artifactID string, version int64) string {
	return workflowArtifactDataKey(sessionID, runID, artifactID) + "\x00" + strconvInt(version)
}

func workflowWorkspaceKey(sessionID, runID string) string {
	return sessionID + "\x00" + runID
}

func workflowNodeResultKey(sessionID, runID, siteID string, ordinal int64) string {
	return sessionID + "\x00" + runID + "\x00" + siteID + "\x00" + strconvInt(ordinal)
}

func strconvInt(value int64) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	buffer := make([]byte, 0, 20)
	for value > 0 {
		buffer = append(buffer, byte('0'+value%10))
		value /= 10
	}
	if negative {
		buffer = append(buffer, '-')
	}
	for left, right := 0, len(buffer)-1; left < right; left, right = left+1, right-1 {
		buffer[left], buffer[right] = buffer[right], buffer[left]
	}
	return string(buffer)
}
