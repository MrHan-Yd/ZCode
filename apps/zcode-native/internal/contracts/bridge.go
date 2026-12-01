// Package contracts 定义原生应用与各层共享的纯合同与类型。
//
// 只允许依赖标准库；不依赖 UI、平台适配、应用编排或第三方库。
package contracts

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ND04 原生桥合同：原生 Go 客户端以 stdio 拉起独立 Node Host，
// 先做 zcode-hello / zcode-hello-ack 行握手，再切换为 @zcode/rpc Channel 二进制帧。
// 本文件只放跨语言可核对的常量、结构与校验，不含 IO。

// 握手消息类型。
const (
	HelloMessageType    = "zcode-hello"
	HelloAckMessageType = "zcode-hello-ack"
)

// 握手上限：单行 JSON 帧不超过 64 KiB，超时与 Node 入口保持一致。
const (
	MaxHandshakeLineBytes = 64 * 1024
	HandshakeTimeout      = 10 * time.Second
)

// Channel 帧头与协议版本常量，来源 @zcode/rpc 与 zcode-protocol-v4。
const (
	// FrameHeaderSize 是 @zcode/rpc Channel 帧头字节数：type(1)+id(4)+ack(4)+length(4)。
	FrameHeaderSize = 13
	// MaxChannelFrameBytes 是防御性上限，对齐 V4 逻辑帧组装上限 16 MiB。
	MaxChannelFrameBytes = 16 << 20
	// V4WireProtocolVersion 是 V4 物理帧版本；V4SnapshotProtocolVersion 是投影快照版本。
	V4WireProtocolVersion     = 3
	V4SnapshotProtocolVersion = 1
	// MaxFrameFragments 是单个逻辑帧允许的最大分片数。
	MaxFrameFragments = 1024
)

// Channel 请求/响应类型码，来源 packages/rpc/src/channels.shared.ts。
const (
	RequestTypePromise        uint8 = 100
	RequestTypePromiseCancel  uint8 = 101
	RequestTypeEventListen    uint8 = 102
	RequestTypeEventDispose   uint8 = 103
	ResponseTypeInitialize    uint8 = 200
	ResponseTypePromiseOK     uint8 = 201
	ResponseTypePromiseError  uint8 = 202
	ResponseTypePromiseErrObj uint8 = 203
	ResponseTypeEventFire     uint8 = 204
)

// JSON-RPC 风格错误码。仅镜像当前 Node 协议实际使用的数值，未知码按原值透传。
const (
	ProtocolErrorParseError     int32 = -32700
	ProtocolErrorInvalidRequest int32 = -32600
	ProtocolErrorMethodNotFound int32 = -32601
	ProtocolErrorInvalidParams  int32 = -32602
	ProtocolErrorInternalError  int32 = -32603
	ProtocolErrorSessionUnavail int32 = -32004
)

// HelloMessage 是 Host 启动后写入 stdout 的第一行。
type HelloMessage struct {
	Type     string `json:"type"`
	Version  string `json:"version"`
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	PID      int    `json:"pid"`
}

// HelloAckMessage 是客户端对 Host 握手的应答。
type HelloAckMessage struct {
	Type     string `json:"type"`
	Version  string `json:"version"`
	ClientID string `json:"clientId"`
}

// ValidateHello 校验 Host 握手消息的类型、版本与进程字段。
func ValidateHello(msg HelloMessage) error {
	if msg.Type != HelloMessageType {
		return fmt.Errorf("%w: unexpected hello type %q", ErrProtocol, msg.Type)
	}
	if msg.Version == "" {
		return fmt.Errorf("%w: hello version is empty", ErrProtocol)
	}
	if msg.Platform == "" || msg.Arch == "" {
		return fmt.Errorf("%w: hello platform/arch is empty", ErrProtocol)
	}
	if msg.PID <= 0 {
		return fmt.Errorf("%w: hello pid must be positive", ErrProtocol)
	}
	return nil
}

// ValidateHelloAck 校验客户端应答消息。
func ValidateHelloAck(msg HelloAckMessage) error {
	if msg.Type != HelloAckMessageType {
		return fmt.Errorf("%w: unexpected hello-ack type %q", ErrProtocol, msg.Type)
	}
	if msg.Version == "" {
		return fmt.Errorf("%w: hello-ack version is empty", ErrProtocol)
	}
	if msg.ClientID == "" {
		return fmt.Errorf("%w: hello-ack client_id is empty", ErrProtocol)
	}
	return nil
}

// ValidateHandshakeVersions 要求宿主版本与原生构建版本完全一致。
//
// 第一阶段原生版与 Host 同包发布，不做静默降级或跨版本兼容。
func ValidateHandshakeVersions(hostVersion, nativeVersion string) error {
	if hostVersion == "" || nativeVersion == "" {
		return fmt.Errorf("%w: handshake version is empty", ErrProtocol)
	}
	if hostVersion != nativeVersion {
		return fmt.Errorf("%w: host version %q != native version %q", ErrProtocol, hostVersion, nativeVersion)
	}
	return nil
}

// FrameHeader 是 Channel 帧头。
type FrameHeader struct {
	Type   uint8
	ID     uint32
	Ack    uint32
	Length uint32
}

// EncodeFrameHeader 按大端编码 13 字节帧头。
func EncodeFrameHeader(h FrameHeader) []byte {
	buf := make([]byte, FrameHeaderSize)
	buf[0] = h.Type
	binary.BigEndian.PutUint32(buf[1:5], h.ID)
	binary.BigEndian.PutUint32(buf[5:9], h.Ack)
	binary.BigEndian.PutUint32(buf[9:13], h.Length)
	return buf
}

// DecodeFrameHeader 解析并校验 13 字节帧头。
func DecodeFrameHeader(buf []byte) (FrameHeader, error) {
	if len(buf) < FrameHeaderSize {
		return FrameHeader{}, fmt.Errorf("%w: frame header needs %d bytes, got %d", ErrProtocol, FrameHeaderSize, len(buf))
	}
	h := FrameHeader{
		Type:   buf[0],
		ID:     binary.BigEndian.Uint32(buf[1:5]),
		Ack:    binary.BigEndian.Uint32(buf[5:9]),
		Length: binary.BigEndian.Uint32(buf[9:13]),
	}
	if !IsKnownMessageType(h.Type) {
		return FrameHeader{}, fmt.Errorf("%w: unknown frame type %d", ErrProtocol, h.Type)
	}
	if h.Length > MaxChannelFrameBytes {
		return FrameHeader{}, fmt.Errorf("%w: frame length %d exceeds limit %d", ErrProtocol, h.Length, MaxChannelFrameBytes)
	}
	return h, nil
}

// IsKnownMessageType 判断类型码是否属于当前 Channel 合同。
func IsKnownMessageType(t uint8) bool {
	switch t {
	case RequestTypePromise, RequestTypePromiseCancel, RequestTypeEventListen, RequestTypeEventDispose,
		ResponseTypeInitialize, ResponseTypePromiseOK, ResponseTypePromiseError, ResponseTypePromiseErrObj,
		ResponseTypeEventFire:
		return true
	default:
		return false
	}
}

// ErrorKind 区分失败来源，禁止把不同语义折叠成同一种错误。
type ErrorKind string

const (
	ErrorKindTransport ErrorKind = "transport"
	ErrorKindProtocol  ErrorKind = "protocol"
	ErrorKindService   ErrorKind = "service"
	ErrorKindTimeout   ErrorKind = "timeout"
	ErrorKindCanceled  ErrorKind = "canceled"
	ErrorKindClosed    ErrorKind = "closed"
	ErrorKindDenied    ErrorKind = "denied"
)

// 基础错误用于 errors.Is 判定类别；具体错误通过 BridgeError 携带细节。
var (
	ErrTransport = errors.New("bridge transport error")
	ErrProtocol  = errors.New("bridge protocol error")
	ErrService   = errors.New("bridge service error")
	ErrTimeout   = errors.New("bridge timeout")
	ErrCanceled  = errors.New("bridge canceled")
	ErrClosed    = errors.New("bridge closed")
	ErrDenied    = errors.New("bridge capability denied")
)

// BridgeError 保留类别、服务端错误码与原始细节。
type BridgeError struct {
	Kind     ErrorKind
	Code     int32
	Message  string
	Data     json.RawMessage
	ExitCode int
	Err      error
}

func (e *BridgeError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Message != "" {
		return fmt.Sprintf("%s: %s", e.Kind, e.Message)
	}
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Kind, e.Err)
	}
	return string(e.Kind)
}

// Unwrap 暴露底层错误，便于 errors.Is/As。
func (e *BridgeError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Is 让 errors.Is 按类别匹配基础错误。
func (e *BridgeError) Is(target error) bool {
	if e == nil {
		return false
	}
	switch e.Kind {
	case ErrorKindTransport:
		return target == ErrTransport
	case ErrorKindProtocol:
		return target == ErrProtocol
	case ErrorKindService:
		return target == ErrService
	case ErrorKindTimeout:
		return target == ErrTimeout
	case ErrorKindCanceled:
		return target == ErrCanceled
	case ErrorKindClosed:
		return target == ErrClosed
	case ErrorKindDenied:
		return target == ErrDenied
	default:
		return false
	}
}

// NewServiceError 原样保留服务端 code/message/data，不改写。
func NewServiceError(code int32, message string, data json.RawMessage) *BridgeError {
	return &BridgeError{Kind: ErrorKindService, Code: code, Message: message, Data: data, Err: ErrService}
}

// NewDeniedError 表示调用未列入公开允许清单或缺少授权。
func NewDeniedError(message string) *BridgeError {
	return &BridgeError{Kind: ErrorKindDenied, Message: message, Err: ErrDenied}
}

// NewClosedError 记录连接关闭与可选退出码。
func NewClosedError(exitCode int, err error) *BridgeError {
	return &BridgeError{Kind: ErrorKindClosed, ExitCode: exitCode, Err: errors.Join(ErrClosed, err)}
}

// ExitStatus 描述 Host 子进程退出结果。
type ExitStatus struct {
	Code   int
	Signal string
	Err    error
}

// HostState 是 Host 子进程与连接的生命周期状态。
type HostState string

const (
	HostStateStarting    HostState = "starting"
	HostStateHandshaking HostState = "handshaking"
	HostStateReady       HostState = "ready"
	HostStateRestarting  HostState = "restarting"
	HostStateClosing     HostState = "closing"
	HostStateClosed      HostState = "closed"
	HostStateFailed      HostState = "failed"
)

// NonNilSlice 返回非 nil 切片，避免 Go 的 nil slice 被编码成 JSON null。
//
// 跨语言合同要求 [] 与 null 可区分；需要空数组时调用此函数。
func NonNilSlice[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}
