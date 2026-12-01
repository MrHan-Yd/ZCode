// Package ports 定义原生应用依赖的端口接口。
//
// 只描述能力与生命周期，不包含实现；实现由 platform/transport 提供，
// 由 cmd 组装根接入。依赖方向：ports -> contracts。
package ports

import (
	"context"
	"encoding/json"

	"zcode-native/internal/contracts"
)

// HostProcess 是独立 Node Host 子进程的生命周期端口。
type HostProcess interface {
	// Start 启动子进程但不等待握手。
	Start(ctx context.Context) error
	// Handshake 读取 zcode-hello 并写回 zcode-hello-ack。
	Handshake(ctx context.Context, nativeVersion, clientID string) (contracts.HelloMessage, error)
	// Channel 返回握手后的 RPC 连接；未握手时报错。
	Channel() (ChannelConn, error)
	// Wait 阻塞到进程退出。
	Wait() (contracts.ExitStatus, error)
	// Close 优雅关闭：EOF → 宽限 → 终止 → 强杀。
	Close(ctx context.Context) (contracts.ExitStatus, error)
	// CloseInput 关闭 stdin，触发 Host 优雅停止。
	CloseInput() error
	// Terminate 请求进程树终止（宽限期后使用）。
	Terminate() error
	// Kill 强制终止进程树。
	Kill() error
}

// Event 是一条订阅事件，保持 channel/event 名称与原始 JSON 载荷。
type Event struct {
	Channel string
	Event   string
	Data    json.RawMessage
}

// EventStream 是单条订阅事件流。
type EventStream interface {
	Events() <-chan Event
	Err() error
	Close() error
}

// ChannelConn 是一条已完成握手的 Channel 连接。
//
// 只暴露服务调用与订阅；不暴露任意求值、Repo 或凭据对象。
type ChannelConn interface {
	// WaitInitialize 等待服务端 Initialize 帧；调用前必须就绪。
	WaitInitialize(ctx context.Context) error
	// Call 调用一个服务方法；args 按 ProxyChannel 约定编码为参数数组。
	Call(ctx context.Context, channel, method string, args []any) (json.RawMessage, error)
	// Listen 订阅服务事件；arg 为动态事件的单参数（普通事件传 nil）。
	Listen(ctx context.Context, channel, event string, arg any) (EventStream, error)
	// Close 幂等关闭连接并释放待决请求。
	Close() error
}

// ServiceClient 是面向业务页面的稳定入口，隐藏连接与进程细节。
type ServiceClient interface {
	Invoke(ctx context.Context, channel, method string, params json.RawMessage) (json.RawMessage, error)
}
