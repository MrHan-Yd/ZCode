//go:build linux

package platform

import (
	"context"
	"io"
)

// 当前依赖没有公开、可报错且只抑制自动睡眠的 login manager/DBus API。
// MyGo KeepAwake 吞失败并回退 ScreenSaver，可能阻止显示且无法确认获取；不使用假成功。
// 不强装 DBus/systemd 依赖，也不以阻止手动睡眠的 login1 sleep inhibitor 替代。
func nativePowerAcquire(ctx context.Context) (io.Closer, error) { return unsupportedPowerAcquire(ctx) }
