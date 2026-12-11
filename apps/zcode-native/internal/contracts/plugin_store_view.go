package contracts

// OfficialPluginMarketplaceID 是官方市场 id；公开分段与自动刷新只认它。
const OfficialPluginMarketplaceID = "zcode-plugins-official"

// FallbackPluginCategory 是无分类条目的归并区块。
const FallbackPluginCategory = "other"

// PluginCategoryOrder 是公开分段的默认分类顺序。
var PluginCategoryOrder = []string{
	"productivity",
	"developer-tools",
	"utilities",
	"finance",
	"legal",
	"template",
}

// documentPluginRanks 让官方文档插件在类内优先；完整 ID 避免同名个人插件误置顶。
var documentPluginRanks = map[string]int{
	"pdf@" + OfficialPluginMarketplaceID:           0,
	"presentations@" + OfficialPluginMarketplaceID: 1,
	"spreadsheets@" + OfficialPluginMarketplaceID:  2,
	"documents@" + OfficialPluginMarketplaceID:     3,
}

// PluginStoreItem 把 overview 的目录条目、运行时信息与安装记录按完整 ID join 成单一视图模型。
type PluginStoreItem struct {
	ID            string
	Name          string
	Marketplace   string
	Installed     bool
	Restorable    bool
	Orphaned      bool
	Listing       *PluginStoreListing
	Summary       *PluginAvailable
	Info          *PluginInfo
	InstalledMeta *PluginInstalled
}

// PluginCategoryGroup 是公开分段的分类区块。
type PluginCategoryGroup struct {
	Category string
	Items    []PluginStoreItem
}

// PluginPersonalGroup 是个人分段的市场区块。
type PluginPersonalGroup struct {
	Marketplace string
	Title       string
	Items       []PluginStoreItem
}

// BuildPluginStoreItems 生成商店条目宇宙：available ∪ restorable ∪ 实际发现的插件包。
func BuildPluginStoreItems(overview PluginOverview, marketplaceAvailabilityKnown bool) []PluginStoreItem {
	infos := make(map[string]*PluginInfo, len(overview.RuntimeInfos))
	for index := range overview.RuntimeInfos {
		info := overview.RuntimeInfos[index]
		infos[info.ID] = &info
	}
	metas := make(map[string]*PluginInstalled, len(overview.InstalledPlugins))
	for index := range overview.InstalledPlugins {
		meta := overview.InstalledPlugins[index]
		metas[meta.ID] = &meta
	}
	marketplaceIDs := make(map[string]struct{}, len(overview.Marketplaces))
	for _, marketplace := range overview.Marketplaces {
		marketplaceIDs[marketplace.ID] = struct{}{}
	}

	items := make([]PluginStoreItem, 0, len(overview.AvailablePlugins)+len(overview.RestorableBuiltins))
	indexByID := make(map[string]int, len(overview.AvailablePlugins))

	for _, summary := range overview.AvailablePlugins {
		summary := summary
		item := PluginStoreItem{
			ID:            summary.ID,
			Name:          summary.Name,
			Marketplace:   summary.Marketplace,
			Summary:       &summary,
			Info:          infos[summary.ID],
			InstalledMeta: metas[summary.ID],
		}
		item.Installed = summary.Installed || (item.Info != nil && !item.Info.IsPackageMissing())
		if item.Info != nil && item.Info.IsPackageMissing() {
			item.Installed = false
		}
		if summary.Listing != nil {
			listing := *summary.Listing
			item.Listing = &listing
		}
		indexByID[item.ID] = len(items)
		items = append(items, item)
	}

	for _, summary := range overview.RestorableBuiltins {
		summary := summary
		if index, ok := indexByID[summary.ID]; ok {
			existing := &items[index]
			hasOwnership := existing.Installed || existing.InstalledMeta != nil || existing.Info != nil
			if hasOwnership {
				continue
			}
			existing.Installed = false
			existing.Restorable = true
			if existing.Listing == nil && summary.Listing != nil {
				listing := *summary.Listing
				existing.Listing = &listing
			}
			continue
		}
		item := PluginStoreItem{
			ID:          summary.ID,
			Name:        summary.Name,
			Marketplace: summary.Marketplace,
			Restorable:  true,
			Summary:     &summary,
		}
		if summary.Listing != nil {
			listing := *summary.Listing
			item.Listing = &listing
		}
		indexByID[item.ID] = len(items)
		items = append(items, item)
	}

	for index := range overview.RuntimeInfos {
		info := &overview.RuntimeInfos[index]
		if _, ok := indexByID[info.ID]; ok {
			continue
		}
		if info.IsPackageMissing() {
			continue
		}
		_, sourceExists := marketplaceIDs[info.Marketplace]
		items = append(items, PluginStoreItem{
			ID:            info.ID,
			Name:          info.Name,
			Marketplace:   info.Marketplace,
			Installed:     true,
			Info:          info,
			InstalledMeta: metas[info.ID],
			Orphaned:      marketplaceAvailabilityKnown && info.Source == "cache" && !sourceExists,
		})
	}
	return items
}

// PluginUpdatePending 判断更新角标是否有意义。
func PluginUpdatePending(status string) bool {
	return status == "update-available" || status == "version-changed"
}

// CanUpdatePlugin 要求来源仍存在且有更新。
func CanUpdatePlugin(item PluginStoreItem) bool {
	if item.Orphaned || item.InstalledMeta == nil {
		return false
	}
	return PluginUpdatePending(item.InstalledMeta.UpdateStatus)
}

// PluginItemEnabled 返回插件当前启用态；运行时缺失时回退安装记录。
func PluginItemEnabled(item PluginStoreItem) bool {
	if item.Info != nil {
		return item.Info.Enabled
	}
	if item.InstalledMeta != nil {
		return item.InstalledMeta.Enabled
	}
	return false
}

// PluginDetailComponentOrder 是详情页组件分区顺序。
var PluginDetailComponentOrder = []string{"mcp", "skill", "command", "agent", "hook"}

// PluginDetailComponentGroups 选择已安装权威组件或 describe 结果，并按详情顺序过滤空组。
func PluginDetailComponentGroups(info *PluginInfo, describe *PluginDescribeResult) []PluginComponentGroup {
	var groups []PluginComponentGroup
	if info != nil {
		groups = info.Components
	} else if describe != nil {
		groups = describe.Components
	}
	byKind := make(map[string]PluginComponentGroup, len(groups))
	for _, group := range groups {
		if len(group.Items) == 0 {
			continue
		}
		byKind[group.Kind] = group
	}
	ordered := make([]PluginComponentGroup, 0, len(byKind))
	for _, kind := range PluginDetailComponentOrder {
		if group, ok := byKind[kind]; ok {
			ordered = append(ordered, group)
		}
	}
	return ordered
}

// PluginWarnings 返回指定插件的 warning 诊断。
func PluginWarnings(diagnostics []PluginDiagnostic, pluginID string) []PluginDiagnostic {
	result := make([]PluginDiagnostic, 0)
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == "warning" && (pluginID == "" || diagnostic.PluginID == pluginID) {
			result = append(result, diagnostic)
		}
	}
	return result
}
