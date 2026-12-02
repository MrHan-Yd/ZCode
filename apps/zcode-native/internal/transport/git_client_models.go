package transport

import (
	"bytes"
	"context"
	"encoding/json"

	"zcode-native/internal/contracts"
)

// view 的 config 只校验对象边界，不把它投影或记录到原生目录，避免携带凭据。
type gitModelSelectionViewWire struct {
	Revision  int `json:"revision"`
	Providers []struct {
		ProviderID   string  `json:"providerId"`
		ProviderName *string `json:"providerName"`
		Models       []struct {
			ModelID string `json:"modelId"`
		} `json:"models"`
	} `json:"providers"`
	PreferredSelection json.RawMessage `json:"preferredSelection"`
}

var gitModelConfigWire = gitWireRule{kind: "object", allowExtra: true}
var gitModelViewWire = gitWireObject(map[string]gitWireRule{
	"revision": gitWireCount,
	"providers": gitWireArray(gitWireObject(map[string]gitWireRule{
		"providerId": gitWireName, "providerName": gitWireOptional(gitWireNullString),
		"templateId": gitWireOptional(gitWireNullString), "config": gitModelConfigWire,
		"models": gitWireArray(gitWireObject(map[string]gitWireRule{"modelId": gitWireName, "config": gitModelConfigWire})),
	})),
	"preferredSelection": gitWireOptional(gitSelectionSchema),
	"effectiveSelection": gitWireOptional(gitWireNullable(gitSelectionSchema)),
	"selectionIssue":     gitWireOptional(gitWireEnum("selection-missing", "account-connection-unavailable", "provider-not-found", "model-not-found", "reasoning-level-missing", "reasoning-level-not-supported")),
})

var gitSettingsProjectionWire = gitWireRule{
	kind: "object", allowExtra: true,
	fields: map[string]gitWireRule{
		"gitCommitMessageModelSelection": gitWireOptional(gitWireNullable(gitSelectionSchema)),
	},
}

// GetModelCatalog 只合并公开的可选模型投影与独立 Git 设置，不读取 provider-settings。
func (c *GitClient) GetModelCatalog(ctx context.Context) (contracts.GitModelCatalog, error) {
	raw, err := c.call(ctx, ChannelModelSelection, "getView", []any{})
	if err != nil {
		return contracts.GitModelCatalog{}, err
	}
	view, err := gitDecode[gitModelSelectionViewWire](raw, gitModelViewWire)
	if err != nil {
		return contracts.GitModelCatalog{}, err
	}
	catalog := contracts.GitModelCatalog{Revision: view.Revision, Models: []contracts.GitModelOption{}}
	for _, provider := range view.Providers {
		for _, model := range provider.Models {
			catalog.Models = append(catalog.Models, contracts.GitModelOption{
				ProviderID: provider.ProviderID, ProviderName: contracts.GitString(provider.ProviderName), ModelID: model.ModelID,
			})
		}
	}
	if len(view.PreferredSelection) != 0 {
		catalog.PreferredSelection, err = gitDecodeSelection(view.PreferredSelection)
		if err != nil {
			return contracts.GitModelCatalog{}, err
		}
	}
	// 第二条 RPC 重新解析来源；不能在 Host 重连后继续使用第一条 RPC 的旧连接。
	raw, err = c.call(ctx, ChannelSetting, "get", []any{})
	if err != nil {
		return contracts.GitModelCatalog{}, err
	}
	settings, err := gitDecode[struct {
		Selection json.RawMessage `json:"gitCommitMessageModelSelection"`
	}](raw, gitSettingsProjectionWire)
	if err != nil {
		return contracts.GitModelCatalog{}, err
	}
	if len(settings.Selection) != 0 && !bytes.Equal(bytes.TrimSpace(settings.Selection), []byte("null")) {
		catalog.ConfiguredSelection, err = gitDecodeSelection(settings.Selection)
		if err != nil {
			return contracts.GitModelCatalog{}, err
		}
	}
	return catalog, nil
}

// SetCommitMessageSelection 只调用 ISettingService.update(patch)，nil 显式重置为 null。
func (c *GitClient) SetCommitMessageSelection(ctx context.Context, selection *contracts.DraftModelSelection) error {
	wire, err := gitEncodeSelection(selection)
	if err != nil {
		return err
	}
	raw, err := c.call(ctx, ChannelSetting, "update", []any{map[string]any{"gitCommitMessageModelSelection": wire}})
	if err != nil {
		return err
	}
	return gitDecodeVoid(raw)
}
