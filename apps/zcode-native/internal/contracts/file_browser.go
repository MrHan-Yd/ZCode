package contracts

import (
	"fmt"
	"path/filepath"
	"strings"
)

// 本文件是 ND21 文件浏览的纯合同，对应
// packages/services/src/file/file.ts 与 packages/ui/src/lib/codeViewer.ts。

// FileViewerMaxTextBytes 是只读文本预览的单次读取上限，与原版一致。
const FileViewerMaxTextBytes = 256 << 10

// FileTreeSearchLimit 是文件树搜索的展示上限；Host 侧另有索引与忽略规则。
const FileTreeSearchLimit = 1000

// FileSearchQueryMaxBytes 限制本地输入的搜索词长度，避免无界请求。
const FileSearchQueryMaxBytes = 2 << 10

// FileNode 是 readdir 返回的目录条目。
type FileNode struct {
	Name           string `json:"name"`
	Path           string `json:"path"`
	Type           string `json:"type"`
	IsSymbolicLink bool   `json:"isSymbolicLink,omitempty"`
}

// IsDirectory 判断条目是否为目录；未知类型按文件处理。
func (n FileNode) IsDirectory() bool { return n.Type == "directory" }

// Validate 校验目录条目；空名称或非法类型直接拒绝。
func (n FileNode) Validate() error {
	if strings.TrimSpace(n.Path) == "" || strings.TrimSpace(n.Name) == "" {
		return fmt.Errorf("文件条目缺少名称或路径")
	}
	switch n.Type {
	case "file", "directory":
		return nil
	default:
		return fmt.Errorf("未知文件条目类型 %q", n.Type)
	}
}

// FileStat 是单个路径的类型与大小；目录不返回大小。
type FileStat struct {
	Path string `json:"path"`
	Type string `json:"type"`
	Size int64  `json:"size,omitempty"`
	// Host 的 file.stat 返回 Node 的毫秒时间戳，可能带小数；
	// 用 float64 接收，避免真实 Host 上因小数部分拒绝整个 stat。
	MtimeMs float64 `json:"mtimeMs,omitempty"`
}

// IsDirectory 判断路径是否为目录。
func (s FileStat) IsDirectory() bool { return s.Type == "directory" }

// FileTextSlice 是 readTextFile 返回的一段文本；二进制文件 content 为空。
type FileTextSlice struct {
	Path       string `json:"path"`
	Content    string `json:"content"`
	Offset     int    `json:"offset"`
	BytesRead  int    `json:"bytesRead"`
	TotalBytes int64  `json:"totalBytes"`
	Truncated  bool   `json:"truncated"`
	IsBinary   bool   `json:"isBinary"`
}

// Lines 按行切分预览内容；末尾换行不产生额外空行。
func (s FileTextSlice) Lines() []string {
	return SplitFileLines(s.Content)
}

// LineCount 返回预览行数；二进制或空内容为 0。
func (s FileTextSlice) LineCount() int {
	if s.IsBinary || s.Content == "" {
		return 0
	}
	return len(s.Lines())
}

// SplitFileLines 按 "\n" 切分并去掉行尾 "\r"；末尾换行不产生额外空行。
func SplitFileLines(content string) []string {
	if content == "" {
		return nil
	}
	trimmed := strings.TrimSuffix(content, "\n")
	collapsed := strings.TrimSuffix(trimmed, "\r")
	if collapsed == "" {
		return []string{""}
	}
	lines := strings.Split(collapsed, "\n")
	for index, line := range lines {
		lines[index] = strings.TrimSuffix(line, "\r")
	}
	return lines
}

// NormalizePathKey 统一路径比较键：正斜杠、去掉末尾分隔符；不改变大小写。
//
// 只用于身份/去重与包含判断；文件操作仍使用原始路径。盘符根（C:\）保留为 C:/。
func NormalizePathKey(path string) string {
	normalized := strings.ReplaceAll(strings.TrimSpace(path), "\\", "/")
	if normalized == "" {
		return ""
	}
	if len(normalized) > 1 {
		trimmed := strings.TrimRight(normalized, "/")
		if trimmed == "" {
			return "/"
		}
		normalized = trimmed
	}
	if len(normalized) == 2 && normalized[1] == ':' {
		normalized += "/"
	}
	return normalized
}

// pathKeyPrefix 返回包含判断用的前缀；盘符根保持 "C:/"。
func pathKeyPrefix(root string) string {
	if strings.HasSuffix(root, "/") {
		return root
	}
	return root + "/"
}

// IsPathInside 判断 candidate 是否等于 root 或位于 root 之下。
func IsPathInside(root, candidate string) bool {
	normalizedRoot := NormalizePathKey(root)
	normalizedCandidate := NormalizePathKey(candidate)
	if normalizedRoot == "" || normalizedCandidate == "" {
		return false
	}
	if normalizedCandidate == normalizedRoot {
		return true
	}
	return strings.HasPrefix(normalizedCandidate, pathKeyPrefix(normalizedRoot))
}

// WorkspaceRelativePath 返回文件相对 workspace 的路径；不在 workspace 内时回退为文件名。
func WorkspaceRelativePath(root, filePath string) string {
	normalizedRoot := NormalizePathKey(root)
	normalizedFile := NormalizePathKey(filePath)
	if normalizedRoot == "" || normalizedFile == "" {
		return PathLeaf(filePath)
	}
	if normalizedFile == normalizedRoot {
		return "."
	}
	prefix := pathKeyPrefix(normalizedRoot)
	if strings.HasPrefix(normalizedFile, prefix) {
		return normalizedFile[len(prefix):]
	}
	return PathLeaf(filePath)
}

// PathLeaf 返回路径最后一段；兼容 Windows 与 POSIX 分隔符。
func PathLeaf(path string) string {
	normalized := NormalizePathKey(path)
	if normalized == "" {
		return ""
	}
	if index := strings.LastIndex(normalized, "/"); index >= 0 {
		if index == len(normalized)-1 {
			return ""
		}
		return normalized[index+1:]
	}
	return normalized
}

// Breadcrumbs 返回相对路径的分段；文件本身包含在最后一段。
func Breadcrumbs(root, filePath string) []string {
	relative := WorkspaceRelativePath(root, filePath)
	if relative == "" || relative == "." {
		return nil
	}
	segments := make([]string, 0, 4)
	for _, segment := range strings.Split(relative, "/") {
		if segment != "" {
			segments = append(segments, segment)
		}
	}
	return segments
}

// InferFileLanguage 按扩展名推断高亮语言；未知返回空串。
func InferFileLanguage(path string) string {
	ext := strings.ToLower(filepath.Ext(PathLeaf(path)))
	switch ext {
	case ".go":
		return "go"
	case ".ts", ".tsx", ".mts", ".cts":
		return "ts"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "js"
	case ".py":
		return "python"
	case ".rs":
		return "rust"
	case ".java":
		return "java"
	case ".c", ".h":
		return "c"
	case ".cc", ".cpp", ".hpp", ".cxx":
		return "cpp"
	case ".swift":
		return "swift"
	case ".kt", ".kts":
		return "kotlin"
	case ".rb":
		return "ruby"
	case ".php":
		return "php"
	case ".sh", ".bash", ".zsh":
		return "sh"
	case ".json", ".jsonc":
		return "json"
	case ".md", ".markdown":
		return "markdown"
	case ".yaml", ".yml":
		return "yaml"
	case ".toml":
		return "toml"
	case ".css":
		return "css"
	case ".html", ".htm":
		return "html"
	case ".sql":
		return "sql"
	case ".diff", ".patch":
		return "diff"
	default:
		return ""
	}
}

// EditorInfo 是平台探测到的外部编辑器或文件管理器。
type EditorInfo struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	IsFileManager bool   `json:"isFileManager,omitempty"`
}

// Validate 校验编辑器标识；空 id/name 直接拒绝。
func (e EditorInfo) Validate() error {
	if strings.TrimSpace(e.ID) == "" || strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("编辑器缺少 id 或名称")
	}
	return nil
}
