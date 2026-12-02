package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ND18 会话只读查询：历史分页与文件回滚预检。
//
// 两者都与 rows/range、fileRewindPreview 的只读无状态语义一致：查询不推进
// revision，也不写入投影；结果只用于补齐已加载窗口或展示预检。

// ConversationRowTarget 是行级动作的稳定目标：rowId 定位显示行，
// entityId 是 CLI 给出的稳定实体；只带 rowId 视为不可提交。
type ConversationRowTarget struct {
	RowID    int64  `json:"rowId"`
	EntityID string `json:"entityId"`
}

// Validate 校验行目标与协议 strict 形状一致。
func (t ConversationRowTarget) Validate() error {
	if t.RowID < 0 {
		return fmt.Errorf("行目标 rowId 不能为负")
	}
	if strings.TrimSpace(t.EntityID) == "" {
		return fmt.Errorf("行目标缺少 entityId")
	}
	return nil
}

// RowsRangeParams 是 v4/conversation/rowsRange 的参数。
type RowsRangeParams struct {
	SessionID   string
	BeforeRowID *int64
	Limit       int
}

// Validate 校验游标与限额。
func (p RowsRangeParams) Validate() error {
	if strings.TrimSpace(p.SessionID) == "" {
		return fmt.Errorf("行分页缺少 sessionId")
	}
	if p.Limit <= 0 {
		return fmt.Errorf("行分页 limit 必须为正")
	}
	if p.BeforeRowID != nil && *p.BeforeRowID < 0 {
		return fmt.Errorf("行分页 beforeRowId 不能为负")
	}
	return nil
}

// RowsRangeResult 是 rowsRange 的严格解码结果：rows 已按 rowId 升序。
type RowsRangeResult struct {
	Rows       []ConversationRow
	AtSeq      int64
	AtRevision int64
	AtLogEpoch string
	HasMore    bool
}

type rowsRangeWire struct {
	Rows       []json.RawMessage `json:"rows"`
	AtSeq      int64             `json:"atSeq"`
	AtRevision int64             `json:"atRevision"`
	AtLogEpoch string            `json:"atLogEpoch"`
	HasMore    bool              `json:"hasMore"`
}

// ParseRowsRangeResult 严格解码行分页结果；任一非法行拒绝整帧。
func ParseRowsRangeResult(raw []byte) (RowsRangeResult, error) {
	var wire rowsRangeWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return RowsRangeResult{}, fmt.Errorf("解析行分页失败: %w", err)
	}
	if wire.AtSeq < 0 || wire.AtRevision < 0 {
		return RowsRangeResult{}, fmt.Errorf("行分页水位非法")
	}
	if len(wire.Rows) > 0 && strings.TrimSpace(wire.AtLogEpoch) == "" {
		return RowsRangeResult{}, fmt.Errorf("行分页缺少 logEpoch")
	}
	rows, err := DecodeConversationRows(wire.Rows)
	if err != nil {
		return RowsRangeResult{}, err
	}
	return RowsRangeResult{
		Rows:       rows,
		AtSeq:      wire.AtSeq,
		AtRevision: wire.AtRevision,
		AtLogEpoch: wire.AtLogEpoch,
		HasMore:    wire.HasMore,
	}, nil
}

// FileRewindSafeFile 是预检通过、可恢复或删除的文件。
type FileRewindSafeFile struct {
	Action         string
	OperationCount int
	Path           string
	ToolNames      []string
}

// FileRewindUnsafeFile 是预检未通过的文件；reason 属于协议闭集。
type FileRewindUnsafeFile struct {
	CurrentHash    string
	ExpectedHash   string
	Message        string
	OperationCount int
	Path           string
	Reason         string
	ToolNames      []string
}

// FileRewindIgnoredFile 是被显式忽略的 bash 变更。
type FileRewindIgnoredFile struct {
	OperationCount int
	Path           string
	Reason         string
	ToolNames      []string
}

// FileRewindPreview 是 applyFileRewind 的预检结果。
type FileRewindPreview struct {
	CanApply     bool
	SafeFiles    []FileRewindSafeFile
	UnsafeFiles  []FileRewindUnsafeFile
	IgnoredFiles []FileRewindIgnoredFile
}

type fileRewindPreviewWire struct {
	CanApply     bool                    `json:"canApply"`
	SafeFiles    []fileRewindSafeWire    `json:"safeFiles"`
	UnsafeFiles  []fileRewindUnsafeWire  `json:"unsafeFiles"`
	IgnoredFiles []fileRewindIgnoredWire `json:"ignoredFiles"`
}

type fileRewindSafeWire struct {
	Action         string   `json:"action"`
	OperationCount int      `json:"operationCount"`
	Path           string   `json:"path"`
	ToolNames      []string `json:"toolNames"`
}

type fileRewindUnsafeWire struct {
	CurrentHash    string   `json:"currentHash"`
	ExpectedHash   string   `json:"expectedHash"`
	Message        string   `json:"message"`
	OperationCount int      `json:"operationCount"`
	Path           string   `json:"path"`
	Reason         string   `json:"reason"`
	ToolNames      []string `json:"toolNames"`
}

type fileRewindIgnoredWire struct {
	OperationCount int      `json:"operationCount"`
	Path           string   `json:"path"`
	Reason         string   `json:"reason"`
	ToolNames      []string `json:"toolNames"`
}

var fileRewindUnsafeReasons = map[string]struct{}{
	"checkpoint_missing": {}, "checkpoint_unreadable": {}, "external_modified": {},
	"file_read_failed": {}, "unsupported_checkpoint": {},
}

// ParseFileRewindPreview 严格解码预检结果；未知 unsafe reason 视为非法。
func ParseFileRewindPreview(raw []byte) (FileRewindPreview, error) {
	var wire fileRewindPreviewWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return FileRewindPreview{}, fmt.Errorf("解析文件回滚预检失败: %w", err)
	}
	preview := FileRewindPreview{CanApply: wire.CanApply}
	for _, file := range wire.SafeFiles {
		if strings.TrimSpace(file.Path) == "" {
			return FileRewindPreview{}, fmt.Errorf("预检文件缺少 path")
		}
		if file.Action != "restore" && file.Action != "delete" {
			return FileRewindPreview{}, fmt.Errorf("预检文件动作非法 %q", file.Action)
		}
		preview.SafeFiles = append(preview.SafeFiles, FileRewindSafeFile{
			Action: file.Action, OperationCount: file.OperationCount,
			Path: file.Path, ToolNames: file.ToolNames,
		})
	}
	for _, file := range wire.UnsafeFiles {
		if strings.TrimSpace(file.Path) == "" {
			return FileRewindPreview{}, fmt.Errorf("预检不安全文件缺少 path")
		}
		if _, ok := fileRewindUnsafeReasons[file.Reason]; !ok {
			return FileRewindPreview{}, fmt.Errorf("预检不安全原因非法 %q", file.Reason)
		}
		preview.UnsafeFiles = append(preview.UnsafeFiles, FileRewindUnsafeFile{
			CurrentHash: file.CurrentHash, ExpectedHash: file.ExpectedHash,
			Message: file.Message, OperationCount: file.OperationCount,
			Path: file.Path, Reason: file.Reason, ToolNames: file.ToolNames,
		})
	}
	for _, file := range wire.IgnoredFiles {
		if strings.TrimSpace(file.Path) == "" || file.Reason != "bash_ignored" {
			return FileRewindPreview{}, fmt.Errorf("预检忽略文件非法")
		}
		preview.IgnoredFiles = append(preview.IgnoredFiles, FileRewindIgnoredFile{
			OperationCount: file.OperationCount, Path: file.Path,
			Reason: file.Reason, ToolNames: file.ToolNames,
		})
	}
	if !preview.CanApply && len(preview.SafeFiles) > 0 {
		return FileRewindPreview{}, fmt.Errorf("预检 canApply=false 却包含可执行文件")
	}
	return preview, nil
}
