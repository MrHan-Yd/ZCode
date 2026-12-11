package workbench

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type pluginUIGateway struct {
	mu sync.Mutex

	overview contracts.PluginOverview
	known    bool

	addSources    []string
	removeSources []string
	updateSources []string
	installed     []string
	updated       []string
	uninstalled   []string
	restored      []string
	enabled       []string
	configured    []map[string]any
	clearKeys     [][]string
	reset         []string
	describeCalls int
	cancelCalls   int
}

func (g *pluginUIGateway) Overview(context.Context, contracts.PluginStoreTarget) (contracts.PluginOverview, bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.overview, g.known, nil
}

func (g *pluginUIGateway) AddMarketplace(_ context.Context, _ contracts.PluginStoreTarget, source, _ string) (contracts.PluginMarketplaceMutation, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.addSources = append(g.addSources, source)
	return contracts.PluginMarketplaceMutation{}, nil
}

func (g *pluginUIGateway) RemoveMarketplace(_ context.Context, _ contracts.PluginStoreTarget, marketplace string) (contracts.PluginMarketplaceMutation, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.removeSources = append(g.removeSources, marketplace)
	return contracts.PluginMarketplaceMutation{}, nil
}

func (g *pluginUIGateway) UpdateMarketplace(_ context.Context, _ contracts.PluginStoreTarget, marketplace, _ string) (contracts.PluginMarketplaceMutation, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.updateSources = append(g.updateSources, marketplace)
	return contracts.PluginMarketplaceMutation{}, nil
}

func (g *pluginUIGateway) Install(_ context.Context, _ contracts.PluginStoreTarget, pluginName, _ string, _ string) (contracts.PluginInstallResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.installed = append(g.installed, pluginName)
	return contracts.PluginInstallResult{}, nil
}

func (g *pluginUIGateway) Uninstall(_ context.Context, _ contracts.PluginStoreTarget, pluginID string) (contracts.PluginUninstallResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.uninstalled = append(g.uninstalled, pluginID)
	return contracts.PluginUninstallResult{}, nil
}

func (g *pluginUIGateway) Update(_ context.Context, _ contracts.PluginStoreTarget, pluginID string) (contracts.PluginInstallResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.updated = append(g.updated, pluginID)
	return contracts.PluginInstallResult{}, nil
}

func (g *pluginUIGateway) RestoreBuiltin(_ context.Context, _ contracts.PluginStoreTarget, pluginID string) (contracts.PluginRestoreBuiltinResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.restored = append(g.restored, pluginID)
	return contracts.PluginRestoreBuiltinResult{PluginID: pluginID}, nil
}

func (g *pluginUIGateway) SetEnabled(_ context.Context, _ contracts.PluginStoreTarget, pluginID string, enabled bool, _ string) (contracts.PluginSetEnabledResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.enabled = append(g.enabled, pluginID)
	info := contracts.PluginInfo{ID: pluginID, Name: pluginID, Marketplace: contracts.OfficialPluginMarketplaceID, Enabled: enabled}
	return contracts.PluginSetEnabledResult{Plugin: info, Enabled: enabled}, nil
}

func (g *pluginUIGateway) Configure(_ context.Context, _ contracts.PluginStoreTarget, _ string, options map[string]any, clearKeys []string) (contracts.PluginConfigureResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.configured = append(g.configured, options)
	g.clearKeys = append(g.clearKeys, clearKeys)
	return contracts.PluginConfigureResult{PluginID: "pdf@zcode-plugins-official"}, nil
}

func (g *pluginUIGateway) ResetConfig(_ context.Context, _ contracts.PluginStoreTarget, pluginID string) (contracts.PluginConfigureResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.reset = append(g.reset, pluginID)
	return contracts.PluginConfigureResult{PluginID: pluginID}, nil
}

func (g *pluginUIGateway) ValidateSource(context.Context, contracts.PluginStoreTarget, string) (contracts.PluginValidateResult, error) {
	return contracts.PluginValidateResult{}, nil
}

func (g *pluginUIGateway) Describe(context.Context, contracts.PluginStoreTarget, string, string) (contracts.PluginDescribeResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.describeCalls++
	return contracts.PluginDescribeResult{Components: []contracts.PluginComponentGroup{
		{Kind: "skill", Items: []contracts.PluginComponentItem{{Name: "candidate-skill"}}},
	}}, nil
}

func (g *pluginUIGateway) CancelOperation(context.Context, string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cancelCalls++
	return true, nil
}

func (g *pluginUIGateway) WatchProgress(context.Context, string) (ports.EventStream, error) {
	return nil, context.Canceled
}

func pluginUIOverview() contracts.PluginOverview {
	enabled := true
	return contracts.PluginOverview{
		Marketplaces: []contracts.PluginMarketplace{
			{ID: contracts.OfficialPluginMarketplaceID, Name: "ZCode 官方市场", PluginCount: 2, Featured: []string{"pdf"}, LastUpdated: "2026-12-11"},
			{ID: "team-market", Name: "团队市场", PluginCount: 1, LastUpdated: "2026-12-10"},
		},
		AvailablePlugins: []contracts.PluginAvailable{
			{
				ID: "pdf@zcode-plugins-official", Name: "pdf", Marketplace: contracts.OfficialPluginMarketplaceID,
				Installed: true,
				Listing: &contracts.PluginStoreListing{
					DisplayName:    "PDF 工具",
					Category:       "productivity",
					Author:         "ZCode",
					ExamplePrompts: []string{"Summarize this pdf"},
				},
			},
			{ID: "notes@zcode-plugins-official", Name: "notes", Marketplace: contracts.OfficialPluginMarketplaceID, Listing: &contracts.PluginStoreListing{Category: "productivity"}},
			{ID: "team-widget@team-market", Name: "team-widget", Marketplace: "team-market", Listing: &contracts.PluginStoreListing{Category: "utilities"}},
		},
		InstalledPlugins: []contracts.PluginInstalled{
			{ID: "pdf@zcode-plugins-official", Name: "pdf", Marketplace: contracts.OfficialPluginMarketplaceID, Scope: contracts.PluginScopeUser, Enabled: true, UpdateStatus: "update-available", LatestVersion: "2.0"},
		},
		RestorableBuiltins: []contracts.PluginAvailable{
			{ID: "legacy@zcode-plugins-official", Name: "legacy", Marketplace: contracts.OfficialPluginMarketplaceID},
		},
		Capability: contracts.PluginCapability{Supported: true},
		RuntimeInfos: []contracts.PluginInfo{
			{
				ID: "pdf@zcode-plugins-official", Name: "pdf", Marketplace: contracts.OfficialPluginMarketplaceID,
				Source: "cache", Enabled: true, RootPath: "C:/plugins/pdf",
				Components: []contracts.PluginComponentGroup{
					{Kind: "skill", Items: []contracts.PluginComponentItem{{Name: "demo-skill", Description: "PDF helper"}}},
					{Kind: "mcp", Items: []contracts.PluginComponentItem{{Name: "pdf-mcp"}}},
				},
				UserConfig: map[string]contracts.PluginUserConfigOption{
					"token":   {Title: "Token", Sensitive: true, Type: "string"},
					"enabled": {Title: "Enabled", Type: "boolean"},
					"limit":   {Title: "Limit", Type: "number"},
				},
				ConfiguredOptions: map[string]any{"token": "old", "enabled": enabled, "limit": 5},
			},
		},
	}
}

func newPluginUITest(t *testing.T) (*View, *ui.Tester, *app.PluginStoreController, *pluginUIGateway, *app.DraftController) {
	t.Helper()
	gateway := &pluginUIGateway{overview: pluginUIOverview(), known: true}
	controller := app.NewPluginStoreController(gateway, nil)
	deps := testDeps()
	scope := contracts.WorkspaceScope{WorkspacePath: "/tmp/nd34-workspace", WorkspacePurpose: contracts.WorkspacePurposeProject}
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatal(err)
	}
	deps.Plugins = controller
	view := New(deps)
	view.openSettings("plugin")
	tester := ui.NewTester(view.Content, 1280, 900)
	tester.Frame()
	return view, tester, controller, gateway, deps.Drafts
}

func waitPluginUI(t *testing.T, tester *ui.Tester, controller *app.PluginStoreController, condition func(app.PluginStoreSnapshot) bool) app.PluginStoreSnapshot {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		snapshot := controller.Snapshot()
		if condition(snapshot) {
			return snapshot
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待插件界面超时: %+v", controller.Snapshot())
	return app.PluginStoreSnapshot{}
}

func waitPluginUIIdle(t *testing.T, tester *ui.Tester, controller *app.PluginStoreController) app.PluginStoreSnapshot {
	return waitPluginUI(t, tester, controller, func(snapshot app.PluginStoreSnapshot) bool {
		return snapshot.Loaded && snapshot.Busy == "" && !snapshot.Refreshing && !snapshot.Loading
	})
}
