package contracts

import (
	"encoding/json"
	"testing"
)

func TestBrowserViewportClampAndValidate(t *testing.T) {
	viewport := BrowserViewport{Width: 100, Height: 100}.Clamp()
	if viewport.Width != BrowserMinViewportWidth || viewport.Height != BrowserMinViewportHeight || viewport.DPR != 1 {
		t.Fatalf("clamp = %#v", viewport)
	}
	if err := (BrowserViewport{Width: 800, Height: 600, DPR: 1.5}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (BrowserViewport{Width: 800, Height: 600, DPR: 3}).Validate(); err == nil {
		t.Fatal("DPR > 2 accepted")
	}
	if got := (BrowserViewport{}).Clamp(); got != DefaultAgentViewport() {
		t.Fatalf("zero viewport = %#v", got)
	}
}

func TestDecodeBrowserCommand(t *testing.T) {
	command, err := DecodeBrowserCommand(json.RawMessage(`{"method":"click","ref":"e1","tabId":"t1"}`))
	if err != nil || command.Method != "click" || command.TabID() != "t1" || !command.NeedsTab() {
		t.Fatalf("decode = %#v %v", command, err)
	}
	if _, err := DecodeBrowserCommand(json.RawMessage(`{"method":"unknown"}`)); err == nil {
		t.Fatal("unknown method accepted")
	}
	if _, err := DecodeBrowserCommand(json.RawMessage(`{"tabId":"t1"}`)); err == nil {
		t.Fatal("missing method accepted")
	}
	if _, err := DecodeBrowserCommand(json.RawMessage(`[]`)); err == nil {
		t.Fatal("array accepted")
	}
}

func TestBrowserInputValidation(t *testing.T) {
	if err := ValidateBrowserInputs([]BrowserInputEvent{
		{Type: BrowserInputPointerDown, X: 10, Y: 20, Button: 0, Clicks: 1},
		{Type: BrowserInputScroll, DX: 0, DY: 120, Precise: false},
		{Type: BrowserInputKeyDown, Key: "a", Code: "KeyA"},
		{Type: BrowserInputText, Text: "中"},
		{Type: BrowserInputCompose, Text: "zh", Caret: 2},
	}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateBrowserInputs([]BrowserInputEvent{{Type: BrowserInputText}}); err == nil {
		t.Fatal("empty text accepted")
	}
	if err := ValidateBrowserInputs([]BrowserInputEvent{{Type: BrowserInputPointerDown, Button: 5}}); err == nil {
		t.Fatal("bad button accepted")
	}
	if err := ValidateBrowserInputs([]BrowserInputEvent{{Type: BrowserInputKeyDown}}); err == nil {
		t.Fatal("key without key/code accepted")
	}
}

func TestBrowserResultShape(t *testing.T) {
	meta := NewBrowserMeta("browser", 3, nil)
	if meta.OpenTabIDs == nil || meta.BackendType != "cdp" || !meta.BrowserUse {
		t.Fatalf("meta = %#v", meta)
	}
	result := BrowserCommandResult{OK: true, Dialog: json.RawMessage("null"), ElapsedMs: 1, Meta: meta}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, exists := decoded["dialog"]; !exists {
		t.Fatalf("dialog null omitted: %s", raw)
	}
	if ids, _ := decoded["meta"].(map[string]any)["openTabIds"].([]any); ids == nil {
		t.Fatalf("openTabIds null: %s", raw)
	}
}
