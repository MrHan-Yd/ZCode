// Package ports 定义原生应用依赖的端口接口。
//
// 只描述能力与生命周期，不包含实现；实现由 platform/transport 提供，
// 由 cmd 组装根接入。依赖方向：ports -> contracts。
package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// HostLauncher 负责拉起一个窗口级 Host 子进程；由组装根注入实现。
type HostLauncher interface {
	Launch(ctx context.Context) (HostProcess, error)
}

// WindowHostManager 是每窗口唯一 Host 的生命周期所有者。
//
// 只暴露状态、只读通道与停止能力；不暴露进程句柄或可绕过 lane 的原始连接。
type WindowHostManager interface {
	// Start 拉起 Host 并完成握手；重复调用幂等。
	Start(ctx context.Context) error
	// State 返回当前 Host 生命周期状态。
	State() contracts.HostState
	// Channel 返回握手后的连接；未就绪时报错。
	Channel() (ChannelConn, error)
	// Stop 幂等停止 Host 并返回退出结果。
	Stop(ctx context.Context) (contracts.ExitStatus, error)
}
