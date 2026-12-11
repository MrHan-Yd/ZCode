package contracts

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPromptLibraryConfigSyncStatusDecodeAndValidate(t *testing.T) {
	raw := `{
	  "connected": true, "gistIdShort": "abc123", "gistUrl": "https://gist.github.com/x/abc123",
	  "lastRemoteRevision": 3, "lastSyncedAt": 1700000000000, "localItemCount": 2,
	  "localFingerprint": "ff", "localChangedSinceLastSync": false,
	  "skippedLocalFiles": [], "backupCount": 1
	}`
	var status ConfigSyncStatus
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		t.Fatal(err)
	}
	if err := status.Validate(); err != nil {
		t.Fatalf("合法状态被拒绝: %v", err)
	}
	if status.LastRemoteRevision == nil || *status.LastRemoteRevision != 3 {
		t.Fatalf("状态字段解码错误: %+v", status)
	}
	disconnected := status
	disconnected.Connected = false
	if err := disconnected.Validate(); err == nil {
		t.Fatal("未连接却带 gist 字段应被拒绝")
	}
	negative := status
	negative.BackupCount = -1
	if err := negative.Validate(); err == nil {
		t.Fatal("负 backupCount 应被拒绝")
	}
}

func TestConfigSyncDownloadPlanDecodeAndValidate(t *testing.T) {
	raw := `{
	  "status": "ok", "remoteRevision": 4, "remoteUpdatedAt": "2026-12-11T00:00:00Z",
	  "gistIdShort": "abc123", "gistUrl": "https://gist.github.com/x/abc123",
	  "entries": [{"name": "a.md", "kind": "add"}, {"name": "b.md", "kind": "same"}],
	  "localChangedSinceLastSync": true,
	  "remoteSkipped": [{"fileName": "x.txt", "reason": "unknown_file"}]
	}`
	var plan ConfigSyncDownloadPlan
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		t.Fatal(err)
	}
	if err := plan.Validate(); err != nil {
		t.Fatalf("合法下载计划被拒绝: %v", err)
	}
	if plan.RemoteRevision != 4 || len(plan.Entries) != 2 || len(plan.RemoteSkipped) != 1 {
		t.Fatalf("下载计划解码错误: %+v", plan)
	}

	errorPlan := ConfigSyncDownloadPlan{Status: ConfigSyncOutcomeError}
	if err := errorPlan.Validate(); err == nil {
		t.Fatal("error 状态缺少 error 应被拒绝")
	}
	errorPlan.Error = &ConfigSyncError{Code: ConfigSyncErrorConflict, Message: "remote changed"}
	if err := errorPlan.Validate(); err != nil {
		t.Fatalf("error 信封应合法: %v", err)
	}
	invalidEntry := plan
	invalidEntry.Entries = []PlanEntry{{Name: "a.md", Kind: "bogus"}}
	if err := invalidEntry.Validate(); err == nil {
		t.Fatal("非法计划条目应被拒绝")
	}
	missingRevision := plan
	missingRevision.RemoteUpdatedAt = ""
	if err := missingRevision.Validate(); err == nil {
		t.Fatal("缺少 remoteUpdatedAt 应被拒绝")
	}
}

func TestConfigSyncUploadResultValidate(t *testing.T) {
	ok := ConfigSyncUploadResult{
		Status: ConfigSyncOutcomeOK, GistIDShort: "abc", GistURL: "https://gist", RemoteRevision: 1, ItemCount: 3,
	}
	if err := ok.Validate(); err != nil {
		t.Fatalf("合法上传结果被拒绝: %v", err)
	}
	unchanged := ok
	unchanged.Status = ConfigSyncUploadUnchanged
	if err := unchanged.Validate(); err != nil {
		t.Fatalf("unchanged 应合法: %v", err)
	}
	unknown := ok
	unknown.Status = "bogus"
	if err := unknown.Validate(); err == nil {
		t.Fatal("未知上传状态应被拒绝")
	}
	errorResult := ConfigSyncUploadResult{
		Status: ConfigSyncOutcomeError,
		Error: &ConfigSyncError{
			Code:           ConfigSyncErrorSecretWarning,
			Message:        "secret detected",
			SecretWarnings: []SecretWarning{{FileName: "a.md", Line: 2, Pattern: "github_pat"}},
		},
	}
	if err := errorResult.Validate(); err != nil {
		t.Fatalf("secret_warning 信封应合法: %v", err)
	}
	secretWithoutWarnings := ConfigSyncUploadResult{
		Status: ConfigSyncOutcomeError,
		Error:  &ConfigSyncError{Code: ConfigSyncErrorSecretWarning, Message: "x"},
	}
	if err := secretWithoutWarnings.Validate(); err == nil {
		t.Fatal("secret_warning 缺少 secretWarnings 应被拒绝")
	}
}

func TestConfigSyncDownloadResultValidate(t *testing.T) {
	ok := ConfigSyncDownloadResult{
		Status:         ConfigSyncOutcomeOK,
		Applied:        ConfigSyncApplied{Added: 1, Updated: 0, Removed: 0, Kept: 2},
		RemoteRevision: 2,
		BackupDir:      promptString("/backup"),
	}
	if err := ok.Validate(); err != nil {
		t.Fatalf("合法应用结果被拒绝: %v", err)
	}
	missingBackup := ok
	missingBackup.BackupDir = nil
	if err := missingBackup.Validate(); err == nil {
		t.Fatal("ok 缺少 backupDir 应被拒绝")
	}
	upToDate := ok
	upToDate.Status = ConfigSyncApplyUpToDate
	upToDate.BackupDir = nil
	if err := upToDate.Validate(); err != nil {
		t.Fatalf("up_to_date 应合法: %v", err)
	}
	upToDateWithBackup := ok
	upToDateWithBackup.Status = ConfigSyncApplyUpToDate
	if err := upToDateWithBackup.Validate(); err == nil {
		t.Fatal("up_to_date 携带 backupDir 应被拒绝")
	}
	negative := ok
	negative.Applied.Removed = -1
	if err := negative.Validate(); err == nil {
		t.Fatal("负计数应被拒绝")
	}
	conflict := ConfigSyncDownloadResult{
		Status: ConfigSyncOutcomeError,
		Error:  &ConfigSyncError{Code: ConfigSyncErrorConflict, Message: "x"},
	}
	if err := conflict.Validate(); err != nil {
		t.Fatalf("冲突信封应合法: %v", err)
	}
}

func TestConfigSyncRestoreResultValidate(t *testing.T) {
	count := 2
	ok := ConfigSyncRestoreResult{
		Status: ConfigSyncOutcomeOK, BackupDir: "/backup/a", SafetyBackupDir: "/backup/safe", ItemCount: &count,
	}
	if err := ok.Validate(); err != nil {
		t.Fatalf("合法还原结果被拒绝: %v", err)
	}
	missingSafety := ok
	missingSafety.SafetyBackupDir = ""
	if err := missingSafety.Validate(); err == nil {
		t.Fatal("缺少 safetyBackupDir 应被拒绝")
	}
	negative := ok
	negative.ItemCount = promptInt(-1)
	if err := negative.Validate(); err == nil {
		t.Fatal("负 itemCount 应被拒绝")
	}
	errorResult := ConfigSyncRestoreResult{
		Status: ConfigSyncOutcomeError,
		Error:  &ConfigSyncError{Code: ConfigSyncErrorNotFound, Message: "missing"},
	}
	if err := errorResult.Validate(); err != nil {
		t.Fatalf("还原失败信封应合法: %v", err)
	}
}

func TestConfigSyncErrorTextChinese(t *testing.T) {
	cases := map[string]string{
		ConfigSyncErrorNotAuthenticated:  "登录",
		ConfigSyncErrorUnauthorized:      "重新登录",
		ConfigSyncErrorInsufficientScope: "权限",
		ConfigSyncErrorNotFound:          "gist",
		ConfigSyncErrorRateLimited:       "频繁",
		ConfigSyncErrorNetwork:           "网络",
		ConfigSyncErrorTimeout:           "超时",
		ConfigSyncErrorRemoteInvalid:     "远端",
		ConfigSyncErrorTooLarge:          "大小",
		ConfigSyncErrorLocalInvalid:      "不可写",
		ConfigSyncErrorConflict:          "重新预览",
		ConfigSyncErrorBusy:              "进行中",
		ConfigSyncErrorSecretWarning:     "疑似密钥",
	}
	for code, substring := range cases {
		text := ConfigSyncErrorText(ConfigSyncError{Code: code, Message: "technical detail"})
		if !strings.Contains(text, substring) {
			t.Fatalf("%s 的中文解释缺少 %q: %q", code, substring, text)
		}
		if strings.Contains(text, "technical detail") {
			t.Fatalf("%s 不应回显技术细节: %q", code, text)
		}
	}
	unknown := ConfigSyncError{Code: "weird", Message: "technical detail"}
	if got := ConfigSyncErrorText(unknown); got != "technical detail" {
		t.Fatalf("未知码应回退 message: %q", got)
	}
	if got := ConfigSyncErrorText(ConfigSyncError{Code: "weird"}); !strings.Contains(got, "同步失败") {
		t.Fatalf("未知码且无 message 应给通用文案: %q", got)
	}
}

func TestConfigSyncSecretWarningNeverCarriesValue(t *testing.T) {
	raw := `{
	  "code": "secret_warning", "message": "detected",
	  "secretWarnings": [{"fileName": "a.md", "line": 3, "pattern": "github_pat", "value": "ghp_should_not_surface"}]
	}`
	var errValue ConfigSyncError
	if err := json.Unmarshal([]byte(raw), &errValue); err != nil {
		t.Fatal(err)
	}
	if err := errValue.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(errValue.SecretWarnings) != 1 || errValue.SecretWarnings[0].FileName != "a.md" ||
		errValue.SecretWarnings[0].Line != 3 || errValue.SecretWarnings[0].Pattern != "github_pat" {
		t.Fatalf("警告字段解码错误: %+v", errValue.SecretWarnings)
	}
	if text := ConfigSyncErrorText(errValue); strings.Contains(text, "ghp_should_not_surface") {
		t.Fatalf("错误文案不得包含命中值: %q", text)
	}
}

func TestIsValidConfigSyncStrategy(t *testing.T) {
	if !IsValidConfigSyncStrategy(ConfigSyncStrategyMerge) || !IsValidConfigSyncStrategy(ConfigSyncStrategyReplace) {
		t.Fatal("merge/replace 应为合法策略")
	}
	if IsValidConfigSyncStrategy("bogus") || IsValidConfigSyncStrategy("") {
		t.Fatal("其他策略应被拒绝")
	}
}
