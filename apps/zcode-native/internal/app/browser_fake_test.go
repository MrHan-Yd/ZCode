package app

import (
	"context"
	"encoding/json"
	"sync"

	"zcode-native/internal/contracts"
)

// fakeBrowserEngine 只实现测试需要的页面行为；其余方法保持空实现。
type fakeBrowserEngine struct {
	mu        sync.Mutex
	handler   func(contracts.BrowserEvent)
	opened    map[string]contracts.BrowserPageState
	actions   []json.RawMessage
	inputs    []contracts.BrowserInputEvent
	viewports map[string]contracts.BrowserViewport
	frames    []string
	viewport  contracts.BrowserViewport
}

func newFakeBrowserEngine() *fakeBrowserEngine {
	return &fakeBrowserEngine{
		opened:    map[string]contracts.BrowserPageState{},
		viewports: map[string]contracts.BrowserViewport{},
	}
}

func (f *fakeBrowserEngine) OpenTab(_ context.Context, tabID, url string, viewport contracts.BrowserViewport) (contracts.BrowserPageState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	state := contracts.BrowserPageState{URL: urlOrBlank(url), Title: "新标签页", ViewportWidth: viewport.Width, ViewportHeight: viewport.Height}
	f.opened[tabID] = state
	f.viewports[tabID] = viewport
	return state, nil
}

func urlOrBlank(url string) string {
	if url == "" {
		return "about:blank"
	}
	return url
}

func (f *fakeBrowserEngine) CloseTab(_ context.Context, tabID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.opened, tabID)
	return nil
}

func (f *fakeBrowserEngine) AdoptPopup(context.Context, string, string) (contracts.BrowserPageState, error) {
	return contracts.BrowserPageState{URL: "about:blank"}, nil
}

func (f *fakeBrowserEngine) ClosePopup(context.Context, string) error { return nil }

func (f *fakeBrowserEngine) Navigate(_ context.Context, tabID, url string) (contracts.BrowserPageState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	state := contracts.BrowserPageState{URL: url, Title: "页面", CanGoBack: true}
	f.opened[tabID] = state
	return state, nil
}

func (f *fakeBrowserEngine) History(_ context.Context, tabID, action string) (contracts.BrowserPageState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	state := f.opened[tabID]
	state.CanGoBack = action != "back"
	return state, nil
}

func (f *fakeBrowserEngine) State(_ context.Context, tabID string) (contracts.BrowserPageState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.opened[tabID], nil
}

func (f *fakeBrowserEngine) SetViewport(_ context.Context, tabID string, viewport contracts.BrowserViewport) (contracts.BrowserViewport, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.viewports[tabID] = viewport
	f.viewport = viewport
	return viewport, nil
}

func (f *fakeBrowserEngine) Input(_ context.Context, _ string, events []contracts.BrowserInputEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inputs = append(f.inputs, events...)
	return nil
}

func (f *fakeBrowserEngine) StartFrames(_ context.Context, tabID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.frames = append(f.frames, tabID)
	return nil
}

func (f *fakeBrowserEngine) StopFrames(context.Context, string) error { return nil }

func (f *fakeBrowserEngine) Screenshot(context.Context, string, json.RawMessage) ([]byte, error) {
	return []byte("png"), nil
}

func (f *fakeBrowserEngine) Snapshot(context.Context, string, json.RawMessage) (json.RawMessage, error) {
	return json.RawMessage(`{"url":"https://example.com","title":"t","elements":[],"truncated":false}`), nil
}

func (f *fakeBrowserEngine) ElementInfo(context.Context, string, float64, float64) (json.RawMessage, error) {
	return json.RawMessage(`{"ref":"e1","tag":"button","selector":"button","xpath":"/button[1]","rect":{"x":0,"y":0,"width":10,"height":10},"inViewport":true}`), nil
}

func (f *fakeBrowserEngine) Act(_ context.Context, _ string, action json.RawMessage, _ int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actions = append(f.actions, action)
	return nil
}

func (f *fakeBrowserEngine) Evaluate(context.Context, string, string) (json.RawMessage, error) {
	return json.RawMessage(`"ok"`), nil
}

func (f *fakeBrowserEngine) Playwright(context.Context, string, json.RawMessage, int) (contracts.BrowserPlaywrightResult, error) {
	return contracts.BrowserPlaywrightResult{Value: json.RawMessage(`{"url":"https://example.com"}`)}, nil
}

func (f *fakeBrowserEngine) WaitTimeout(context.Context, string, int) error { return nil }

func (f *fakeBrowserEngine) Highlight(context.Context, string, string, int) error { return nil }

func (f *fakeBrowserEngine) WaitFor(context.Context, string, json.RawMessage) error { return nil }

func (f *fakeBrowserEngine) GetDialog(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage("null"), nil
}

func (f *fakeBrowserEngine) HandleDialog(context.Context, string, bool, string) error { return nil }

func (f *fakeBrowserEngine) Downloads(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage("[]"), nil
}

func (f *fakeBrowserEngine) Capabilities(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"id":"fake","generation":1,"type":"cdp","capabilities":{"tab":[]}}`), nil
}

func (f *fakeBrowserEngine) SetEventHandler(handler func(contracts.BrowserEvent)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.handler = handler
}

func (f *fakeBrowserEngine) Generation() uint64 { return 1 }

func (f *fakeBrowserEngine) Close() {}

func (f *fakeBrowserEngine) emit(event contracts.BrowserEvent) {
	f.mu.Lock()
	handler := f.handler
	f.mu.Unlock()
	if handler != nil {
		handler(event)
	}
}

func (f *fakeBrowserEngine) ClearCache(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"success":true}`), nil
}

func (f *fakeBrowserEngine) ClearAll(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"success":true}`), nil
}

func (f *fakeBrowserEngine) SetCertMode(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`{"success":true}`), nil
}

func (f *fakeBrowserEngine) ImportChromeData(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"success":true,"cookies":{"imported":1,"skipped":0,"failed":0},"localStorage":{"originsImported":0,"entriesImported":0,"originsSkipped":0,"originsFailed":0}}`), nil
}

func (f *fakeBrowserEngine) RecordStart(context.Context, string, json.RawMessage) (json.RawMessage, error) {
	return json.RawMessage(`{"id":"rec","status":"running","phase":"capturing","progress":0,"startedAt":0,"updatedAt":0}`), nil
}

func (f *fakeBrowserEngine) RecordStatus(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`{"id":"rec","status":"completed","phase":"completed","progress":1,"startedAt":0,"updatedAt":0,"artifact":{"path":"C:/tmp/rec.webm","mimeType":"video/webm","width":640,"height":480,"fps":25,"durationMs":1000,"frameCount":25}}`), nil
}

func (f *fakeBrowserEngine) RecordCancel(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`{"id":"rec","status":"cancelled","phase":"cancelled","progress":0,"startedAt":0,"updatedAt":0}`), nil
}
