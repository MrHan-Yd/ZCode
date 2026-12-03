package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

type fakeBridgeHandler struct {
	executed json.RawMessage
}

func (f *fakeBridgeHandler) ListBrowserBackends(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"browsers":[]}`), nil
}

func (f *fakeBridgeHandler) ExecuteBrowserCommand(_ context.Context, request json.RawMessage) (json.RawMessage, error) {
	f.executed = request
	return json.RawMessage(`{"ok":true,"elapsedMs":1}`), nil
}

func TestBridgeAuthListAndExecute(t *testing.T) {
	handler := &fakeBridgeHandler{}
	bridge, err := StartBridge(handler)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	endpoint, token := bridge.Endpoint()

	post := func(path, auth string, body string) (int, map[string]any) {
		request, err := http.NewRequest(http.MethodPost, endpoint+path, bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		if auth != "" {
			request.Header.Set("Authorization", auth)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var payload map[string]any
		_ = json.NewDecoder(response.Body).Decode(&payload)
		return response.StatusCode, payload
	}

	if status, _ := post("/list", "", `{}`); status != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", status)
	}
	if status, _ := post("/list", "Bearer wrong", `{}`); status != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d", status)
	}
	status, payload := post("/list", "Bearer "+token, `{}`)
	if status != http.StatusOK {
		t.Fatalf("list status = %d %#v", status, payload)
	}
	if result, _ := payload["result"].(map[string]any); result == nil || result["browsers"] == nil {
		t.Fatalf("list payload = %#v", payload)
	}
	status, payload = post("/execute", "Bearer "+token, `{"requestId":"r1","command":{"method":"list"}}`)
	if status != http.StatusOK || payload["result"].(map[string]any)["ok"] != true {
		t.Fatalf("execute = %d %#v", status, payload)
	}
	if len(handler.executed) == 0 {
		t.Fatal("execute not forwarded")
	}
	if status, _ := post("/execute", "Bearer "+token, `not json`); status != http.StatusBadRequest {
		t.Fatalf("invalid json status = %d", status)
	}
}
