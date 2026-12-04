package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// ModelProviderGateway 只访问窗口 base Host 的 provider-settings 服务。
// 不接收 workspace 参数做配置写入；连接测试使用独立输入中的本地 workspace。
type ModelProviderGateway interface {
	GetView(context.Context) (contracts.ModelProviderView, error)
	Refresh(context.Context, string) (contracts.ModelProviderView, error)
	CreateProvider(context.Context, contracts.ProviderCreateRequest) (contracts.ProviderCreationResult, error)
	SaveProvider(context.Context, contracts.ProviderSaveRequest) (contracts.ModelProviderView, error)
	DeleteProvider(context.Context, string) (contracts.ModelProviderView, error)
	AddModel(context.Context, contracts.ProviderAddModelRequest) (contracts.ModelProviderView, error)
	SaveModelDraft(context.Context, contracts.ProviderModelDraftRequest) (contracts.ModelProviderView, error)
	SetModelEnabled(context.Context, string, string, bool) (contracts.ModelProviderView, error)
	DeleteModel(context.Context, string, string) (contracts.ModelProviderView, error)
	TestConnectivity(context.Context, contracts.ProviderConnectivityInput) (contracts.ProviderConnectivityResult, error)
}
