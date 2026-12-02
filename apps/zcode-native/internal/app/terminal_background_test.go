package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

type fakeBackgroundReader struct {
	mu      sync.Mutex
	results []contracts.BackgroundBashResult
	err     error
	calls   int
	gate    chan struct{}
}

func (r *fakeBackgroundReader) BackgroundBashOutput(context.Context, contracts.AttachmentTarget, string) (contracts.BackgroundBashResult, error) {
	r.mu.Lock()
	r.calls++
	index := r.calls - 1
	gate := r.gate
	err := r.err
	results := append([]contracts.BackgroundBashResult(nil), r.results...)
	r.mu.Unlock()
	if gate != nil && index >= 1 {
		<-gate
	}
	if err != nil {
		return contracts.BackgroundBashResult{}, err
	}
	if index >= len(results) {
		index = len(results) - 1
	}
	return results[index], nil
}

func TestBackgroundBashPollingAndFollow(t *testing.T) {
	reader := &fakeBackgroundReader{results: []contracts.BackgroundBashResult{
		{Kind: contracts.BackgroundBashKindOutput, WorkID: "w", Status: contracts.BackgroundBashRunning, Output: "one", OutputPath: "/tmp/out"},
		{Kind: contracts.BackgroundBashKindOutput, WorkID: "w", Status: contracts.BackgroundBashCompleted, Output: "two", OutputPath: "/tmp/out"},
	}}
	controller := NewBackgroundBashController(reader, nil)
	controller.pollInterval = 10 * time.Millisecond
	defer controller.CloseAll()
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s"}
	if !controller.Ensure("tab", "ws", target, "w") {
		t.Fatal("Ensure 失败")
	}
	controller.SetVisible("tab", true)
	waitForTerminal(t, func() bool {
		view := controller.View("tab")
		return view.Display != nil && view.Display.Output == "two" && view.Display.Status == contracts.BackgroundBashCompleted
	})
	reader.mu.Lock()
	calls := reader.calls
	reader.mu.Unlock()
	if calls < 2 {
		t.Fatalf("应轮询到完成，calls=%d", calls)
	}
	controller.SetVisible("tab", false)
	before := controller.View("tab").Display
	if before == nil || before.Output != "two" {
		t.Fatalf("隐藏后仍应保留快照: %+v", before)
	}
}

func TestBackgroundBashPauseResume(t *testing.T) {
	gate := make(chan struct{})
	reader := &fakeBackgroundReader{gate: gate, results: []contracts.BackgroundBashResult{
		{Kind: contracts.BackgroundBashKindOutput, WorkID: "w", Status: contracts.BackgroundBashRunning, Output: "one", OutputPath: "/tmp/out"},
		{Kind: contracts.BackgroundBashKindOutput, WorkID: "w", Status: contracts.BackgroundBashRunning, Output: "two", OutputPath: "/tmp/out"},
	}}
	controller := NewBackgroundBashController(reader, nil)
	controller.pollInterval = 10 * time.Millisecond
	defer controller.CloseAll()
	target := contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s"}
	controller.Ensure("tab", "ws", target, "w")
	controller.SetVisible("tab", true)
	waitForTerminal(t, func() bool {
		view := controller.View("tab")
		return view.Display != nil && view.Display.Output == "one"
	})
	controller.Pause("tab")
	if got := controller.View("tab").Display; got == nil || got.Output != "one" {
		t.Fatalf("暂停后 display=%+v", got)
	}
	close(gate)
	waitForTerminal(t, func() bool {
		view := controller.View("tab")
		return view.Latest != nil && view.Latest.Output == "two"
	})
	if got := controller.View("tab").Display; got == nil || got.Output != "one" {
		t.Fatalf("暂停期间 display 不应变化: %+v", got)
	}
	controller.Resume("tab")
	waitForTerminal(t, func() bool {
		view := controller.View("tab")
		return view.Following && view.Display != nil && view.Display.Output == "two"
	})
}
