package transport

import (
	"bytes"
	"fmt"
	"sort"
	"sync"
	"time"

	"zcode-native/internal/contracts"
)

// V4 分片重组器：暂存 fragment，集齐后校验 CRC 并原子交付；失败原子丢弃整帧分片。
//
// 对应 TS 侧 ownership 过滤后的 assembler 行为（wire.ts 注释 + core.ts 限额）。

// V4 组装失败原因。
const (
	FaultFrameTooLarge        = "frame_too_large"
	FaultTooManyConcurrent    = "too_many_concurrent"
	FaultStagedBytesExceeded  = "staged_bytes_exceeded"
	FaultTooManyFragments     = "too_many_fragments"
	FaultFragmentInconsistent = "fragment_inconsistent"
	FaultLengthMismatch       = "length_mismatch"
	FaultChecksumMismatch     = "checksum_mismatch"
	FaultAssemblyTimeout      = "assembly_timeout"
	FaultInvalidFragment      = "invalid_fragment"
)

// WireFault 是一个被原子丢弃的逻辑帧及其原因。
type WireFault struct {
	LogicalFrameID string
	Reason         string
	Err            error
}

func (f *WireFault) Error() string {
	if f.Err != nil {
		return fmt.Sprintf("v4 wire fault %s (%s): %v", f.Reason, f.LogicalFrameID, f.Err)
	}
	return fmt.Sprintf("v4 wire fault %s (%s)", f.Reason, f.LogicalFrameID)
}

// AssembledFrame 是一次成功组装的逻辑帧。
type AssembledFrame struct {
	Topic               string
	SubscriptionID      string
	LogicalFrameID      string
	LogicalFrameOrdinal int64
	DeliveryKind        string
	LogicalBytes        []byte
}

// AssemblerConfig 是重组器限额；零值取 contracts 中的缺省。
type AssemblerConfig struct {
	MaxConcurrent    int
	MaxStagedBytes   int
	MaxAssemblyBytes int
	MaxFragments     int
	Timeout          time.Duration
	Now              func() time.Time
}

// Assembler 是并发安全的分片重组器。
type Assembler struct {
	mu            sync.Mutex
	cfg           AssemblerConfig
	now           func() time.Time
	staged        map[string]*staging
	stagedBytes   int
	pendingFaults []*WireFault
}

type staging struct {
	topic          string
	subscriptionID string
	ordinal        int64
	deliveryKind   string
	fragmentCount  int
	logicalBytes   int
	checksum       TopicWireChecksum
	parts          map[int][]byte
	storedBytes    int
	deadline       time.Time
}

// NewAssembler 用给定配置构造重组器。
func NewAssembler(cfg AssemblerConfig) *Assembler {
	if cfg.MaxConcurrent == 0 {
		cfg.MaxConcurrent = contracts.V4LogicalFrameAssemblyMaxConcurrent
	}
	if cfg.MaxStagedBytes == 0 {
		cfg.MaxStagedBytes = contracts.V4LogicalFrameAssemblyMaxStagedBytes
	}
	if cfg.MaxAssemblyBytes == 0 {
		cfg.MaxAssemblyBytes = contracts.V4LogicalFrameAssemblyMaxBytes
	}
	if cfg.MaxFragments == 0 {
		cfg.MaxFragments = contracts.V4LogicalFrameAssemblyMaxFragments
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = time.Duration(contracts.V4LogicalFrameAssemblyTimeoutMs) * time.Millisecond
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Assembler{cfg: cfg, now: now, staged: make(map[string]*staging)}
}

// Accept 处理一个已校验的物理帧。
//
// complete 直接原子交付；fragment 暂存并在集齐时校验 CRC 交付。返回的 AssembledFrame
// 非 nil 表示一次逻辑帧完成；返回的 *WireFault 表示该逻辑帧被原子丢弃（不含未完成帧）。
// 重复 fragmentIndex 幂等忽略，返回 (nil, nil)。
func (a *Assembler) Accept(frame *TopicWireFrame) (*AssembledFrame, *WireFault) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sweepLocked()

	if frame.Kind == WireKindComplete {
		if len(frame.Frame) > a.cfg.MaxAssemblyBytes {
			return nil, a.fault(frame.LogicalFrameID, FaultFrameTooLarge, nil)
		}
		return &AssembledFrame{
			Topic:               frame.Topic,
			SubscriptionID:      frame.SubscriptionID,
			LogicalFrameID:      frame.LogicalFrameID,
			LogicalFrameOrdinal: frame.LogicalFrameOrdinal,
			DeliveryKind:        frame.DeliveryKind,
			LogicalBytes:        append([]byte(nil), frame.Frame...),
		}, nil
	}
	return a.acceptFragmentLocked(frame)
}

func (a *Assembler) acceptFragmentLocked(frame *TopicWireFrame) (*AssembledFrame, *WireFault) {
	if frame.FragmentIndex == nil || frame.FragmentCount == nil || frame.LogicalBytes == nil ||
		frame.Checksum == nil || frame.DataBase64 == nil {
		return nil, a.fault(frame.LogicalFrameID, FaultInvalidFragment, nil)
	}
	existing := a.staged[frame.LogicalFrameID]
	if existing != nil {
		if !existing.matches(frame) {
			a.dropLocked(frame.LogicalFrameID)
			return nil, a.fault(frame.LogicalFrameID, FaultFragmentInconsistent, nil)
		}
	} else {
		if len(a.staged) >= a.cfg.MaxConcurrent {
			return nil, a.fault(frame.LogicalFrameID, FaultTooManyConcurrent, nil)
		}
		if *frame.LogicalBytes > a.cfg.MaxAssemblyBytes {
			return nil, a.fault(frame.LogicalFrameID, FaultFrameTooLarge, nil)
		}
		if *frame.FragmentCount > a.cfg.MaxFragments {
			return nil, a.fault(frame.LogicalFrameID, FaultTooManyFragments, nil)
		}
		existing = &staging{
			topic:          frame.Topic,
			subscriptionID: frame.SubscriptionID,
			ordinal:        frame.LogicalFrameOrdinal,
			deliveryKind:   frame.DeliveryKind,
			fragmentCount:  *frame.FragmentCount,
			logicalBytes:   *frame.LogicalBytes,
			checksum:       *frame.Checksum,
			parts:          make(map[int][]byte),
			deadline:       a.now().Add(a.cfg.Timeout),
		}
		a.staged[frame.LogicalFrameID] = existing
	}

	index := *frame.FragmentIndex
	if _, ok := existing.parts[index]; ok {
		return nil, nil // 重复分片幂等忽略
	}
	data, err := DecodeWireBase64(*frame.DataBase64)
	if err != nil {
		a.dropLocked(frame.LogicalFrameID)
		return nil, a.fault(frame.LogicalFrameID, FaultInvalidFragment, err)
	}
	if a.stagedBytes+len(data) > a.cfg.MaxStagedBytes {
		a.dropLocked(frame.LogicalFrameID)
		return nil, a.fault(frame.LogicalFrameID, FaultStagedBytesExceeded, nil)
	}
	existing.parts[index] = data
	existing.storedBytes += len(data)
	a.stagedBytes += len(data)

	if len(existing.parts) < existing.fragmentCount {
		return nil, nil
	}
	return a.finishLocked(frame.LogicalFrameID)
}

func (a *Assembler) finishLocked(id string) (*AssembledFrame, *WireFault) {
	staging := a.staged[id]
	indices := make([]int, 0, len(staging.parts))
	for index := range staging.parts {
		indices = append(indices, index)
	}
	sort.Ints(indices)
	var buffer bytes.Buffer
	for _, index := range indices {
		buffer.Write(staging.parts[index])
	}
	assembled := buffer.Bytes()
	if len(assembled) != staging.logicalBytes {
		a.dropLocked(id)
		return nil, a.fault(id, FaultLengthMismatch, nil)
	}
	if CRC32WireHex(assembled) != staging.checksum.Value {
		a.dropLocked(id)
		return nil, a.fault(id, FaultChecksumMismatch, nil)
	}
	result := &AssembledFrame{
		Topic:               staging.topic,
		SubscriptionID:      staging.subscriptionID,
		LogicalFrameID:      id,
		LogicalFrameOrdinal: staging.ordinal,
		DeliveryKind:        staging.deliveryKind,
		LogicalBytes:        append([]byte(nil), assembled...),
	}
	a.dropLocked(id)
	return result, nil
}

func (s *staging) matches(frame *TopicWireFrame) bool {
	return s.topic == frame.Topic &&
		s.subscriptionID == frame.SubscriptionID &&
		s.ordinal == frame.LogicalFrameOrdinal &&
		s.deliveryKind == frame.DeliveryKind &&
		s.fragmentCount == *frame.FragmentCount &&
		s.logicalBytes == *frame.LogicalBytes &&
		s.checksum == *frame.Checksum
}

// Expire 主动清理超时未完成的组装，返回被丢弃的帧 fault 列表。
func (a *Assembler) Expire() []*WireFault {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sweepLocked()
	faults := a.pendingFaults
	a.pendingFaults = nil
	return faults
}

// Pending 返回当前进行中的组装数量（诊断用）。
func (a *Assembler) Pending() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.staged)
}

func (a *Assembler) sweepLocked() {
	now := a.now()
	for id, staging := range a.staged {
		if now.After(staging.deadline) {
			a.dropLocked(id)
			a.pendingFaults = append(a.pendingFaults, a.fault(id, FaultAssemblyTimeout, nil))
		}
	}
}

func (a *Assembler) dropLocked(id string) {
	staging, ok := a.staged[id]
	if !ok {
		return
	}
	a.stagedBytes -= staging.storedBytes
	delete(a.staged, id)
}

func (a *Assembler) fault(id, reason string, err error) *WireFault {
	return &WireFault{LogicalFrameID: id, Reason: reason, Err: err}
}
