package ports

import (
	"context"
	"errors"
	"io"
)

// ErrPowerUnsupported 表示当前平台没有可验证且不阻止显示/手动睡眠的防休眠能力。
var ErrPowerUnsupported = errors.New("automatic sleep inhibition is unsupported on this platform")

// PowerInhibitor 是自动休眠平台端口；不改变显示、合盖或手动睡眠策略。
// Acquire 返回独占、幂等可释放的资源，ctx 取消也必须释放；失败不得返回假成功。
// 调用方仍应 Close，等待释放完成并读取释放错误。
type PowerInhibitor interface {
	Acquire(ctx context.Context) (io.Closer, error)
}
