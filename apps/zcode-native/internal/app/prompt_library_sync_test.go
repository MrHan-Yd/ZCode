package app

import (
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

func TestPromptLibraryControllerSyncCapabilityUnavailable(t *testing.T) {
	fake := &promptLibraryFake{
		listResult: promptLibraryFixtureResult(),
		statusErr:  &contracts.BridgeError{Code: contracts.ProtocolErrorMethodNotFound, Message: "Method not found: getSyncStatus"},
	}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	controller.EnsureLoaded(false)
	snapshot := waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return snapshot.Loaded && snapshot.Busy == ""
	})
	if snapshot.Sync.Available {
		t.Fatalf("Method not found 时同步应不可用: %+v", snapshot.Sync)
	}
	controller.CheckSync()
	time.Sleep(20 * time.Millisecond)
	if controller.Snapshot().Sync.Available {
		t.Fatal("缺失方法再次探测仍应不可用")
	}
}

func TestPromptLibraryControllerSecretWarningsStopUpload(t *testing.T) {
	fake := &promptLibraryFake{listResult: promptLibraryFixtureResult()}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	controller.EnsureLoaded(false)
	waitPromptIdle(t, controller)

	fake.mu.Lock()
	fake.uploadResult = contracts.ConfigSyncUploadResult{
		Status: contracts.ConfigSyncOutcomeError,
		Error: &contracts.ConfigSyncError{
			Code:           contracts.ConfigSyncErrorSecretWarning,
			Message:        "secret",
			SecretWarnings: []contracts.SecretWarning{{FileName: "a.md", Line: 2, Pattern: "github_pat"}},
		},
	}
	fake.mu.Unlock()
	controller.Upload(false)
	snapshot := waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return len(snapshot.Sync.SecretWarnings) == 1 && snapshot.Busy == ""
	})
	if snapshot.Sync.Error != "" {
		t.Fatalf("secret_warning 不应写普通错误: %q", snapshot.Sync.Error)
	}
	if fake.lastUpload() {
		t.Fatal("首次上传不得自动确认 secret")
	}

	fake.mu.Lock()
	fake.uploadResult = contracts.ConfigSyncUploadResult{
		Status: contracts.ConfigSyncUploadUnchanged, GistIDShort: "abc", GistURL: "https://gist", RemoteRevision: 1, ItemCount: 2,
	}
	fake.mu.Unlock()
	controller.Upload(true)
	snapshot = waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return len(snapshot.Sync.SecretWarnings) == 0 && snapshot.Notice != "" && snapshot.Busy == ""
	})
	if !fake.lastUpload() {
		t.Fatal("确认后应携带 confirmSecretUpload=true")
	}
	if snapshot.Notice == "" {
		t.Fatal("上传成功应写 Notice")
	}
}

func TestPromptLibraryControllerApplyConflictClearsPlan(t *testing.T) {
	fake := &promptLibraryFake{listResult: promptLibraryFixtureResult()}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	controller.EnsureLoaded(false)
	waitPromptIdle(t, controller)

	plan := contracts.ConfigSyncDownloadPlan{
		Status: contracts.ConfigSyncOutcomeOK, RemoteRevision: 7, RemoteUpdatedAt: "2026-12-11T00:00:00Z",
		GistIDShort: "abc", GistURL: "https://gist",
		Entries: []contracts.PlanEntry{{Name: "a.md", Kind: contracts.ConfigSyncPlanKindAdd}},
	}
	fake.mu.Lock()
	fake.previewResult = plan
	fake.mu.Unlock()
	controller.PreviewDownload()
	waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return snapshot.Sync.Plan != nil && snapshot.Busy == ""
	})

	fake.mu.Lock()
	fake.applyResult = contracts.ConfigSyncDownloadResult{
		Status: contracts.ConfigSyncOutcomeError,
		Error:  &contracts.ConfigSyncError{Code: contracts.ConfigSyncErrorConflict, Message: "changed"},
	}
	fake.mu.Unlock()
	controller.ApplyDownload(contracts.ConfigSyncStrategyMerge)
	snapshot := waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return snapshot.Sync.Plan == nil && snapshot.Sync.Error != "" && snapshot.Busy == ""
	})
	apply := fake.lastApply()
	if apply.revision != 7 || apply.confirm || apply.strategy != contracts.ConfigSyncStrategyMerge {
		t.Fatalf("apply 应使用计划 revision 且 merge 不确认: %+v", apply)
	}
	if snapshot.Sync.Error == "" {
		t.Fatal("conflict 应写 Sync.Error")
	}

	// replace 需要显式确认；成功清空 plan 并重读。
	fake.mu.Lock()
	fake.previewResult = plan
	fake.applyResult = contracts.ConfigSyncDownloadResult{
		Status: contracts.ConfigSyncOutcomeOK, RemoteRevision: 8,
		Applied: contracts.ConfigSyncApplied{Added: 1}, BackupDir: promptStringPtr("/backup"),
	}
	fake.mu.Unlock()
	controller.PreviewDownload()
	waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return snapshot.Sync.Plan != nil && snapshot.Busy == ""
	})
	listsBefore, _ := fake.counts()
	controller.ApplyDownload(contracts.ConfigSyncStrategyReplace)
	snapshot = waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return snapshot.Sync.Plan == nil && snapshot.Notice != "" && snapshot.Busy == ""
	})
	if apply := fake.lastApply(); !apply.confirm || apply.strategy != contracts.ConfigSyncStrategyReplace {
		t.Fatalf("replace 应确认: %+v", apply)
	}
	waitFakeLists(t, fake, listsBefore+1)
}

func promptStringPtr(value string) *string { return &value }

func TestPromptLibraryControllerRestoreOnlyKnownBackup(t *testing.T) {
	fake := &promptLibraryFake{listResult: promptLibraryFixtureResult()}
	controller := NewPromptLibraryController(fake, nil)
	defer controller.Close()
	controller.EnsureLoaded(false)
	waitPromptIdle(t, controller)

	controller.RestoreSyncBackup("/unknown")
	if len(fake.restoreCalls()) != 0 {
		t.Fatal("未知备份目录不得提交")
	}
	if controller.Snapshot().Sync.Error == "" {
		t.Fatal("未知备份目录应写 Sync.Error")
	}

	fake.mu.Lock()
	fake.backupsResult = contracts.ConfigSyncBackupList{
		BackupRoot: "/b",
		Backups:    []contracts.ConfigSyncBackupInfo{{BackupDir: "/b/1", CreatedAt: 1}},
	}
	fake.mu.Unlock()
	controller.ListSyncBackups()
	waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return snapshot.Sync.RestoreBackups != nil && snapshot.Busy == ""
	})

	fake.mu.Lock()
	fake.restoreResult = contracts.ConfigSyncRestoreResult{
		Status: contracts.ConfigSyncOutcomeOK, BackupDir: "/b/1", SafetyBackupDir: "/b/2",
	}
	fake.mu.Unlock()
	controller.RestoreSyncBackup("/b/1")
	waitPromptSnapshot(t, controller, func(snapshot PromptLibrarySnapshot) bool {
		return snapshot.Sync.RestoreBackups == nil && snapshot.Notice != "" && snapshot.Busy == ""
	})
	restores := fake.restoreCalls()
	if len(restores) != 1 || restores[0] != "/b/1" {
		t.Fatalf("还原目录错误: %v", restores)
	}
}
