package contracts

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// ArtifactID 标识一类可迁移内容。
type ArtifactID string

const (
	// ArtifactMemories 是用户级项目记忆。
	ArtifactMemories ArtifactID = "memories"
	// ArtifactSkills 是用户级技能。
	ArtifactSkills ArtifactID = "skills"
	// ArtifactAgents 是用户级子代理。
	ArtifactAgents ArtifactID = "agents"
	// ArtifactHistory 是任务索引与会话库；本轮只读盘点。
	ArtifactHistory ArtifactID = "history"
	// ArtifactSettings 是原版设置；含凭据，禁止导入。
	ArtifactSettings ArtifactID = "settings"
	// ArtifactCommands 是原版混合配置；schema 未定，禁止导入。
	ArtifactCommands ArtifactID = "commands"
)

// ArtifactKind 区分目录树与单文件产物。
type ArtifactKind string

const (
	// ArtifactKindTree 表示递归目录。
	ArtifactKindTree ArtifactKind = "tree"
	// ArtifactKindFile 表示单个文件。
	ArtifactKindFile ArtifactKind = "file"
)

// Artifact 描述一类导入产物的源/目标相对路径与放行状态。
type Artifact struct {
	ID         ArtifactID   `json:"id"`
	Label      string       `json:"label"`
	SourceRel  string       `json:"sourceRel"`
	DestRel    string       `json:"destRel"`
	Kind       ArtifactKind `json:"kind"`
	Importable bool         `json:"importable"`
	Reason     string       `json:"reason,omitempty"`
}

var importArtifacts = []Artifact{
	{
		ID:         ArtifactMemories,
		Label:      "项目记忆",
		SourceRel:  "cli/memories/projects",
		DestRel:    "cli/memories/projects",
		Kind:       ArtifactKindTree,
		Importable: true,
	},
	{
		ID:         ArtifactSkills,
		Label:      "用户级技能",
		SourceRel:  "skills",
		DestRel:    "skills",
		Kind:       ArtifactKindTree,
		Importable: true,
	},
	{
		ID:         ArtifactAgents,
		Label:      "用户级子代理",
		SourceRel:  "agents",
		DestRel:    "agents",
		Kind:       ArtifactKindTree,
		Importable: true,
	},
	{
		ID:         ArtifactHistory,
		Label:      "任务索引与会话库",
		SourceRel:  "v2/tasks-index.sqlite",
		DestRel:    "v2/tasks-index.sqlite",
		Kind:       ArtifactKindFile,
		Importable: false,
		Reason:     "需要原生会话读取器与静止快照（ND15），本轮只读盘点",
	},
	{
		ID:         ArtifactSettings,
		Label:      "设置与凭据",
		SourceRel:  "v2/setting.json",
		DestRel:    "v2/setting.json",
		Kind:       ArtifactKindFile,
		Importable: false,
		Reason:     "含凭据与未定的原生设置 schema（ND31），禁止导入",
	},
	{
		ID:         ArtifactCommands,
		Label:      "命令与子代理配置",
		SourceRel:  "cli/config.json",
		DestRel:    "cli/config.json",
		Kind:       ArtifactKindFile,
		Importable: false,
		Reason:     "混合配置 schema 未定（ND31），禁止整文件导入",
	},
}

// ImportArtifacts 返回内置产物表的副本，调用方可安全排序/筛选。
func ImportArtifacts() []Artifact {
	out := make([]Artifact, len(importArtifacts))
	copy(out, importArtifacts)
	return out
}

// ImportArtifact 按 ID 查找产物定义。
func ImportArtifact(id ArtifactID) (Artifact, bool) {
	for _, artifact := range importArtifacts {
		if artifact.ID == id {
			return artifact, true
		}
	}
	return Artifact{}, false
}

// ConflictPolicy 决定目标已存在时的行为；默认 fail，绝不覆盖。
type ConflictPolicy string

const (
	// ConflictPolicyFail 在任何冲突存在时拒绝执行。
	ConflictPolicyFail ConflictPolicy = "fail"
	// ConflictPolicySkip 跳过冲突文件，只导入其余文件。
	ConflictPolicySkip ConflictPolicy = "skip"
)

// ImportEntry 是计划或结果中的一个文件条目。
type ImportEntry struct {
	ArtifactID ArtifactID `json:"artifact"`
	SourcePath string     `json:"sourcePath"`
	DestPath   string     `json:"destPath"`
	Size       int64      `json:"size"`
	SHA256     string     `json:"sha256,omitempty"`
	Conflict   bool       `json:"conflict"`
}

// ImportPlan 是显式导入的预检结果；条目来源与目标均须通过越界校验。
type ImportPlan struct {
	BatchID        string         `json:"batchId"`
	SourceRoot     string         `json:"sourceRoot"`
	DestRoot       string         `json:"destRoot"`
	Policy         ConflictPolicy `json:"conflictPolicy"`
	Artifacts      []Artifact     `json:"artifacts"`
	Entries        []ImportEntry  `json:"entries"`
	Conflicts      []ImportEntry  `json:"conflicts"`
	SkippedMissing []ArtifactID   `json:"skippedMissing"`
	Warnings       []string       `json:"warnings"`
}

// ImportResult 是执行结果；RolledBack 为真时表示本批次新建文件已清理。
type ImportResult struct {
	BatchID      string        `json:"batchId"`
	StagingDir   string        `json:"stagingDir"`
	ManifestPath string        `json:"manifestPath"`
	Imported     []ImportEntry `json:"imported"`
	Skipped      []ImportEntry `json:"skipped"`
	RolledBack   bool          `json:"rolledBack"`
	Residual     []string      `json:"residual,omitempty"`
}

var batchIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Validate 校验计划不越界、不覆盖、产物均放行。
func (p ImportPlan) Validate() error {
	if !batchIDPattern.MatchString(p.BatchID) {
		return fmt.Errorf("非法批次 ID: %q", p.BatchID)
	}
	if err := ValidateImportSourceRoot(p.SourceRoot, p.DestRoot); err != nil {
		return err
	}
	if _, err := requireAbsPath("destRoot", p.DestRoot); err != nil {
		return err
	}
	if p.Policy != ConflictPolicyFail && p.Policy != ConflictPolicySkip {
		return fmt.Errorf("未知冲突策略: %q", p.Policy)
	}
	if len(p.Artifacts) == 0 {
		return fmt.Errorf("导入计划未选择任何产物")
	}
	for _, artifact := range p.Artifacts {
		if !artifact.Importable {
			return fmt.Errorf("产物 %s 当前不可导入: %s", artifact.ID, artifact.Reason)
		}
	}

	seen := make(map[string]struct{}, len(p.Entries))
	for _, entry := range p.Entries {
		if !IsPathWithin(p.SourceRoot, entry.SourcePath) {
			return fmt.Errorf("源路径越界: %s", entry.SourcePath)
		}
		if !IsPathWithin(p.DestRoot, entry.DestPath) {
			return fmt.Errorf("目标路径越界: %s", entry.DestPath)
		}
		if SamePath(entry.SourcePath, entry.DestPath) {
			return fmt.Errorf("源与目标相同: %s", entry.SourcePath)
		}
		key := filepath.Clean(entry.DestPath)
		if strings.TrimSpace(key) == "" {
			return fmt.Errorf("目标路径为空")
		}
		if _, dup := seen[key]; dup {
			return fmt.Errorf("重复的目标路径: %s", entry.DestPath)
		}
		seen[key] = struct{}{}
	}
	return nil
}

// ValidateImportSourceRoot 校验导入源是原版根且与原生根不重叠。
func ValidateImportSourceRoot(sourceRoot, destRoot string) error {
	source, err := requireAbsPath("sourceRoot", sourceRoot)
	if err != nil {
		return err
	}
	dest, err := requireAbsPath("destRoot", destRoot)
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Base(source), ClassicRootDirName) {
		return fmt.Errorf("导入源必须是原版根 %s: %s", ClassicRootDirName, sourceRoot)
	}
	if !strings.EqualFold(filepath.Base(dest), NativeRootDirName) {
		return fmt.Errorf("导入目标必须是原生根 %s: %s", NativeRootDirName, destRoot)
	}
	if PathsOverlap(source, dest) {
		return fmt.Errorf("导入源与原生根重叠: %s", sourceRoot)
	}
	return nil
}

// ValidateImportSourceForLayout 额外检查导入源不落在原生任一可写根内。
func ValidateImportSourceForLayout(layout RootPaths, sourceRoot string) error {
	source, err := requireAbsPath("sourceRoot", sourceRoot)
	if err != nil {
		return err
	}
	guarded := []struct {
		name string
		path string
	}{
		{"bootstrapRoot", layout.BootstrapRoot},
		{"dataRoot", layout.DataRoot},
		{"userDataRoot", layout.UserDataRoot},
		{"cacheRoot", layout.CacheRoot},
	}
	for _, root := range guarded {
		if PathsOverlap(source, root.path) {
			return fmt.Errorf("导入源 %s 与原生 %s 重叠，拒绝导入", sourceRoot, root.name)
		}
	}
	return nil
}
