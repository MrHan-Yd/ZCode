package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

// ---- fixtures ----

func syncTestClock() time.Time { return time.UnixMilli(1_700_000_000_000) }

func syncInstantSleep(context.Context, time.Duration) bool { return true }

func syncStrPtr(value string) *string { return &value }
func syncIntPtr(value int) *int       { return &value }

func syncConnectedAccountState() contracts.GithubAuthAccountState {
	return contracts.GithubAuthAccountState{
		Connected: true,
		Login:     syncStrPtr("octocat"),
		Name:      syncStrPtr("Octo"),
		AvatarURL: syncStrPtr("https://example.com/avatar.png"),
	}
}

func syncSmartView(revision string) contracts.ModelSmartConfigView {
	return contracts.ModelSmartConfigView{
		FilePath:  "C:/data/model-smart-config.json",
		RemoteURL: "https://example.com/index.json",
		Revision:  revision,
		Present:   true,
		Entries: []contracts.ModelSmartConfigEntry{{
			ProviderID:      syncStrPtr("p"),
			ModelID:         syncStrPtr("m"),
			ReasoningLevels: []string{"low", "high"},
		}},
	}
}

func syncStatusFixture() contracts.ConfigSyncStatus {
	return contracts.ConfigSyncStatus{
		Connected:                 true,
		GistIDShort:               syncStrPtr("abcd1234"),
		GistURL:                   syncStrPtr("https://gist.github.com/abcd1234"),
		LastRemoteRevision:        syncIntPtr(3),
		LocalItemCount:            2,
		LocalFingerprint:          "fingerprint",
		LocalChangedSinceLastSync: true,
		SkippedLocalFiles:         []string{},
		BackupCount:               1,
	}
}

func syncUploadOK() contracts.ConfigSyncUploadOutcome {
	return contracts.ConfigSyncUploadOutcome{
		Status:         contracts.ConfigSyncOutcomeOK,
		GistIDShort:    "abcd1234",
		GistURL:        "https://gist.github.com/abcd1234",
		RemoteRevision: 4,
		ItemCount:      2,
	}
}

func syncPreviewOK(revision int) contracts.ConfigSyncPreviewOutcome {
	return contracts.ConfigSyncPreviewOutcome{
		Status:          contracts.ConfigSyncOutcomeOK,
		RemoteRevision:  revision,
		RemoteUpdatedAt: "2026-01-01T00:00:00.000Z",
		GistIDShort:     "abcd1234",
		GistURL:         "https://gist.github.com/abcd1234",
		Entries: []contracts.ConfigSyncPlanEntry{{
			Name: "p", Kind: contracts.ConfigSyncPlanKindUpdate,
		}},
	}
}

func syncApplyOK() contracts.ConfigSyncApplyOutcome {
	return contracts.ConfigSyncApplyOutcome{
		Status:         contracts.ConfigSyncOutcomeOK,
		Applied:        contracts.ConfigSyncApplied{Added: 0, Updated: 1, Removed: 0, Kept: 1},
		RemoteRevision: 5,
		BackupDir:      syncStrPtr("C:/backups/applied"),
	}
}

func syncBackupListFixture() contracts.ConfigSyncBackupList {
	return contracts.ConfigSyncBackupList{
		BackupRoot: "C:/backups",
		Backups: []contracts.ConfigSyncBackupInfo{{
			BackupDir: "C:/backups/one",
			CreatedAt: 1_700_000_000_000,
			ItemCount: syncIntPtr(2),
		}},
	}
}

func syncRestoreOK() contracts.ConfigSyncRestoreOutcome {
	return contracts.ConfigSyncRestoreOutcome{
		Status:          contracts.ConfigSyncOutcomeOK,
		BackupDir:       "C:/backups/one",
		SafetyBackupDir: "C:/backups/safety",
		ItemCount:       syncIntPtr(2),
	}
}

func waitSyncConfig(t *testing.T, label string, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待同步配置状态超时: %s", label)
}

type syncHookCounter struct {
	mu    sync.Mutex
	count int
}

func (h *syncHookCounter) hook() {
	h.mu.Lock()
	h.count++
	h.mu.Unlock()
}

func (h *syncHookCounter) value() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.count
}
