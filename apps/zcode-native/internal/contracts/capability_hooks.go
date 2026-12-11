package contracts

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// ND36 Hooks 设置的严格 DTO。
//
// 文件、legacy 兼容源、workspace bundle digest 与 trust store 的事实都在 Host
// `hooks` 服务；原生只解析投影、把用户动作转换为 saveHooks/grantWorkspaceHookTrust。

// HookEventNames 与 classic HookEvent 闭集一致。
var HookEventNames = []string{
	"SessionStart",
	"UserPromptSubmit",
	"PreToolUse",
	"PermissionRequest",
	"PostToolUse",
	"PostToolUseFailure",
	"Stop",
}

// HookTrustStates 与 workspace-hook-review 的 trustState 闭集一致。
var HookTrustStates = []string{
	"not_applicable",
	"pending_trust",
	"trusted_persistent",
	"blocked_untrusted",
	"blocked_policy",
	"revoked",
	"stale_digest",
}

var hookDigestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

// HookLocation 是 Hook 声明所在目录；source/scope 决定可写性。
type HookLocation struct {
	Source        string `json:"source,omitempty"`
	Scope         string `json:"scope,omitempty"`
	DirectoryPath string `json:"directoryPath,omitempty"`
	ProjectPath   string `json:"projectPath,omitempty"`
}

// HookConfiguredState 记录四道启用 gate 与源文件路径。
type HookConfiguredState struct {
	SourceRootEnabled   bool   `json:"sourceRootEnabled"`
	DeclarationEnabled  bool   `json:"declarationEnabled"`
	RuntimeHooksEnabled bool   `json:"runtimeHooksEnabled"`
	ConfiguredEnabled   bool   `json:"configuredEnabled"`
	SourcePath          string `json:"sourcePath"`
}

// WorkspaceHookState 是 workspace discovery 附加的审查与 digest 信息。
// HookConfiguredState 匿名字段让 gate 与原版 JSON 平铺一致。
type WorkspaceHookState struct {
	HookConfiguredState
	ReviewItemID          string `json:"reviewItemId"`
	WorkspaceIdentity     string `json:"workspaceIdentity"`
	BundleDigest          string `json:"bundleDigest"`
	HookDeclarationDigest string `json:"hookDeclarationDigest"`
	SourceFileIndex       int    `json:"sourceFileIndex"`
	TrustState            string `json:"trustState,omitempty"`
}

// HookView 是 hooks.loadHooks 的单条投影。
type HookView struct {
	ID              string               `json:"id"`
	Event           string               `json:"event"`
	Matcher         string               `json:"matcher,omitempty"`
	Type            string               `json:"type"`
	Command         string               `json:"command"`
	Args            []string             `json:"args,omitempty"`
	Async           *bool                `json:"async,omitempty"`
	Shell           any                  `json:"shell,omitempty"`
	StatusMessage   string               `json:"statusMessage,omitempty"`
	Timeout         float64              `json:"timeout,omitempty"`
	Enabled         bool                 `json:"enabled"`
	Editable        *bool                `json:"editable,omitempty"`
	ConfiguredState *HookConfiguredState `json:"configuredState,omitempty"`
	WorkspaceHook   *WorkspaceHookState  `json:"workspaceHook,omitempty"`
	Custom          map[string]any       `json:"custom,omitempty"`
	Location        *HookLocation        `json:"location,omitempty"`
}

// WorkspaceHookSourceFile 是 bundle snapshot 中的源文件。
type WorkspaceHookSourceFile struct {
	CanonicalPath         string `json:"canonicalPath"`
	BaseDir               string `json:"baseDir"`
	DiscoveryOrder        int    `json:"discoveryOrder"`
	ConfigFileKind        string `json:"configFileKind"`
	ExplicitProjectConfig bool   `json:"explicitProjectConfig"`
	Editable              bool   `json:"editable"`
}

// WorkspaceHookSnapshotRef 只保留原生展示需要的 snapshot 字段。
type WorkspaceHookSnapshotRef struct {
	SchemaVersion     int                       `json:"schemaVersion"`
	WorkspaceIdentity string                    `json:"workspaceIdentity"`
	BundleDigest      string                    `json:"bundleDigest"`
	SourceFiles       []WorkspaceHookSourceFile `json:"sourceFiles"`
}

// HookListResult 是 hooks.loadHooks 的严格投影。
type HookListResult struct {
	Hooks                 []HookView                `json:"hooks"`
	HooksEnabled          bool                      `json:"hooksEnabled"`
	WorkspaceHookSnapshot *WorkspaceHookSnapshotRef `json:"workspaceHookSnapshot,omitempty"`
	TrustStoreCorrupt     bool                      `json:"trustStoreCorrupt,omitempty"`
}

// IsValidHookEvent 判断事件名是否在闭集内。
func IsValidHookEvent(event string) bool {
	for _, candidate := range HookEventNames {
		if candidate == event {
			return true
		}
	}
	return false
}

// IsValidHookType 只接受 command/process。
func IsValidHookType(kind string) bool { return kind == "command" || kind == "process" }

// IsValidHookTrustState 判断 trustState 是否属于闭集。
func IsValidHookTrustState(state string) bool {
	for _, candidate := range HookTrustStates {
		if candidate == state {
			return true
		}
	}
	return false
}

// Validate 校验单条 Hook 的必填字段与 digest 形状。
func (h HookView) Validate() error {
	if strings.TrimSpace(h.ID) == "" {
		return fmt.Errorf("Hook 缺少 id")
	}
	if !IsValidHookEvent(h.Event) {
		return fmt.Errorf("未知 Hook event %q", h.Event)
	}
	if !IsValidHookType(h.Type) {
		return fmt.Errorf("未知 Hook type %q", h.Type)
	}
	if err := validateCapabilityText("Hook command", h.Command, true); err != nil {
		return err
	}
	if h.WorkspaceHook != nil {
		hook := h.WorkspaceHook
		if strings.TrimSpace(hook.ReviewItemID) == "" || strings.TrimSpace(hook.WorkspaceIdentity) == "" {
			return fmt.Errorf("Workspace Hook 缺少 reviewItemId/workspaceIdentity")
		}
		if !hookDigestPattern.MatchString(hook.BundleDigest) ||
			!hookDigestPattern.MatchString(hook.HookDeclarationDigest) {
			return fmt.Errorf("Workspace Hook digest 非法")
		}
		if hook.TrustState != "" && !IsValidHookTrustState(hook.TrustState) {
			return fmt.Errorf("未知 trustState %q", hook.TrustState)
		}
	}
	return nil
}

// Validate 校验列表结果；坏快照或坏 digest 让整次读取失败，避免半套信任状态。
func (r HookListResult) Validate() error {
	for _, hook := range r.Hooks {
		if err := hook.Validate(); err != nil {
			return err
		}
	}
	if snapshot := r.WorkspaceHookSnapshot; snapshot != nil {
		if !hookDigestPattern.MatchString(snapshot.BundleDigest) {
			return fmt.Errorf("workspaceHookSnapshot bundleDigest 非法")
		}
		for _, file := range snapshot.SourceFiles {
			if strings.TrimSpace(file.CanonicalPath) == "" {
				return fmt.Errorf("workspaceHookSnapshot 源文件缺少路径")
			}
		}
	}
	return nil
}

// IsEditable 与 classic 规则一致：优先尊重 Host 下发的 editable。
func (h HookView) IsEditable() bool {
	if h.Editable != nil {
		return *h.Editable
	}
	return h.Location == nil || h.Location.Source == "" || h.Location.Source == "zcode"
}

// IsReadOnlyZCode 表示上游/祖先 zcode.json 的只读工作区 Hook：不可写但仍可逐条 Trust。
func (h HookView) IsReadOnlyZCode() bool {
	source := ""
	if h.Location != nil {
		source = h.Location.Source
	}
	return h.Editable != nil && !*h.Editable && (source == "" || source == "zcode")
}

// IsCompatibility 表示 legacy agents/claude 兼容源，只读展示、不进入安装目录分组。
func (h HookView) IsCompatibility() bool { return !h.IsEditable() && !h.IsReadOnlyZCode() }

// Scope 返回 user/project；缺失 location 时按用户级处理。
func (h HookView) Scope() string {
	if h.Location != nil && h.Location.Scope != "" {
		return h.Location.Scope
	}
	return "user"
}

// SourcePath 返回展示用的声明来源路径。
func (h HookView) SourcePath() string {
	if h.WorkspaceHook != nil && h.WorkspaceHook.SourcePath != "" {
		return h.WorkspaceHook.SourcePath
	}
	if h.ConfiguredState != nil && h.ConfiguredState.SourcePath != "" {
		return h.ConfiguredState.SourcePath
	}
	if h.Location != nil {
		return h.Location.DirectoryPath
	}
	return ""
}

// TrustState 返回 workspace Hook 的当前信任状态；无 workspaceHook 时返回空。
func (h HookView) TrustState() string {
	if h.WorkspaceHook == nil {
		return ""
	}
	if h.WorkspaceHook.TrustState == "" {
		return "pending_trust"
	}
	return h.WorkspaceHook.TrustState
}

// RequiresTrust 判断是否必须完成 workspace 审核后才能启用。
func (h HookView) RequiresTrust() bool {
	return h.WorkspaceHook != nil && h.TrustState() != "trusted_persistent"
}

// Trustable 判断当前状态是否允许用户授权。
func (h HookView) Trustable() bool {
	switch h.TrustState() {
	case "pending_trust", "revoked", "stale_digest", "blocked_untrusted", "trusted_persistent":
		return h.WorkspaceHook != nil
	default:
		return false
	}
}

// CommandLine 拼接命令与参数用于列表展示。
func (h HookView) CommandLine() string {
	if len(h.Args) == 0 {
		return h.Command
	}
	return strings.TrimSpace(h.Command + " " + strings.Join(h.Args, " "))
}

// SortHooks 稳定排序：可写 zcode → 只读 zcode → 兼容源，再按事件/命令/id。
func SortHooks(hooks []HookView) {
	rank := func(hook HookView) int {
		switch {
		case hook.IsEditable():
			return 0
		case hook.IsReadOnlyZCode():
			return 1
		default:
			return 2
		}
	}
	sort.SliceStable(hooks, func(i, j int) bool {
		left, right := hooks[i], hooks[j]
		if rankLeft, rankRight := rank(left), rank(right); rankLeft != rankRight {
			return rankLeft < rankRight
		}
		if eventLeft, eventRight := hookEventRank(left.Event), hookEventRank(right.Event); eventLeft != eventRight {
			return eventLeft < eventRight
		}
		if commandLeft, commandRight := left.CommandLine(), right.CommandLine(); commandLeft != commandRight {
			return commandLeft < commandRight
		}
		return left.ID < right.ID
	})
}

// FilterHooks 按 scope（user/project）与 query 过滤。
func FilterHooks(hooks []HookView, query, scope string) []HookView {
	filtered := make([]HookView, 0, len(hooks))
	for _, hook := range hooks {
		if scope != "" && scope != "all" && hook.Scope() != scope {
			continue
		}
		args := strings.Join(hook.Args, " ")
		if !capabilitySearchMatch(query, hook.Event, hook.Type, hook.Matcher, hook.Command, args,
			hook.StatusMessage, hook.SourcePath(), hook.ID) {
			continue
		}
		filtered = append(filtered, hook)
	}
	return filtered
}

// HookEventRank 提供事件分组的稳定顺序；未知事件排在最后。
func hookEventRank(event string) int {
	for index, candidate := range HookEventNames {
		if candidate == event {
			return index
		}
	}
	return len(HookEventNames)
}

// HookTrustLabel 返回中文信任状态说明。
func HookTrustLabel(state string) string {
	switch state {
	case "trusted_persistent":
		return "已信任"
	case "pending_trust":
		return "待信任"
	case "revoked":
		return "已撤销"
	case "stale_digest":
		return "声明已变更，需重新信任"
	case "blocked_untrusted":
		return "未授权，已阻断"
	case "blocked_policy":
		return "策略阻止"
	case "not_applicable":
		return "不适用"
	default:
		return state
	}
}

// HookTrustReasonText 把 Host reasonCode 映射为可读解释。
func HookTrustReasonText(reason string) string {
	switch reason {
	case "workspace_hooks_blocked_by_policy":
		return "策略禁止信任该 workspace Hook。"
	case "workspace_hooks_bundle_changed":
		return "workspace Hook 声明已变更，请刷新后重新审核。"
	case "workspace_hooks_snapshot_mismatch":
		return "信任请求与当前 Hook 快照不一致，请刷新后重试。"
	case "workspace_hooks_policy_requires_pretrust":
		return "当前策略要求先完成预信任。"
	case "workspace_hooks_trust_store_corrupt":
		return "信任存储损坏，全部持久信任已按未授权处理。"
	case "workspace_hooks_config_unreadable":
		return "Hook 配置文件不可读，无法确认声明。"
	case "":
		return "信任命令未被接受。"
	default:
		return reason
	}
}
