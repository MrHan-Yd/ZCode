package transport

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"zcode-native/internal/contracts"
)

// V4 topic wire 帧类型与严格校验。
//
// 合同来源 packages/shared/src/zcode-protocol-v4/wire.ts：
// complete 携带 inner frame，fragment 携带分片字段；wireVersion 恒为 3。

// V4 物理帧编码阶段的可区分类型错误，对应 TS TopicWireFrameEncodingError 的 reasonCode。
var (
	ErrV4FrameAssemblyTooLarge      = errors.New("v4 frame assembly too large")
	ErrV4FrameEnvelopeTooLarge      = errors.New("v4 frame envelope too large")
	ErrV4FrameFragmentCountExceeded = errors.New("v4 frame fragment count exceeded")
)

// V4 帧的 kind 与 deliveryKind 字面量。
const (
	WireKindComplete = "complete"
	WireKindFragment = "fragment"

	DeliveryKindInitial  = "initial"
	DeliveryKindOnline   = "online"
	DeliveryKindRecovery = "recovery"
)

// TopicWireChecksum 是 V4 分片的 CRC32 校验和。
type TopicWireChecksum struct {
	Algorithm string `json:"algorithm"`
	Value     string `json:"value"`
}

// TopicWireFrame 是 V4 物理帧。complete 与 fragment 共用结构，未使用的字段为 nil 并由
// omitempty 省略，从而与 TS 的两种字面形状对应。
type TopicWireFrame struct {
	WireVersion         int    `json:"wireVersion"`
	Kind                string `json:"kind"`
	DeliveryKind        string `json:"deliveryKind"`
	LogicalFrameID      string `json:"logicalFrameId"`
	LogicalFrameOrdinal int64  `json:"logicalFrameOrdinal"`
	Topic               string `json:"topic"`
	SubscriptionID      string `json:"subscriptionId"`

	// complete
	Frame json.RawMessage `json:"frame,omitempty"`

	// fragment
	FragmentIndex *int               `json:"fragmentIndex,omitempty"`
	FragmentCount *int               `json:"fragmentCount,omitempty"`
	LogicalBytes  *int               `json:"logicalBytes,omitempty"`
	Checksum      *TopicWireChecksum `json:"checksum,omitempty"`
	DataBase64    *string            `json:"dataBase64,omitempty"`
}

var wireChecksumPattern = regexp.MustCompile(`^[0-9a-f]{8}$`)

// DecodeTopicWireFrame 严格解析一个 V4 物理帧 JSON，并执行结构与限额校验。
//
// 未知字段、尾随字节、非法版本/种类/校验和/分片边界都判为协议错误。
func DecodeTopicWireFrame(raw []byte) (*TopicWireFrame, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var frame TopicWireFrame
	if err := decoder.Decode(&frame); err != nil {
		return nil, fmt.Errorf("%w: decode v4 wire frame: %v", contracts.ErrProtocol, err)
	}
	if decoder.More() {
		return nil, fmt.Errorf("%w: trailing bytes after v4 wire frame", contracts.ErrProtocol)
	}
	if err := ValidateTopicWireFrame(&frame); err != nil {
		return nil, err
	}
	return &frame, nil
}

// ValidateTopicWireFrame 校验已解码的 V4 物理帧。
func ValidateTopicWireFrame(frame *TopicWireFrame) error {
	if frame.WireVersion != contracts.V4WireProtocolVersion {
		return fmt.Errorf("%w: wireVersion %d != %d", contracts.ErrProtocol, frame.WireVersion, contracts.V4WireProtocolVersion)
	}
	if frame.LogicalFrameID == "" {
		return fmt.Errorf("%w: empty logicalFrameId", contracts.ErrProtocol)
	}
	if frame.LogicalFrameOrdinal < 1 {
		return fmt.Errorf("%w: logicalFrameOrdinal %d < 1", contracts.ErrProtocol, frame.LogicalFrameOrdinal)
	}
	if frame.Topic == "" || frame.SubscriptionID == "" {
		return fmt.Errorf("%w: empty topic/subscriptionId", contracts.ErrProtocol)
	}
	if !isKnownDeliveryKind(frame.DeliveryKind) {
		return fmt.Errorf("%w: unknown deliveryKind %q", contracts.ErrProtocol, frame.DeliveryKind)
	}
	switch frame.Kind {
	case WireKindComplete:
		return validateComplete(frame)
	case WireKindFragment:
		return validateFragment(frame)
	default:
		return fmt.Errorf("%w: unknown frame kind %q", contracts.ErrProtocol, frame.Kind)
	}
}

func isKnownDeliveryKind(kind string) bool {
	return kind == DeliveryKindInitial || kind == DeliveryKindOnline || kind == DeliveryKindRecovery
}

func validateComplete(frame *TopicWireFrame) error {
	if len(frame.Frame) == 0 {
		return fmt.Errorf("%w: complete frame missing frame payload", contracts.ErrProtocol)
	}
	if frame.FragmentIndex != nil || frame.FragmentCount != nil || frame.LogicalBytes != nil ||
		frame.Checksum != nil || frame.DataBase64 != nil {
		return fmt.Errorf("%w: complete frame carries fragment fields", contracts.ErrProtocol)
	}
	var inner struct {
		Topic          string `json:"topic"`
		SubscriptionID string `json:"subscriptionId"`
	}
	if err := json.Unmarshal(frame.Frame, &inner); err != nil {
		return fmt.Errorf("%w: complete inner frame is not an object: %v", contracts.ErrProtocol, err)
	}
	if inner.Topic != frame.Topic || inner.SubscriptionID != frame.SubscriptionID {
		return fmt.Errorf("%w: complete inner topic/subscription mismatch", contracts.ErrProtocol)
	}
	return nil
}

func validateFragment(frame *TopicWireFrame) error {
	if len(frame.Frame) != 0 {
		return fmt.Errorf("%w: fragment frame carries complete payload", contracts.ErrProtocol)
	}
	if frame.FragmentIndex == nil || frame.FragmentCount == nil ||
		frame.LogicalBytes == nil || frame.Checksum == nil || frame.DataBase64 == nil {
		return fmt.Errorf("%w: fragment missing required fields", contracts.ErrProtocol)
	}
	index, count := *frame.FragmentIndex, *frame.FragmentCount
	if index < 0 || count < 1 || index >= count {
		return fmt.Errorf("%w: invalid fragmentIndex/Count %d/%d", contracts.ErrProtocol, index, count)
	}
	if count > contracts.V4LogicalFrameAssemblyMaxFragments {
		return fmt.Errorf("%w: fragmentCount %d exceeds %d", contracts.ErrProtocol, count, contracts.V4LogicalFrameAssemblyMaxFragments)
	}
	if *frame.LogicalBytes < 1 {
		return fmt.Errorf("%w: logicalBytes %d < 1", contracts.ErrProtocol, *frame.LogicalBytes)
	}
	if count > *frame.LogicalBytes {
		return fmt.Errorf("%w: fragmentCount %d exceeds logicalBytes %d", contracts.ErrProtocol, count, *frame.LogicalBytes)
	}
	if frame.Checksum.Algorithm != "crc32" {
		return fmt.Errorf("%w: unknown checksum algorithm %q", contracts.ErrProtocol, frame.Checksum.Algorithm)
	}
	if !wireChecksumPattern.MatchString(frame.Checksum.Value) {
		return fmt.Errorf("%w: malformed checksum %q", contracts.ErrProtocol, frame.Checksum.Value)
	}
	if _, err := DecodeWireBase64(*frame.DataBase64); err != nil {
		return err
	}
	return nil
}
