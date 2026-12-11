package contracts

import (
	"errors"
	"strings"
)

// IsServiceMethodUnavailable 判断错误是否表示 Host 缺少被调用的服务方法。
//
// 旧 Host 的 packages/rpc proxy-channel 以 `Method not found: <command>` 文本报错，
// 因此除结构化 BridgeError code 外还保留大小写不敏感的消息回退。
// 调用方据此降级能力（onboarding 镜像、prompt-library 同步），不把缺失方法当成普通失败。
func IsServiceMethodUnavailable(err error) bool {
	if err == nil {
		return false
	}
	var bridgeErr *BridgeError
	if errors.As(err, &bridgeErr) {
		if bridgeErr.Code == ProtocolErrorMethodNotFound {
			return true
		}
	}
	return strings.Contains(strings.ToLower(err.Error()), "method not found")
}
