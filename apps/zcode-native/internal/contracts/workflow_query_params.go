package contracts

import (
	"fmt"
	"strings"
)

// ND30 工作流 journal 查询参数，对应 packages/shared/src/zcode-protocol-v4
// 的 workflow-workspace.ts、workflow-artifacts.ts 与 transport.ts。
//
// 只读、无状态、超时重发安全；不带 baseRevision/atSeq，读的是 journal 而不是
// conversation log。这里只做形状与边界校验，授权与执行事实全部在 CLI。

const (
	WorkflowJournalMaxEvents = 500
	WorkflowRunsQueryMax     = 64
	WorkflowRunsSummaryLabel = 160

	WorkflowArtifactMaxItemsPerPage     = 500
	WorkflowArtifactDefaultItemsPerPage = 200
	WorkflowArtifactMaxReadChunk        = 512 * 1024
	WorkflowArtifactMaxReadChunks       = 96
	WorkflowArtifactMaxSourcePath       = 1024
	WorkflowArtifactMaxURILength        = 512

	WorkflowWorkspaceMaxNodes        = 2000
	WorkflowWorkspaceMaxOpLength     = 32
	WorkflowWorkspaceMaxArgs         = 16
	WorkflowWorkspaceMaxErrorMessage = 2000
	WorkflowNodeResultMaxBytes       = 32 * 1024
)

// WorkflowRunEventsParams 是 workflowRunEvents 的入参。
type WorkflowRunEventsParams struct {
	SessionID     string `json:"sessionId"`
	RunID         string `json:"runId"`
	AfterSequence *int64 `json:"afterSequence,omitempty"`
	Limit         *int   `json:"limit,omitempty"`
}

// Validate 校验事件游标与页大小。
func (p WorkflowRunEventsParams) Validate() error {
	if strings.TrimSpace(p.SessionID) == "" {
		return fmt.Errorf("工作流事件查询缺少 sessionId")
	}
	if strings.TrimSpace(p.RunID) == "" || len(p.RunID) > WorkflowRunsMaxRunIDLength {
		return fmt.Errorf("工作流事件查询缺少合法 runId")
	}
	if p.AfterSequence != nil && *p.AfterSequence < 0 {
		return fmt.Errorf("工作流事件查询 afterSequence 不能为负")
	}
	if p.Limit != nil && (*p.Limit < 1 || *p.Limit > WorkflowJournalMaxEvents) {
		return fmt.Errorf("工作流事件查询 limit 必须在 1..%d 之间", WorkflowJournalMaxEvents)
	}
	return nil
}

// WorkflowRunsQueryParams 是 workflowRuns 枚举的入参。
type WorkflowRunsQueryParams struct {
	SessionID string `json:"sessionId"`
	Limit     *int   `json:"limit,omitempty"`
}

// Validate 校验会话与条数上限。
func (p WorkflowRunsQueryParams) Validate() error {
	if strings.TrimSpace(p.SessionID) == "" {
		return fmt.Errorf("工作流目录查询缺少 sessionId")
	}
	if p.Limit != nil && (*p.Limit < 1 || *p.Limit > WorkflowRunsQueryMax) {
		return fmt.Errorf("工作流目录查询 limit 必须在 1..%d 之间", WorkflowRunsQueryMax)
	}
	return nil
}

// WorkflowRunArtifactsParams 是产物清单查询入参。
type WorkflowRunArtifactsParams struct {
	SessionID string `json:"sessionId"`
	RunID     string `json:"runId"`
}

// Validate 校验会话与 run 身份。
func (p WorkflowRunArtifactsParams) Validate() error {
	return validateWorkflowRunScope(p.SessionID, p.RunID, "产物清单查询")
}

// WorkflowRunArtifactDataParams 是看板条目分页查询入参。
type WorkflowRunArtifactDataParams struct {
	SessionID     string `json:"sessionId"`
	RunID         string `json:"runId"`
	ArtifactID    string `json:"artifactId"`
	AfterSequence *int64 `json:"afterSequence,omitempty"`
	Limit         *int   `json:"limit,omitempty"`
}

// Validate 校验产物身份、游标与页大小。
func (p WorkflowRunArtifactDataParams) Validate() error {
	if err := validateWorkflowRunScope(p.SessionID, p.RunID, "产物数据查询"); err != nil {
		return err
	}
	if strings.TrimSpace(p.ArtifactID) == "" || len(p.ArtifactID) > WorkflowRunsMaxArtifactIDLength {
		return fmt.Errorf("产物数据查询缺少合法 artifactId")
	}
	if p.AfterSequence != nil && *p.AfterSequence < 0 {
		return fmt.Errorf("产物数据查询 afterSequence 不能为负")
	}
	if p.Limit != nil && (*p.Limit < 1 || *p.Limit > WorkflowArtifactMaxItemsPerPage) {
		return fmt.Errorf("产物数据查询 limit 必须在 1..%d 之间", WorkflowArtifactMaxItemsPerPage)
	}
	return nil
}

// WorkflowRunArtifactReadParams 是内容产物字节分块读取的入参。
type WorkflowRunArtifactReadParams struct {
	SessionID  string `json:"sessionId"`
	RunID      string `json:"runId"`
	ArtifactID string `json:"artifactId"`
	Version    int64  `json:"version"`
	Offset     int64  `json:"offset"`
	Limit      int64  `json:"limit"`
}

// Validate 校验版本、偏移与单块大小。
func (p WorkflowRunArtifactReadParams) Validate() error {
	if err := validateWorkflowRunScope(p.SessionID, p.RunID, "产物读取"); err != nil {
		return err
	}
	if strings.TrimSpace(p.ArtifactID) == "" || len(p.ArtifactID) > WorkflowRunsMaxArtifactIDLength {
		return fmt.Errorf("产物读取缺少合法 artifactId")
	}
	if p.Version < 1 || p.Version > WorkflowRunsMaxVersions {
		return fmt.Errorf("产物读取 version 必须在 1..%d 之间", WorkflowRunsMaxVersions)
	}
	if p.Offset < 0 {
		return fmt.Errorf("产物读取 offset 不能为负")
	}
	if p.Limit < 1 || p.Limit > WorkflowArtifactMaxReadChunk {
		return fmt.Errorf("产物读取 limit 必须在 1..%d 之间", WorkflowArtifactMaxReadChunk)
	}
	return nil
}

// WorkflowRunWorkspaceParams 是 workspace 节点清单查询入参。
type WorkflowRunWorkspaceParams struct {
	SessionID string `json:"sessionId"`
	RunID     string `json:"runId"`
}

// Validate 校验会话与 run 身份。
func (p WorkflowRunWorkspaceParams) Validate() error {
	return validateWorkflowRunScope(p.SessionID, p.RunID, "工作区清单查询")
}

// WorkflowRunNodeResultParams 是单个 workspace 节点正文查询入参。
type WorkflowRunNodeResultParams struct {
	SessionID string `json:"sessionId"`
	RunID     string `json:"runId"`
	SiteID    string `json:"siteId"`
	Ordinal   int64  `json:"ordinal"`
	MaxBytes  *int64 `json:"maxBytes,omitempty"`
}

// Validate 校验节点身份与正文字节上限。
func (p WorkflowRunNodeResultParams) Validate() error {
	if err := validateWorkflowRunScope(p.SessionID, p.RunID, "节点正文查询"); err != nil {
		return err
	}
	if strings.TrimSpace(p.SiteID) == "" || len(p.SiteID) > WorkflowRunsMaxSiteIDLength {
		return fmt.Errorf("节点正文查询缺少合法 siteId")
	}
	if p.Ordinal < 0 {
		return fmt.Errorf("节点正文查询 ordinal 不能为负")
	}
	if p.MaxBytes != nil && (*p.MaxBytes < 1 || *p.MaxBytes > WorkflowNodeResultMaxBytes) {
		return fmt.Errorf("节点正文查询 maxBytes 必须在 1..%d 之间", WorkflowNodeResultMaxBytes)
	}
	return nil
}

func validateWorkflowRunScope(sessionID, runID, action string) error {
	if strings.TrimSpace(sessionID) == "" {
		return fmt.Errorf("%s缺少 sessionId", action)
	}
	if strings.TrimSpace(runID) == "" || len(runID) > WorkflowRunsMaxRunIDLength {
		return fmt.Errorf("%s缺少合法 runId", action)
	}
	return nil
}
