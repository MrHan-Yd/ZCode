package contracts

import (
	"fmt"
	"math"
	"strings"
)

// ND37 Project Memory 只读 catalog 与 roots 描述的线协议 DTO。
//
// 文件事实全部由 Host memory 服务持有；原生只解码、校验并渲染，
// 不自行拼接路径，也不把 inactive 根合并进 active 列表。
const (
	ProjectMemoryKindIndex = "index"
	ProjectMemoryKindItem  = "item"

	ProjectMemoryRootHome        = "home"
	ProjectMemoryRootDataBaseDir = "dataBaseDir"

	// ProjectMemoryPreviewLimitExceededCode 表示文件超过 Host 的 5MB 只读预览上限。
	ProjectMemoryPreviewLimitExceededCode = "PROJECT_MEMORY_PREVIEW_LIMIT_EXCEEDED"
	// ProjectMemoryFileChangedCode 表示读取期间文件被替换/修改，正文不可信。
	ProjectMemoryFileChangedCode = "PROJECT_MEMORY_FILE_CHANGED"
)

// ProjectMemoryFileSummary 是单个 Project Memory Markdown 文件的目录项。
type ProjectMemoryFileSummary struct {
	Name      string  `json:"name"`
	Path      string  `json:"path"`
	Kind      string  `json:"kind"`
	Size      int64   `json:"size"`
	UpdatedAt float64 `json:"updatedAt"`
}

// ProjectMemoryWorkspaceSummary 是一个 workspace 的记忆文件集合。
type ProjectMemoryWorkspaceSummary struct {
	ID        string                     `json:"id"`
	Label     string                     `json:"label"`
	UpdatedAt float64                    `json:"updatedAt"`
	Files     []ProjectMemoryFileSummary `json:"files"`
}

// ProjectMemoryInactiveRootSummary 是存在记忆但当前不生效的其它数据根摘要。
type ProjectMemoryInactiveRootSummary struct {
	RootID         string `json:"rootId"`
	Path           string `json:"path"`
	WorkspaceCount int    `json:"workspaceCount"`
	FileCount      int    `json:"fileCount"`
}

// ProjectMemoryRootsDescription 是当前生效根与 inactive 根提示。
type ProjectMemoryRootsDescription struct {
	ActiveRootPath string                             `json:"activeRootPath"`
	InactiveRoots  []ProjectMemoryInactiveRootSummary `json:"inactiveRoots"`
}

// ProjectMemoryFileContent 是一次只读预览的原始正文。
type ProjectMemoryFileContent struct {
	Content   string  `json:"content"`
	UpdatedAt float64 `json:"updatedAt"`
}

// ValidateProjectMemoryPathSegment 拒绝空值、. / .. 与路径分隔符。
//
// workspaceId 与 fileName 都必须是单个路径段，避免把逃逸路径发给 Host。
func ValidateProjectMemoryPathSegment(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s 不能为空", field)
	}
	if value == "." || value == ".." {
		return fmt.Errorf("%s 不能是 . 或 ..", field)
	}
	if strings.ContainsAny(value, `/\`) {
		return fmt.Errorf("%s 不能包含路径分隔符", field)
	}
	return nil
}

func validateProjectMemoryTimestamp(field string, value float64) error {
	if math.IsNaN(value) || value < 0 {
		return fmt.Errorf("%s 不能为负数", field)
	}
	return nil
}

// Validate 校验文件摘要；kind 只接受 index/item。
func (f ProjectMemoryFileSummary) Validate() error {
	if err := ValidateProjectMemoryPathSegment("记忆文件名", f.Name); err != nil {
		return err
	}
	if strings.TrimSpace(f.Path) == "" {
		return fmt.Errorf("记忆文件路径不能为空")
	}
	if f.Kind != ProjectMemoryKindIndex && f.Kind != ProjectMemoryKindItem {
		return fmt.Errorf("未知记忆文件 kind %q", f.Kind)
	}
	if f.Size < 0 {
		return fmt.Errorf("记忆文件大小不能为负数")
	}
	return validateProjectMemoryTimestamp("记忆文件更新时间", f.UpdatedAt)
}

// Validate 校验 workspace 目录项；id 同时是 workspaceId 路径段。
func (w ProjectMemoryWorkspaceSummary) Validate() error {
	if err := ValidateProjectMemoryPathSegment("workspaceId", w.ID); err != nil {
		return err
	}
	if strings.TrimSpace(w.Label) == "" {
		return fmt.Errorf("workspace 标签不能为空")
	}
	if err := validateProjectMemoryTimestamp("workspace 更新时间", w.UpdatedAt); err != nil {
		return err
	}
	for _, file := range w.Files {
		if err := file.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Validate 校验 inactive 根摘要；rootId 只接受 home/dataBaseDir。
func (r ProjectMemoryInactiveRootSummary) Validate() error {
	if r.RootID != ProjectMemoryRootHome && r.RootID != ProjectMemoryRootDataBaseDir {
		return fmt.Errorf("未知记忆根 rootId %q", r.RootID)
	}
	if strings.TrimSpace(r.Path) == "" {
		return fmt.Errorf("记忆根路径不能为空")
	}
	if r.WorkspaceCount < 0 {
		return fmt.Errorf("记忆根 workspace 数量不能为负数")
	}
	if r.FileCount < 0 {
		return fmt.Errorf("记忆根文件数量不能为负数")
	}
	return nil
}

// Validate 校验 roots 描述；inactive 根只用于提示，不参与列表。
func (r ProjectMemoryRootsDescription) Validate() error {
	if strings.TrimSpace(r.ActiveRootPath) == "" {
		return fmt.Errorf("生效记忆根路径不能为空")
	}
	for _, root := range r.InactiveRoots {
		if err := root.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Validate 校验预览正文。零字节文件返回空正文是合法的，因此只校验时间戳。
func (c ProjectMemoryFileContent) Validate() error {
	return validateProjectMemoryTimestamp("记忆正文更新时间", c.UpdatedAt)
}

// ProjectMemoryErrorCode 从 Host 错误文本中识别已知的预览失败码。
//
// Host 通过 Bridge 传递错误消息；原生只做字符串识别，不重试、不把失败当空正文。
func ProjectMemoryErrorCode(err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	for _, code := range []string{ProjectMemoryFileChangedCode, ProjectMemoryPreviewLimitExceededCode} {
		if strings.Contains(text, code) {
			return code
		}
	}
	return ""
}
