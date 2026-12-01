package transport

import "zcode-native/internal/ports"

// 编译期确认 Channel 实现公开端口，避免接口漂移后才发现。
var _ ports.ChannelConn = (*Channel)(nil)
