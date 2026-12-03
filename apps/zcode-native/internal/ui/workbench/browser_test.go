package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

func TestBrowserKeyMapping(t *testing.T) {
	cases := []struct {
		key  ui.Key
		want string
		code string
	}{
		{ui.KeyEnter, "Enter", "Enter"},
		{ui.KeyA, "a", "KeyA"},
		{ui.KeyZ, "z", "KeyZ"},
		{ui.Key0, "0", "Digit0"},
		{ui.KeyLeft, "ArrowLeft", "ArrowLeft"},
		{ui.KeyF5, "F5", "F5"},
		{ui.KeySlash, "/", "Slash"},
	}
	for _, test := range cases {
		key, code, _ := browserKey(test.key)
		if key != test.want || code != test.code {
			t.Fatalf("browserKey(%v) = %q/%q", test.key, key, code)
		}
	}
}

func TestBrowserInputBatchGeometry(t *testing.T) {
	geom := browserSurfaceGeom{surfaceW: 400, surfaceH: 300, displayW: 200, displayH: 150, cssW: 800, cssH: 600}
	events, ok := browserInputBatch(ui.InputEvent{Kind: ui.InputPointerDown, X: 100, Y: 75, Button: 0, Clicks: 1, Mods: ui.Ctrl | ui.Shift}, geom)
	if !ok || len(events) != 1 {
		t.Fatalf("events = %#v", events)
	}
	event := events[0]
	if event.Type != contracts.BrowserInputPointerDown || event.X != 400 || event.Y != 300 {
		t.Fatalf("pointer = %#v", event)
	}
	if len(event.Mods) != 2 || event.Mods[0] != contracts.BrowserModifierControl || event.Mods[1] != contracts.BrowserModifierShift {
		t.Fatalf("mods = %#v", event.Mods)
	}

	scrolls, ok := browserInputBatch(ui.InputEvent{Kind: ui.InputScroll, X: 10, Y: 10, DX: 5, DY: 10}, geom)
	if !ok || scrolls[0].DX != 20 || scrolls[0].DY != 40 {
		t.Fatalf("scroll = %#v", scrolls)
	}

	text, ok := browserInputBatch(ui.InputEvent{Kind: ui.InputText, Text: "中"}, geom)
	if !ok || text[0].Text != "中" {
		t.Fatalf("text = %#v", text)
	}

	compose, ok := browserInputBatch(ui.InputEvent{Kind: ui.InputCompose, Text: "zh", Caret: 1}, geom)
	if !ok || compose[0].Text != "zh" || compose[0].Caret != 1 {
		t.Fatalf("compose = %#v", compose)
	}

	if _, ok := browserInputBatch(ui.InputEvent{Kind: ui.InputSelect}, geom); ok {
		t.Fatal("select event forwarded")
	}
}

func TestBrowserAddressHelpers(t *testing.T) {
	if got := normalizeBrowserAddress(" example.com "); got != "https://example.com" {
		t.Fatalf("normalize = %q", got)
	}
	if got := normalizeBrowserAddress("http://127.0.0.1:1/a"); got != "http://127.0.0.1:1/a" {
		t.Fatalf("keep scheme = %q", got)
	}
	if got := displayBrowserURL("about:blank"); got != "" {
		t.Fatalf("about blank = %q", got)
	}
	if got := displayBrowserURL("https://example.com"); got != "https://example.com" {
		t.Fatalf("display = %q", got)
	}
}
