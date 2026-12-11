package contracts

import (
	"fmt"
	"strings"
)

// ND35 capability 设置共用的目标与常量。
//
// 四个分区的文件事实都在 Host；原生只携带 workspace 目标与用户级标记。
const (
	// CapabilityProvider 是 classic 设置页固定传给 Skills/Subagents 的 provider。
	CapabilityProvider = "glm"
	// CapabilityCommandAgentSource 是 commands 服务固定的 agentSource。
	CapabilityCommandAgentSource = "zcodeAgent"
)

// CapabilityTarget 标识一次 capability 读取/写入的目标。
//
// UserScope 为 true 时允许空 WorkspacePath（用户级设置）；工作区级必须给出路径。
type CapabilityTarget struct {
	WorkspacePath     string
	WorkspaceIdentity string
	UserScope         bool
}

// NormalizeCapabilityTarget 去掉首尾空白，避免同一目标因空格被当成两个 scope。
func NormalizeCapabilityTarget(target CapabilityTarget) CapabilityTarget {
	return CapabilityTarget{
		WorkspacePath:     strings.TrimSpace(target.WorkspacePath),
		WorkspaceIdentity: strings.TrimSpace(target.WorkspaceIdentity),
		UserScope:         target.UserScope,
	}
}

// Key 是 UI 局部状态与 generation 守卫使用的稳定身份。
func (t CapabilityTarget) Key() string {
	identity := t.WorkspaceIdentity
	if identity == "" {
		identity = t.WorkspacePath
	}
	scope := "workspace"
	if t.UserScope {
		scope = "user"
	}
	return scope + "|" + identity
}

// MentionKey 返回 ND13 MentionController 使用的 workspace key（identity 优先）。
// 它与 Key() 不同：不能带 scope 前缀，否则 Invalidate 永远匹配不到目录缓存。
func (t CapabilityTarget) MentionKey() string {
	if identity := strings.TrimSpace(t.WorkspaceIdentity); identity != "" {
		return identity
	}
	return strings.TrimSpace(t.WorkspacePath)
}

// Validate 要求工作区级目标必须有路径；用户级可以只带 identity。
func (t CapabilityTarget) Validate() error {
	if !t.UserScope && t.WorkspacePath == "" {
		return fmt.Errorf("工作区级 capability 目标缺少 workspacePath")
	}
	if t.WorkspacePath != "" && strings.TrimSpace(t.WorkspacePath) == "" {
		return fmt.Errorf("workspacePath 不能只包含空白")
	}
	return nil
}

// capabilitySearchMatch 统一大小写不敏感的多字段匹配；空 query 恒为 true。
func capabilitySearchMatch(query string, fields ...string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

const maxCapabilityTextBytes = 64 << 10

func validateCapabilityText(field, value string, required bool) error {
	value = strings.TrimSpace(value)
	if required && value == "" {
		return fmt.Errorf("%s 不能为空", field)
	}
	if len(value) > maxCapabilityTextBytes {
		return fmt.Errorf("%s 超过长度上限", field)
	}
	return nil
}

// capabilityScopeRank 让 workspace → user → plugin → built-in 稳定排序。
func capabilityScopeRank(scope string) int {
	switch scope {
	case "workspace":
		return 0
	case "user":
		return 1
	case "plugin":
		return 2
	case "built-in":
		return 3
	default:
		return 4
	}
}
