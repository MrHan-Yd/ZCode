package contracts

import "encoding/json"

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
		CanStop     bool            `json:"canStop"`
		ActiveWorks json.RawMessage `json:"activeWorks"`
	} `json:"control"`
	InputRouting struct {
		Mode       string `json:"mode"`
		ReasonCode string `json:"reasonCode"`
	} `json:"inputRouting"`
	Config       json.RawMessage `json:"config"`
	Availability json.RawMessage `json:"availability"`
	Usage        json.RawMessage `json:"usage"`
	Goal         json.RawMessage `json:"goal"`
	Plan         json.RawMessage `json:"plan"`
	Subagents    json.RawMessage `json:"subagents"`
	Queue        queueWire       `json:"queue"`
	Rows         struct {
		Window     []json.RawMessage `json:"window"`
		TotalCount int64             `json:"totalCount"`
		FirstRowID *int64            `json:"firstRowId"`
	} `json:"rows"`
	PendingInteractions    json.RawMessage `json:"pendingInteractions"`
	WorkspaceHookAdmission json.RawMessage `json:"workspaceHookAdmission"`
	SharedContextImport    json.RawMessage `json:"sharedContextImport"`
	WorkflowRuns           json.RawMessage `json:"workflowRuns"`
}

type conversationDeltaWire struct {
	Op  string          `json:"op"`
	Row json.RawMessage `json:"row"`
	// row.removed：删除 rowId >= FromRowID 的已加载行。
	FromRowID *int64 `json:"fromRowId"`
	// row.delta：仅允许四条流式路径。
	RowID  *int64 `json:"rowId"`
	Path   string `json:"path"`
	Append string `json:"append"`
	// workflowRun.updated / workflowRun.removed：run 级键增量。
	RunID         string          `json:"runId"`
	Revision      *int64          `json:"revision"`
	Run           json.RawMessage `json:"run"`
	Cleared       json.RawMessage `json:"cleared"`
	RemovedActors json.RawMessage `json:"removedActors"`
	RemovedNodes  json.RawMessage `json:"removedNodes"`
	Actors        json.RawMessage `json:"actors"`
	Nodes         json.RawMessage `json:"nodes"`
	Patch         *struct {
		Revision *int64 `json:"revision"`
		Control  *struct {
			CanStop     bool            `json:"canStop"`
			ActiveWorks json.RawMessage `json:"activeWorks"`
		} `json:"control"`
		InputRouting *struct {
			Mode       string `json:"mode"`
			ReasonCode string `json:"reasonCode"`
		} `json:"inputRouting"`
		Config                 json.RawMessage `json:"config"`
		Availability           json.RawMessage `json:"availability"`
		Usage                  json.RawMessage `json:"usage"`
		Goal                   json.RawMessage `json:"goal"`
		Plan                   json.RawMessage `json:"plan"`
		Subagents              json.RawMessage `json:"subagents"`
		Queue                  *queueWire      `json:"queue"`
		PendingInteractions    json.RawMessage `json:"pendingInteractions"`
		WorkspaceHookAdmission json.RawMessage `json:"workspaceHookAdmission"`
		SharedContextImport    json.RawMessage `json:"sharedContextImport"`
		WorkflowRuns           json.RawMessage `json:"workflowRuns"`
	} `json:"patch"`
}
