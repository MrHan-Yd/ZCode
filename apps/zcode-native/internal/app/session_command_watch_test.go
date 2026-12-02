package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakeProjectionSource struct {
	mu             sync.Mutex
	stream         *fakeEventStream
	logical        []byte
	subscribeCalls int
	unsubscribes   int
}

func (f *fakeProjectionSource) Subscribe(context.Context, contracts.AttachmentTarget) (string, error) {
	f.mu.Lock()
	f.subscribeCalls++
	f.mu.Unlock()
	return "sub-1", nil
}

func (f *fakeProjectionSource) Frames(context.Context, contracts.AttachmentTarget) (ports.EventStream, error) {
	return f.stream, nil
}

func (f *fakeProjectionSource) Unsubscribe(context.Context, contracts.AttachmentTarget, string) error {
	f.mu.Lock()
	f.unsubscribes++
	f.mu.Unlock()
	return nil
}

func (f *fakeProjectionSource) DecodeFrame([]byte, string) ([]byte, error) {
	return f.logical, nil
}

func TestWatchSessionIngestsProjection(t *testing.T) {
	frame := `{"topic":"conversation/s1","subscriptionId":"sub-1","fromSeq":0,"toSeq":4,"sentAt":1,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1","seq":4,"revision":3,
		"control":{"canStop":false},"inputRouting":{"mode":"enqueue"},"config":{"followupMode":"queue"},
		"queue":{"items":[],"autoDrain":false},"rows":{"window":[]}}}}`
	source := &fakeProjectionSource{stream: &fakeEventStream{events: make(chan ports.Event, 4)}, logical: []byte(frame)}
	controller := newTestController(nil, nil)
	controller.SetProjectionSource(source)
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	if err := controller.WatchSession(context.Background(), target); err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	source.stream.events <- ports.Event{Channel: "zcode-agent", Event: "onDynamicConversationFrame", Data: []byte(`{}`)}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if state, ok := controller.SessionState("s1"); ok && state.Revision == 3 {
			if state.Routing != contracts.RoutingEnqueue {
				t.Fatalf("投影字段错误: %+v", state)
			}
			controller.Close()
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	controller.Close()
	t.Fatal("订阅帧未摄入会话状态")
}

func TestWatchSessionRequiresSource(t *testing.T) {
	controller := newTestController(nil, nil)
	if err := controller.WatchSession(context.Background(), contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}); err != nil {
		t.Fatalf("无订阅端口应静默降级: %v", err)
	}
}
