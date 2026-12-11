package contracts

import (
	"sort"
	"strings"
)

// ResolveLocalizedText 按精确 locale → 语言前缀 → 基础文本解析本地化字符串。
func ResolveLocalizedText(locale, base string, i18n map[string]string) string {
	if len(i18n) > 0 {
		normalized := strings.TrimSpace(locale)
		if exact, ok := i18n[normalized]; ok && strings.TrimSpace(exact) != "" {
			return exact
		}
		language := strings.ToLower(strings.SplitN(normalized, "-", 2)[0])
		for key, value := range i18n {
			if strings.ToLower(strings.SplitN(key, "-", 2)[0]) == language && strings.TrimSpace(value) != "" {
				return value
			}
		}
	}
	return base
}

// ResolveLocalizedList 解析本地化列表，空列表回退基础列表。
func ResolveLocalizedList(locale string, base []string, i18n map[string][]string) []string {
	if len(i18n) > 0 {
		normalized := strings.TrimSpace(locale)
		if exact, ok := i18n[normalized]; ok && len(exact) > 0 {
			return exact
		}
		language := strings.ToLower(strings.SplitN(normalized, "-", 2)[0])
		for key, value := range i18n {
			if strings.ToLower(strings.SplitN(key, "-", 2)[0]) == language && len(value) > 0 {
				return value
			}
		}
	}
	if len(base) == 0 {
		return nil
	}
	return base
}

// PluginDisplayName 返回商店显示名；listing 本地化优先，其次 manifest/目录名称。
func PluginDisplayName(item PluginStoreItem, locale string) string {
	if item.Listing != nil {
		name := ResolveLocalizedText(locale, item.Listing.DisplayName, item.Listing.DisplayNameI18n)
		if strings.TrimSpace(name) != "" {
			return name
		}
	}
	if item.Info != nil && strings.TrimSpace(item.Info.Name) != "" {
		return item.Info.Name
	}
	if item.Summary != nil && strings.TrimSpace(item.Summary.Name) != "" {
		return item.Summary.Name
	}
	if item.InstalledMeta != nil && strings.TrimSpace(item.InstalledMeta.Name) != "" {
		return item.InstalledMeta.Name
	}
	return item.Name
}

// PluginDescription 返回本地化描述；缺失时返回空串。
func PluginDescription(item PluginStoreItem, locale string) string {
	base := ""
	switch {
	case item.Summary != nil && strings.TrimSpace(item.Summary.Description) != "":
		base = item.Summary.Description
	case item.Info != nil && strings.TrimSpace(item.Info.Description) != "":
		base = item.Info.Description
	case item.InstalledMeta != nil:
		base = item.InstalledMeta.Description
	}
	if item.Listing != nil && len(item.Listing.DescriptionI18n) > 0 {
		return ResolveLocalizedText(locale, base, item.Listing.DescriptionI18n)
	}
	return base
}

// PluginExamplePrompts 返回本地化示例提示词。
func PluginExamplePrompts(item PluginStoreItem, locale string) []string {
	if item.Listing == nil {
		return nil
	}
	return ResolveLocalizedList(locale, item.Listing.ExamplePrompts, item.Listing.ExamplePromptsI18n)
}

// ResolvePluginCategory 归并 guides 到 utilities；空值返回空串。
func ResolvePluginCategory(category string) string {
	normalized := strings.TrimSpace(category)
	if normalized == "guides" {
		return "utilities"
	}
	return normalized
}

// PluginCategory 返回条目的分类区块键；无分类归 other。
func PluginCategory(item PluginStoreItem) string {
	if item.Listing != nil {
		if category := ResolvePluginCategory(item.Listing.Category); category != "" {
			return category
		}
	}
	return FallbackPluginCategory
}

// PluginAuthor 返回 listing/manifest 的作者。
func PluginAuthor(item PluginStoreItem) string {
	if item.Listing != nil && strings.TrimSpace(item.Listing.Author) != "" {
		return item.Listing.Author
	}
	if item.Info != nil {
		return item.Info.Author
	}
	return ""
}

// IsPublicPluginMarketplace 判断来源是否属于公开分段。
func IsPublicPluginMarketplace(marketplace string) bool {
	return marketplace == OfficialPluginMarketplaceID
}

// MarketplaceDisplayName 优先使用概览名称，缺失回退原始 id。
func MarketplaceDisplayName(marketplaceID string, marketplaces []PluginMarketplace) string {
	for _, marketplace := range marketplaces {
		if marketplace.ID == marketplaceID && strings.TrimSpace(marketplace.Name) != "" {
			return marketplace.Name
		}
	}
	return marketplaceID
}

// SortPluginStoreItems 按分类顺序、文档插件优先级、显示名稳定排序。
func SortPluginStoreItems(items []PluginStoreItem, locale string) {
	sort.SliceStable(items, func(i, j int) bool {
		if rank := comparePluginCategory(PluginCategory(items[i]), PluginCategory(items[j])); rank != 0 {
			return rank < 0
		}
		if rank := compareDocumentPluginPriority(items[i].ID, items[j].ID); rank != 0 {
			return rank < 0
		}
		leftName := strings.ToLower(PluginDisplayName(items[i], locale))
		rightName := strings.ToLower(PluginDisplayName(items[j], locale))
		if leftName != rightName {
			return leftName < rightName
		}
		return items[i].ID < items[j].ID
	})
}

func comparePluginCategory(left, right string) int {
	if left == right {
		return 0
	}
	if left == FallbackPluginCategory {
		return 1
	}
	if right == FallbackPluginCategory {
		return -1
	}
	leftRank, rightRank := categoryRank(left), categoryRank(right)
	if leftRank != rightRank {
		return leftRank - rightRank
	}
	return strings.Compare(left, right)
}

func categoryRank(category string) int {
	for index, known := range PluginCategoryOrder {
		if known == category {
			return index
		}
	}
	// 未知分类排在已知分类之后、other 之前。
	return len(PluginCategoryOrder) + 100
}

func compareDocumentPluginPriority(leftID, rightID string) int {
	left, leftOK := documentPluginRanks[leftID]
	right, rightOK := documentPluginRanks[rightID]
	if leftOK && rightOK {
		return left - right
	}
	if leftOK {
		return -1
	}
	if rightOK {
		return 1
	}
	return 0
}

// GroupPluginItemsByCategory 生成公开分段分类区块，other 排最后。
func GroupPluginItemsByCategory(items []PluginStoreItem, locale string) []PluginCategoryGroup {
	sorted := append([]PluginStoreItem(nil), items...)
	SortPluginStoreItems(sorted, locale)
	groups := make([]PluginCategoryGroup, 0, len(PluginCategoryOrder)+2)
	indexByCategory := make(map[string]int)
	for _, item := range sorted {
		category := PluginCategory(item)
		index, ok := indexByCategory[category]
		if !ok {
			index = len(groups)
			indexByCategory[category] = index
			groups = append(groups, PluginCategoryGroup{Category: category})
		}
		groups[index].Items = append(groups[index].Items, item)
	}
	return groups
}

// SelectFeaturedPluginItems 按官方市场的 featured 名单顺序取条目并去重。
func SelectFeaturedPluginItems(items []PluginStoreItem, marketplaces []PluginMarketplace) []PluginStoreItem {
	byName := make(map[string]PluginStoreItem, len(items))
	for _, item := range items {
		if _, exists := byName[item.Name]; !exists {
			byName[item.Name] = item
		}
	}
	featured := make([]PluginStoreItem, 0)
	seen := make(map[string]struct{})
	for _, marketplace := range marketplaces {
		if !IsPublicPluginMarketplace(marketplace.ID) {
			continue
		}
		for _, name := range marketplace.Featured {
			item, ok := byName[name]
			if !ok {
				continue
			}
			if _, exists := seen[item.ID]; exists {
				continue
			}
			seen[item.ID] = struct{}{}
			featured = append(featured, item)
		}
	}
	return featured
}

// FilterPluginItems 在名称/ID/来源/本地化显示名/描述/分类/作者中做包含匹配。
func FilterPluginItems(items []PluginStoreItem, query, locale string) []PluginStoreItem {
	keyword := strings.ToLower(strings.TrimSpace(query))
	if keyword == "" {
		return nil
	}
	result := make([]PluginStoreItem, 0, len(items))
	for _, item := range items {
		haystack := []string{
			item.Name,
			item.ID,
			item.Marketplace,
			PluginDisplayName(item, locale),
			PluginDescription(item, locale),
			PluginCategory(item),
			PluginAuthor(item),
		}
		if item.Listing != nil {
			haystack = append(haystack, item.Listing.DisplayName)
			for _, name := range item.Listing.DisplayNameI18n {
				haystack = append(haystack, name)
			}
		}
		matched := false
		for _, candidate := range haystack {
			if strings.Contains(strings.ToLower(candidate), keyword) {
				matched = true
				break
			}
		}
		if matched {
			result = append(result, item)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		return strings.ToLower(PluginDisplayName(result[i], locale)) <
			strings.ToLower(PluginDisplayName(result[j], locale))
	})
	return result
}

// SortInstalledStripItems 排序已安装条：文档插件 → 内置 → 安装时间倒序 → 名称。
func SortInstalledStripItems(items []PluginStoreItem, locale string) {
	sort.SliceStable(items, func(i, j int) bool {
		if rank := compareDocumentPluginPriority(items[i].ID, items[j].ID); rank != 0 {
			return rank < 0
		}
		leftBuiltin := items[i].Info != nil && items[i].Info.Source != "cache"
		rightBuiltin := items[j].Info != nil && items[j].Info.Source != "cache"
		if leftBuiltin != rightBuiltin {
			return leftBuiltin
		}
		if !leftBuiltin {
			leftAt, rightAt := "", ""
			if items[i].InstalledMeta != nil {
				leftAt = items[i].InstalledMeta.InstalledAt
			}
			if items[j].InstalledMeta != nil {
				rightAt = items[j].InstalledMeta.InstalledAt
			}
			if leftAt != rightAt {
				return leftAt > rightAt
			}
		}
		return strings.ToLower(PluginDisplayName(items[i], locale)) <
			strings.ToLower(PluginDisplayName(items[j], locale))
	})
}

// SortMarketplaceSources 官方置顶，其余按最近刷新倒序、名称、id。
func SortMarketplaceSources(marketplaces []PluginMarketplace) {
	sort.SliceStable(marketplaces, func(i, j int) bool {
		leftOfficial := IsPublicPluginMarketplace(marketplaces[i].ID)
		rightOfficial := IsPublicPluginMarketplace(marketplaces[j].ID)
		if leftOfficial != rightOfficial {
			return leftOfficial
		}
		if marketplaces[i].LastUpdated != marketplaces[j].LastUpdated {
			return marketplaces[i].LastUpdated > marketplaces[j].LastUpdated
		}
		if marketplaces[i].Name != marketplaces[j].Name {
			return marketplaces[i].Name < marketplaces[j].Name
		}
		return marketplaces[i].ID < marketplaces[j].ID
	})
}

// GroupPersonalPluginItems 按个人市场分组，最近刷新的市场在前。
func GroupPersonalPluginItems(items []PluginStoreItem, marketplaces []PluginMarketplace) []PluginPersonalGroup {
	groups := make([]PluginPersonalGroup, 0)
	indexByMarketplace := make(map[string]int)
	for _, item := range items {
		if IsPublicPluginMarketplace(item.Marketplace) {
			continue
		}
		index, ok := indexByMarketplace[item.Marketplace]
		if !ok {
			index = len(groups)
			indexByMarketplace[item.Marketplace] = index
			groups = append(groups, PluginPersonalGroup{
				Marketplace: item.Marketplace,
				Title:       MarketplaceDisplayName(item.Marketplace, marketplaces),
			})
		}
		groups[index].Items = append(groups[index].Items, item)
	}
	lastUpdated := make(map[string]string, len(marketplaces))
	for _, marketplace := range marketplaces {
		lastUpdated[marketplace.ID] = marketplace.LastUpdated
	}
	sort.SliceStable(groups, func(i, j int) bool {
		leftAt := lastUpdated[groups[i].Marketplace]
		rightAt := lastUpdated[groups[j].Marketplace]
		if leftAt != rightAt {
			return leftAt > rightAt
		}
		return groups[i].Title < groups[j].Title
	})
	for index := range groups {
		sort.SliceStable(groups[index].Items, func(i, j int) bool {
			return strings.ToLower(PluginDisplayName(groups[index].Items[i], "")) <
				strings.ToLower(PluginDisplayName(groups[index].Items[j], ""))
		})
	}
	return groups
}
