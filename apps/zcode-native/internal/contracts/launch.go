package contracts

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// LaunchKind 是启动请求的动作类型。
type LaunchKind string

const (
	// LaunchOpenWorkspace 打开一个工作区目录。
	LaunchOpenWorkspace LaunchKind = "open-workspace"
	// LaunchImportShare 只预填分享导入对话框，不执行网络导入。
	LaunchImportShare LaunchKind = "import-share"
)

// LaunchSource 说明启动请求来源。
type LaunchSource string

const (
	// LaunchFromArgs 来自本进程命令行。
	LaunchFromArgs LaunchSource = "args"
	// LaunchFromDeepLink 来自原生 scheme 深链。
	LaunchFromDeepLink LaunchSource = "deep-link"
	// LaunchFromSecondInstance 来自后启动实例的转发。
	LaunchFromSecondInstance LaunchSource = "second-instance"
)

// LaunchRequest 是一条已解析的启动请求。
type LaunchRequest struct {
	Kind      LaunchKind   `json:"kind"`
	Path      string       `json:"path"`
	ShareCode string       `json:"shareCode,omitempty"`
	Source    LaunchSource `json:"source"`
	Raw       string       `json:"raw,omitempty"`
}

// LaunchRejection 记录被拒绝的启动参数及原因。
type LaunchRejection struct {
	Value  string `json:"value"`
	Reason string `json:"reason"`
}

// LaunchParseResult 是一次参数解析的全部结果。
type LaunchParseResult struct {
	Requests []LaunchRequest   `json:"requests"`
	Rejected []LaunchRejection `json:"rejected,omitempty"`
}

// PathKindFunc 判断路径是否存在以及是否为目录。
type PathKindFunc func(path string) (exists bool, isDir bool)

const openWorkspaceFlag = "--open-workspace"

func (r *LaunchParseResult) add(request LaunchRequest) {
	for _, existing := range r.Requests {
		// 分享请求没有Path；按空路径去重会吞掉不同分享码，必须以动作对应载荷区分。
		if existing.Kind == request.Kind &&
			((request.Kind == LaunchImportShare && existing.ShareCode == request.ShareCode) ||
				(request.Kind != LaunchImportShare && existing.Path == request.Path)) {
			return
		}
	}
	r.Requests = append(r.Requests, request)
}

func (r *LaunchParseResult) reject(value, reason string) {
	for _, existing := range r.Rejected {
		if existing.Value == value && existing.Reason == reason {
			return
		}
	}
	r.Rejected = append(r.Rejected, LaunchRejection{Value: value, Reason: reason})
}

// ParseDeepLink 解析原生工作区与分享导入深链；原版scheme和账户回调不接受。
func ParseDeepLink(identity ProductIdentity, raw string) (LaunchRequest, error) {
	value := trimLaunchValue(raw)
	if value == "" {
		return LaunchRequest{}, fmt.Errorf("空深链")
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return LaunchRequest{}, fmt.Errorf("无法解析深链 %q: %w", value, err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme == "" {
		return LaunchRequest{}, fmt.Errorf("深链缺少 scheme")
	}
	if scheme != strings.ToLower(identity.DeepLinkScheme) {
		if scheme == ClassicDeepLinkScheme {
			return LaunchRequest{}, fmt.Errorf("拒绝原版深链 scheme %q", scheme)
		}
		return LaunchRequest{}, fmt.Errorf("未知深链 scheme %q", scheme)
	}
	action := deepLinkAction(parsed)
	if action == "share/import" {
		query, err := url.ParseQuery(parsed.RawQuery)
		if err != nil {
			return LaunchRequest{}, fmt.Errorf("分享深链query非法: %w", err)
		}
		codes := query["code"]
		if len(codes) != 1 {
			return LaunchRequest{}, fmt.Errorf("分享深链必须含一个code参数")
		}
		if err := ValidateShareImportCode(codes[0]); err != nil {
			return LaunchRequest{}, err
		}
		return LaunchRequest{Kind: LaunchImportShare, ShareCode: codes[0], Source: LaunchFromDeepLink, Raw: raw}, nil
	}
	if action != "workspace/open" {
		if action == "oauth/callback" || action == "payment/callback" {
			return LaunchRequest{}, fmt.Errorf("深链动作 %q 延期到 ND31/ND39", action)
		}
		return LaunchRequest{}, fmt.Errorf("不支持的深链动作 %q", action)
	}
	path := trimLaunchValue(parsed.Query().Get("path"))
	if path == "" {
		return LaunchRequest{}, fmt.Errorf("workspace 深链缺少 path 参数")
	}
	return LaunchRequest{Kind: LaunchOpenWorkspace, Path: path, Source: LaunchFromDeepLink, Raw: raw}, nil
}

// ValidateShareImportCode 与分享导入schema保持1–512位ASCII码的边界。
func ValidateShareImportCode(code string) error {
	if len(code) < 1 || len(code) > 512 {
		return fmt.Errorf("分享码必须为1–512位ASCII字符")
	}
	for index := range len(code) {
		c := code[index]
		if !isASCIIAlpha(c) && (c < '0' || c > '9') && c != '.' && c != '_' && c != '~' && c != '-' {
			return fmt.Errorf("分享码只能包含字母、数字或 ._~-")
		}
	}
	return nil
}

func deepLinkAction(parsed *url.URL) string {
	if parsed.Opaque != "" {
		return strings.ToLower(strings.Trim(parsed.Opaque, "/"))
	}
	path := strings.Trim(parsed.Path, "/")
	if parsed.Host != "" {
		action := strings.ToLower(parsed.Host)
		if path != "" {
			action += "/" + path
		}
		return action
	}
	return strings.ToLower(path)
}

// ParseLaunchArgs 解析命令行参数；未知标志被忽略，无法处理的参数记录拒绝原因。
func ParseLaunchArgs(identity ProductIdentity, args []string, cwd string, kind PathKindFunc) LaunchParseResult {
	var result LaunchParseResult
	for index := 0; index < len(args); index++ {
		raw := args[index]
		if raw == "" {
			continue
		}
		if raw == openWorkspaceFlag {
			value := ""
			if index+1 < len(args) {
				value = args[index+1]
				index++
			}
			if err := addWorkspacePath(&result, value, cwd, kind, LaunchFromArgs, raw); err != nil {
				result.reject(raw, err.Error())
			}
			continue
		}
		if strings.HasPrefix(raw, openWorkspaceFlag+"=") {
			value := strings.TrimPrefix(raw, openWorkspaceFlag+"=")
			if err := addWorkspacePath(&result, value, cwd, kind, LaunchFromArgs, raw); err != nil {
				result.reject(raw, err.Error())
			}
			continue
		}
		if strings.HasPrefix(raw, "-") {
			continue
		}
		if isURLCandidate(raw) {
			request, err := ParseDeepLink(identity, raw)
			if err != nil {
				result.reject(raw, err.Error())
				continue
			}
			// 分享码不是文件路径，不能因工作区目录校验而拒绝合法分享意图。
			if request.Kind == LaunchOpenWorkspace && kind != nil {
				if exists, isDir := kind(request.Path); !exists || !isDir {
					result.reject(raw, "深链工作区不存在或不是目录")
					continue
				}
			}
			result.add(request)
			continue
		}
		if err := addWorkspacePath(&result, raw, cwd, kind, LaunchFromArgs, raw); err != nil {
			result.reject(raw, err.Error())
		}
	}
	return result
}

func addWorkspacePath(result *LaunchParseResult, raw, cwd string, kind PathKindFunc, source LaunchSource, origin string) error {
	path, err := ResolveLaunchPath(raw, cwd)
	if err != nil {
		return err
	}
	if kind != nil {
		exists, isDir := kind(path)
		if !exists {
			return fmt.Errorf("路径不存在")
		}
		if !isDir {
			return fmt.Errorf("路径不是目录")
		}
	}
	result.add(LaunchRequest{Kind: LaunchOpenWorkspace, Path: path, Source: source, Raw: origin})
	return nil
}

// ResolveLaunchPath 去掉包裹引号并把相对路径解析为绝对路径。
func ResolveLaunchPath(raw, cwd string) (string, error) {
	value := trimLaunchValue(raw)
	if value == "" {
		return "", fmt.Errorf("空路径")
	}
	if !filepath.IsAbs(value) {
		if cwd == "" {
			return "", fmt.Errorf("相对路径缺少工作目录")
		}
		value = filepath.Join(cwd, value)
	}
	return filepath.Clean(value), nil
}

func trimLaunchValue(value string) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) >= 2 {
		first, last := trimmed[0], trimmed[len(trimmed)-1]
		if (first == '"' || first == '\'') && first == last {
			trimmed = trimmed[1 : len(trimmed)-1]
		}
	}
	// Windows Explorer 的 Drive\shell 菜单会把结尾引号折叠进路径。
	if len(trimmed) >= 3 {
		last := trimmed[len(trimmed)-1]
		if last == '"' || last == '\'' {
			body := trimmed[:len(trimmed)-1]
			if len(body) >= 2 && body[1] == ':' && isASCIIAlpha(body[0]) &&
				(len(body) == 2 || body[2] == '\\') {
				return body + `\`
			}
		}
	}
	return trimmed
}

func isURLCandidate(value string) bool {
	if strings.Contains(value, "://") {
		return true
	}
	colon := strings.IndexByte(value, ':')
	if colon <= 1 {
		return false
	}
	scheme := value[:colon]
	if !isASCIIAlpha(scheme[0]) {
		return false
	}
	for index := 1; index < len(scheme); index++ {
		c := scheme[index]
		if !isASCIIAlpha(c) && (c < '0' || c > '9') && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

func isASCIIAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
