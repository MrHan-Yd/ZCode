package transport

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

func sampleLogicalFrame(t *testing.T, topic, subscriptionID string, pad int) []byte {
	t.Helper()
	frame := map[string]any{
		"topic":          topic,
		"subscriptionId": subscriptionID,
		"fromSeq":        0,
		"toSeq":          3,
		"sentAt":         1764547200000,
		"payload":        map[string]any{"kind": "snapshot", "snapshot": map[string]any{"note": strings.Repeat("a", pad)}},
	}
	encoded, err := json.Marshal(frame)
	if err != nil {
		t.Fatalf("marshal logical frame: %v", err)
	}
	return encoded
}

func baseEncodeOptions(logical []byte) EncodeOptions {
	return EncodeOptions{
		DeliveryKind:        DeliveryKindOnline,
		Topic:               "conversation/s",
		SubscriptionID:      "sub",
		LogicalFrameID:      "lf",
		LogicalFrameOrdinal: 1,
		Measure:             func(f TopicWireFrame) int { return jsonWireMeasure(f) },
	}
}

func TestEncodeSingleComplete(t *testing.T) {
	logical := sampleLogicalFrame(t, "conversation/s", "sub", 8)
	frames, err := EncodeTopicWireFrames(logical, baseEncodeOptions(logical))
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if len(frames) != 1 || frames[0].Kind != WireKindComplete {
		t.Fatalf("expected single complete frame, got %d", len(frames))
	}
	decoded, err := DecodeTopicWireFrame(mustWireJSON(t, frames[0]))
	if err != nil {
		t.Fatalf("decode complete: %v", err)
	}
	if !bytes.Equal(decoded.Frame, logical) {
		t.Fatalf("complete frame payload mismatch")
	}
}

func TestEncodeFragmentReassemble(t *testing.T) {
	logical := sampleLogicalFrame(t, "conversation/s", "sub", 3000)
	opts := baseEncodeOptions(logical)
	opts.MaxPhysicalFrameBytes = 600
	frames, err := EncodeTopicWireFrames(logical, opts)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if len(frames) < 2 {
		t.Fatalf("expected fragmentation, got %d frames", len(frames))
	}
	assembler := NewAssembler(AssemblerConfig{})
	var assembled *AssembledFrame
	for _, frame := range frames {
		if _, err := DecodeTopicWireFrame(mustWireJSON(t, frame)); err != nil {
			t.Fatalf("decode fragment: %v", err)
		}
		result, fault := assembler.Accept(&frame)
		if fault != nil {
			t.Fatalf("fault: %v", fault)
		}
		if result != nil {
			assembled = result
		}
	}
	if assembled == nil || !bytes.Equal(assembled.LogicalBytes, logical) {
		t.Fatalf("reassembled bytes mismatch")
	}
	if frames[0].Checksum.Value != CRC32WireHex(logical) {
		t.Fatalf("checksum mismatch")
	}
}

func TestEncodeAssemblyTooLarge(t *testing.T) {
	logical := sampleLogicalFrame(t, "conversation/s", "sub", 100)
	opts := baseEncodeOptions(logical)
	opts.MaxAssemblyBytes = 10
	if _, err := EncodeTopicWireFrames(logical, opts); !errors.Is(err, ErrV4FrameAssemblyTooLarge) {
		t.Fatalf("err = %v, want ErrV4FrameAssemblyTooLarge", err)
	}
}

func TestEncodeEnvelopeTooLarge(t *testing.T) {
	logical := sampleLogicalFrame(t, "conversation/s", "sub", 100)
	opts := baseEncodeOptions(logical)
	opts.MaxPhysicalFrameBytes = 1
	if _, err := EncodeTopicWireFrames(logical, opts); !errors.Is(err, ErrV4FrameEnvelopeTooLarge) {
		t.Fatalf("err = %v, want ErrV4FrameEnvelopeTooLarge", err)
	}
}

func TestEncodeNonPositiveLimit(t *testing.T) {
	logical := sampleLogicalFrame(t, "conversation/s", "sub", 8)
	opts := baseEncodeOptions(logical)
	opts.MaxPhysicalFrameBytes = -5
	if _, err := EncodeTopicWireFrames(logical, opts); !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("err = %v, want protocol error", err)
	}
}

func TestEncodeInvalidJSON(t *testing.T) {
	opts := baseEncodeOptions(nil)
	if _, err := EncodeTopicWireFrames([]byte("not json"), opts); !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("err = %v, want protocol error", err)
	}
}

func TestEncodeFragmentCountExceeded(t *testing.T) {
	logical := sampleLogicalFrame(t, "conversation/s", "sub", 6000)
	opts := baseEncodeOptions(logical)
	checksum := &TopicWireChecksum{Algorithm: "crc32", Value: CRC32WireHex(logical)}
	// 把物理上限设在"chunk=1 的最坏信封"上，强制 chunk∈[1,3]，使分片数超过 1024。
	probe := makeFragment(opts, len(logical)-1, len(logical), len(logical), checksum, "AAAA")
	opts.MaxPhysicalFrameBytes = jsonWireMeasure(probe)
	if _, err := EncodeTopicWireFrames(logical, opts); !errors.Is(err, ErrV4FrameFragmentCountExceeded) {
		t.Fatalf("err = %v, want ErrV4FrameFragmentCountExceeded", err)
	}
}
