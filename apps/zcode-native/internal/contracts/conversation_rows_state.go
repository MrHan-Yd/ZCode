package contracts

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ND17 行窗口状态：snapshot 整体替换，deltas 按 apply.ts 语义应用。
//
// 行窗口是客户端已加载集合；upserted 未加载行、delta 命中未知行都按 no-op，
// 不向 Host 反查。removed 删除 rowId >= fromRowId 的全部已加载行。

func decodeRowsWindow(window []json.RawMessage, totalCount int64, firstRowID *int64) ([]ConversationRow, int64, *int64, error) {
	rows, err := DecodeConversationRows(window)
	if err != nil {
		return nil, 0, nil, err
	}
	if totalCount < int64(len(rows)) {
		totalCount = int64(len(rows))
	}
	var first *int64
	if firstRowID != nil {
		value := *firstRowID
		first = &value
	}
	return rows, totalCount, first, nil
}

func (p *ConversationProjection) applyRowAppended(raw json.RawMessage) (bool, error) {
	row, err := DecodeConversationRow(raw)
	if err != nil {
		return false, err
	}
	p.Rows = append(p.Rows, row)
	p.RowsTotalCount++
	if p.RowsFirstRowID == nil {
		value := row.RowID
		p.RowsFirstRowID = &value
	}
	p.appendRowDerivedState(row)
	return true, nil
}

func (p *ConversationProjection) applyRowUpserted(raw json.RawMessage) (bool, error) {
	row, err := DecodeConversationRow(raw)
	if err != nil {
		return false, err
	}
	index := p.rowIndex(row.RowID)
	if index < 0 {
		return false, nil
	}
	p.Rows[index] = row
	// 整行替换可能改变/清空 sourceCommandId；这种行很少，重建比维护脏索引简单。
	p.refreshRowDerivedState()
	return true, nil
}

func (p *ConversationProjection) applyRowRemoved(fromRowID int64) bool {
	if len(p.Rows) == 0 {
		return false
	}
	removesEntireBranch := p.RowsFirstRowID != nil && fromRowID <= *p.RowsFirstRowID
	kept := p.Rows[:0]
	for _, row := range p.Rows {
		if row.RowID >= fromRowID {
			continue
		}
		kept = append(kept, row)
	}
	removed := len(p.Rows) - len(kept)
	p.Rows = kept
	if removesEntireBranch {
		p.RowsTotalCount = 0
		p.RowsFirstRowID = nil
	} else {
		p.RowsTotalCount -= int64(removed)
		if p.RowsTotalCount < 0 {
			p.RowsTotalCount = 0
		}
	}
	p.refreshRowDerivedState()
	return removed > 0
}

func (p *ConversationProjection) applyRowDelta(rowID int64, path, appendText string) bool {
	index := p.rowIndex(rowID)
	if index < 0 {
		return false
	}
	row := &p.Rows[index]
	switch path {
	case "text":
		if row.Kind != RowAssistantText && row.Kind != RowReasoning {
			return false
		}
		row.Text += appendText
	case "inputText":
		if row.Kind != RowToolCall {
			return false
		}
		row.InputText += appendText
	case "output.text":
		if row.Kind != RowToolCall || row.Output == nil {
			return false
		}
		row.Output.Text += appendText
	case "summaryText":
		if row.Kind != RowSubagent {
			return false
		}
		row.SummaryText += appendText
	default:
		return false
	}
	return true
}

func (p *ConversationProjection) rowIndex(rowID int64) int {
	for index := range p.Rows {
		if p.Rows[index].RowID == rowID {
			return index
		}
	}
	return -1
}

// refreshRowDerivedState 从当前已加载行重建结算所需 sourceCommandId 列表。
//
// 行被 rewind/compact 删除后，旧 id 不应继续让待对账命令落账。
func (p *ConversationProjection) refreshRowDerivedState() {
	userInputs, compactMarkers := rowCommandIDsOf(p.Rows)
	p.State.UserInputSourceCommandIDs = userInputs
	p.State.CompactMarkerSourceCommandIDs = compactMarkers
}

// appendRowDerivedState 只把新行的 userInput/compact sourceCommandId 增量加入。
//
// 追加是 99% 的行事件；避免每条 append 重建整张 id 表退化为 O(N²)。
func (p *ConversationProjection) appendRowDerivedState(row ConversationRow) {
	if strings.TrimSpace(row.SourceCommandID) == "" {
		return
	}
	switch row.Kind {
	case RowUserInput:
		if !containsString(p.State.UserInputSourceCommandIDs, row.SourceCommandID) {
			p.State.UserInputSourceCommandIDs = append(p.State.UserInputSourceCommandIDs, row.SourceCommandID)
		}
	case RowTimelineMarker:
		if row.Marker == nil || row.Marker.Type != "compact" {
			return
		}
		if !containsString(p.State.CompactMarkerSourceCommandIDs, row.SourceCommandID) {
			p.State.CompactMarkerSourceCommandIDs = append(p.State.CompactMarkerSourceCommandIDs, row.SourceCommandID)
		}
	}
}

func rowCommandIDsOf(rows []ConversationRow) (userInputs, compactMarkers []string) {
	userInputs = make([]string, 0, 4)
	compactMarkers = make([]string, 0, 1)
	for _, row := range rows {
		if strings.TrimSpace(row.SourceCommandID) == "" {
			continue
		}
		switch row.Kind {
		case RowUserInput:
			userInputs = append(userInputs, row.SourceCommandID)
		case RowTimelineMarker:
			if row.Marker != nil && row.Marker.Type == "compact" {
				compactMarkers = append(compactMarkers, row.SourceCommandID)
			}
		}
	}
	return userInputs, compactMarkers
}

// ApplyOlderRows 把 rowsRange 拉到的更早行前插到窗口。
//
// 只接受 rowId < expectedAnchor 的行；当前首行已变化（rewind/压缩/重连替换）
// 时整批丢弃，避免把旧分支拼到新窗口上。返回值表示是否有行进入窗口。
func (p *ConversationProjection) ApplyOlderRows(expectedAnchor int64, rows []ConversationRow) bool {
	if p.RowsFirstRowID == nil || *p.RowsFirstRowID != expectedAnchor {
		return false
	}
	older := make([]ConversationRow, 0, len(rows))
	for _, row := range rows {
		if row.RowID >= expectedAnchor {
			continue
		}
		older = append(older, row)
	}
	if len(older) == 0 {
		return false
	}
	sort.SliceStable(older, func(i, j int) bool { return older[i].RowID < older[j].RowID })
	merged := make([]ConversationRow, 0, len(older)+len(p.Rows))
	seen := make(map[int64]struct{}, len(older))
	for _, row := range older {
		if _, ok := seen[row.RowID]; ok {
			continue
		}
		seen[row.RowID] = struct{}{}
		merged = append(merged, row)
	}
	merged = append(merged, p.Rows...)
	p.Rows = merged
	first := merged[0].RowID
	p.RowsFirstRowID = &first
	if p.RowsTotalCount < int64(len(merged)) {
		p.RowsTotalCount = int64(len(merged))
	}
	p.refreshRowDerivedState()
	return true
}

// RowsSnapshot 返回当前行窗口的只读副本。
func (p *ConversationProjection) RowsSnapshot() ([]ConversationRow, int64, *int64) {
	rows := append([]ConversationRow(nil), p.Rows...)
	var first *int64
	if p.RowsFirstRowID != nil {
		value := *p.RowsFirstRowID
		first = &value
	}
	return rows, p.RowsTotalCount, first
}

func decodeRowDelta(raw json.RawMessage) (int64, string, string, error) {
	var wire struct {
		RowID  int64  `json:"rowId"`
		Path   string `json:"path"`
		Append string `json:"append"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return 0, "", "", fmt.Errorf("解析行增量失败: %w", err)
	}
	if !isStreamablePath(wire.Path) {
		return 0, "", "", fmt.Errorf("行增量路径非法 %q", wire.Path)
	}
	return wire.RowID, wire.Path, wire.Append, nil
}

func isStreamablePath(path string) bool {
	switch path {
	case "text", "inputText", "output.text", "summaryText":
		return true
	default:
		return false
	}
}
