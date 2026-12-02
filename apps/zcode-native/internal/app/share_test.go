package app

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakeShareStream struct {
	events chan ports.Event
	closed bool
	mu     sync.Mutex
}

func newFakeShareStream(events ...ports.Event) *fakeShareStream {
	stream := &fakeShareStream{events: make(chan ports.Event, len(events)+1)}
	for _, event := range events {
		stream.events <- event
	}
	return stream
}

func (s *fakeShareStream) Events() <-chan ports.Event { return s.events }
func (s *fakeShareStream) Err() error                 { return nil }
func (s *fakeShareStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		close(s.events)
	}
	return nil
}

type fakeShareGateway struct {
	mu            sync.Mutex
	capabilities  contracts.ShareCapabilities
	preflight     contracts.SharePreflight
	record        contracts.ShareRecord
	publishErr    error
	importResult  contracts.ShareImportResult
	importErr     error
	publishCalls  int
	importCalls   int
	publishGate   chan struct{}
	progressEvent []ports.Event
}

func (f *fakeShareGateway) GetCapabilities(context.Context) (contracts.ShareCapabilities, error) {
	return f.capabilities, nil
}

func (f *fakeShareGateway) Preflight(context.Context, contracts.PreflightParams) (contracts.SharePreflight, error) {
	return f.preflight, nil
}

func (f *fakeShareGateway) Publish(context.Context, contracts.PublishParams, string) (contracts.ShareRecord, error) {
	f.mu.Lock()
	f.publishCalls++
	gate := f.publishGate
	err := f.publishErr
	record := f.record
	f.mu.Unlock()
	if gate != nil {
		<-gate
	}
	if err != nil {
		return contracts.ShareRecord{}, err
	}
	return record, nil
}

func (f *fakeShareGateway) ImportShare(context.Context, contracts.ImportParams, string) (contracts.ShareImportResult, error) {
	f.mu.Lock()
	f.importCalls++
	err := f.importErr
	result := f.importResult
	f.mu.Unlock()
	if err != nil {
		return contracts.ShareImportResult{}, err
	}
	return result, nil
}

func (f *fakeShareGateway) GetPreview(context.Context, string) (contracts.SharePreview, error) {
	return contracts.SharePreview{}, nil
}

func (f *fakeShareGateway) GetImportedConversation(context.Context, string, string) (*contracts.ImportedShareConversation, error) {
	return nil, nil
}

func (f *fakeShareGateway) ListenPublishProgress(context.Context, string) (ports.EventStream, error) {
	return newFakeShareStream(f.progressEvent...), nil
}

func (f *fakeShareGateway) ListenImportProgress(context.Context, string) (ports.EventStream, error) {
	return newFakeShareStream(), nil
}

func publishParams(requestID string) contracts.PublishParams {
	return contracts.PublishParams{
		Target: contracts.ShareWorkspaceTarget{
			WorkspacePath: "/w", SessionID: "s1",
		},
		Title: "分享", AccessMode: contracts.ShareAccessPublicReadonly,
		Selection:       contracts.NewShareSelectionAll(),
		ClientRequestID: requestID, DisclosureAcceptedAt: 1, Locale: "zh-CN",
	}
}

func TestShareControllerPublishSuccessAndProgress(t *testing.T) {
	progress := ports.Event{Data: json.RawMessage(
		`{"operationId":"op","phase":"uploading","completedArtifacts":1,"totalArtifacts":2}`)}
	gateway := &fakeShareGateway{
		record: contracts.ShareRecord{
			ShareCode: "abc", ShareURL: "https://z.ai/cn/share/abc",
			AccessMode: contracts.ShareAccessPublicReadonly,
		},
		progressEvent: []ports.Event{progress},
	}
	controller := NewShareController(gateway, nil)
	record, err := controller.Publish(context.Background(), publishParams("req-1"))
	if err != nil || record.ShareCode != "abc" {
		t.Fatalf("发布失败: %+v %v", record, err)
	}
	state := controller.State()
	if state.Record == nil || state.Record.ShareURL != record.ShareURL || state.Failure != nil {
		t.Fatalf("发布状态错误: %+v", state)
	}
}

func TestShareControllerPublishFailureKeepsRequestID(t *testing.T) {
	gateway := &fakeShareGateway{
		publishErr: contracts.NewServiceError(0, "publish failed", json.RawMessage(
			`{"message":"publish failed","details":{"requestId":"req-9","reasonCode":"running_turn"}}`)),
	}
	controller := NewShareController(gateway, nil)
	if _, err := controller.Publish(context.Background(), publishParams("req-2")); err == nil {
		t.Fatalf("失败发布应返回错误")
	}
	state := controller.State()
	if state.Record != nil || state.Failure == nil || state.Failure.RequestID != "req-9" {
		t.Fatalf("失败状态错误: %+v", state)
	}
}

func TestShareControllerImportReusesResult(t *testing.T) {
	gateway := &fakeShareGateway{importResult: contracts.ShareImportResult{
		WorkspacePath: "/w", SessionID: "share-import-1", ContextID: "ctx-1",
		ShareURL: "https://z.ai/cn/share/x", Title: "导入", Reused: true,
	}}
	controller := NewShareController(gateway, nil)
	result, err := controller.Import(context.Background(), contracts.ImportParams{
		ShareCode: "x", ClientRequestID: "req-3",
	})
	if err != nil || !result.Reused || result.SessionID != "share-import-1" {
		t.Fatalf("导入失败: %+v %v", result, err)
	}
	if gateway.importCalls != 1 {
		t.Fatalf("导入应只调用一次: %d", gateway.importCalls)
	}
}
