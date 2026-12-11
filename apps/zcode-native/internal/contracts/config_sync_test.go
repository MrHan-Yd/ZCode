package contracts

import (
	"encoding/json"
	"testing"
)

func TestConfigSyncErrorDecodeAndValidate(t *testing.T) {
	var syncErr ConfigSyncError
	raw := `{"code":"secret_warning","message":"疑似密钥","secretWarnings":[{"fileName":"provider.p.json","line":3,"pattern":"apiHeaders"}]}`
	if err := json.Unmarshal([]byte(raw), &syncErr); err != nil {
		t.Fatal(err)
	}
	if syncErr.Code != ConfigSyncErrorSecretWarning || syncErr.Message != "疑似密钥" || len(syncErr.SecretWarnings) != 1 {
		t.Fatalf("错误信封解码错误: %+v", syncErr)
	}
	warning := syncErr.SecretWarnings[0]
	if warning.FileName != "provider.p.json" || warning.Line != 3 || warning.Pattern != "apiHeaders" {
		t.Fatalf("疑似密钥警告解码错误: %+v", warning)
	}
	if err := syncErr.Validate(); err != nil {
		t.Fatalf("合法 secret_warning 被拒绝: %v", err)
	}

	var network ConfigSyncError
	if err := json.Unmarshal([]byte(`{"code":"network","message":"boom"}`), &network); err != nil {
		t.Fatal(err)
	}
	if err := network.Validate(); err != nil {
		t.Fatalf("合法 network 错误被拒绝: %v", err)
	}

	for _, invalid := range []string{
		`{"code":"not_a_code","message":"x"}`,
		`{"code":"","message":"x"}`,
		// secret_warning 必须带 warnings
		`{"code":"secret_warning","message":"x"}`,
		`{"code":"secret_warning","message":"x","secretWarnings":[]}`,
		`{"code":"secret_warning","message":"x","secretWarnings":[{"fileName":" ","line":1,"pattern":"p"}]}`,
		`{"code":"secret_warning","message":"x","secretWarnings":[{"fileName":"f","line":0,"pattern":"p"}]}`,
		`{"code":"secret_warning","message":"x","secretWarnings":[{"fileName":"f","line":1,"pattern":""}]}`,
	} {
		var value ConfigSyncError
		if err := json.Unmarshal([]byte(invalid), &value); err != nil {
			t.Fatalf("解码 %s: %v", invalid, err)
		}
		if err := value.Validate(); err == nil {
			t.Errorf("接受了非法同步错误 %s", invalid)
		}
	}
}

func TestConfigSyncStatusDecodeAndValidate(t *testing.T) {
	var status ConfigSyncStatus
	raw := `{"connected":true,"scopeLabel":"project","gistIdShort":"abc1234","gistUrl":"https://gist.github.com/u/abc1234","lastRemoteRevision":4,"lastSyncedAt":1760000000000,"localItemCount":6,"localFingerprint":"sha256:abc","localChangedSinceLastSync":true,"skippedLocalFiles":[],"backupCount":2}`
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		t.Fatal(err)
	}
	if !status.Connected || status.ScopeLabel == nil || *status.ScopeLabel != "project" ||
		status.GistIDShort == nil || *status.GistIDShort != "abc1234" ||
		status.GistURL == nil || status.LastRemoteRevision == nil || *status.LastRemoteRevision != 4 ||
		status.LastSyncedAt == nil || *status.LastSyncedAt != 1760000000000 ||
		status.LocalItemCount != 6 || status.LocalFingerprint != "sha256:abc" ||
		!status.LocalChangedSinceLastSync || status.BackupCount != 2 {
		t.Fatalf("同步状态字段/tag 解码错误: %+v", status)
	}
	if err := status.Validate(); err != nil {
		t.Fatalf("合法同步状态被拒绝: %v", err)
	}

	// 未连接、无 gist 的状态合法。
	var disconnected ConfigSyncStatus
	if err := json.Unmarshal([]byte(`{"connected":false,"localItemCount":0,"localFingerprint":"","localChangedSinceLastSync":false,"skippedLocalFiles":[],"backupCount":0}`), &disconnected); err != nil {
		t.Fatal(err)
	}
	if err := disconnected.Validate(); err != nil {
		t.Fatalf("合法未连接状态被拒绝: %v", err)
	}

	// connected=false 时不得携带 gistIdShort/gistUrl。
	for _, invalid := range []string{
		`{"connected":false,"gistIdShort":"abc1234","localItemCount":0,"localFingerprint":"","localChangedSinceLastSync":false,"backupCount":0}`,
		`{"connected":false,"gistUrl":"https://gist.github.com/u/abc","localItemCount":0,"localFingerprint":"","localChangedSinceLastSync":false,"backupCount":0}`,
		`{"connected":true,"localItemCount":-1,"localFingerprint":"","localChangedSinceLastSync":false,"backupCount":0}`,
		`{"connected":true,"localItemCount":0,"localFingerprint":"","localChangedSinceLastSync":false,"backupCount":-1}`,
		`{"connected":true,"lastRemoteRevision":-1,"localItemCount":0,"localFingerprint":"","localChangedSinceLastSync":false,"backupCount":0}`,
	} {
		var value ConfigSyncStatus
		if err := json.Unmarshal([]byte(invalid), &value); err != nil {
			t.Fatalf("解码 %s: %v", invalid, err)
		}
		if err := value.Validate(); err == nil {
			t.Errorf("接受了非法同步状态 %s", invalid)
		}
	}
}

func TestConfigSyncBackupListDecodeAndValidate(t *testing.T) {
	var list ConfigSyncBackupList
	raw := `{"backupRoot":"C:/data/backups","backups":[{"backupDir":"C:/data/backups/2026-01-01","createdAt":1760000000000,"itemCount":3},{"backupDir":"C:/data/backups/2025-12-31","createdAt":1750000000000,"itemCount":null}]}`
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		t.Fatal(err)
	}
	if list.BackupRoot == "" || len(list.Backups) != 2 ||
		list.Backups[0].ItemCount == nil || *list.Backups[0].ItemCount != 3 ||
		list.Backups[1].ItemCount != nil {
		t.Fatalf("备份列表解码错误: %+v", list)
	}
	if err := list.Validate(); err != nil {
		t.Fatalf("合法备份列表被拒绝: %v", err)
	}

	for _, invalid := range []string{
		`{"backupRoot":"","backups":[]}`,
		`{"backupRoot":"r","backups":[{"backupDir":"","createdAt":1,"itemCount":1}]}`,
		`{"backupRoot":"r","backups":[{"backupDir":"d","createdAt":0,"itemCount":1}]}`,
		`{"backupRoot":"r","backups":[{"backupDir":"d","createdAt":1,"itemCount":-1}]}`,
	} {
		var value ConfigSyncBackupList
		if err := json.Unmarshal([]byte(invalid), &value); err != nil {
			t.Fatalf("解码 %s: %v", invalid, err)
		}
		if err := value.Validate(); err == nil {
			t.Errorf("接受了非法备份列表 %s", invalid)
		}
	}
}

func TestConfigSyncPlanEntryAndSkippedDecodeAndValidate(t *testing.T) {
	for _, kind := range []string{ConfigSyncPlanKindAdd, ConfigSyncPlanKindUpdate, ConfigSyncPlanKindSame, ConfigSyncPlanKindLocalOnly} {
		entry := ConfigSyncPlanEntry{Name: "provider.p.json", Kind: kind}
		if err := entry.Validate(); err != nil {
			t.Errorf("合法计划 kind %s 被拒绝: %v", kind, err)
		}
	}
	if err := (ConfigSyncPlanEntry{Name: " ", Kind: ConfigSyncPlanKindAdd}).Validate(); err == nil {
		t.Error("计划条目空名称未拒绝")
	}
	if err := (ConfigSyncPlanEntry{Name: "x", Kind: "delete"}).Validate(); err == nil {
		t.Error("未知计划 kind 未拒绝")
	}

	for _, reason := range []string{ConfigSyncSkippedUnknownFile, ConfigSyncSkippedInvalid} {
		skipped := ConfigSyncSkippedRemoteFile{FileName: "other.json", Reason: reason}
		if err := skipped.Validate(); err != nil {
			t.Errorf("合法跳过原因 %s 被拒绝: %v", reason, err)
		}
	}
	if err := (ConfigSyncSkippedRemoteFile{FileName: "", Reason: ConfigSyncSkippedInvalid}).Validate(); err == nil {
		t.Error("跳过项空文件名未拒绝")
	}
	if err := (ConfigSyncSkippedRemoteFile{FileName: "f", Reason: "other"}).Validate(); err == nil {
		t.Error("未知跳过原因未拒绝")
	}
}

func TestConfigSyncUploadOutcomeDecodeAndValidate(t *testing.T) {
	for _, raw := range []string{
		`{"status":"ok","gistIdShort":"abc1234","gistUrl":"https://gist.github.com/u/abc1234","remoteRevision":3,"itemCount":5}`,
		`{"status":"unchanged","gistIdShort":"abc1234","gistUrl":"https://gist.github.com/u/abc1234","remoteRevision":3,"itemCount":5}`,
		`{"status":"error","error":{"code":"network","message":"boom"}}`,
		`{"status":"error","error":{"code":"busy","message":"busy"}}`,
	} {
		var outcome ConfigSyncUploadOutcome
		if err := json.Unmarshal([]byte(raw), &outcome); err != nil {
			t.Fatalf("解码 %s: %v", raw, err)
		}
		if err := outcome.Validate(); err != nil {
			t.Errorf("合法上传结果 %s 被拒绝: %v", raw, err)
		}
	}

	for _, invalid := range []string{
		// 错误信封缺 error
		`{"status":"error"}`,
		// 成功结果不得携带 error
		`{"status":"ok","gistIdShort":"a","gistUrl":"b","remoteRevision":1,"itemCount":1,"error":{"code":"network","message":"x"}}`,
		`{"status":"bogus","gistIdShort":"a","gistUrl":"b","remoteRevision":1,"itemCount":1}`,
		`{"status":"ok","gistUrl":"b","remoteRevision":1,"itemCount":1}`,
		`{"status":"ok","gistIdShort":"a","remoteRevision":1,"itemCount":1}`,
		`{"status":"ok","gistIdShort":"a","gistUrl":"b","remoteRevision":-1,"itemCount":1}`,
		`{"status":"ok","gistIdShort":"a","gistUrl":"b","remoteRevision":1,"itemCount":-1}`,
	} {
		var outcome ConfigSyncUploadOutcome
		if err := json.Unmarshal([]byte(invalid), &outcome); err != nil {
			t.Fatalf("解码 %s: %v", invalid, err)
		}
		if err := outcome.Validate(); err == nil {
			t.Errorf("接受了非法上传结果 %s", invalid)
		}
	}
}

func TestConfigSyncPreviewOutcomeDecodeAndValidate(t *testing.T) {
	var outcome ConfigSyncPreviewOutcome
	raw := `{"status":"ok","remoteRevision":7,"remoteUpdatedAt":"2026-01-01T00:00:00Z","gistIdShort":"abc1234","gistUrl":"https://gist.github.com/u/abc1234","entries":[{"name":"provider.p.json","kind":"update"},{"name":"local.json","kind":"localOnly"}],"localChangedSinceLastSync":true,"remoteSkipped":[{"fileName":"other.md","reason":"unknown_file"}]}`
	if err := json.Unmarshal([]byte(raw), &outcome); err != nil {
		t.Fatal(err)
	}
	if outcome.Status != ConfigSyncOutcomeOK || outcome.RemoteRevision != 7 || outcome.RemoteUpdatedAt == "" ||
		len(outcome.Entries) != 2 || outcome.Entries[0].Kind != ConfigSyncPlanKindUpdate ||
		!outcome.LocalChangedSinceLastSync || len(outcome.RemoteSkipped) != 1 ||
		outcome.RemoteSkipped[0].Reason != ConfigSyncSkippedUnknownFile {
		t.Fatalf("预览结果解码错误: %+v", outcome)
	}
	if err := outcome.Validate(); err != nil {
		t.Fatalf("合法预览结果被拒绝: %v", err)
	}

	var errOutcome ConfigSyncPreviewOutcome
	if err := json.Unmarshal([]byte(`{"status":"error","error":{"code":"conflict","message":"changed"}}`), &errOutcome); err != nil {
		t.Fatal(err)
	}
	if err := errOutcome.Validate(); err != nil {
		t.Fatalf("合法预览错误信封被拒绝: %v", err)
	}

	for _, invalid := range []string{
		`{"status":"error"}`,
		`{"status":"ok","gistIdShort":"a","gistUrl":"b","entries":[]}`,
		`{"status":"ok","remoteUpdatedAt":"t","gistIdShort":"a","gistUrl":"b","remoteRevision":-1}`,
		`{"status":"ok","remoteUpdatedAt":"t","gistIdShort":"a","gistUrl":"b","entries":[{"name":"n","kind":"delete"}]}`,
		`{"status":"ok","remoteUpdatedAt":"t","gistIdShort":"a","gistUrl":"b","remoteSkipped":[{"fileName":"f","reason":"other"}]}`,
	} {
		var value ConfigSyncPreviewOutcome
		if err := json.Unmarshal([]byte(invalid), &value); err != nil {
			t.Fatalf("解码 %s: %v", invalid, err)
		}
		if err := value.Validate(); err == nil {
			t.Errorf("接受了非法预览结果 %s", invalid)
		}
	}
}

func TestConfigSyncApplyOutcomeDecodeAndValidate(t *testing.T) {
	var applied ConfigSyncApplyOutcome
	raw := `{"status":"ok","applied":{"added":2,"updated":1,"removed":0,"kept":3},"remoteRevision":5,"backupDir":"C:/data/backups/b1"}`
	if err := json.Unmarshal([]byte(raw), &applied); err != nil {
		t.Fatal(err)
	}
	if applied.Status != ConfigSyncOutcomeOK || applied.Applied.Added != 2 || applied.Applied.Kept != 3 ||
		applied.BackupDir == nil || *applied.BackupDir != "C:/data/backups/b1" {
		t.Fatalf("应用结果解码错误: %+v", applied)
	}
	if err := applied.Validate(); err != nil {
		t.Fatalf("合法应用结果被拒绝: %v", err)
	}

	var upToDate ConfigSyncApplyOutcome
	if err := json.Unmarshal([]byte(`{"status":"up_to_date","applied":{"added":0,"updated":0,"removed":0,"kept":4},"remoteRevision":5}`), &upToDate); err != nil {
		t.Fatal(err)
	}
	if err := upToDate.Validate(); err != nil {
		t.Fatalf("合法 up_to_date 被拒绝: %v", err)
	}

	var errOutcome ConfigSyncApplyOutcome
	if err := json.Unmarshal([]byte(`{"status":"error","error":{"code":"local_invalid","message":"bad"}}`), &errOutcome); err != nil {
		t.Fatal(err)
	}
	if err := errOutcome.Validate(); err != nil {
		t.Fatalf("合法应用错误信封被拒绝: %v", err)
	}

	for _, invalid := range []string{
		`{"status":"error"}`,
		// up_to_date 不产生备份
		`{"status":"up_to_date","remoteRevision":1,"backupDir":"b"}`,
		// ok 必须有备份目录
		`{"status":"ok","remoteRevision":1}`,
		`{"status":"ok","applied":{"added":-1,"updated":0,"removed":0,"kept":0},"remoteRevision":1,"backupDir":"b"}`,
		`{"status":"ok","remoteRevision":-1,"backupDir":"b"}`,
		`{"status":"weird","remoteRevision":1,"backupDir":"b"}`,
	} {
		var value ConfigSyncApplyOutcome
		if err := json.Unmarshal([]byte(invalid), &value); err != nil {
			t.Fatalf("解码 %s: %v", invalid, err)
		}
		if err := value.Validate(); err == nil {
			t.Errorf("接受了非法应用结果 %s", invalid)
		}
	}
}

func TestConfigSyncRestoreOutcomeDecodeAndValidate(t *testing.T) {
	var outcome ConfigSyncRestoreOutcome
	raw := `{"status":"ok","backupDir":"C:/data/backups/b1","safetyBackupDir":"C:/data/backups/safety","itemCount":4}`
	if err := json.Unmarshal([]byte(raw), &outcome); err != nil {
		t.Fatal(err)
	}
	if outcome.Status != ConfigSyncOutcomeOK || outcome.BackupDir != "C:/data/backups/b1" ||
		outcome.SafetyBackupDir != "C:/data/backups/safety" || outcome.ItemCount == nil || *outcome.ItemCount != 4 {
		t.Fatalf("还原结果解码错误: %+v", outcome)
	}
	if err := outcome.Validate(); err != nil {
		t.Fatalf("合法还原结果被拒绝: %v", err)
	}
	// itemCount 允许未知。
	if err := (ConfigSyncRestoreOutcome{Status: ConfigSyncOutcomeOK, BackupDir: "b", SafetyBackupDir: "s"}).Validate(); err != nil {
		t.Fatalf("itemCount=null 的还原结果被拒绝: %v", err)
	}

	var errOutcome ConfigSyncRestoreOutcome
	if err := json.Unmarshal([]byte(`{"status":"error","error":{"code":"not_found","message":"missing"}}`), &errOutcome); err != nil {
		t.Fatal(err)
	}
	if err := errOutcome.Validate(); err != nil {
		t.Fatalf("合法还原错误信封被拒绝: %v", err)
	}

	for _, invalid := range []string{
		`{"status":"error"}`,
		`{"status":"ok","safetyBackupDir":"s"}`,
		`{"status":"ok","backupDir":"b"}`,
		`{"status":"ok","backupDir":"b","safetyBackupDir":"s","itemCount":-1}`,
		`{"status":"weird","backupDir":"b","safetyBackupDir":"s"}`,
	} {
		var value ConfigSyncRestoreOutcome
		if err := json.Unmarshal([]byte(invalid), &value); err != nil {
			t.Fatalf("解码 %s: %v", invalid, err)
		}
		if err := value.Validate(); err == nil {
			t.Errorf("接受了非法还原结果 %s", invalid)
		}
	}
}
