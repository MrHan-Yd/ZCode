package app

import (
	"strings"

	"zcode-native/internal/contracts"
)

// ND17 会话行只读快照。
//
// 行窗口由 contracts.ConversationProjection 唯一持有；本层只把当前已加载集合
// 交给视图渲染，不缓存第二份、不在这里做分组或折叠。
//
// ConversationRows 返回浅拷贝：调用方只能读。嵌套 attachments/executions
// 与投影共享底层数组，视图不得修改。

// ConversationRows 返回指定会话的已加载行窗口；缺失时返回 nil。
func (c *SessionCommandController) ConversationRows(sessionID string) ([]contracts.ConversationRow, int64, *int64) {
	if c == nil || strings.TrimSpace(sessionID) == "" {
		return nil, 0, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	projection, ok := c.projections[sessionID]
	if !ok || projection == nil {
		return nil, 0, nil
	}
	rows, totalCount, firstRowID := projection.RowsSnapshot()
	return rows, totalCount, firstRowID
}

// SharedContextImport 返回指定会话的导入分享 provenance；缺失时 nil。
func (c *SessionCommandController) SharedContextImport(sessionID string) *contracts.SharedContextImport {
	if c == nil || strings.TrimSpace(sessionID) == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	projection, ok := c.projections[sessionID]
	if !ok || projection == nil || projection.SharedContextImport == nil {
		return nil
	}
	copied := *projection.SharedContextImport
	return &copied
}
