package app

import (
	"context"
	"sync"

	"zcode-native/internal/contracts"
)

// ---- GitHub fake ----

type fakeGithubAuthGateway struct {
	mu sync.Mutex

	beginResult contracts.GithubAuthBeginResult
	beginErr    error
	beginCalls  int
	beginGate   chan struct{}

	pollResults     []contracts.GithubAuthPollResult
	pollErr         error
	pollCalls       int
	pollDeviceCodes []string
	pollIntervals   []int
	pollGate        chan struct{}

	accountState contracts.GithubAuthAccountState
	accountErr   error
	accountCalls int
	accountGate  chan struct{}

	signOutErr   error
	signOutCalls int
	signOutGate  chan struct{}
}

func syncWaitGate(ctx context.Context, gate chan struct{}) error {
	if gate == nil {
		return nil
	}
	select {
	case <-gate:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (g *fakeGithubAuthGateway) BeginDeviceAuth(ctx context.Context) (contracts.GithubAuthBeginResult, error) {
	g.mu.Lock()
	g.beginCalls++
	result, err, gate := g.beginResult, g.beginErr, g.beginGate
	g.mu.Unlock()
	if waitErr := syncWaitGate(ctx, gate); waitErr != nil {
		return contracts.GithubAuthBeginResult{}, waitErr
	}
	return result, err
}

func (g *fakeGithubAuthGateway) PollDeviceAuth(ctx context.Context, deviceCode string, interval int) (contracts.GithubAuthPollResult, error) {
	g.mu.Lock()
	g.pollCalls++
	g.pollDeviceCodes = append(g.pollDeviceCodes, deviceCode)
	g.pollIntervals = append(g.pollIntervals, interval)
	index := len(g.pollIntervals) - 1
	var result contracts.GithubAuthPollResult
	switch {
	case index < len(g.pollResults):
		result = g.pollResults[index]
	case len(g.pollResults) > 0:
		result = g.pollResults[len(g.pollResults)-1]
	}
	err, gate := g.pollErr, g.pollGate
	g.mu.Unlock()
	if waitErr := syncWaitGate(ctx, gate); waitErr != nil {
		return contracts.GithubAuthPollResult{}, waitErr
	}
	return result, err
}

func (g *fakeGithubAuthGateway) GetAccount(ctx context.Context) (contracts.GithubAuthAccountState, error) {
	g.mu.Lock()
	g.accountCalls++
	state, err, gate := g.accountState, g.accountErr, g.accountGate
	g.mu.Unlock()
	if waitErr := syncWaitGate(ctx, gate); waitErr != nil {
		return contracts.GithubAuthAccountState{}, waitErr
	}
	return state, err
}

func (g *fakeGithubAuthGateway) SignOut(ctx context.Context) error {
	g.mu.Lock()
	g.signOutCalls++
	err, gate := g.signOutErr, g.signOutGate
	g.mu.Unlock()
	if waitErr := syncWaitGate(ctx, gate); waitErr != nil {
		return waitErr
	}
	return err
}

func (g *fakeGithubAuthGateway) counts() (int, int, int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.beginCalls, g.pollCalls, g.accountCalls
}

// ---- smart fake ----

type fakeSmartConfigGateway struct {
	mu sync.Mutex

	readView  contracts.ModelSmartConfigView
	readErr   error
	readCalls int
	readGate  chan struct{}

	syncView  contracts.ModelSmartConfigView
	syncErr   error
	syncCalls int
	syncGate  chan struct{}
}

func (g *fakeSmartConfigGateway) Read(ctx context.Context) (contracts.ModelSmartConfigView, error) {
	g.mu.Lock()
	g.readCalls++
	view, err, gate := g.readView, g.readErr, g.readGate
	g.mu.Unlock()
	if waitErr := syncWaitGate(ctx, gate); waitErr != nil {
		return contracts.ModelSmartConfigView{}, waitErr
	}
	return view, err
}

func (g *fakeSmartConfigGateway) SyncFromRemote(ctx context.Context) (contracts.ModelSmartConfigView, error) {
	g.mu.Lock()
	g.syncCalls++
	view, err, gate := g.syncView, g.syncErr, g.syncGate
	g.mu.Unlock()
	if waitErr := syncWaitGate(ctx, gate); waitErr != nil {
		return contracts.ModelSmartConfigView{}, waitErr
	}
	return view, err
}

func (g *fakeSmartConfigGateway) counts() (int, int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.readCalls, g.syncCalls
}

// ---- provider config sync fake ----

type fakeProviderConfigSyncGateway struct {
	mu sync.Mutex

	status      contracts.ConfigSyncStatus
	statusErr   error
	statusCalls int
	statusGate  chan struct{}

	upload        contracts.ConfigSyncUploadOutcome
	uploadErr     error
	uploadCalls   int
	uploadConfirm []bool
	uploadGate    chan struct{}

	preview      contracts.ConfigSyncPreviewOutcome
	previewErr   error
	previewCalls int
	previewGate  chan struct{}

	apply         contracts.ConfigSyncApplyOutcome
	applyErr      error
	applyCalls    int
	applyStrategy []string
	applyRevision []int
	applyConfirm  []bool
	applyGate     chan struct{}

	backups      contracts.ConfigSyncBackupList
	backupsErr   error
	backupsCalls int
	backupsGate  chan struct{}

	restore      contracts.ConfigSyncRestoreOutcome
	restoreErr   error
	restoreCalls int
	restoreDirs  []string
	restoreGate  chan struct{}
}

func (g *fakeProviderConfigSyncGateway) ConfigSyncStatus(ctx context.Context) (contracts.ConfigSyncStatus, error) {
	g.mu.Lock()
	g.statusCalls++
	status, err, gate := g.status, g.statusErr, g.statusGate
	g.mu.Unlock()
	if waitErr := syncWaitGate(ctx, gate); waitErr != nil {
		return contracts.ConfigSyncStatus{}, waitErr
	}
	return status, err
}

func (g *fakeProviderConfigSyncGateway) ListConfigSyncBackups(ctx context.Context) (contracts.ConfigSyncBackupList, error) {
	g.mu.Lock()
	g.backupsCalls++
	list, err, gate := g.backups, g.backupsErr, g.backupsGate
	g.mu.Unlock()
	if waitErr := syncWaitGate(ctx, gate); waitErr != nil {
		return contracts.ConfigSyncBackupList{}, waitErr
	}
	return list, err
}

func (g *fakeProviderConfigSyncGateway) RestoreConfigSyncBackup(ctx context.Context, backupDir string) (contracts.ConfigSyncRestoreOutcome, error) {
	g.mu.Lock()
	g.restoreCalls++
	g.restoreDirs = append(g.restoreDirs, backupDir)
	outcome, err, gate := g.restore, g.restoreErr, g.restoreGate
	g.mu.Unlock()
	if waitErr := syncWaitGate(ctx, gate); waitErr != nil {
		return contracts.ConfigSyncRestoreOutcome{}, waitErr
	}
	return outcome, err
}

func (g *fakeProviderConfigSyncGateway) SyncConfigToGist(ctx context.Context, confirmSecretUpload bool) (contracts.ConfigSyncUploadOutcome, error) {
	g.mu.Lock()
	g.uploadCalls++
	g.uploadConfirm = append(g.uploadConfirm, confirmSecretUpload)
	outcome, err, gate := g.upload, g.uploadErr, g.uploadGate
	g.mu.Unlock()
	if waitErr := syncWaitGate(ctx, gate); waitErr != nil {
		return contracts.ConfigSyncUploadOutcome{}, waitErr
	}
	return outcome, err
}

func (g *fakeProviderConfigSyncGateway) PreviewConfigFromGist(ctx context.Context) (contracts.ConfigSyncPreviewOutcome, error) {
	g.mu.Lock()
	g.previewCalls++
	outcome, err, gate := g.preview, g.previewErr, g.previewGate
	g.mu.Unlock()
	if waitErr := syncWaitGate(ctx, gate); waitErr != nil {
		return contracts.ConfigSyncPreviewOutcome{}, waitErr
	}
	return outcome, err
}

func (g *fakeProviderConfigSyncGateway) ApplyConfigFromGist(ctx context.Context, strategy string, expectedRemoteRevision int, confirmReplace bool) (contracts.ConfigSyncApplyOutcome, error) {
	g.mu.Lock()
	g.applyCalls++
	g.applyStrategy = append(g.applyStrategy, strategy)
	g.applyRevision = append(g.applyRevision, expectedRemoteRevision)
	g.applyConfirm = append(g.applyConfirm, confirmReplace)
	outcome, err, gate := g.apply, g.applyErr, g.applyGate
	g.mu.Unlock()
	if waitErr := syncWaitGate(ctx, gate); waitErr != nil {
		return contracts.ConfigSyncApplyOutcome{}, waitErr
	}
	return outcome, err
}

func (g *fakeProviderConfigSyncGateway) counts() (status, upload, preview, apply, backups, restore int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.statusCalls, g.uploadCalls, g.previewCalls, g.applyCalls, g.backupsCalls, g.restoreCalls
}

func (g *fakeProviderConfigSyncGateway) applyCallsSnapshot() ([]string, []int, []bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.applyStrategy...), append([]int(nil), g.applyRevision...), append([]bool(nil), g.applyConfirm...)
}

func (g *fakeProviderConfigSyncGateway) uploadConfirmSnapshot() []bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]bool(nil), g.uploadConfirm...)
}

func (g *fakeProviderConfigSyncGateway) restoreDirsSnapshot() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.restoreDirs...)
}
