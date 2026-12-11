package contracts

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ModelSelectionView 对应 classic ModelSelection；options 只保留 reasoningLevel。
type ModelSelectionView struct {
	ProviderID     string `json:"providerId"`
	ModelID        string `json:"modelId"`
	ReasoningLevel string `json:"reasoningLevel,omitempty"`
}

// Validate 要求 provider/model 同时存在；思考等级为可选。
func (m ModelSelectionView) Validate() error {
	if strings.TrimSpace(m.ProviderID) == "" || strings.TrimSpace(m.ModelID) == "" {
		return fmt.Errorf("模型选择缺少 provider/model")
	}
	return nil
}

// UnmarshalJSON 兼容 classic 的 options.reasoningLevel 嵌套形状。
func (m *ModelSelectionView) UnmarshalJSON(raw []byte) error {
	var wire struct {
		ProviderID string `json:"providerId"`
		ModelID    string `json:"modelId"`
		Options    *struct {
			ReasoningLevel string `json:"reasoningLevel"`
		} `json:"options"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return err
	}
	m.ProviderID = wire.ProviderID
	m.ModelID = wire.ModelID
	m.ReasoningLevel = ""
	if wire.Options != nil {
		m.ReasoningLevel = wire.Options.ReasoningLevel
	}
	return m.Validate()
}

// MarshalJSON 输出 classic 的 {providerId, modelId, options?} 形状。
func (m ModelSelectionView) MarshalJSON() ([]byte, error) {
	wire := struct {
		ProviderID string `json:"providerId"`
		ModelID    string `json:"modelId"`
		Options    *struct {
			ReasoningLevel string `json:"reasoningLevel,omitempty"`
		} `json:"options,omitempty"`
	}{ProviderID: m.ProviderID, ModelID: m.ModelID}
	if m.ReasoningLevel != "" {
		wire.Options = &struct {
			ReasoningLevel string `json:"reasoningLevel,omitempty"`
		}{ReasoningLevel: m.ReasoningLevel}
	}
	return json.Marshal(wire)
}

// ParseModelSelectionInput 解析 `provider/model` 或 `provider/model$level`。
// 空字符串返回 nil，表示不设置模型。
func ParseModelSelectionInput(raw string) (*ModelSelectionView, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	slash := strings.Index(raw, "/")
	if slash <= 0 || slash == len(raw)-1 {
		return nil, fmt.Errorf("模型选择格式应为 provider/model")
	}
	selection := &ModelSelectionView{
		ProviderID: strings.TrimSpace(raw[:slash]),
		ModelID:    strings.TrimSpace(raw[slash+1:]),
	}
	if dollar := strings.Index(selection.ModelID, "$"); dollar >= 0 {
		level := strings.TrimSpace(selection.ModelID[dollar+1:])
		selection.ModelID = strings.TrimSpace(selection.ModelID[:dollar])
		if level == "" || selection.ModelID == "" {
			return nil, fmt.Errorf("思考等级为空")
		}
		selection.ReasoningLevel = level
	}
	if err := selection.Validate(); err != nil {
		return nil, err
	}
	return selection, nil
}

// Format 返回稳定的展示值。
func (m *ModelSelectionView) Format() string {
	if m == nil {
		return ""
	}
	value := m.ProviderID + "/" + m.ModelID
	if m.ReasoningLevel != "" {
		value += "$" + m.ReasoningLevel
	}
	return value
}

// AgentView 是 subagents.list 的单条投影。
type AgentView struct {
	ID               string              `json:"id"`
	Name             string              `json:"name"`
	Description      string              `json:"description"`
	SystemPrompt     string              `json:"systemPrompt"`
	Color            string              `json:"color,omitempty"`
	ModelSelection   *ModelSelectionView `json:"modelSelection,omitempty"`
	DefaultModel     *ModelSelectionView `json:"defaultModelSelection,omitempty"`
	OverrideModel    *ModelSelectionView `json:"modelSelectionOverride,omitempty"`
	Tools            []string            `json:"tools,omitempty"`
	DisallowedTools  []string            `json:"disallowedTools,omitempty"`
	InjectAgentsMD   *bool               `json:"injectAgentsMd,omitempty"`
	Skills           []string            `json:"skills,omitempty"`
	PermissionMode   string              `json:"permissionMode,omitempty"`
	MaxTurns         *int                `json:"maxTurns,omitempty"`
	Background       *bool               `json:"background,omitempty"`
	Path             string              `json:"path"`
	Scope            string              `json:"scope"`
	Source           string              `json:"source"`
	Enabled          bool                `json:"enabled"`
	ReadOnly         bool                `json:"readOnly,omitempty"`
	ProjectPath      string              `json:"projectPath,omitempty"`
	PluginID         string              `json:"pluginId,omitempty"`
	PluginName       string              `json:"pluginName,omitempty"`
	DiagnosticsCount int                 `json:"-"`
}

// AgentDiagnostic 是子代理解析诊断。
type AgentDiagnostic struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Path    string `json:"path,omitempty"`
}

// AgentsCapability 表示 Host 是否允许用户级子代理。
type AgentsCapability struct {
	UserScopeAvailable bool   `json:"userScopeAvailable"`
	UserScopeReason    string `json:"userScopeReason,omitempty"`
}

// SubagentsListResult 是 subagents.list 的严格投影。
type SubagentsListResult struct {
	Agents       []AgentView       `json:"agents"`
	UserAgents   []AgentView       `json:"userAgents"`
	PluginAgents []AgentView       `json:"pluginAgents"`
	Capability   AgentsCapability  `json:"capability"`
	Diagnostics  []AgentDiagnostic `json:"diagnostics"`
}

// IsBuiltInAgent 判断是否为内置子代理。
func (a AgentView) IsBuiltInAgent() bool { return a.Scope == "built-in" || a.Source == "built-in" }

// IsPluginAgent 判断是否来自插件（只读）。
func (a AgentView) IsPluginAgent() bool { return a.Source == "plugin" }

// CanEdit 只允许 user/workspace 的自建 agent 编辑文件。
func (a AgentView) CanEdit() bool {
	return a.Source == "user" && (a.Scope == "user" || a.Scope == "workspace") && !a.ReadOnly
}

// CanToggle 只允许用户级自建 agent 启停；运行时不应用 workspace 的禁用位。
func (a AgentView) CanToggle() bool {
	return a.Source == "user" && a.Scope == "user"
}

// Validate 校验子代理条目的必填字段与枚举。
func (a AgentView) Validate() error {
	if strings.TrimSpace(a.ID) == "" || strings.TrimSpace(a.Name) == "" {
		return fmt.Errorf("子代理缺少 id/name")
	}
	if err := validateCapabilityText("子代理 path", a.Path, true); err != nil {
		return err
	}
	switch a.Scope {
	case "built-in", "workspace", "user":
	default:
		return fmt.Errorf("未知子代理 scope %q", a.Scope)
	}
	switch a.Source {
	case "built-in", "user", "plugin":
	default:
		return fmt.Errorf("未知子代理 source %q", a.Source)
	}
	return nil
}

// Validate 校验列表结果。
func (r SubagentsListResult) Validate() error {
	for _, group := range [][]AgentView{r.Agents, r.UserAgents, r.PluginAgents} {
		for _, agent := range group {
			if err := agent.Validate(); err != nil {
				return err
			}
		}
	}
	return nil
}

// ProjectSubagents 生成设置页投影：非插件 agents + 一文件一条的 pluginAgents。
func ProjectSubagents(result SubagentsListResult) []AgentView {
	projected := make([]AgentView, 0, len(result.Agents)+len(result.PluginAgents))
	for _, agent := range result.Agents {
		if agent.Source == "plugin" {
			continue
		}
		projected = append(projected, agent)
	}
	projected = append(projected, result.PluginAgents...)
	return projected
}

// FilterSubagents 按分段、query 与 scope 过滤。
func FilterSubagents(agents []AgentView, query, tab, scope string) []AgentView {
	filtered := make([]AgentView, 0, len(agents))
	for _, agent := range agents {
		if tab == "user" && agent.Scope == "workspace" {
			continue
		}
		if tab == "workspace" {
			if agent.IsBuiltInAgent() || agent.Scope != "workspace" {
				continue
			}
			if agent.Source == "plugin" && agent.ProjectPath == "" {
				continue
			}
		}
		if scope != "" && scope != "all" && agent.Scope != scope && agent.Source != scope {
			continue
		}
		if !capabilitySearchMatch(query, agent.Name, agent.Description, agent.ID, agent.Path, agent.PluginName) {
			continue
		}
		filtered = append(filtered, agent)
	}
	return filtered
}

// SortAgents 稳定排序：built-in → user → workspace → plugin，再按名称。
func SortAgents(agents []AgentView) {
	rank := func(agent AgentView) int {
		switch {
		case agent.IsBuiltInAgent():
			return 0
		case agent.Source == "user" && agent.Scope == "user":
			return 1
		case agent.Scope == "workspace":
			return 2
		case agent.Source == "plugin":
			return 3
		default:
			return 4
		}
	}
	sort.SliceStable(agents, func(i, j int) bool {
		left, right := agents[i], agents[j]
		if rankLeft, rankRight := rank(left), rank(right); rankLeft != rankRight {
			return rankLeft < rankRight
		}
		if nameLeft, nameRight := strings.ToLower(left.Name), strings.ToLower(right.Name); nameLeft != nameRight {
			return nameLeft < nameRight
		}
		return left.ID < right.ID
	})
}

// AgentBadgeLabel 返回来源标签。
func AgentBadgeLabel(agent AgentView) string {
	switch {
	case agent.IsBuiltInAgent():
		return "内置"
	case agent.Source == "plugin":
		return "插件"
	case agent.Scope == "workspace":
		return "工作区"
	default:
		return "用户"
	}
}

// SubagentConfig 是 create/update 的写入配置；未知字段不进入。
type SubagentConfig struct {
	Name            string              `json:"name"`
	Description     string              `json:"description"`
	SystemPrompt    string              `json:"systemPrompt"`
	Color           string              `json:"color,omitempty"`
	ModelSelection  *ModelSelectionView `json:"modelSelection,omitempty"`
	Tools           []string            `json:"tools,omitempty"`
	DisallowedTools []string            `json:"disallowedTools,omitempty"`
	InjectAgentsMD  *bool               `json:"injectAgentsMd,omitempty"`
	Skills          []string            `json:"skills,omitempty"`
	PermissionMode  string              `json:"permissionMode,omitempty"`
	MaxTurns        *int                `json:"maxTurns,omitempty"`
	Background      *bool               `json:"background,omitempty"`
}

// Validate 校验名称、描述与系统提示；颜色/权限模式为可选枚举。
func (c SubagentConfig) Validate() error {
	if err := validateCapabilityText("子代理名称", c.Name, true); err != nil {
		return err
	}
	if err := validateCapabilityText("子代理描述", c.Description, true); err != nil {
		return err
	}
	if err := validateCapabilityText("系统提示", c.SystemPrompt, true); err != nil {
		return err
	}
	switch c.PermissionMode {
	case "", "auto", "plan":
	default:
		return fmt.Errorf("未知权限模式 %q", c.PermissionMode)
	}
	if c.ModelSelection != nil {
		if err := c.ModelSelection.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// SubagentWriteScope 表示写入 scope；built-in/plugin 不允许。
func SubagentWriteScope(scope string) (string, error) {
	switch strings.TrimSpace(scope) {
	case "user", "workspace":
		return strings.TrimSpace(scope), nil
	default:
		return "", fmt.Errorf("子代理写入 scope 必须是 user/workspace")
	}
}
