package contracts

import "testing"

func pluginTestOverview() PluginOverview {
	info := PluginInfo{
		ID:          "pdf@zcode-plugins-official",
		Name:        "pdf",
		Marketplace: OfficialPluginMarketplaceID,
		Source:      "cache",
		Enabled:     true,
		RootPath:    "C:/plugins/pdf",
		Components: []PluginComponentGroup{
			{Kind: "hook", Items: []PluginComponentItem{{Name: "on-save"}}},
			{Kind: "mcp", Items: []PluginComponentItem{{Name: "pdf-tools"}}},
			{Kind: "skill", Items: []PluginComponentItem{}},
		},
		UserConfig: map[string]PluginUserConfigOption{
			"token": {Title: "Token", Sensitive: true, Type: "string"},
		},
	}
	return PluginOverview{
		Marketplaces: []PluginMarketplace{
			{
				ID:          OfficialPluginMarketplaceID,
				Name:        "ZCode Official",
				PluginCount: 2,
				Featured:    []string{"pdf", "notes"},
			},
			{
				ID:          "team-market",
				Name:        "Team market",
				PluginCount: 1,
				LastUpdated: "2026-12-10T00:00:00Z",
			},
		},
		AvailablePlugins: []PluginAvailable{
			{
				ID:          "pdf@zcode-plugins-official",
				Name:        "pdf",
				Marketplace: OfficialPluginMarketplaceID,
				Installed:   true,
				Listing: &PluginStoreListing{
					DisplayName:     "PDF",
					DisplayNameI18n: map[string]string{"zh-CN": "PDF 工具"},
					Category:        "productivity",
					ExamplePrompts:  []string{"Summarize this pdf"},
					DescriptionI18n: map[string]string{"zh-CN": "处理 PDF"},
				},
			},
			{
				ID:          "notes@zcode-plugins-official",
				Name:        "notes",
				Marketplace: OfficialPluginMarketplaceID,
				Listing:     &PluginStoreListing{Category: "productivity"},
			},
			{
				ID:          "team-widget@team-market",
				Name:        "team-widget",
				Marketplace: "team-market",
				Listing:     &PluginStoreListing{Category: "guides"},
			},
		},
		InstalledPlugins: []PluginInstalled{
			{
				ID:            "pdf@zcode-plugins-official",
				Name:          "pdf",
				Marketplace:   OfficialPluginMarketplaceID,
				Enabled:       true,
				Scope:         PluginScopeUser,
				UpdateStatus:  "update-available",
				LatestVersion: "2.0.0",
			},
		},
		RestorableBuiltins: []PluginAvailable{
			{
				ID:          "legacy@zcode-plugins-official",
				Name:        "legacy",
				Marketplace: OfficialPluginMarketplaceID,
			},
		},
		Diagnostics: []PluginDiagnostic{{Code: "scan-empty", Message: "no skills", Severity: "warning", PluginID: info.ID}},
		Capability:  PluginCapability{Supported: true},
		RuntimeInfos: []PluginInfo{
			info,
			{
				ID:          "orphan@gone-market",
				Name:        "orphan",
				Marketplace: "gone-market",
				Source:      "cache",
				RootPath:    "C:/plugins/orphan",
			},
		},
	}
}

func TestPluginOverviewValidateRejectsEmptyIdentity(t *testing.T) {
	overview := pluginTestOverview()
	if err := overview.Validate(); err != nil {
		t.Fatalf("合法概览被拒绝: %v", err)
	}
	overview.Marketplaces[0].ID = ""
	if err := overview.Validate(); err == nil {
		t.Fatal("空市场 id 应被拒绝")
	}
}

func TestBuildPluginStoreItemsJoinsOwnershipAndOrphans(t *testing.T) {
	overview := pluginTestOverview()
	items := BuildPluginStoreItems(overview, true)
	byID := make(map[string]PluginStoreItem, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	pdf, ok := byID["pdf@zcode-plugins-official"]
	if !ok || !pdf.Installed || pdf.Info == nil || pdf.InstalledMeta == nil {
		t.Fatalf("pdf 条目未完成 join: %+v", pdf)
	}
	if !CanUpdatePlugin(pdf) {
		t.Fatal("有更新的安装插件应允许更新")
	}
	legacy, ok := byID["legacy@zcode-plugins-official"]
	if !ok || !legacy.Restorable || legacy.Installed {
		t.Fatalf("可恢复内置状态错误: %+v", legacy)
	}
	orphan, ok := byID["orphan@gone-market"]
	if !ok || !orphan.Orphaned || !orphan.Installed {
		t.Fatalf("孤立插件应仍可见且标记孤立: %+v", orphan)
	}
	if CanUpdatePlugin(orphan) {
		t.Fatal("孤立插件不应允许更新")
	}
}

func TestRestorableDoesNotOverrideMarketplaceOwnership(t *testing.T) {
	overview := pluginTestOverview()
	// 同名 CDN 插件已安装时，restorable 名单不得把它改成 Restore。
	overview.RestorableBuiltins = append(overview.RestorableBuiltins, PluginAvailable{
		ID:          "pdf@zcode-plugins-official",
		Name:        "pdf",
		Marketplace: OfficialPluginMarketplaceID,
	})
	items := BuildPluginStoreItems(overview, true)
	for _, item := range items {
		if item.ID == "pdf@zcode-plugins-official" && (!item.Installed || item.Restorable) {
			t.Fatalf("已有 ownership 的条目被误标为 restorable: %+v", item)
		}
	}
}

func TestPluginStoreGroupingFeaturedAndSearch(t *testing.T) {
	overview := pluginTestOverview()
	items := BuildPluginStoreItems(overview, true)
	featured := SelectFeaturedPluginItems(items, overview.Marketplaces)
	if len(featured) != 2 || featured[0].Name != "pdf" || featured[1].Name != "notes" {
		t.Fatalf("featured 顺序错误: %+v", featured)
	}
	public := make([]PluginStoreItem, 0)
	for _, item := range items {
		if IsPublicPluginMarketplace(item.Marketplace) {
			public = append(public, item)
		}
	}
	groups := GroupPluginItemsByCategory(public, "zh-CN")
	if len(groups) == 0 || groups[len(groups)-1].Category != FallbackPluginCategory {
		t.Fatalf("other 应排最后: %+v", groups)
	}
	if got := PluginDisplayName(public[0], "zh-CN"); got != "PDF 工具" {
		t.Fatalf("中文显示名错误: %q", got)
	}
	personal := GroupPersonalPluginItems(items, overview.Marketplaces)
	if len(personal) != 2 || personal[0].Title != "Team market" || personal[1].Marketplace != "gone-market" {
		t.Fatalf("个人市场分组/排序错误: %+v", personal)
	}
	if got := PluginCategory(personal[0].Items[0]); got != "utilities" {
		t.Fatalf("guides 应归并到 utilities: %q", got)
	}
	results := FilterPluginItems(items, "pdf", "en-US")
	if len(results) != 1 || results[0].ID != "pdf@zcode-plugins-official" {
		t.Fatalf("搜索结果错误: %+v", results)
	}
	if results := FilterPluginItems(items, "team-market", "en-US"); len(results) != 1 {
		t.Fatalf("应按市场 id 搜索命中: %+v", results)
	}
}

func TestPluginDetailComponentGroupsOrderAndEmptyFilter(t *testing.T) {
	info := pluginTestOverview().RuntimeInfos[0]
	groups := PluginDetailComponentGroups(&info, nil)
	if len(groups) != 2 || groups[0].Kind != "mcp" || groups[1].Kind != "hook" {
		t.Fatalf("组件顺序/空组过滤错误: %+v", groups)
	}
	describe := PluginDescribeResult{Components: []PluginComponentGroup{
		{Kind: "agent", Items: []PluginComponentItem{{Name: "a"}}},
		{Kind: "command", Items: []PluginComponentItem{{Name: "c"}}},
	}}
	groups = PluginDetailComponentGroups(nil, &describe)
	if len(groups) != 2 || groups[0].Kind != "command" || groups[1].Kind != "agent" {
		t.Fatalf("describe 组件顺序错误: %+v", groups)
	}
}

func TestSetEnabledResultConsistency(t *testing.T) {
	result := PluginSetEnabledResult{
		Plugin:  PluginInfo{ID: "pdf@zcode-plugins-official", Name: "pdf", Marketplace: OfficialPluginMarketplaceID, Enabled: false},
		Enabled: false,
	}
	if err := result.Validate(); err != nil {
		t.Fatalf("一致结果被拒绝: %v", err)
	}
	result.Enabled = true
	if err := result.Validate(); err == nil {
		t.Fatal("启停结果不一致应被拒绝")
	}
}
