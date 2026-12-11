package contracts

import (
	"fmt"
	"sort"
	"strings"
)

// MCPFileReference 是 Host 返回的配置文件位置。
type MCPFileReference struct {
	Format   string `json:"format"`
	FilePath string `json:"filePath"`
}

// MCPAuthorization 是 OAuth 授权进行中的投影。
type MCPAuthorization struct {
	Type             string `json:"type"`
	AuthorizationURL string `json:"authorizationUrl"`
	StartedAt        string `json:"startedAt"`
}

// MCPServerRecord 是 loadMcpFromUserDirectory 的单条记录。
type MCPServerRecord struct {
	Source      string                     `json:"source"`
	Scope       string                     `json:"scope"`
	Name        string                     `json:"name"`
	Config      map[string]any             `json:"config"`
	Enabled     *bool                      `json:"enabled,omitempty"`
	ProjectPath string                     `json:"projectPath,omitempty"`
	Location    *SettingsDirectoryLocation `json:"location,omitempty"`
	File        *MCPFileReference          `json:"file,omitempty"`
}

// MCPStatusSnapshot 是 agent 对单个 server 的运行态快照。
type MCPStatusSnapshot struct {
	Status          string            `json:"status"`
	Transport       string            `json:"transport"`
	ToolCount       int               `json:"toolCount"`
	UpdatedAt       string            `json:"updatedAt"`
	Error           string            `json:"error,omitempty"`
	FailureKind     string            `json:"failureKind,omitempty"`
	ServerRequestID string            `json:"serverRequestId,omitempty"`
	Authorization   *MCPAuthorization `json:"authorization,omitempty"`
}

// MCPStatusResult 是 listWorkspaceMcpServerStatuses 的结果；key 是 server name。
type MCPStatusResult struct {
	Statuses map[string]MCPStatusSnapshot `json:"statuses"`
}

// MCPServerView 是 MCP 列表的渲染投影。
type MCPServerView struct {
	ID          string
	Name        string
	Source      string
	Scope       string
	ProjectPath string
	Config      map[string]any
	Enabled     bool
	Location    *SettingsDirectoryLocation
	File        *MCPFileReference
	Status      MCPStatusSnapshot
}

// MCPSaveRequest 是一次 saveMcpToUserDirectory 写操作。
type MCPSaveRequest struct {
	Action      string
	Name        string
	Config      map[string]any
	Enabled     *bool
	ProjectPath string
	Location    *SettingsDirectoryLocation
}

// Validate 校验动作、名称与 upsert 配置。
func (r MCPSaveRequest) Validate() error {
	if err := ValidateMCPSaveAction(r.Action); err != nil {
		return err
	}
	if err := validateMCPName(r.Name); err != nil {
		return err
	}
	if r.Action == "upsert" && r.Config == nil {
		return fmt.Errorf("MCP upsert 缺少配置")
	}
	return nil
}

// MCPListResult 是 loadMcpFromUserDirectory 的严格投影。
type MCPListResult struct {
	Servers []MCPServerRecord `json:"servers"`
}

// Validate 校验记录来源/作用域/名称与配置对象。
func (r MCPServerRecord) Validate() error {
	switch r.Source {
	case "mcp", "zcodeagentmcp":
	default:
		return fmt.Errorf("未知 MCP source %q", r.Source)
	}
	switch r.Scope {
	case "common", "user", "workspace":
	default:
		return fmt.Errorf("未知 MCP scope %q", r.Scope)
	}
	if err := validateMCPName(r.Name); err != nil {
		return err
	}
	if r.Config == nil {
		return fmt.Errorf("MCP 配置不能为空对象")
	}
	return nil
}

// Validate 校验服务器列表。
func (r MCPListResult) Validate() error {
	for _, record := range r.Servers {
		if err := record.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Validate 校验状态快照；未知 status 降级为 unknown 由调用方决定。
func (s MCPStatusSnapshot) Validate() error {
	switch s.Status {
	case "connected", "disconnected", "error", "connecting", "unknown":
	default:
		return fmt.Errorf("未知 MCP status %q", s.Status)
	}
	if s.ToolCount < 0 {
		return fmt.Errorf("MCP toolCount 不能为负")
	}
	return nil
}

func validateMCPName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("MCP server 名称不能为空")
	}
	if len(name) > 128 {
		return fmt.Errorf("MCP server 名称超过长度上限")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("MCP server 名称包含控制字符")
		}
	}
	return nil
}

// MCPRecordID 构造稳定选择键；projectPath 区分同名工作区配置。
func MCPRecordID(record MCPServerRecord) string {
	return strings.Join([]string{record.Source, record.Scope, record.ProjectPath, record.Name}, "|")
}

// MCPRecordEnabled 把缺省 enabled 视为 true。
func MCPRecordEnabled(record MCPServerRecord) bool {
	return record.Enabled == nil || *record.Enabled
}

// BuildMCPServers 把记录与状态 join 成列表；状态按 server name 匹配。
func BuildMCPServers(result MCPListResult, statuses map[string]MCPStatusSnapshot) []MCPServerView {
	servers := make([]MCPServerView, 0, len(result.Servers))
	for _, record := range result.Servers {
		status, ok := statuses[record.Name]
		if !ok {
			status = MCPStatusSnapshot{Status: "unknown"}
		}
		servers = append(servers, MCPServerView{
			ID:          MCPRecordID(record),
			Name:        record.Name,
			Source:      record.Source,
			Scope:       record.Scope,
			ProjectPath: record.ProjectPath,
			Config:      record.Config,
			Enabled:     MCPRecordEnabled(record),
			Location:    record.Location,
			File:        record.File,
			Status:      status,
		})
	}
	sort.SliceStable(servers, func(i, j int) bool {
		left, right := servers[i], servers[j]
		if rankLeft, rankRight := mcpScopeRank(left.Scope), mcpScopeRank(right.Scope); rankLeft != rankRight {
			return rankLeft < rankRight
		}
		if nameLeft, nameRight := strings.ToLower(left.Name), strings.ToLower(right.Name); nameLeft != nameRight {
			return nameLeft < nameRight
		}
		return left.ID < right.ID
	})
	return servers
}

func mcpScopeRank(scope string) int {
	switch scope {
	case "user":
		return 0
	case "workspace":
		return 1
	case "common":
		return 2
	default:
		return 3
	}
}

// FilterMCPServers 按 query、scope 与 source 过滤。
func FilterMCPServers(servers []MCPServerView, query, scope, source string) []MCPServerView {
	filtered := make([]MCPServerView, 0, len(servers))
	for _, server := range servers {
		if scope != "" && scope != "all" && server.Scope != scope {
			continue
		}
		if source != "" && source != "all" && server.Source != source {
			continue
		}
		if !capabilitySearchMatch(query, server.Name, MCPSourceLabel(server.Source), server.ProjectPath) {
			continue
		}
		filtered = append(filtered, server)
	}
	return filtered
}

// MCPSourceLabel 返回来源标签。
func MCPSourceLabel(source string) string {
	switch source {
	case "zcodeagentmcp":
		return "ZCode MCP"
	case "mcp":
		return "MCP"
	default:
		return source
	}
}

// MCPScopeLabel 返回作用域标签。
func MCPScopeLabel(scope string) string {
	switch scope {
	case "user":
		return "用户"
	case "workspace":
		return "工作区"
	case "common":
		return "通用"
	default:
		return scope
	}
}
