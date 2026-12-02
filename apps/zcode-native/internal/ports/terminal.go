package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// TerminalDataStream 是严格解码后的 PTY 输出流。
type TerminalDataStream interface {
	Data() <-chan []byte
	Err() error
	Close() error
}

// TerminalExitStream 是严格解码后的 PTY 退出码流。
type TerminalExitStream interface {
	Exit() <-chan int
	Err() error
	Close() error
}

// TerminalService 是 ND23 的公开端口：事实与副作用始终归 Node terminal 服务。
// 原生端不启动 shell，也不保存第二份 PTY 状态。
type TerminalService interface {
	Create(context.Context, contracts.TerminalCreateParams) (contracts.TerminalSessionProfile, error)
	Write(context.Context, string, []byte) error
	Resize(context.Context, string, int, int) error
	Dispose(context.Context, string) error
	Data(context.Context, string) (TerminalDataStream, error)
	Exit(context.Context, string) (TerminalExitStream, error)
}

// BackgroundBashReader 查询既有后台 work 的一次性输出快照。
type BackgroundBashReader interface {
	BackgroundBashOutput(context.Context, contracts.AttachmentTarget, string) (contracts.BackgroundBashResult, error)
}
