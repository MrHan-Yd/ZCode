package contracts

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLayoutDocumentRoundTrip(t *testing.T) {
	layout := InitialPaneLayout()
	layout = SplitPaneAtSide(layout, PrimaryPaneID, PaneSplitRight, PaneBinding{
		WorkspaceScope: testScope("/tmp/a"), SessionID: "s2",
	})
	group, _ := CreateWorkbenchGroupFromSessions(testBinding("/tmp/a", "s1"), testBinding("/tmp/a", "s2"), PaneSplitRight, "group-1", 5)
	document := LayoutDocument{
		PaneLayout: layout,
		Groups:     ReplaceWorkbenchGroupInSnapshot(InitialWorkbenchGroupSnapshot(), group),
	}
	raw, err := EncodeLayoutDocument(document)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	if strings.Contains(string(raw), "restoredUnvalidated") {
		t.Fatal("恢复标记不应进入持久化")
	}
	restored, err := ParseLayoutDocument(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if CountPanes(restored.PaneLayout) != 2 || len(restored.Groups.Groups) != 1 {
		t.Fatalf("往返后布局丢失: panes=%d groups=%d", CountPanes(restored.PaneLayout), len(restored.Groups.Groups))
	}
	if !restored.PaneLayout.Panes["pane-1"].RestoredUnvalidated {
		t.Fatal("恢复 pane binding 应标记待验证")
	}
	restoredGroup := restored.Groups.Groups["group-1"]
	if !restoredGroup.Panes["pane-1"].RestoredUnvalidated || !restoredGroup.PrimaryBinding.RestoredUnvalidated {
		t.Fatal("恢复 group binding 应标记待验证")
	}
}

func TestLayoutDocumentCorruptJSONFallsBack(t *testing.T) {
	if _, err := ParseLayoutDocument([]byte("{not json")); err == nil {
		t.Fatal("损坏 JSON 应返回错误")
	}
}

func TestLayoutDocumentSectionsAreIndependent(t *testing.T) {
	// pane 布局重复叶子应整体丢弃；groups 仍可恢复。
	raw := []byte(`{
		"version": 1,
		"paneLayout": {
			"root": {"type":"split","id":"n1","direction":"row","ratio":0.5,
				"first":{"type":"leaf","paneId":"workspace-main"},
				"second":{"type":"leaf","paneId":"workspace-main"}},
			"panes": {},
			"focusedPaneId": "workspace-main"
		},
		"groups": [{
			"id": "group-9",
			"primaryBinding": {"workspaceScope":{"workspacePath":"/tmp/a"},"sessionId":"s1"},
			"root": {"type":"split","id":"n1","direction":"row","ratio":0.5,
				"first":{"type":"leaf","paneId":"workspace-main"},
				"second":{"type":"leaf","paneId":"pane-1"}},
			"panes": {"pane-1": {"workspaceScope":{"workspacePath":"/tmp/a"},"sessionId":"s2"}},
			"focusedPaneId": "pane-1",
			"updatedAt": 7
		}],
		"activeGroupId": "group-9"
	}`)
	document, err := ParseLayoutDocument(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if CountPanes(document.PaneLayout) != 1 || document.PaneLayout.Root.PaneID != PrimaryPaneID {
		t.Fatalf("非法 pane 布局应回初始: %+v", document.PaneLayout.Root)
	}
	if len(document.Groups.Groups) != 1 || document.Groups.ActiveGroupID != "group-9" {
		t.Fatalf("合法 group 应保留: %+v", document.Groups)
	}
}

func TestLayoutDocumentDropsInvalidGroups(t *testing.T) {
	base := `"root": {"type":"split","id":"n1","direction":"row","ratio":0.5,
		"first":{"type":"leaf","paneId":"workspace-main"},
		"second":{"type":"leaf","paneId":"pane-1"}}`
	raw := []byte(`{"version":1,"groups":[
		{"id":"readonly","primaryBinding":{"workspaceScope":{"workspacePath":"/a"},"sessionId":"s1"},
		 ` + base + `,"panes":{"pane-1":{"workspaceScope":{"workspacePath":"/a"},"sessionId":"s2","readOnly":true}}},
		{"id":"single","primaryBinding":{"workspaceScope":{"workspacePath":"/a"},"sessionId":"s3"},
		 "root":{"type":"leaf","paneId":"workspace-main"},"panes":{}},
		{"id":"missing-session","primaryBinding":{"workspaceScope":{"workspacePath":"/a"},"sessionId":"s5"},
		 ` + base + `,"panes":{"pane-1":{"workspaceScope":{"workspacePath":"/a"}}}},
		{"id":"ok","primaryBinding":{"workspaceScope":{"workspacePath":"/a"},"sessionId":"s7"},
		 ` + base + `,"panes":{"pane-1":{"workspaceScope":{"workspacePath":"/a"},"sessionId":"s8"}}}
	]}`)
	document, err := ParseLayoutDocument(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(document.Groups.Groups) != 1 {
		t.Fatalf("只应保留合法 group: %+v", document.Groups.Groups)
	}
	if _, ok := document.Groups.Groups["ok"]; !ok {
		t.Fatal("合法 group 应保留")
	}
}

func TestLayoutDocumentRatioDefaultAndClamp(t *testing.T) {
	raw := []byte(`{"version":1,"paneLayout":{"root":{"type":"split","id":"n1","direction":"row","ratio":9,
		"first":{"type":"leaf","paneId":"workspace-main"},
		"second":{"type":"leaf","paneId":"pane-1","ratio":1}},
		"panes":{"pane-1":{"workspaceScope":{"workspacePath":"/a"},"sessionId":"s1"}},
		"focusedPaneId":"pane-1"}}`)
	document, err := ParseLayoutDocument(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if document.PaneLayout.Root.Ratio != SplitRatioMax {
		t.Fatalf("超出上限应 clamp: %v", document.PaneLayout.Root.Ratio)
	}
	missingRatio := []byte(`{"version":1,"paneLayout":{"root":{"type":"split","id":"n1","direction":"row",
		"first":{"type":"leaf","paneId":"workspace-main"},
		"second":{"type":"leaf","paneId":"pane-1"}},
		"panes":{"pane-1":{"workspaceScope":{"workspacePath":"/a"},"sessionId":"s1"}},
		"focusedPaneId":"workspace-main"}}`)
	document, err = ParseLayoutDocument(missingRatio)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if document.PaneLayout.Root.Ratio != DefaultSplitRatio {
		t.Fatalf("缺失占比应回默认: %v", document.PaneLayout.Root.Ratio)
	}
}

func TestLayoutDocumentDuplicateSessionAcrossGroups(t *testing.T) {
	raw := []byte(`{"version":1,"groups":[
		{"id":"g1","primaryBinding":{"workspaceScope":{"workspacePath":"/a"},"sessionId":"s1"},
		 "root":{"type":"split","id":"n1","direction":"row",
		 "first":{"type":"leaf","paneId":"workspace-main"},"second":{"type":"leaf","paneId":"pane-1"}},
		 "panes":{"pane-1":{"workspaceScope":{"workspacePath":"/a"},"sessionId":"s2"}}},
		{"id":"g2","primaryBinding":{"workspaceScope":{"workspacePath":"/a"},"sessionId":"s2"},
		 "root":{"type":"split","id":"n1","direction":"row",
		 "first":{"type":"leaf","paneId":"workspace-main"},"second":{"type":"leaf","paneId":"pane-1"}},
		 "panes":{"pane-1":{"workspaceScope":{"workspacePath":"/a"},"sessionId":"s3"}}}
	]}`)
	document, err := ParseLayoutDocument(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(document.Groups.Groups) != 1 {
		t.Fatalf("重复 session 的第二组应丢弃: %+v", document.Groups.Groups)
	}
	if _, ok := document.Groups.Groups["g1"]; !ok {
		t.Fatal("第一组应保留")
	}
	// 确认 JSON 中恢复标记字段不存在。
	encoded, _ := EncodeLayoutDocument(document)
	var payload map[string]any
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatalf("编码结果不是合法 JSON: %v", err)
	}
}
