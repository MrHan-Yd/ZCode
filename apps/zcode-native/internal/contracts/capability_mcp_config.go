package contracts

import (
	"fmt"
	"sort"
	"strings"
)

// MCP 配置表单的纯函数；只处理 map 形状，不访问文件或网络。

// MCPTransport 推断配置的传输类型：显式 type 优先，其次 command/url。
func MCPTransport(config map[string]any) string {
	if value, ok := config["type"].(string); ok {
		switch value {
		case "stdio", "http", "sse":
			return value
		}
	}
	if _, ok := config["command"].(string); ok {
		return "stdio"
	}
	if _, ok := config["url"].(string); ok {
		return "http"
	}
	return "stdio"
}

// MergeMCPConfig 以现有配置为底写入已知字段，保留未知字段（apiKey 等）。
func MergeMCPConfig(existing, patch map[string]any) map[string]any {
	merged := make(map[string]any, len(existing)+len(patch))
	for key, value := range existing {
		merged[key] = value
	}
	for key, value := range patch {
		if value == nil {
			delete(merged, key)
			continue
		}
		merged[key] = value
	}
	return merged
}

// StringListValue 把 JSON 数组或字符串转成字符串列表。
func StringListValue(value any) []string {
	switch typed := value.(type) {
	case []string:
		return append([]string(nil), typed...)
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok {
				result = append(result, text)
			}
		}
		return result
	case string:
		if strings.TrimSpace(typed) == "" {
			return nil
		}
		return []string{typed}
	default:
		return nil
	}
}

// ParseMCPLines 解析一行一个值的列表，忽略空行。
func ParseMCPLines(raw string) []string {
	lines := strings.Split(raw, "\n")
	values := make([]string, 0, len(lines))
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			values = append(values, trimmed)
		}
	}
	return values
}

// ParseMCPKeyValues 解析 KEY=VALUE 行；缺少 = 的行忽略。
func ParseMCPKeyValues(raw string) map[string]string {
	values := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		index := strings.Index(line, "=")
		if index <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:index])
		if key == "" {
			continue
		}
		values[key] = strings.TrimSpace(line[index+1:])
	}
	return values
}

// FormatMCPKeyValues 把 map 格式化为 KEY=VALUE 行，按 key 排序保证稳定。
func FormatMCPKeyValues(values map[string]any) string {
	if len(values) == 0 {
		return ""
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		if text, ok := values[key].(string); ok {
			lines = append(lines, key+"="+text)
		}
	}
	return strings.Join(lines, "\n")
}

// ValidateMCPSaveAction 只允许 Host 支持的三种写操作。
func ValidateMCPSaveAction(action string) error {
	switch strings.TrimSpace(action) {
	case "upsert", "delete", "set-enabled":
		return nil
	default:
		return fmt.Errorf("未知 MCP 写操作 %q", action)
	}
}
