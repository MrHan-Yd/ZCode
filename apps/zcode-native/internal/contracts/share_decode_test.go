package contracts

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestParseShareCapabilitiesNarrowsUnknownValues(t *testing.T) {
	raw := json.RawMessage(`{
		"schema_version":1,"ttl_ms":60000,"max_rows":100,"max_payload_bytes":1024,
		"max_artifact_count":2,"max_artifact_bytes":2048,"max_total_artifact_bytes":4096,
		"access_modes":["private","future_mode","public_readonly"],
		"allowed_artifacts":[{"type":"file","extensions":["md"],"mime_types":["text/markdown"]}]
	}`)
	capabilities, unsupportedTypes, unsupportedModes, err := ParseShareCapabilities(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(unsupportedTypes) != 0 || len(unsupportedModes) != 1 || unsupportedModes[0] != "future_mode" {
		t.Fatalf("未知值窄化错误: %v %v", unsupportedTypes, unsupportedModes)
	}
	if len(capabilities.AccessModes) != 2 || !capabilities.SupportsAccessMode(ShareAccessPublicReadonly) {
		t.Fatalf("访问模式错误: %+v", capabilities.AccessModes)
	}
	if capabilities.MaxTotalBytes != 4096 || len(capabilities.AllowedArtifacts) != 1 {
		t.Fatalf("能力字段错误: %+v", capabilities)
	}
}

func TestParseSharePreflightAndRecord(t *testing.T) {
	preflightRaw := json.RawMessage(`{
		"revision":7,"logEpoch":"e1","capabilitiesFingerprint":"fp",
		"blockingIssues":[{"code":"running_turn","scope":"turn","productTurnId":"pt-1"}],
		"skippableWarnings":[{"code":"artifact_changed","scope":"artifact","artifactDisplayName":"a.md"}],
		"deferredIssues":[],"supportedArtifactTypes":[],
		"turnResults":[{"productTurnId":"pt-1","blockingIssues":[],"skippableWarnings":[],"deferredIssues":[]}]
	}`)
	preflight, err := ParseSharePreflight(preflightRaw)
	if err != nil {
		t.Fatalf("预检解析失败: %v", err)
	}
	if preflight.CanPublish() || len(preflight.Blocking) != 1 ||
		preflight.Blocking[0].Describe() == "" || len(preflight.Turns) != 1 {
		t.Fatalf("预检结果错误: %+v", preflight)
	}
	record, err := ParseShareRecord(json.RawMessage(
		`{"share_code":"abc","share_url":"https://z.ai/cn/share/abc","access_mode":"public_readonly","expires_at":1}`))
	if err != nil || record.ShareCode != "abc" || record.AccessMode != ShareAccessPublicReadonly {
		t.Fatalf("记录解析错误: %+v %v", record, err)
	}
	if _, err := ParseShareRecord(json.RawMessage(
		`{"share_code":"abc","share_url":"file:///etc/passwd","access_mode":"private","expires_at":1}`)); err == nil {
		t.Fatalf("非 http(s) 链接应拒绝")
	}
}

func TestParseShareProgressAndImport(t *testing.T) {
	progress, err := ParseSharePublishProgress(json.RawMessage(
		`{"operationId":"op","phase":"uploading","completedArtifacts":1,"totalArtifacts":2,"warnings":[{"code":"x"}]}`))
	if err != nil || progress.OperationID != "op" || len(progress.Warnings) != 1 {
		t.Fatalf("进度解析错误: %+v %v", progress, err)
	}
	imported, err := ParseShareImportResult(json.RawMessage(
		`{"workspacePath":"/w","sessionId":"s","contextId":"c","shareUrl":"https://z.ai/cn/share/x","title":"t","reused":true}`))
	if err != nil || !imported.Reused || imported.Title != "t" {
		t.Fatalf("导入结果错误: %+v %v", imported, err)
	}
	if _, err := ParseShareImportResult(json.RawMessage(`{"workspacePath":"/w"}`)); err == nil {
		t.Fatalf("缺少 session/context 应拒绝")
	}
}

func TestParseSharePreviewSkipsUnknownRows(t *testing.T) {
	raw := json.RawMessage(`{
		"schema_version":1,
		"share":{"title":"t","access_mode":"public_readonly","created_at":1,"expires_at":2},
		"rows":[
			{"rowId":1,"turnId":"t1","kind":"assistantText","entityId":"e1","state":"complete","text":"hi"},
			{"rowId":2,"turnId":"t1","kind":"futureRow","entityId":"e2"}
		],
		"artifacts":[],
		"integrity":{"projection_sha256":"` + strings.Repeat("a", 64) + `","artifact_set_sha256":"` + strings.Repeat("b", 64) + `"}
	}`)
	preview, err := ParseSharePreview(raw)
	if err != nil {
		t.Fatalf("预览解析失败: %v", err)
	}
	if len(preview.Rows) != 1 || preview.UnsupportedRowCount != 1 {
		t.Fatalf("未知行应跳过并计数: %+v", preview)
	}
}

func TestParseImportedShareConversation(t *testing.T) {
	if parsed, err := ParseImportedShareConversation(json.RawMessage(`null`)); err != nil || parsed != nil {
		t.Fatalf("null 应返回 nil: %+v %v", parsed, err)
	}
	raw := json.RawMessage(`{
		"shareId":"share-1","contextId":"ctx-1","title":"导入会话","unsupportedRowCount":0,
		"rows":[{"rowId":1,"turnId":"t1","kind":"assistantText","entityId":"e1","state":"complete","text":"hi"}],
		"artifacts":[{"artifactId":"a1","displayName":"a.md","mimeType":"text/markdown","workspaceRelativePath":"a.md"}]
	}`)
	conversation, err := ParseImportedShareConversation(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if conversation.ContextID != "ctx-1" || len(conversation.Rows) != 1 ||
		len(conversation.Artifacts) != 1 || conversation.Artifacts[0].WorkspaceRelativePath != "a.md" {
		t.Fatalf("导入副本字段错误: %+v", conversation)
	}
	partial := json.RawMessage(`{"contextId":"ctx-2","rows":[{"rowId":1,"kind":"future"}],"unsupportedRowCount":1}`)
	loaded, err := ParseImportedShareConversation(partial)
	if err != nil || loaded.UnsupportedRowCount != 2 || len(loaded.Rows) != 0 {
		t.Fatalf("未知行应累加计数: %+v %v", loaded, err)
	}
}

func TestParseShareFailureExtractsRequestID(t *testing.T) {
	payload := json.RawMessage(`{
		"message":"publish failed","code":0,"status":409,
		"details":{"requestId":"req-1","reasonCode":"running_turn","issues":[{"code":"running_turn","scope":"turn"}]}
	}`)
	failure := ParseShareFailure(NewServiceError(0, "publish failed", payload))
	if failure.RequestID != "req-1" || failure.ReasonCode != "running_turn" ||
		failure.StatusCode != 409 || len(failure.Issues) != 1 {
		t.Fatalf("失败载荷解析错误: %+v", failure)
	}
	if failure.Describe() == "" || !strings.Contains(failure.Describe(), "req-1") {
		t.Fatalf("失败描述缺少 requestId: %q", failure.Describe())
	}
	plain := ParseShareFailure(errors.New("offline"))
	if plain.RequestID != "" || plain.Describe() == "" {
		t.Fatalf("普通错误应保留消息: %+v", plain)
	}
}
