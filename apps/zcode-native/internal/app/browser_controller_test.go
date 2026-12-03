package app

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"zcode-native/internal/contracts"
)

func newTestBrowser(t *testing.T) (*BrowserController, *fakeBrowserEngine) {
	t.Helper()
	engine := newFakeBrowserEngine()
	return NewBrowserController(engine, "test-browser", nil), engine
}

func testScope() BrowserTabScope {
	return BrowserTabScope{
		WorkspaceKey: "F:/ws", WorkspacePath: "F:/ws", WorkspaceIdentity: "ws-id",
		SessionID: "session-1", ClientMode: "desktop-continuous",
	}
}

var browserRequestSeq int

func executeAgent(t *testing.T, controller *BrowserController, scope BrowserTabScope, command string) map[string]any {
	t.Helper()
	browserRequestSeq++
	var parsed map[string]any
	if err := json.Unmarshal([]byte(command), &parsed); err != nil {
		t.Fatalf("bad command: %v", err)
	}
	envelope, err := json.Marshal(map[string]any{
		"requestId": fmt.Sprintf("req-%d", browserRequestSeq), "sessionId": scope.SessionID,
		"workspaceKey": scope.WorkspaceKey, "workspacePath": scope.WorkspacePath,
		"workspaceIdentity": scope.WorkspaceIdentity, "clientMode": scope.ClientMode,
		"command": parsed,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := controller.ExecuteBrowserCommand(context.Background(), envelope)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("bad result: %v", err)
	}
	return result
}

func TestBrowserClaimSnapshotActionAndRelease(t *testing.T) {
	controller, engine := newTestBrowser(t)
	scope := testScope()
	tabID, err := controller.OpenHumanTab(context.Background(), scope, "https://example.com", DefaultBrowserViewportPreference())
	if err != nil {
		t.Fatal(err)
	}

	userTabs := executeAgent(t, controller, scope, `{"method":"listUserTabs"}`)
	if tabs, _ := userTabs["userTabs"].([]any); len(tabs) != 1 {
		t.Fatalf("userTabs = %#v", userTabs["userTabs"])
	}
	claim := executeAgent(t, controller, scope, fmt.Sprintf(`{"method":"claimTab","tabId":%q}`, tabID))
	if claim["ok"] != true {
		t.Fatalf("claim failed: %#v", claim)
	}
	list := executeAgent(t, controller, scope, `{"method":"list"}`)
	if tabs, _ := list["tabs"].([]any); len(tabs) != 1 {
		t.Fatalf("tabs = %#v", list["tabs"])
	}

	snapshot := executeAgent(t, controller, scope, `{"method":"snapshot"}`)
	if snapshot["snapshot"] == nil {
		t.Fatalf("snapshot missing: %#v", snapshot)
	}
	click := executeAgent(t, controller, scope, `{"method":"click","ref":"e1"}`)
	if click["ok"] != true || len(engine.actions) != 1 {
		t.Fatalf("click failed: %#v actions=%d", click, len(engine.actions))
	}
	var action map[string]any
	if err := json.Unmarshal(engine.actions[0], &action); err != nil || action["ref"] != "e1" {
		t.Fatalf("action = %s", engine.actions[0])
	}

	executeAgent(t, controller, scope, fmt.Sprintf(`{"method":"finalizeTabs","keep":[{"tabId":%q,"status":"deliverable"}]}`, tabID))
	view, ok := controller.Tab(tabID)
	if !ok || view.Origin != "user" || view.Lifecycle != "active" {
		t.Fatalf("released tab = %#v", view)
	}
	list = executeAgent(t, controller, scope, `{"method":"list"}`)
	if tabs, _ := list["tabs"].([]any); len(tabs) != 0 {
		t.Fatalf("tabs after release = %#v", list["tabs"])
	}
}

func TestBrowserNewTabTurnEndAndCloseSession(t *testing.T) {
	controller, _ := newTestBrowser(t)
	scope := testScope()
	newTab := executeAgent(t, controller, scope, `{"method":"newTab"}`)
	tab, _ := newTab["tab"].(map[string]any)
	tabID, _ := tab["tabId"].(string)
	if tabID == "" || newTab["ok"] != true {
		t.Fatalf("newTab = %#v", newTab)
	}
	executeAgent(t, controller, scope, `{"method":"turnEnded"}`)
	view, _ := controller.Tab(tabID)
	if view.Origin != "agent" || view.Lifecycle != "active" {
		t.Fatalf("turnEnded changed active agent tab: %#v", view)
	}
	executeAgent(t, controller, scope, `{"method":"closeSession"}`)
	view, _ = controller.Tab(tabID)
	if view.Origin != "user" || !view.Claimable {
		t.Fatalf("closeSession did not release: %#v", view)
	}
}

func TestBrowserScopeOwnershipAndValidation(t *testing.T) {
	controller, _ := newTestBrowser(t)
	scope := testScope()
	newTab := executeAgent(t, controller, scope, `{"method":"newTab"}`)
	tabID := newTab["tab"].(map[string]any)["tabId"].(string)

	other := scope
	other.SessionID = "session-2"
	denied := executeAgent(t, controller, other, fmt.Sprintf(`{"method":"getState","tabId":%q}`, tabID))
	if denied["ok"] != false || denied["error"].(map[string]any)["code"] != "execution_error" {
		t.Fatalf("cross-session access = %#v", denied)
	}

	blocked := executeAgent(t, controller, scope, `{"method":"navigate","url":"file:///C:/Windows/win.ini"}`)
	if blocked["ok"] != false || blocked["error"].(map[string]any)["code"] != "navigation_blocked" {
		t.Fatalf("file navigate = %#v", blocked)
	}
	playwright := executeAgent(t, controller, scope, `{"method":"playwright","action":{"name":"domSnapshot"}}`)
	if playwright["ok"] != true || playwright["value"] == nil {
		t.Fatalf("playwright = %#v", playwright)
	}
}

func TestBrowserEventsAndViewport(t *testing.T) {
	controller, engine := newTestBrowser(t)
	scope := testScope()
	tabID, err := controller.OpenHumanTab(context.Background(), scope, "https://example.com", DefaultBrowserViewportPreference())
	if err != nil {
		t.Fatal(err)
	}
	engine.emit(contracts.BrowserEvent{Kind: contracts.BrowserEventFrame, TabID: tabID, Frame: &contracts.BrowserFrame{TabID: tabID, Seq: 7, Width: 10, Height: 8, JPEG: []byte{1, 2, 3}}})
	seq, jpeg, ok := controller.Frame(tabID)
	if !ok || seq != 7 || len(jpeg) != 3 {
		t.Fatalf("frame = %d %v", seq, jpeg)
	}
	engine.emit(contracts.BrowserEvent{Kind: contracts.BrowserEventState, TabID: tabID, State: &contracts.BrowserPageState{URL: "https://example.com/a", Title: "A"}})
	view, _ := controller.Tab(tabID)
	if view.Title != "A" || view.URL != "https://example.com/a" {
		t.Fatalf("state = %#v", view)
	}
	engine.emit(contracts.BrowserEvent{Kind: contracts.BrowserEventDialog, TabID: tabID, Dialog: &contracts.BrowserDialog{Type: "alert", Message: "hi"}})
	if dialog, ok := controller.Dialog(tabID); !ok || dialog.Message != "hi" {
		t.Fatalf("dialog = %#v", dialog)
	}
	engine.emit(contracts.BrowserEvent{Kind: contracts.BrowserEventClosed, TabID: tabID})
	if _, ok := controller.Tab(tabID); ok {
		t.Fatal("closed tab remained")
	}
}

func TestBrowserViewportResetAndInputForwarding(t *testing.T) {
	controller, engine := newTestBrowser(t)
	scope := testScope()
	newTab := executeAgent(t, controller, scope, `{"method":"newTab"}`)
	tabID := newTab["tab"].(map[string]any)["tabId"].(string)
	set := executeAgent(t, controller, scope, fmt.Sprintf(`{"method":"browserViewportSet","tabId":%q,"width":800,"height":600}`, tabID))
	if set["ok"] != true {
		t.Fatalf("viewport set = %#v", set)
	}
	if engine.viewport.Width != 800 || engine.viewport.Height != 600 {
		t.Fatalf("viewport = %#v", engine.viewport)
	}
	reset := executeAgent(t, controller, scope, fmt.Sprintf(`{"method":"browserViewportReset","tabId":%q}`, tabID))
	if reset["ok"] != true || engine.viewport.Width != contracts.BrowserDefaultViewportWidth {
		t.Fatalf("viewport reset = %#v %#v", reset, engine.viewport)
	}
	if err := controller.SendInput(context.Background(), tabID, []contracts.BrowserInputEvent{{Type: contracts.BrowserInputPointerDown, X: 1, Y: 2}}); err != nil {
		t.Fatal(err)
	}
	if len(engine.inputs) != 1 {
		t.Fatalf("inputs = %#v", engine.inputs)
	}
}

func TestBrowserTabLimitEvictsOldest(t *testing.T) {
	controller, _ := newTestBrowser(t)
	scope := testScope()
	first := executeAgent(t, controller, scope, `{"method":"newTab"}`)
	firstID := first["tab"].(map[string]any)["tabId"].(string)
	for index := 1; index < contracts.BrowserMaxTabs; index++ {
		if result := executeAgent(t, controller, scope, `{"method":"newTab"}`); result["ok"] != true {
			t.Fatalf("newTab %d = %#v", index, result)
		}
	}
	if result := executeAgent(t, controller, scope, `{"method":"newTab"}`); result["ok"] != true {
		t.Fatalf("newTab over limit = %#v", result)
	}
	if view, ok := controller.Tab(firstID); !ok || !view.PageClosed {
		t.Fatalf("oldest tab not suspended: %#v", view)
	}
}

func TestDangerousDownloadNames(t *testing.T) {
	for _, name := range []string{"a.exe", "b.MSI", "c.ps1", "d.sh"} {
		if !dangerousDownloadName(name) {
			t.Fatalf("%q should be dangerous", name)
		}
	}
	for _, name := range []string{"a.pdf", "b.png", "c.webm"} {
		if dangerousDownloadName(name) {
			t.Fatalf("%q should be safe", name)
		}
	}
}
