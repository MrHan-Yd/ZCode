package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"zcode-native/internal/app"
	"zcode-native/internal/platform/browser"
)

// 验证 Go 回环桥 → BrowserController → 内容进程 → Chromium 的完整命令链（Host 除外）。
func TestBrowserBridgeEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node 不可用")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><meta charset="utf-8"><title>E2E</title></head>
<body><button id="go" onclick="document.getElementById('out').textContent='clicked'">Press</button><div id="out"></div></body></html>`))
	}))
	defer server.Close()

	root := t.TempDir()
	engine := browser.NewEngine(browser.Config{
		ProfileDir: root + "/profile", DownloadDir: root + "/downloads", CertMode: "system",
	})
	controller := app.NewBrowserController(engine, "e2e-browser", nil)
	bridge, err := browser.StartBridge(controller)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	defer controller.Close()

	call := func(command string) map[string]any {
		t.Helper()
		envelope, _ := json.Marshal(map[string]any{
			"requestId": "req-" + time.Now().Format("150405.000000"),
			"sessionId": "session-1", "workspaceKey": "ws", "workspacePath": "ws",
			"clientMode": "desktop-continuous", "command": json.RawMessage(command),
		})
		request, _ := http.NewRequest(http.MethodPost, bridgeEndpoint(t, bridge)+"/execute", bytes.NewReader(envelope))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+bridgeToken(t, bridge))
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var payload struct {
			Result map[string]any `json:"result"`
		}
		if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		return payload.Result
	}

	newTab := call(`{"method":"newTab"}`)
	if newTab["ok"] != true {
		t.Fatalf("newTab = %#v", newTab)
	}
	tabID := newTab["tab"].(map[string]any)["tabId"].(string)

	navigate := call(`{"method":"navigate","tabId":"` + tabID + `","url":"` + server.URL + `"}`)
	if navigate["ok"] != true {
		t.Fatalf("navigate = %#v", navigate)
	}
	if state, _ := navigate["state"].(map[string]any); state["title"] != "E2E" {
		t.Fatalf("state = %#v", navigate["state"])
	}
	snapshot := call(`{"method":"snapshot","tabId":"` + tabID + `"}`)
	if !strings.Contains(mustJSON(t, snapshot["snapshot"]), "Press") {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	screenshot := call(`{"method":"screenshot","tabId":"` + tabID + `"}`)
	if image, _ := screenshot["image"].(map[string]any); image["mimeType"] != "image/png" {
		t.Fatalf("screenshot = %#v", screenshot)
	}
	list := call(`{"method":"list"}`)
	if tabs, _ := list["tabs"].([]any); len(tabs) != 1 {
		t.Fatalf("list = %#v", list)
	}
	playwright := call(`{"method":"playwright","tabId":"` + tabID + `","action":{"name":"locator","selector":"button","operation":"innerText"}}`)
	if playwright["ok"] != true || playwright["value"] != "Press" {
		t.Fatalf("playwright = %#v", playwright)
	}
	domSnapshot := call(`{"method":"playwright","tabId":"` + tabID + `","action":{"name":"domSnapshot"}}`)
	if domSnapshot["ok"] != true || domSnapshot["value"] == nil {
		t.Fatalf("domSnapshot = %#v", domSnapshot)
	}
	if wait := call(`{"method":"playwrightWaitForTimeout","tabId":"` + tabID + `","timeoutMs":10}`); wait["ok"] != true {
		t.Fatalf("waitForTimeout = %#v", wait)
	}
	closed := call(`{"method":"close","tabId":"` + tabID + `"}`)
	if closed["ok"] != true {
		t.Fatalf("close = %#v", closed)
	}
}

func bridgeEndpoint(t *testing.T, bridge *browser.Bridge) string {
	t.Helper()
	endpoint, _ := bridge.Endpoint()
	return endpoint
}

func bridgeToken(t *testing.T, bridge *browser.Bridge) string {
	t.Helper()
	_, token := bridge.Endpoint()
	return token
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
