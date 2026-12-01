package transport

import (
	"bytes"
	"testing"
	"time"
)

func encodeFragments(t *testing.T, logical []byte, id string) []TopicWireFrame {
	t.Helper()
	opts := baseEncodeOptions(logical)
	opts.LogicalFrameID = id
	opts.MaxPhysicalFrameBytes = 600
	frames, err := EncodeTopicWireFrames(logical, opts)
	if err != nil {
		t.Fatalf("encode fragments: %v", err)
	}
	if len(frames) < 2 {
		t.Fatalf("expected fragmented output, got %d", len(frames))
	}
	return frames
}

func feedAll(t *testing.T, assembler *Assembler, frames []TopicWireFrame) (*AssembledFrame, *WireFault) {
	t.Helper()
	var assembled *AssembledFrame
	for index := range frames {
		result, fault := assembler.Accept(&frames[index])
		if fault != nil {
			return nil, fault
		}
		if result != nil {
			assembled = result
		}
	}
	return assembled, nil
}

func TestAssemblerOutOfOrder(t *testing.T) {
	logical := sampleLogicalFrame(t, "conversation/s", "sub", 3000)
	frames := encodeFragments(t, logical, "lf-order")
	reversed := make([]TopicWireFrame, len(frames))
	for index := range frames {
		reversed[index] = frames[len(frames)-1-index]
	}
	assembled, fault := feedAll(t, NewAssembler(AssemblerConfig{}), reversed)
	if fault != nil {
		t.Fatalf("fault: %v", fault)
	}
	if assembled == nil || !bytes.Equal(assembled.LogicalBytes, logical) {
		t.Fatalf("out-of-order reassembly mismatch")
	}
}

func TestAssemblerDuplicateFragmentIdempotent(t *testing.T) {
	logical := sampleLogicalFrame(t, "conversation/s", "sub", 3000)
	frames := encodeFragments(t, logical, "lf-dup")
	assembler := NewAssembler(AssemblerConfig{})
	if result, fault := assembler.Accept(&frames[0]); result != nil || fault != nil {
		t.Fatalf("first fragment: result=%v fault=%v", result, fault)
	}
	if result, fault := assembler.Accept(&frames[0]); result != nil || fault != nil {
		t.Fatalf("duplicate fragment should be ignored: result=%v fault=%v", result, fault)
	}
	if got := assembler.Pending(); got != 1 {
		t.Fatalf("pending = %d, want 1", got)
	}
}

func TestAssemblerInconsistentFragment(t *testing.T) {
	logicalA := sampleLogicalFrame(t, "conversation/s", "sub", 3000)
	logicalB := bytes.Replace(logicalA, []byte(`"note":"a`), []byte(`"note":"b`), 1)
	if bytes.Equal(logicalA, logicalB) {
		t.Fatal("test setup: logical frames must differ")
	}
	framesA := encodeFragments(t, logicalA, "lf-mix")
	framesB := encodeFragments(t, logicalB, "lf-mix")
	assembler := NewAssembler(AssemblerConfig{})
	if _, fault := assembler.Accept(&framesA[0]); fault != nil {
		t.Fatalf("first accept: %v", fault)
	}
	_, fault := assembler.Accept(&framesB[1])
	if fault == nil || fault.Reason != FaultFragmentInconsistent {
		t.Fatalf("fault = %v, want %s", fault, FaultFragmentInconsistent)
	}
	if assembler.Pending() != 0 {
		t.Fatal("inconsistent frame should be dropped entirely")
	}
}

func TestAssemblerChecksumMismatch(t *testing.T) {
	logical := sampleLogicalFrame(t, "conversation/s", "sub", 3000)
	frames := encodeFragments(t, logical, "lf-crc")
	data, err := DecodeWireBase64(*frames[0].DataBase64)
	if err != nil || len(data) == 0 {
		t.Fatalf("decode fragment data: %v", err)
	}
	data[0] ^= 0xff
	corrupted := EncodeWireBase64(data)
	frames[0].DataBase64 = &corrupted
	_, fault := feedAll(t, NewAssembler(AssemblerConfig{}), frames)
	if fault == nil || fault.Reason != FaultChecksumMismatch {
		t.Fatalf("fault = %v, want %s", fault, FaultChecksumMismatch)
	}
}

func TestAssemblerLengthMismatch(t *testing.T) {
	logical := sampleLogicalFrame(t, "conversation/s", "sub", 3000)
	frames := encodeFragments(t, logical, "lf-len")
	declared := len(logical) + 1
	for index := range frames {
		lb := declared
		frames[index].LogicalBytes = &lb
	}
	_, fault := feedAll(t, NewAssembler(AssemblerConfig{}), frames)
	if fault == nil || fault.Reason != FaultLengthMismatch {
		t.Fatalf("fault = %v, want %s", fault, FaultLengthMismatch)
	}
}

func TestAssemblerTimeoutDropsHalfframe(t *testing.T) {
	now := time.Unix(0, 0)
	assembler := NewAssembler(AssemblerConfig{
		Timeout: time.Second,
		Now:     func() time.Time { return now },
	})
	logical := sampleLogicalFrame(t, "conversation/s", "sub", 3000)
	frames := encodeFragments(t, logical, "lf-timeout")
	if _, fault := assembler.Accept(&frames[0]); fault != nil {
		t.Fatalf("first accept: %v", fault)
	}
	now = now.Add(2 * time.Second)
	faults := assembler.Expire()
	if len(faults) != 1 || faults[0].Reason != FaultAssemblyTimeout {
		t.Fatalf("expire faults = %v", faults)
	}
	if assembler.Pending() != 0 {
		t.Fatal("timed-out staging should be dropped")
	}
	// 迟到分片不得复活已丢弃帧：剩余分片只能新建一个缺失索引 0 的 staging。
	for index := 1; index < len(frames); index++ {
		if result, fault := assembler.Accept(&frames[index]); result != nil || fault != nil {
			t.Fatalf("late fragment %d: result=%v fault=%v", index, result, fault)
		}
	}
	if assembler.Pending() != 1 {
		t.Fatalf("pending = %d, want 1 (incomplete late staging)", assembler.Pending())
	}
}

func TestAssemblerTooManyConcurrent(t *testing.T) {
	assembler := NewAssembler(AssemblerConfig{MaxConcurrent: 1})
	framesA := encodeFragments(t, sampleLogicalFrame(t, "conversation/s", "sub", 3000), "lf-a")
	framesB := encodeFragments(t, sampleLogicalFrame(t, "conversation/s", "sub", 3000), "lf-b")
	if _, fault := assembler.Accept(&framesA[0]); fault != nil {
		t.Fatalf("first accept: %v", fault)
	}
	_, fault := assembler.Accept(&framesB[0])
	if fault == nil || fault.Reason != FaultTooManyConcurrent {
		t.Fatalf("fault = %v, want %s", fault, FaultTooManyConcurrent)
	}
}

func TestAssemblerStagedBytesExceeded(t *testing.T) {
	assembler := NewAssembler(AssemblerConfig{MaxStagedBytes: 1})
	frames := encodeFragments(t, sampleLogicalFrame(t, "conversation/s", "sub", 3000), "lf-staged")
	_, fault := assembler.Accept(&frames[0])
	if fault == nil || fault.Reason != FaultStagedBytesExceeded {
		t.Fatalf("fault = %v, want %s", fault, FaultStagedBytesExceeded)
	}
}

func TestAssemblerCompleteTooLarge(t *testing.T) {
	assembler := NewAssembler(AssemblerConfig{MaxAssemblyBytes: 5})
	frame := TopicWireFrame{
		WireVersion:         3,
		Kind:                WireKindComplete,
		DeliveryKind:        DeliveryKindOnline,
		LogicalFrameID:      "lf-big",
		LogicalFrameOrdinal: 1,
		Topic:               "conversation/s",
		SubscriptionID:      "sub",
		Frame:               []byte("0123456789"),
	}
	_, fault := assembler.Accept(&frame)
	if fault == nil || fault.Reason != FaultFrameTooLarge {
		t.Fatalf("fault = %v, want %s", fault, FaultFrameTooLarge)
	}
}
