package transport

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"zcode-native/internal/contracts"
)

func TestProviderSettingsClientConfigSyncStatusAndBackups(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"provider-settings.getConfigSyncStatus":   json.RawMessage(`{"connected":false,"localItemCount":0,"localFingerprint":"sha256:empty","localChangedSinceLastSync":false,"skippedLocalFiles":[],"backupCount":0}`),
		"provider-settings.listConfigSyncBackups": json.RawMessage(`{"backupRoot":"C:/data/backups","backups":[]}`),
	}}
	client := providerClientForTest(t, conn)

	status, err := client.ConfigSyncStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.Connected || status.LocalFingerprint == "" || status.BackupCount != 0 || status.LocalItemCount != 0 {
		t.Fatalf("同步状态解码错误: %+v", status)
	}
	if call := conn.calls[0]; call.channel != "provider-settings" || call.method != "getConfigSyncStatus" || len(call.args) != 0 {
		t.Fatalf("状态调用=%#v", call)
	}

	backups, err := client.ListConfigSyncBackups(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if backups.BackupRoot != "C:/data/backups" || len(backups.Backups) != 0 {
		t.Fatalf("备份列表解码错误: %+v", backups)
	}
	if call := conn.calls[1]; call.channel != "provider-settings" || call.method != "listConfigSyncBackups" || len(call.args) != 0 {
		t.Fatalf("备份列表调用=%#v", call)
	}
}

func TestProviderSettingsClientConfigSyncMutations(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"provider-settings.restoreConfigSyncBackup": json.RawMessage(`{"status":"ok","backupDir":"C:/data/backups/1","safetyBackupDir":"C:/data/backups/safety","itemCount":2}`),
		"provider-settings.syncConfigToGist":        json.RawMessage(`{"status":"ok","gistIdShort":"abc1234","gistUrl":"https://gist.github.com/u/abc1234","remoteRevision":3,"itemCount":5}`),
		"provider-settings.previewConfigFromGist":   json.RawMessage(`{"status":"ok","remoteRevision":7,"remoteUpdatedAt":"2026-01-01T00:00:00Z","gistIdShort":"abc1234","gistUrl":"https://gist.github.com/u/abc1234","entries":[{"name":"provider.p.json","kind":"update"}],"localChangedSinceLastSync":false,"remoteSkipped":[]}`),
		"provider-settings.applyConfigFromGist":     json.RawMessage(`{"status":"ok","applied":{"added":1,"updated":0,"removed":0,"kept":0},"remoteRevision":7,"backupDir":"C:/data/backups/2"}`),
	}}
	client := providerClientForTest(t, conn)

	restore, err := client.RestoreConfigSyncBackup(context.Background(), " C:/data/backups/1 ")
	if err != nil {
		t.Fatal(err)
	}
	if restore.Status != contracts.ConfigSyncOutcomeOK || restore.BackupDir != "C:/data/backups/1" ||
		restore.SafetyBackupDir != "C:/data/backups/safety" || restore.ItemCount == nil || *restore.ItemCount != 2 {
		t.Fatalf("还原结果解码错误: %+v", restore)
	}
	restoreCall := conn.calls[0]
	if restoreCall.method != "restoreConfigSyncBackup" || len(restoreCall.args) != 1 {
		t.Fatalf("还原调用=%#v", restoreCall)
	}
	if payload := restoreCall.args[0].(map[string]any); payload["backupDir"] != "C:/data/backups/1" {
		t.Fatalf("还原参数=%#v", payload)
	}

	upload, err := client.SyncConfigToGist(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if upload.Status != contracts.ConfigSyncOutcomeOK || upload.GistIDShort != "abc1234" || upload.ItemCount != 5 {
		t.Fatalf("上传结果解码错误: %+v", upload)
	}
	if call := conn.calls[1]; call.method != "syncConfigToGist" || len(call.args) != 0 {
		t.Fatalf("默认上传不应发送参数: %#v", call)
	}

	if _, err = client.SyncConfigToGist(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	confirmed := conn.calls[2]
	if confirmed.method != "syncConfigToGist" || len(confirmed.args) != 1 {
		t.Fatalf("确认上传调用=%#v", confirmed)
	}
	if payload := confirmed.args[0].(map[string]any); payload["confirmSecretUpload"] != true {
		t.Fatalf("确认上传参数=%#v", payload)
	}

	preview, err := client.PreviewConfigFromGist(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if preview.Status != contracts.ConfigSyncOutcomeOK || preview.RemoteRevision != 7 ||
		len(preview.Entries) != 1 || preview.Entries[0].Kind != contracts.ConfigSyncPlanKindUpdate {
		t.Fatalf("预览结果解码错误: %+v", preview)
	}
	if call := conn.calls[3]; call.method != "previewConfigFromGist" || len(call.args) != 0 {
		t.Fatalf("预览调用=%#v", call)
	}

	applied, err := client.ApplyConfigFromGist(context.Background(), "merge", 7, false)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Status != contracts.ConfigSyncOutcomeOK || applied.Applied.Added != 1 ||
		applied.RemoteRevision != 7 || applied.BackupDir == nil || *applied.BackupDir != "C:/data/backups/2" {
		t.Fatalf("应用结果解码错误: %+v", applied)
	}
	applyCall := conn.calls[4]
	if applyCall.method != "applyConfigFromGist" || len(applyCall.args) != 1 {
		t.Fatalf("应用调用=%#v", applyCall)
	}
	payload := applyCall.args[0].(map[string]any)
	if payload["strategy"] != "merge" || payload["expectedRemoteRevision"] != 7 || payload["confirmReplace"] != false {
		t.Fatalf("应用参数=%#v", payload)
	}
}

func TestProviderSettingsClientConfigSyncErrorEnvelopeAndValidation(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"provider-settings.syncConfigToGist": json.RawMessage(`{"status":"error","error":{"code":"network","message":"boom"}}`),
	}}
	client := providerClientForTest(t, conn)
	outcome, err := client.SyncConfigToGist(context.Background(), true)
	if err != nil {
		t.Fatalf("带内错误不应变成 RPC 错误: %v", err)
	}
	if outcome.Status != contracts.ConfigSyncOutcomeError || outcome.Error == nil || outcome.Error.Code != contracts.ConfigSyncErrorNetwork {
		t.Fatalf("错误信封未正确暴露 code: %+v", outcome)
	}

	// 本地参数校验不得触达 RPC。
	before := len(conn.calls)
	if _, err = client.RestoreConfigSyncBackup(context.Background(), " "); err == nil {
		t.Fatal("空 backupDir 未被拒绝")
	}
	if _, err = client.ApplyConfigFromGist(context.Background(), "mirror", 1, false); err == nil {
		t.Fatal("非法 strategy 未被拒绝")
	}
	if _, err = client.ApplyConfigFromGist(context.Background(), "replace", -1, true); err == nil {
		t.Fatal("负 expectedRemoteRevision 未被拒绝")
	}
	if len(conn.calls) != before {
		t.Fatalf("本地校验不应发起 RPC: %#v", conn.calls)
	}

	for method, raw := range map[string]string{
		"provider-settings.listConfigSyncBackups":   `{"backupRoot":"","backups":[]}`,
		"provider-settings.restoreConfigSyncBackup": `{"status":"ok","backupDir":"b"}`,
		"provider-settings.previewConfigFromGist":   `{"status":"ok","gistIdShort":"a","gistUrl":"b","entries":[]}`,
		"provider-settings.applyConfigFromGist":     `{"status":"ok","applied":{"added":0,"updated":0,"removed":0,"kept":0},"remoteRevision":1}`,
		"provider-settings.getConfigSyncStatus":     `{"connected":false,"localItemCount":-1,"localFingerprint":"x","backupCount":0}`,
	} {
		sub := &fakeGitConn{responses: map[string]json.RawMessage{method: json.RawMessage(raw)}}
		subClient := providerClientForTest(t, sub)
		var callErr error
		switch method {
		case "provider-settings.listConfigSyncBackups":
			_, callErr = subClient.ListConfigSyncBackups(context.Background())
		case "provider-settings.restoreConfigSyncBackup":
			_, callErr = subClient.RestoreConfigSyncBackup(context.Background(), "b")
		case "provider-settings.previewConfigFromGist":
			_, callErr = subClient.PreviewConfigFromGist(context.Background())
		case "provider-settings.applyConfigFromGist":
			_, callErr = subClient.ApplyConfigFromGist(context.Background(), "merge", 1, false)
		default:
			_, callErr = subClient.ConfigSyncStatus(context.Background())
		}
		if !errors.Is(callErr, contracts.ErrProtocol) {
			t.Fatalf("%s 缺字段/越界应返回协议错误: %v", method, callErr)
		}
	}
}
