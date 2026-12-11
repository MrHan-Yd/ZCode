package app

import (
	"zcode-native/internal/contracts"
)

// AddSettingsWriteListener 注册写入落定观察者，成功与失败都会收到一次回调。
//
// 用途：调用方在写入成功但重读失败、或写入被 Host 拒绝时清掉本地 pending。
// 回调在 c.mu 之外执行，携带当前快照与写入错误（成功为 nil）；Close 之后不再触发。
func (c *SettingsController) AddSettingsWriteListener(listener func(contracts.AppSettings, error)) {
	if c == nil || listener == nil {
		return
	}
	c.mu.Lock()
	c.writeListeners = append(c.writeListeners, listener)
	c.mu.Unlock()
}
