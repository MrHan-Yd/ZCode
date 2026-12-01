// Package contracts：V4 物理 wire 的纯常量合同。
//
// 来源：packages/shared/src/zcode-protocol-v4/core.ts 的 PROTOCOL_V4_LIMITS 与
// V4_WIRE_PROTOCOL_VERSION。只放常量，不含 IO；跨语言对账见 transport 的 golden 测试。
package contracts

// V4 物理 wire 版本（V4WireProtocolVersion）与投影快照版本（V4SnapshotProtocolVersion）
// 已在 bridge.go 定义；本文件只补分片与组装限额。

// V4 topic frame 的分片与组装限额，与 TS PROTOCOL_V4_LIMITS 保持一致。
const (
	// V4MaxFrameBytes 是单个物理帧上限（1 MiB）。
	V4MaxFrameBytes = 1024 * 1024
	// V4LogicalFrameAssemblyMaxBytes 是单个逻辑帧组装后上限（16 MiB）。
	V4LogicalFrameAssemblyMaxBytes = 16 * 1024 * 1024
	// V4LogicalFrameAssemblyMaxFragments 是单个逻辑帧最大分片数。
	V4LogicalFrameAssemblyMaxFragments = 1024
	// V4LogicalFrameAssemblyMaxConcurrent 是同时进行中的组装上限。
	V4LogicalFrameAssemblyMaxConcurrent = 32
	// V4LogicalFrameAssemblyMaxStagedBytes 是所有进行中组装累计暂存字节上限。
	V4LogicalFrameAssemblyMaxStagedBytes = 32 * 1024 * 1024
	// V4LogicalFrameAssemblyTimeoutMs 是单个帧组装的超时（毫秒）。
	V4LogicalFrameAssemblyTimeoutMs = 30_000
)
