package transport

import "testing"

func wireFrameStub(id string) *TopicWireFrame {
	return &TopicWireFrame{WireVersion: 3, Kind: WireKindComplete, LogicalFrameID: id}
}

func TestBarrierBuffersUntilActivate(t *testing.T) {
	barrier := NewSubscribeBarrier()
	if barrier.Phase() != BarrierWaiting {
		t.Fatalf("phase = %v, want waiting", barrier.Phase())
	}
	first, second := wireFrameStub("f1"), wireFrameStub("f2")
	if barrier.Offer(first) || barrier.Offer(second) {
		t.Fatal("frames before ACK must be buffered, not delivered")
	}
	if barrier.BufferedCount() != 2 {
		t.Fatalf("buffered = %d, want 2", barrier.BufferedCount())
	}
	released := barrier.Activate()
	if len(released) != 2 || released[0] != first || released[1] != second {
		t.Fatalf("released = %v, want [f1 f2] in order", released)
	}
	if barrier.Phase() != BarrierActive {
		t.Fatalf("phase = %v, want active", barrier.Phase())
	}
	if again := barrier.Activate(); again != nil {
		t.Fatalf("redundant activate = %v, want nil", again)
	}
	if !barrier.Offer(wireFrameStub("f3")) {
		t.Fatal("active barrier must deliver new frames immediately")
	}
}

func TestBarrierUnsubscribeDrops(t *testing.T) {
	barrier := NewSubscribeBarrier()
	barrier.Offer(wireFrameStub("f1"))
	if barrier.Unsubscribe() {
		t.Fatal("waiting barrier should not report was-active")
	}
	if barrier.Phase() != BarrierClosed {
		t.Fatalf("phase = %v, want closed", barrier.Phase())
	}
	if barrier.Offer(wireFrameStub("f2")) {
		t.Fatal("closed barrier must drop frames")
	}
	if barrier.Activate() != nil {
		t.Fatal("closed barrier must not release buffered frames")
	}
	if barrier.BufferedCount() != 0 {
		t.Fatalf("buffered = %d, want 0", barrier.BufferedCount())
	}
}

func TestBarrierUnsubscribeReportsActive(t *testing.T) {
	barrier := NewSubscribeBarrier()
	barrier.Activate()
	if !barrier.Unsubscribe() {
		t.Fatal("Unsubscribe should report was-active")
	}
	if barrier.Unsubscribe() {
		t.Fatal("second Unsubscribe should report not-active")
	}
}
