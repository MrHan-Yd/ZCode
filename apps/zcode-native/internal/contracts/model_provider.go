package contracts

// ModelProviderView 是 provider-settings 服务的读取投影；不是第二份 Provider 配置权威。
// 原生只消费当前 Registry 解析结果，所有写入仍经 ProviderSettingsFacade。
type ModelProviderView struct {
	Revision          int                     `json:"revision"`
	ProviderOrder     []string                `json:"providerOrder"`
	ProviderTemplates []ModelProviderTemplate `json:"providerTemplates"`
	Providers         []ModelProvider         `json:"providers"`
}

type ModelProviderTemplate struct {
	TemplateID      string            `json:"templateId"`
	TemplateNameMap map[string]string `json:"templateNameMap"`
	Config          ProviderConfig    `json:"config"`
}

// ModelProvider 只包含设置页需要的规则元数据与投影；accountState 等未消费字段由 json 忽略。
type ModelProvider struct {
	ProviderID             string               `json:"providerId"`
	ProviderName           *string              `json:"providerName"`
	TemplateID             *string              `json:"templateId"`
	Enabled                bool                 `json:"enabled"`
	Executable             bool                 `json:"executable"`
	EffectiveBuiltinConfig *ProviderConfig      `json:"effectiveBuiltinConfig"`
	PersonalConfig         *ProviderConfig      `json:"personalConfig"`
	EffectiveConfig        ProviderConfig       `json:"effectiveConfig"`
	Issues                 []ProviderIssue      `json:"issues"`
	Models                 []ModelProviderModel `json:"models"`
}

type ModelProviderModel struct {
	Kind                   string          `json:"kind"`
	ModelID                string          `json:"modelId"`
	Builtin                bool            `json:"builtin"`
	EffectiveBuiltinConfig ModelConfig     `json:"effectiveBuiltinConfig"`
	PersonalExactConfig    *ModelConfig    `json:"personalExactConfig"`
	UseRecommendedConfig   *bool           `json:"useRecommendedConfig"`
	EffectiveConfig        ModelConfig     `json:"effectiveConfig"`
	Enabled                bool            `json:"enabled"`
	Executable             bool            `json:"executable"`
	Selectable             bool            `json:"selectable"`
	Issues                 []ProviderIssue `json:"issues"`
}

type ProviderIssue struct {
	Code    string   `json:"code"`
	Path    []string `json:"path"`
	Message string   `json:"message"`
}

type ProviderConfig struct {
	Group            *string               `json:"group"`
	Logo             *ProviderLogo         `json:"logo"`
	Access           *ProviderAccessConfig `json:"access"`
	API              *ProviderAPIConfig    `json:"api"`
	BuiltinModelIDs  []string              `json:"builtinModelIds"`
	PersonalModelIDs []string              `json:"personalModelIds"`
	ModelOrder       []string              `json:"modelOrder"`
	Visibility       *string               `json:"visibility"`
}

type ProviderLogo struct {
	Type string `json:"type"`
	Key  string `json:"key"`
}

type ProviderAccessConfig struct {
	Type                string  `json:"type"`
	APIKey              *string `json:"apiKey,omitempty"`
	APIKeyManagementURL *string `json:"apiKeyManagementUrl,omitempty"`
	AccountType         string  `json:"accountType,omitempty"`
	Mode                string  `json:"mode,omitempty"`
	Entitled            *bool   `json:"entitled,omitempty"`
}

type ProviderAPIConfig struct {
	Type    string            `json:"type"`
	BaseURL *string           `json:"baseUrl,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// ModelConfig 是当前 catalog 合同的稀疏/有效投影；不存在的字段保持 nil，表示继承或未提供。
type ModelConfig struct {
	Enabled     *bool             `json:"enabled,omitempty"`
	Properties  *ModelProperties  `json:"properties,omitempty"`
	OptionSpecs *ModelOptionSpecs `json:"optionSpecs,omitempty"`
}

type ModelProperties struct {
	RequiresMfjsToolSchema        *bool              `json:"requiresMfjsToolSchema,omitempty"`
	ContextWindow                 *int               `json:"contextWindow,omitempty"`
	InputFormat                   *ModelInputFormat  `json:"inputFormat,omitempty"`
	OutputFormat                  *ModelOutputFormat `json:"outputFormat,omitempty"`
	SupportsToolCall              *bool              `json:"supportsToolCall,omitempty"`
	SupportsJSONSchemaOutput      *bool              `json:"supportsJsonSchemaOutput,omitempty"`
	SupportsNativeWebSearch       *bool              `json:"supportsNativeWebSearch,omitempty"`
	SupportsMidConversationSystem *bool              `json:"supportsMidConversationSystem,omitempty"`
}

type ModelInputFormat struct {
	SupportsText  *bool `json:"supportsText,omitempty"`
	SupportsImage *bool `json:"supportsImage,omitempty"`
	SupportsVideo *bool `json:"supportsVideo,omitempty"`
	SupportsAudio *bool `json:"supportsAudio,omitempty"`
	SupportsPDF   *bool `json:"supportsPdf,omitempty"`
}

type ModelOutputFormat struct {
	SupportsText *bool `json:"supportsText,omitempty"`
}

type ModelOptionSpecs struct {
	ReasoningLevel  *ReasoningLevelSpec `json:"reasoningLevel,omitempty"`
	MaxOutputTokens *MaxOutputTokenSpec `json:"maxOutputTokens,omitempty"`
}

type ReasoningLevelSpec struct {
	Values []string `json:"values,omitempty"`
	Map    *string  `json:"map,omitempty"`
}

type MaxOutputTokenSpec struct {
	Max *int    `json:"max,omitempty"`
	Map *string `json:"map,omitempty"`
}

// ProviderCreationResult 保留 Host 生成的 providerId；UI 只在成功后补选，不自行拼 ID。
type ProviderCreationResult struct {
	ProviderID string
	View       ModelProviderView
}

// ProviderCreateRequest 只表达用户选择的模板或自定义名称；Provider ID 由 Host 生成。
type ProviderCreateRequest struct {
	TemplateID   string `json:"templateId,omitempty"`
	ProviderName string `json:"providerName,omitempty"`
	Locale       string `json:"locale,omitempty"`
}

// ProviderSaveRequest 是原生设置页维护的稀疏补丁；nil/空串表示不修改。
// APIType 由 controller 从当前投影补齐，确保只改 URL 时不丢失现有协议。
// PersonalBase 是当前权威 personalConfig，用于合并出 Host 需要的完整稀疏 overlay。
type ProviderSaveRequest struct {
	ProviderID   string
	APIType      string
	BaseURL      *string
	APIKey       *string
	AccessType   string
	ProviderName *string
	Enabled      *bool
	PersonalBase *ProviderConfig
}

// ProviderModelConfigInput 是模型编辑器的输入；Manual=false 时只提交显式覆盖，Manual=true 要求完整手工叶子。
type ProviderModelConfigInput struct {
	Manual                        bool
	Enabled                       *bool
	ContextWindow                 *int
	InputImage                    *bool
	InputVideo                    *bool
	InputPDF                      *bool
	SupportsJSONSchemaOutput      *bool
	SupportsNativeWebSearch       *bool
	SupportsMidConversationSystem *bool
	ReasoningLevels               []string
	ReasoningMap                  *string
	MaxOutputTokens               *int
}

type ProviderAddModelRequest struct {
	ProviderID     string
	ModelID        string
	UseRecommended bool
	Config         ProviderModelConfigInput
}

type ProviderModelDraftRequest struct {
	ProviderID      string
	OriginalModelID string
	ModelID         string
	UseRecommended  bool
	BasedOnRevision int
	Config          ProviderModelConfigInput
	// PersonalBase 保留智能模式下已有的稀疏个人覆盖；固定模式不合并。
	PersonalBase *ModelConfig
}

type ProviderConnectivityInput struct {
	WorkspacePath     string `json:"workspacePath"`
	WorkspaceIdentity string `json:"workspaceIdentity,omitempty"`
	ProviderID        string `json:"providerId"`
	ModelID           string `json:"modelId"`
}

type ProviderConnectivityResult struct {
	Success bool                       `json:"success"`
	Error   *ProviderConnectivityError `json:"error"`
}

type ProviderConnectivityError struct {
	Message string `json:"message"`
	Code    string `json:"code"`
}

var providerAPITypes = []string{"anthropic-messages", "openai-chat-completions", "openai-responses", "gemini-generate-content"}
var providerGroups = []string{"standard-personal", "zai-family", "bigmodel-family"}
var providerAccessTypes = []string{"api-key", "zhipu-coding-plan-api-key", "zhipu-account"}
var providerIssueCodes = []string{
	"required-field-missing", "duplicate-key", "duplicate-model", "invalid-option-spec",
	"invalid-config", "invalid-reasoning-mapping", "invalid-pattern", "invalid-url", "missing-template",
}
