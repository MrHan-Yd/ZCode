package ports

import (
	"context"
	"zcode-native/internal/contracts"
)

// SettingsGateway 仅访问 native base Host Setting owner，不接受 workspace/remote 回退。
type SettingsGateway interface {
	Get(context.Context) (contracts.AppSettings, error)
	Update(context.Context, contracts.SettingsPatch) error
	UpdateDataBaseDir(context.Context, string) error
}

// ClientPreferenceStore 是 native userData 客户端偏好的唯一持久 owner。
type ClientPreferenceStore interface {
	Load(context.Context) (contracts.ClientPreferences, error)
	Save(context.Context, contracts.ClientPreferences) error
}

// SettingsModelCatalogSource 只消费已有模型投影，不创建 Git commit 查询状态。
type SettingsModelCatalogSource interface {
	GetModelCatalog(context.Context) (contracts.GitModelCatalog, error)
}
type SettingsShellCatalogSource interface {
	GetShellOptions(context.Context) ([]contracts.SettingsTerminalShell, error)
}
