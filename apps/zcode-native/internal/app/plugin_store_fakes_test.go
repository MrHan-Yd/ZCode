package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakePluginGateway struct {
	mu sync.Mutex

	overview      contracts.PluginOverview
	overviewKnown bool
	overviewErr   error
	overviewCalls int

	mutationDiags  []contracts.PluginDiagnostic
	mutationErr    error
	operationCalls int

	updateMarketplaceCalls int
	updateMarketplaceID    string
	updateOperationID      string

	installStarted chan struct{}
	installRelease chan struct{}
	cancelCalls    int
	cancelledID    string

	describeResult contracts.PluginDescribeResult
	describeErr    error
	describeCalls  int
}

func (g *fakePluginGateway) Overview(context.Context, contracts.PluginStoreTarget) (contracts.PluginOverview, bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.overviewCalls++
	return g.overview, g.overviewKnown, g.overviewErr
}

func (g *fakePluginGateway) AddMarketplace(context.Context, contracts.PluginStoreTarget, string, string) (contracts.PluginMarketplaceMutation, error) {
	return g.mutation()
}

func (g *fakePluginGateway) RemoveMarketplace(context.Context, contracts.PluginStoreTarget, string) (contracts.PluginMarketplaceMutation, error) {
	return g.mutation()
}

func (g *fakePluginGateway) UpdateMarketplace(_ context.Context, _ contracts.PluginStoreTarget, marketplace, operationID string) (contracts.PluginMarketplaceMutation, error) {
	g.mu.Lock()
	g.updateMarketplaceCalls++
	g.updateMarketplaceID = marketplace
	g.updateOperationID = operationID
	g.mu.Unlock()
	return g.mutation()
}

func (g *fakePluginGateway) mutation() (contracts.PluginMarketplaceMutation, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.operationCalls++
	return contracts.PluginMarketplaceMutation{Diagnostics: g.mutationDiags}, g.mutationErr
}

func (g *fakePluginGateway) Install(ctx context.Context, _ contracts.PluginStoreTarget, _ string, _ string, _ string) (contracts.PluginInstallResult, error) {
	g.mu.Lock()
	g.operationCalls++
	started, release := g.installStarted, g.installRelease
	diags, err := g.mutationDiags, g.mutationErr
	g.mu.Unlock()
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if release != nil {
		select {
		case <-release:
		case <-ctx.Done():
			return contracts.PluginInstallResult{}, ctx.Err()
		}
	}
	return contracts.PluginInstallResult{Diagnostics: diags}, err
}

func (g *fakePluginGateway) Uninstall(context.Context, contracts.PluginStoreTarget, string) (contracts.PluginUninstallResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.operationCalls++
	return contracts.PluginUninstallResult{Diagnostics: g.mutationDiags}, g.mutationErr
}

func (g *fakePluginGateway) Update(context.Context, contracts.PluginStoreTarget, string) (contracts.PluginInstallResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.operationCalls++
	return contracts.PluginInstallResult{Diagnostics: g.mutationDiags}, g.mutationErr
}

func (g *fakePluginGateway) RestoreBuiltin(context.Context, contracts.PluginStoreTarget, string) (contracts.PluginRestoreBuiltinResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.operationCalls++
	return contracts.PluginRestoreBuiltinResult{Diagnostics: g.mutationDiags}, g.mutationErr
}

func (g *fakePluginGateway) SetEnabled(context.Context, contracts.PluginStoreTarget, string, bool, string) (contracts.PluginSetEnabledResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.operationCalls++
	return contracts.PluginSetEnabledResult{}, g.mutationErr
}

func (g *fakePluginGateway) Configure(context.Context, contracts.PluginStoreTarget, string, map[string]any, []string) (contracts.PluginConfigureResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.operationCalls++
	return contracts.PluginConfigureResult{PluginID: "p"}, g.mutationErr
}

func (g *fakePluginGateway) ResetConfig(context.Context, contracts.PluginStoreTarget, string) (contracts.PluginConfigureResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.operationCalls++
	return contracts.PluginConfigureResult{PluginID: "p"}, g.mutationErr
}

func (g *fakePluginGateway) ValidateSource(context.Context, contracts.PluginStoreTarget, string) (contracts.PluginValidateResult, error) {
	return contracts.PluginValidateResult{}, nil
}

func (g *fakePluginGateway) Describe(context.Context, contracts.PluginStoreTarget, string, string) (contracts.PluginDescribeResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.describeCalls++
	return g.describeResult, g.describeErr
}

func (g *fakePluginGateway) CancelOperation(_ context.Context, operationID string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cancelCalls++
	g.cancelledID = operationID
	return true, nil
}

func (g *fakePluginGateway) WatchProgress(context.Context, string) (ports.EventStream, error) {
	return nil, errors.New("no progress stream in fake")
}

func pluginStoreTestOverview() contracts.PluginOverview {
	return contracts.PluginOverview{
		Marketplaces: []contracts.PluginMarketplace{
			{ID: contracts.OfficialPluginMarketplaceID, Name: "Official", PluginCount: 1},
			{ID: "team", Name: "Team", PluginCount: 1, LastUpdated: "2026-12-10"},
		},
		AvailablePlugins: []contracts.PluginAvailable{
			{ID: "pdf@zcode-plugins-official", Name: "pdf", Marketplace: contracts.OfficialPluginMarketplaceID, Installed: true},
		},
		InstalledPlugins: []contracts.PluginInstalled{
			{ID: "pdf@zcode-plugins-official", Name: "pdf", Marketplace: contracts.OfficialPluginMarketplaceID, Scope: contracts.PluginScopeUser, Enabled: true},
		},
		Capability: contracts.PluginCapability{Supported: true},
	}
}

func waitPluginStore(t *testing.T, controller *PluginStoreController, condition func(PluginStoreSnapshot) bool) PluginStoreSnapshot {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		snapshot := controller.Snapshot()
		if condition(snapshot) {
			return snapshot
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待插件商店状态超时: %+v", controller.Snapshot())
	return PluginStoreSnapshot{}
}
