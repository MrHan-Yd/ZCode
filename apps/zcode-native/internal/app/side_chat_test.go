package app

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"zcode-native/internal/contracts"
)

type fakeSideChatGateway struct {
	mu      sync.Mutex
	calls   int
	nextID  int
	gate    chan struct{}
	entered chan struct{}
}

func (f *fakeSideChatGateway) SubmitCommand(_ context.Context, _ contracts.AttachmentTarget, envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
	f.mu.Lock()
	f.calls++
	childID := fmt.Sprintf("child-%d", f.nextID)
	f.nextID++
	gate := f.gate
	entered := f.entered
	f.mu.Unlock()
	if entered != nil {
		select {
		case entered <- struct{}{}:
		default:
		}
	}
	if gate != nil {
		<-gate
	}
	return contracts.CommandAck{
		CommandID: envelope.CommandID,
		Status:    contracts.AckAccepted,
		Result: &contracts.CommandResult{
			Type: "createSelectionSideSession", SessionID: childID,
		},
	}, nil
}

func (f *fakeSideChatGateway) QueryCommands(context.Context, contracts.AttachmentTarget, contracts.CommandsQueryParams) (contracts.CommandsQueryResult, error) {
	return contracts.CommandsQueryResult{}, nil
}

func (f *fakeSideChatGateway) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func sideChatRequest() SideChatRequest {
	return SideChatRequest{
		Target:          contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "parent-1"},
		ParentSessionID: "parent-1",
		WorkspaceKey:    "/w",
		OwnerTaskID:     "parent-1",
	}
}

func TestSideChatCreatesNewChildAfterPendingReleased(t *testing.T) {
	gateway := &fakeSideChatGateway{}
	commands := NewSessionCommandController(gateway, nil, nil)
	layout := NewLayoutController(nil, nil)
	drafts := NewDraftController(nil, nil)
	controller := NewSideChatController(commands, layout, drafts, nil)

	first, err := controller.Open(context.Background(), sideChatRequest())
	if err != nil || !first.Created || first.SessionID != "child-0" {
		t.Fatalf("首次创建失败: %+v %v", first, err)
	}
	state := layout.SidePane("/w")
	if state == nil || len(state.Tabs) != 1 || state.Tabs[0].SessionID != "child-0" ||
		state.Tabs[0].ParentSessionID != "parent-1" {
		t.Fatalf("侧聊标签未绑定: %+v", state)
	}
	second, err := controller.Open(context.Background(), sideChatRequest())
	if err != nil || second.SessionID != "child-1" || gateway.callCount() != 2 {
		t.Fatalf("完成后应创建新 child: %+v %v calls=%d", second, err, gateway.callCount())
	}
}

func TestSideChatDedupesOnlyInFlight(t *testing.T) {
	gateway := &fakeSideChatGateway{gate: make(chan struct{}), entered: make(chan struct{}, 2)}
	commands := NewSessionCommandController(gateway, nil, nil)
	controller := NewSideChatController(commands, NewLayoutController(nil, nil), NewDraftController(nil, nil), nil)
	waited := make(chan struct{}, 1)
	controller.onWait = func() {
		select {
		case waited <- struct{}{}:
		default:
		}
	}

	results := make(chan SideChatResult, 2)
	errs := make(chan error, 2)
	go func() {
		result, err := controller.Open(context.Background(), sideChatRequest())
		results <- result
		errs <- err
	}()
	<-gateway.entered
	go func() {
		result, err := controller.Open(context.Background(), sideChatRequest())
		results <- result
		errs <- err
	}()
	<-waited
	close(gateway.gate)
	first := <-results
	second := <-results
	if err := <-errs; err != nil {
		t.Fatalf("并发创建失败: %v", err)
	}
	if err := <-errs; err != nil {
		t.Fatalf("并发创建失败: %v", err)
	}
	if gateway.callCount() != 1 {
		t.Fatalf("pending 期间只应创建一次: %d", gateway.callCount())
	}
	if first.SessionID != second.SessionID {
		t.Fatalf("并发调用应返回同一 child: %q vs %q", first.SessionID, second.SessionID)
	}
}
