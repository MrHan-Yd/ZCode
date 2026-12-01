package transport

import (
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

// V4 topic wire 帧编码：先尝试单片 complete，超过物理上限才在 UTF-8 字节层分片。
//
// 合同来源 packages/shared/src/zcode-protocol-v4/wire-codec.ts 的 encodeTopicWireFrames。

// EncodeOptions 描述一次逻辑帧编码的路由与限额。
type EncodeOptions struct {
	DeliveryKind          string
	Topic                 string
	SubscriptionID        string
	LogicalFrameID        string
	LogicalFrameOrdinal   int64
	MaxPhysicalFrameBytes int
	MaxAssemblyBytes      int
	// Measure 返回一个 wire 帧在其真实传输信封中的物理字节数。
	// 为 nil 时默认按 JSON 序列化字节数计量。
	Measure func(TopicWireFrame) int
}

// EncodeTopicWireFrames 将逻辑帧字节编码为一个 complete 或多个 fragment 物理帧。
//
// logical 必须是合法 JSON（即 inner topic frame）。超过 maxAssemblyBytes、chunk<1、
// 分片数超限或任一帧超物理上限都 fail-closed。
func EncodeTopicWireFrames(logical []byte, opts EncodeOptions) ([]TopicWireFrame, error) {
	if !json.Valid(logical) {
		return nil, fmt.Errorf("%w: logical frame is not valid JSON", contracts.ErrProtocol)
	}
	maxPhysical, err := resolveLimit(opts.MaxPhysicalFrameBytes, contracts.V4MaxFrameBytes)
	if err != nil {
		return nil, err
	}
	maxAssembly, err := resolveLimit(opts.MaxAssemblyBytes, contracts.V4LogicalFrameAssemblyMaxBytes)
	if err != nil {
		return nil, err
	}
	if len(logical) > maxAssembly {
		return nil, fmt.Errorf("%w: logical frame %d exceeds %d", ErrV4FrameAssemblyTooLarge, len(logical), maxAssembly)
	}
	measure := opts.Measure
	if measure == nil {
		measure = jsonWireMeasure
	}

	complete := TopicWireFrame{
		WireVersion:         contracts.V4WireProtocolVersion,
		Kind:                WireKindComplete,
		DeliveryKind:        opts.DeliveryKind,
		LogicalFrameID:      opts.LogicalFrameID,
		LogicalFrameOrdinal: opts.LogicalFrameOrdinal,
		Topic:               opts.Topic,
		SubscriptionID:      opts.SubscriptionID,
		Frame:               json.RawMessage(logical),
	}
	if measure(complete) <= maxPhysical {
		return []TopicWireFrame{complete}, nil
	}

	checksum := &TopicWireChecksum{Algorithm: "crc32", Value: CRC32WireHex(logical)}
	chunk := findFragmentByteBudget(opts, len(logical), checksum, maxPhysical, measure)
	if chunk < 1 {
		return nil, fmt.Errorf("%w: chunk size 0", ErrV4FrameEnvelopeTooLarge)
	}
	fragmentCount := ceilDiv(len(logical), chunk)
	if fragmentCount > contracts.V4LogicalFrameAssemblyMaxFragments {
		return nil, fmt.Errorf("%w: %d fragments exceed %d", ErrV4FrameFragmentCountExceeded, fragmentCount, contracts.V4LogicalFrameAssemblyMaxFragments)
	}

	frames := make([]TopicWireFrame, 0, fragmentCount)
	for index := 0; index < fragmentCount; index++ {
		start := index * chunk
		end := start + chunk
		if end > len(logical) {
			end = len(logical)
		}
		wire := makeFragment(opts, index, fragmentCount, len(logical), checksum, EncodeWireBase64(logical[start:end]))
		if measure(wire) > maxPhysical {
			return nil, fmt.Errorf("%w: fragment %d exceeds physical limit", ErrV4FrameEnvelopeTooLarge, index)
		}
		frames = append(frames, wire)
	}
	return frames, nil
}

func makeFragment(opts EncodeOptions, index, count, logicalBytes int, checksum *TopicWireChecksum, dataBase64 string) TopicWireFrame {
	idx, cnt, lb := index, count, logicalBytes
	return TopicWireFrame{
		WireVersion:         contracts.V4WireProtocolVersion,
		Kind:                WireKindFragment,
		DeliveryKind:        opts.DeliveryKind,
		LogicalFrameID:      opts.LogicalFrameID,
		LogicalFrameOrdinal: opts.LogicalFrameOrdinal,
		Topic:               opts.Topic,
		SubscriptionID:      opts.SubscriptionID,
		FragmentIndex:       &idx,
		FragmentCount:       &cnt,
		LogicalBytes:        &lb,
		Checksum:            checksum,
		DataBase64:          &dataBase64,
	}
}

// findFragmentByteBudget 用二分法求最大的 chunk 字节数，使最坏信封测量不超过物理上限。
func findFragmentByteBudget(opts EncodeOptions, logicalBytes int, checksum *TopicWireChecksum, maxPhysical int, measure func(TopicWireFrame) int) int {
	low, high := 1, minInt(logicalBytes, maxPhysical)
	best := 0
	for low <= high {
		candidate := (low + high) / 2
		dataBase64 := strings.Repeat("A", 4*ceilDiv(candidate, 3))
		wire := makeFragment(opts, logicalBytes-1, logicalBytes, logicalBytes, checksum, dataBase64)
		if measure(wire) <= maxPhysical {
			best = candidate
			low = candidate + 1
		} else {
			high = candidate - 1
		}
	}
	return best
}

func jsonWireMeasure(frame TopicWireFrame) int {
	encoded, err := json.Marshal(frame)
	if err != nil {
		return 1 << 30
	}
	return len(encoded)
}

// resolveLimit 复刻 TS hardBound：缺省取上限，非正数报错，超过上限则钳制。
func resolveLimit(value, maximum int) (int, error) {
	resolved := value
	if resolved == 0 {
		resolved = maximum
	}
	if resolved <= 0 {
		return 0, fmt.Errorf("%w: non-positive limit %d", contracts.ErrProtocol, resolved)
	}
	if resolved > maximum {
		return maximum, nil
	}
	return resolved, nil
}

func ceilDiv(a, b int) int {
	return (a + b - 1) / b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
