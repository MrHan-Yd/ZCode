package workbench

import "zcode-native/internal/contracts"

// syncConfigUIState 只是同步配置分区的局部视图状态。
//
// Host/控制器仍是连接态、同步计划、备份列表等事实的唯一 owner；
// 这里只保留关闭设置或切换分区即应丢弃的展开/选择状态，避免把弹窗草稿
// 误当成已提交的同步结果。
type syncConfigUIState struct {
	// entriesExpanded 控制模型智能配置规则列表的展开；默认收起。
	entriesExpanded bool
	// providerPendingUploadConfirm 记录用户已在疑似密钥弹窗中确认上传，
	// 防止同一批 warnings 在下一帧重新弹出。
	providerPendingUploadConfirm bool
	// downloadStrategy 是下载预览弹窗当前选择的策略；默认 merge。
	downloadStrategy string
	// restoreTarget 是备份还原弹窗中选中的 backupDir。
	restoreTarget string
}

func newSyncConfigUIState() syncConfigUIState {
	return syncConfigUIState{downloadStrategy: contracts.ConfigSyncStrategyMerge}
}

// reset 丢弃全部同步配置局部状态，恢复默认下载策略。
func (s *syncConfigUIState) reset() {
	if s == nil {
		return
	}
	*s = newSyncConfigUIState()
}
