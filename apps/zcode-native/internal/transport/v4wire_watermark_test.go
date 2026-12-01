package transport

import (
	"errors"
	"testing"

	"zcode-native/internal/contracts"
)

func TestWatermarkContiguousApply(t *testing.T) {
	current := Watermark{LogEpoch: "e1", Seq: 5, Generation: 2}
	result, err := EvaluateFrame(current, "e1", 2, 5, 8)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if result.Decision != FrameApply || result.Watermark.Seq != 8 {
		t.Fatalf("result = %+v, want apply seq 8", result)
	}
}

func TestWatermarkDuplicateIgnore(t *testing.T) {
	current := Watermark{LogEpoch: "e1", Seq: 5, Generation: 2}
	result, _ := EvaluateFrame(current, "e1", 2, 3, 5)
	if result.Decision != FrameIgnore || result.Watermark != current {
		t.Fatalf("result = %+v, want ignore unchanged", result)
	}
}

func TestWatermarkGapResync(t *testing.T) {
	current := Watermark{LogEpoch: "e1", Seq: 5, Generation: 2}
	result, _ := EvaluateFrame(current, "e1", 2, 6, 8)
	if result.Decision != FrameResync || result.Reason != "gap" {
		t.Fatalf("result = %+v, want gap resync", result)
	}
}

func TestWatermarkSnapshotApply(t *testing.T) {
	current := Watermark{LogEpoch: "e1", Seq: 5, Generation: 2}
	result, _ := EvaluateFrame(current, "e1", 2, 0, 12)
	if result.Decision != FrameApply || result.Watermark.Seq != 12 {
		t.Fatalf("result = %+v, want snapshot apply seq 12", result)
	}
}

func TestWatermarkEpochChangeResync(t *testing.T) {
	current := Watermark{LogEpoch: "e1", Seq: 5, Generation: 2}
	result, _ := EvaluateFrame(current, "e2", 2, 5, 8)
	if result.Decision != FrameResync {
		t.Fatalf("result = %+v, want resync on epoch change", result)
	}
}

func TestWatermarkGenerationChangeResync(t *testing.T) {
	current := Watermark{LogEpoch: "e1", Seq: 5, Generation: 2}
	result, _ := EvaluateFrame(current, "e1", 3, 5, 8)
	if result.Decision != FrameResync {
		t.Fatalf("result = %+v, want resync on generation change", result)
	}
}

func TestWatermarkOverlapResync(t *testing.T) {
	current := Watermark{LogEpoch: "e1", Seq: 5, Generation: 2}
	result, _ := EvaluateFrame(current, "e1", 2, 3, 8)
	if result.Decision != FrameResync || result.Reason != "overlap" {
		t.Fatalf("result = %+v, want overlap resync", result)
	}
}

func TestWatermarkInvalidRange(t *testing.T) {
	current := Watermark{LogEpoch: "e1", Seq: 5, Generation: 2}
	if _, err := EvaluateFrame(current, "e1", 2, 7, 6); !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("inverted range err = %v, want protocol error", err)
	}
	if _, err := EvaluateFrame(current, "e1", 2, -1, 3); !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("negative range err = %v, want protocol error", err)
	}
}
