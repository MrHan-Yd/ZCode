package transport

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

const promptLibraryItemFixture = `{
  "id": "pl_1", "title": "T", "content": "C", "tags": [], "alias": "fix",
  "pinned": false, "lastUsedAt": null, "createdAt": 1, "updatedAt": 2
}`

const promptLibraryListFixture = `{
  "items": [{
    "id": "pl_1", "title": "T", "contentPreview": "C", "tags": [], "alias": null,
    "pinned": false, "lastUsedAt": null, "createdAt": 1, "updatedAt": 2
  }],
  "warning": null,
  "readOnly": false
}`

const promptLibrarySyncStatusFixture = `{
  "connected": false, "localItemCount": 0, "localFingerprint": "fp",
  "localChangedSinceLastSync": false, "skippedLocalFiles": [], "backupCount": 0
}`

const promptLibraryPlanFixture = `{
  "status": "ok", "remoteRevision": 3, "remoteUpdatedAt": "2026-12-11T00:00:00Z",
  "gistIdShort": "abc", "gistUrl": "https://gist", "entries": [{"name": "a.md", "kind": "add"}],
  "localChangedSinceLastSync": false, "remoteSkipped": []
}`

func promptLibraryClientForTest(t *testing.T, conn *fakeGitConn) *PromptLibraryClient {
	t.Helper()
	client, err := NewPromptLibraryClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestPromptLibraryClientCoreParameterShapes(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"prompt-library.list":        json.RawMessage(promptLibraryListFixture),
		"prompt-library.get":         json.RawMessage(`{"ok":true,"item":` + promptLibraryItemFixture + `}`),
		"prompt-library.create":      json.RawMessage(`{"ok":true,"item":` + promptLibraryItemFixture + `}`),
		"prompt-library.update":      json.RawMessage(`{"ok":true,"item":` + promptLibraryItemFixture + `}`),
		"prompt-library.remove":      json.RawMessage(`{"ok":true}`),
		"prompt-library.setPinned":   json.RawMessage(`{"ok":true,"item":` + promptLibraryItemFixture + `}`),
		"prompt-library.recordUsage": json.RawMessage(`null`),
		"prompt-library.reset":       json.RawMessage(`{"ok":true}`),
	}}
	client := promptLibraryClientForTest(t, conn)
	ctx := context.Background()

	list, err := client.List(ctx)
	if err != nil || len(list.Items) != 1 {
		t.Fatalf("list 失败: %v %+v", err, list)
	}
	if call := conn.calls[0]; call.channel != "prompt-library" || call.method != "list" || len(call.args) != 0 {
		t.Fatalf("list 参数错误: %+v", call)
	}

	if result, err := client.Get(ctx, " pl_1 "); err != nil || !result.Ok {
		t.Fatalf("get 失败: %v %+v", err, result)
	}
	if args := conn.calls[1].args[0].(map[string]any); args["id"] != "pl_1" || len(args) != 1 {
		t.Fatalf("get 参数错误: %#v", args)
	}

	input := contracts.PromptTemplateInput{Title: "  T  ", Content: "a\r\nb", Tags: []string{" x "}, Alias: "FIX"}
	if _, err := client.Create(ctx, input); err != nil {
		t.Fatal(err)
	}
	args := conn.calls[2].args[0].(map[string]any)
	if args["title"] != "T" || args["content"] != "a\nb" || args["alias"] != "fix" {
		t.Fatalf("create 归一错误: %#v", args)
	}
	if tags, ok := args["tags"].([]string); !ok || len(tags) != 1 || tags[0] != "x" {
		t.Fatalf("create tags 错误: %#v", args["tags"])
	}

	expected := 2.0
	if _, err := client.Update(ctx, "pl_1", input, &expected); err != nil {
		t.Fatal(err)
	}
	args = conn.calls[3].args[0].(map[string]any)
	if args["id"] != "pl_1" || args["expectedUpdatedAt"] != expected {
		t.Fatalf("update 参数错误: %#v", args)
	}

	if _, err := client.Update(ctx, "pl_1", input, nil); err != nil {
		t.Fatal(err)
	}
	args = conn.calls[4].args[0].(map[string]any)
	if _, exists := args["expectedUpdatedAt"]; exists {
		t.Fatalf("无 expected 时不得发送 expectedUpdatedAt: %#v", args)
	}

	if result, err := client.Remove(ctx, "pl_1"); err != nil || !result.Ok {
		t.Fatalf("remove 失败: %v %+v", err, result)
	}
	if args := conn.calls[5].args[0].(map[string]any); args["id"] != "pl_1" {
		t.Fatalf("remove 参数错误: %#v", args)
	}

	if _, err := client.SetPinned(ctx, "pl_1", true); err != nil {
		t.Fatal(err)
	}
	args = conn.calls[6].args[0].(map[string]any)
	if args["id"] != "pl_1" || args["pinned"] != true {
		t.Fatalf("setPinned 参数错误: %#v", args)
	}

	if err := client.RecordUsage(ctx, "pl_1"); err != nil {
		t.Fatal(err)
	}
	if args := conn.calls[7].args[0].(map[string]any); args["id"] != "pl_1" {
		t.Fatalf("recordUsage 参数错误: %#v", args)
	}

	if result, err := client.Reset(ctx); err != nil || !result.Ok {
		t.Fatalf("reset 失败: %v %+v", err, result)
	}
	if call := conn.calls[8]; call.method != "reset" || len(call.args) != 0 {
		t.Fatalf("reset 参数错误: %+v", call)
	}
}

func TestPromptLibraryClientDecodesFailureUnion(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"prompt-library.get": json.RawMessage(`{"ok":false,"reason":"not-found"}`),
	}}
	result, err := promptLibraryClientForTest(t, conn).Get(context.Background(), "pl_missing")
	if err != nil {
		t.Fatalf("not-found 应作为联合结果返回: %v", err)
	}
	if result.Ok || result.Reason != contracts.PromptFailureNotFound {
		t.Fatalf("失败联合解码错误: %+v", result)
	}

	invalid := []struct {
		name    string
		payload string
	}{
		{"成功缺 item", `{"ok":true}`},
		{"未知 reason", `{"ok":false,"reason":"bogus"}`},
		{"缺 createdAt", `{"ok":true,"item":{"id":"pl_1","title":"T","content":"C","tags":[],"pinned":false,"updatedAt":2}}`},
	}
	for _, testCase := range invalid {
		conn := &fakeGitConn{responses: map[string]json.RawMessage{
			"prompt-library.get": json.RawMessage(testCase.payload),
		}}
		if _, err := promptLibraryClientForTest(t, conn).Get(context.Background(), "pl_1"); !errors.Is(err, contracts.ErrProtocol) {
			t.Fatalf("%s 应返回协议错误: %v", testCase.name, err)
		}
	}
}

func TestPromptLibraryClientRejectsInvalidInputBeforeCall(t *testing.T) {
	conn := &fakeGitConn{}
	client := promptLibraryClientForTest(t, conn)
	ctx := context.Background()
	if _, err := client.Get(ctx, "  "); err == nil {
		t.Fatal("空 id 应被拒绝")
	}
	if _, err := client.Create(ctx, contracts.PromptTemplateInput{Title: "", Content: "C"}); err == nil {
		t.Fatal("空标题应被拒绝")
	}
	if _, err := client.SetPinned(ctx, "", true); err == nil {
		t.Fatal("空 id 应被拒绝")
	}
	if _, err := client.ApplyDownload(ctx, "bogus", 1, false); err == nil {
		t.Fatal("非法策略应被拒绝")
	}
	if _, err := client.ApplyDownload(ctx, contracts.ConfigSyncStrategyMerge, -1, false); err == nil {
		t.Fatal("负 revision 应被拒绝")
	}
	if _, err := client.RestoreSyncBackup(ctx, " "); err == nil {
		t.Fatal("空备份目录应被拒绝")
	}
	if len(conn.calls) != 0 {
		t.Fatalf("校验失败不应调用 Host: %+v", conn.calls)
	}
}

func TestPromptLibraryClientSyncParameterShapes(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"prompt-library.getSyncStatus":     json.RawMessage(promptLibrarySyncStatusFixture),
		"prompt-library.uploadToGithub":    json.RawMessage(`{"status":"unchanged","gistIdShort":"abc","gistUrl":"https://gist","remoteRevision":1,"itemCount":0}`),
		"prompt-library.previewDownload":   json.RawMessage(promptLibraryPlanFixture),
		"prompt-library.applyDownload":     json.RawMessage(`{"status":"up_to_date","applied":{"added":0,"updated":0,"removed":0,"kept":1},"remoteRevision":2}`),
		"prompt-library.listSyncBackups":   json.RawMessage(`{"backupRoot":"/b","backups":[{"backupDir":"/b/1","createdAt":1,"itemCount":0}]}`),
		"prompt-library.restoreSyncBackup": json.RawMessage(`{"status":"ok","backupDir":"/b/1","safetyBackupDir":"/b/2","itemCount":1}`),
	}}
	client := promptLibraryClientForTest(t, conn)
	ctx := context.Background()

	if _, err := client.SyncStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if call := conn.calls[0]; call.method != "getSyncStatus" || len(call.args) != 0 {
		t.Fatalf("getSyncStatus 参数错误: %+v", call)
	}

	if result, err := client.Upload(ctx, true); err != nil || result.Status != contracts.ConfigSyncUploadUnchanged {
		t.Fatalf("upload 失败: %v %+v", err, result)
	}
	args := conn.calls[1].args[0].(map[string]any)
	if args["confirmSecretUpload"] != true {
		t.Fatalf("upload 参数错误: %#v", args)
	}

	plan, err := client.PreviewDownload(ctx)
	if err != nil || plan.RemoteRevision != 3 || len(plan.Entries) != 1 {
		t.Fatalf("preview 失败: %v %+v", err, plan)
	}
	if call := conn.calls[2]; call.method != "previewDownload" || len(call.args) != 0 {
		t.Fatalf("preview 参数错误: %+v", call)
	}

	if _, err := client.ApplyDownload(ctx, contracts.ConfigSyncStrategyReplace, 3, true); err != nil {
		t.Fatal(err)
	}
	args = conn.calls[3].args[0].(map[string]any)
	if args["strategy"] != contracts.ConfigSyncStrategyReplace || args["expectedRemoteRevision"] != 3 ||
		args["confirmReplace"] != true {
		t.Fatalf("apply 参数错误: %#v", args)
	}

	if list, err := client.ListSyncBackups(ctx); err != nil || len(list.Backups) != 1 {
		t.Fatalf("备份列表失败: %v %+v", err, list)
	}
	if call := conn.calls[4]; call.method != "listSyncBackups" || len(call.args) != 0 {
		t.Fatalf("listSyncBackups 参数错误: %+v", call)
	}

	if result, err := client.RestoreSyncBackup(ctx, " /b/1 "); err != nil || result.SafetyBackupDir != "/b/2" {
		t.Fatalf("restore 失败: %v %+v", err, result)
	}
	if args := conn.calls[5].args[0].(map[string]any); args["backupDir"] != "/b/1" {
		t.Fatalf("restore 参数错误: %#v", args)
	}
}

func TestPromptLibraryClientMethodNotFoundIsWrapped(t *testing.T) {
	conn := &fakeGitConn{err: errors.New("Method not found: getSyncStatus")}
	_, err := promptLibraryClientForTest(t, conn).SyncStatus(context.Background())
	if err == nil {
		t.Fatal("缺失方法应返回错误")
	}
	if !contracts.IsServiceMethodUnavailable(err) {
		t.Fatalf("缺失方法应可被识别: %v", err)
	}
	if !strings.Contains(err.Error(), "prompt-library.getSyncStatus") {
		t.Fatalf("错误应包装 channel.method: %v", err)
	}
}

func TestPromptLibraryClientRecordUsageRequiresEmptyACK(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"prompt-library.recordUsage": json.RawMessage(`{"unexpected":true}`),
	}}
	err := promptLibraryClientForTest(t, conn).RecordUsage(context.Background(), "pl_1")
	if !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("非空 ACK 应返回协议错误: %v", err)
	}
}
