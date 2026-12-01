# ND05：RPC/V4 编解码、订阅与恢复

**状态：实施中（2026-12-01）——wire 层与订阅屏障原语完成，真实 Host 端到端订阅留 ND15。** 依赖 ND04。本轮交付 V4 物理帧（wire3）与逻辑帧的严格编解码、CRC32/base64、分片/重组、限额与失败原子性、序列水位与 epoch 变更、`subscribe → ACK → activate` 屏障状态机的 Go 实现，并用**真实 TypeScript codec 生成 golden vectors** 做跨语言对账。真实会话订阅、query 命令与 runtime 换代的端到端链路依赖真实会话（ND15）；ND08 已提供窗口级 Host 与通道，但会话创建不在 ND08 范围，仍不在本轮伪造。

## 目标

1. 为 V4 物理帧、逻辑帧与 snapshot/delta 信封建立 golden vectors，按真实端序/标签/校验/长度实现，不猜格式。
2. Go 运行时严格校验：`wire3`/`snapshot1`、CRC32/base64、分片/组装、实际字节限额、失败原子性、序列水位。
3. 实现 `subscribe → ACK → activate` 屏障；ACK 前到达的通知按到达顺序缓冲、激活后保序释放；支持 unsubscribe、same-sub resync、epoch 变化与 runtime 换代失效。
4. 投影共享同一会话数据源，不为每个 pane 保存完整权威副本。

## 非目标

- 不实现会话业务、CommandInbox 或第二份权威投影（ND15+）。
- 不实现真实 Host 上的 `v4/conversation/subscribe` 端到端往返（随 ND15 的真实会话联调）。
- 不改 `main`/`ZCode-classic`，不改 `@zcode/shared` 版本号与现有 TS 协议。

## 一、已核实的事实（写此规格的依据）

| #   | 事实                                                                                                                                                         | 证据                                                                              |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------- | ---------------------- |
| 1   | V4 物理 wire 版本为 3，snapshot 版本独立为 1                                                                                                                 | `packages/shared/src/zcode-protocol-v4/core.ts:7`                                 |
| 2   | logical frame 仅在 UTF-8 字节层分片，`complete`/`fragment` 二态；checksum 为 `crc32` + 8 位小写十六进制                                                      | `packages/shared/src/zcode-protocol-v4/wire.ts:7-43`；`wire-binary.ts:10-19`      |
| 3   | 分片限额：`maxFrameBytes=1MiB`、`logicalFrameAssemblyMaxBytes=16MiB`、`maxFragments=1024`、`maxConcurrent=32`、`maxStagedBytes=32MiB`、`assemblyTimeout=30s` | `core.ts:64-72`                                                                   |
| 4   | base64 严格 schema：min 4、`^(?:[A-Za-z0-9+/]{4})\*(?:[A-Za-z0-9+/]{2}==                                                                                     | [A-Za-z0-9+/]{3}=)?$`                                                             | `wire-binary.ts:5-8`   |
| 5   | 分片编码：先尝试单片 complete；超物理上限才按 UTF-8 字节二分求 chunk，再按 chunk 切片 base64                                                                 | `wire-codec.ts:169-240`                                                           |
| 6   | subscribe 公共响应只含 ACK；initial snapshot/resume 由 post-response outbox 在 response 行之后作为 owned notification 发出（ACK 先于首帧）                   | `packages/shared/src/zcode-protocol-v4/transport.ts:453-460`                      |
| 7   | 订阅水位 `base = {logEpoch, seq}`；ACK `mode: snapshot                                                                                                       | resume`+`logEpoch`；topic frame 以 `(fromSeq, toSeq]`记账，snapshot 的`fromSeq=0` | `transport.ts:115-183` |
| 8   | resync 由 host owned registry 反查 topic/connection，客户端只声明已确认水位与 `forceSnapshot`                                                                | `transport.ts:480-511`                                                            |
| 9   | ND04 只实现 `@zcode/rpc` Channel 帧与 VQL；V4 wire/snapshot/恢复明确留 ND05                                                                                  | `specs/native-desktop/nd04/README.md:307`                                         |

### 1.1 三层协议不可混用

| 层               | 编码                                               | ND 归属             |
| ---------------- | -------------------------------------------------- | ------------------- |
| Go ↔ Node Host   | `@zcode/rpc` Channel：13 字节头 + VQL              | ND04 编解码         |
| Host ↔ CLI Agent | NDJSON JSON-RPC `v4/*`                             | 保留在 Node Host 内 |
| 会话投影         | V4 物理帧 wire3 / snapshot1（CRC32、base64、分片） | **ND05**            |

## 二、边界与唯一所有者

- V4 解码/组装/水位/屏障属于原生传输层（`internal/transport`），拥有"帧校验、组装、水位单调、ACK 屏障"；不拥有会话业务事实。
- 组装后的逻辑帧交给上层投影；投影只读，不写回第二份权威状态。
- 同一逻辑帧一旦完成组装即原子交付；失败（超限/校验/超时/半帧）以 typed fault 丢弃该帧的**全部**已收分片，不污染已交付投影。

## 三、跨语言合同（TS 为唯一合同源）

以 `packages/shared/src/zcode-protocol-v4/{core,wire,wire-binary,wire-codec}.ts` 为唯一来源，Go 不手写宽松 `map[string]any` 作为长期合同：

- **CRC32**：IEEE（poly 0xEDB88320，输出 8 位小写十六进制）。
- **base64**：标准 Base64，严格 schema（长度 4 的倍数、仅字母数字/`+`/`/`、正确 `=` 填充）。
- **wire 帧**：`wireVersion=3`；`kind∈{complete,fragment}`；`deliveryKind∈{initial,online,recovery}`；`logicalFrameOrdinal` 为正整数；complete 的 inner `topic`/`subscriptionId` 必须与外层一致；fragment 的 `fragmentIndex<fragmentCount≤1024`、`logicalBytes>0`、`checksum.algorithm=crc32`。
- **限额**：见上表第 3 条。

## 四、实现分层（Go）

```text
internal/contracts/v4wire.go     V4 限额与版本常量（纯常量）
internal/transport/v4wire_binary.go    CRC32 + 严格 base64
internal/transport/v4wire_frame.go     TopicWireFrame 类型 + 严格 JSON 解码/校验
internal/transport/v4wire_encode.go    分片编码（complete/fragment 二分 chunk）
internal/transport/v4wire_assembly.go  分片重组器（限额/校验/超时/原子释放/typed fault）
internal/transport/v4wire_watermark.go 水位与 epoch：Apply/Ignore/Resync 判定
internal/transport/v4wire_barrier.go   subscribe→ACK→activate 屏障状态机
```

架构层保持 ND04 的 `[contracts, ports, transport, app, ui, platform, cmd]` 不变，新文件都落在既有 `contracts`/`transport` 层内，不新增层。

## 五、行为合同

### 5.1 分片编码（EncodeTopicWireFrames）

1. 逻辑帧序列化为 UTF-8 字节；超过 `maxAssemblyBytes` 即 `frameAssemblyTooLarge`。
2. 若单片 complete 的物理测量 ≤ `maxPhysicalFrameBytes`，直接返回单片。
3. 否则计算 `crc32`，按 UTF-8 字节二分求最大 chunk 使 fragment 物理测量 ≤ 上限；chunk<1 即 `frameEnvelopeTooLarge`。
4. `fragmentCount > maxFragments` 即 `frameFragmentCountExceeded`；任一 fragment 超物理上限 fail-closed。

### 5.2 分片重组（Assembler）

- `complete`：直接原子交付 inner 逻辑字节；超过 `maxAssemblyBytes` 拒绝。
- `fragment`：按 `logicalFrameId` 暂存；校验 `fragmentCount`/`logicalBytes`/`checksum`/`topic`/`subscriptionId`/`ordinal` 一致性；重复 `fragmentIndex` 幂等忽略。
- 限额：新建暂存超 `maxConcurrent`、累计暂存字节超 `maxStagedBytes`、单帧分片超 `maxFragments`、单帧字节超 `maxAssemblyBytes` 均 typed fault。
- 集齐后按 index 顺序拼接，长度须等于 `logicalBytes`，CRC32 须等于 `checksum.value`；不一致即 typed fault 并丢弃全部分片。
- 超时（`assemblyTimeout`）：过期暂存以 typed fault 丢弃；迟到分片不得复活已丢弃帧。

### 5.3 水位与 epoch（Watermark）

- 帧区间 `(fromSeq, toSeq]`；snapshot 的 `fromSeq=0`。
- 判定：`epoch≠当前` → **Resync**（需新 snapshot）；snapshot → **Apply**（重置到 toSeq）；`fromSeq==seq` → **Apply**（推进到 toSeq）；`toSeq<=seq` → **Ignore**（重复/旧）；`fromSeq>seq` → **Resync**（缺口）；`fromSeq<seq<toSeq` → **Resync**（不一致）。
- runtime 换代（generation 变化）等价 epoch 变化，必须重新 snapshot，旧分片/旧帧全部失效。

### 5.4 订阅屏障（SubscribeBarrier）

- `Waiting`：ACK 未发出时到达的通知全部按到达顺序缓冲，不向上交付。
- `Activate`：ACK 已发出 → 进入 `Active`，并按到达顺序一次性释放缓冲帧。
- `Active`：新帧直接交付。
- `Unsubscribe`/关闭：清空缓冲并拒绝后续帧；重复 unsubscribe 幂等。
- 该屏障保证"ACK 先于首帧"，即便 ACK 与首帧同批到达。

## 六、验收与验证

| 命令                                | 覆盖                                                                                                                                                   |
| ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `pnpm native:test`                  | CRC32/base64/帧严格解码/分片编码/重组器（乱序、重复、超限、损坏、半帧、超时、原子丢弃）/水位（Apply/Ignore/Resync/epoch）/屏障（ACK 前缓冲、激活保序） |
| `pnpm native:vet`                   | 静态检查                                                                                                                                               |
| `pnpm native:fmt-check`             | gofmt                                                                                                                                                  |
| `pnpm architecture:check --changed` | 层边界与 contracts 纯度                                                                                                                                |
| `pnpm native:golden:gen`            | 由真实 TS `wire-binary.ts`/`wire-codec.ts` 生成 golden vectors                                                                                         |
| Go golden 测试                      | 解码 TS 产出的 complete + fragment 帧并重组，字节与校验一致                                                                                            |

**未在本轮执行（诚实登记）：**

- 真实 Host `v4/conversation/subscribe` 的 ACK→首帧端到端、resync、unsubscribe、runtime 换代 —— 依赖 ND15 的真实会话；ND08 已提供窗口 Host 与通道但无会话，随 ND15 联调。
- `desktop-continuous` 与 `web-remote-replayable` 两种语义的实链路 —— 随 ND15/ND45 验证；本轮只固定屏障与水位的不变量。

## 七、风险与开放问题

1. **JSON 序列化差异**：Go 与 JS 的 `JSON.stringify` 在键序/转义上不同，分片物理测量在跨语言下不保证逐字节相等；因此跨语言对账以"Go 消费 TS 产出并重组一致"为主，Go 自编码以自洽+限额测试为主，不宣称跨语言 chunk 边界逐字节一致。
2. **inner 帧 schema**：本轮只校验 outer 路由/计量字段与 inner `topic`/`subscriptionId`；完整 conversation snapshot/delta schema 的深度校验随投影层（ND15+）接入，避免在传输层复制业务 schema。
3. **限额调参**：以 `core.ts` 当前值为准，实测调参后同步 Go 常量与 golden。
