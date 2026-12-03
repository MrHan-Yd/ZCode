package browser

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func TestBrowserEngineRealChromium(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node 不可用")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/second" {
			_, _ = w.Write([]byte("<!doctype html><title>Second</title><p>second</p>"))
			return
		}
		_, _ = w.Write([]byte(`<!doctype html><html><head><meta charset="utf-8"><title>Browser Test</title></head><body>
<button id="go" onclick="document.getElementById('out').textContent='clicked'">Press</button>
<input id="name" aria-label="name">
<div id="out"></div></body></html>`))
	}))
	defer server.Close()

	profile := t.TempDir()
	engine := NewEngine(Config{ProfileDir: profile + "/profile", DownloadDir: profile + "/downloads", CertMode: "system"})
	defer engine.Close()
	events := make(chan contracts.BrowserEvent, 64)
	engine.SetEventHandler(func(event contracts.BrowserEvent) {
		select {
		case events <- event:
		default:
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	state, err := engine.OpenTab(ctx, "tab-1", server.URL, contracts.BrowserViewport{Width: 640, Height: 480, DPR: 1})
	if err != nil {
		if errors.Is(err, ports.ErrBrowserEngineUnavailable) || ErrorCode(err) == contracts.BrowserErrorBackendUnavailable {
			t.Skipf("浏览器内容引擎或 Chromium 不可用: %v", err)
		}
		t.Fatal(err)
	}
	if strings.TrimSuffix(state.URL, "/") != strings.TrimSuffix(server.URL, "/") {
		t.Fatalf("open state = %#v", state)
	}
	snapshot, err := engine.Snapshot(ctx, "tab-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(snapshot), "Press") || !strings.Contains(string(snapshot), `"ref"`) {
		t.Fatalf("snapshot = %s", snapshot)
	}
	if err := engine.Act(ctx, "tab-1", []byte(`{"type":"click","ref":"e1"}`), 5000); err != nil {
		t.Fatal(err)
	}
	value, err := engine.Evaluate(ctx, "tab-1", "document.getElementById('out').textContent")
	if err != nil || string(value) != `"clicked"` {
		t.Fatalf("evaluate = %s %v", value, err)
	}
	if err := engine.StartFrames(ctx, "tab-1"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(20 * time.Second)
	for {
		select {
		case event := <-events:
			if event.Kind == contracts.BrowserEventFrame && event.Frame != nil {
				if event.Frame.Width <= 0 || len(event.Frame.JPEG) == 0 {
					t.Fatalf("empty frame = %#v", event.Frame)
				}
				goto frameOK
			}
		case <-deadline:
			t.Fatal("未收到帧")
		}
	}
frameOK:
	if _, err := engine.Navigate(ctx, "tab-1", server.URL+"/second"); err != nil {
		t.Fatal(err)
	}
	if after, _ := engine.State(ctx, "tab-1"); after.Title != "Second" {
		t.Fatalf("second title = %q", after.Title)
	}

	var coded ports.BrowserCodeError
	_, err = engine.Navigate(ctx, "tab-1", "file:///C:/Windows/win.ini")
	if err == nil || !errors.As(err, &coded) || coded.BrowserCode() != "navigation_blocked" {
		t.Fatalf("file navigation = %v", err)
	}
}
