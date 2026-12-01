package platform

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zcode-native/internal/contracts"
)

// Importer 负责原版内容到原生数据根的显式副本导入。
type Importer struct {
	Layout    contracts.RootPaths
	Now       func() time.Time
	RandomHex func(bytes int) (string, error)
}

// NewImporter 构造使用真实时钟与加密随机数的导入器。
func NewImporter(layout contracts.RootPaths) Importer {
	return Importer{Layout: layout, Now: time.Now}
}

// Plan 预检导入：只读遍历源目录，记录目标冲突与缺失产物。
func (im Importer) Plan(sourceRoot string, selection []contracts.ArtifactID, policy contracts.ConflictPolicy) (contracts.ImportPlan, error) {
	if policy == "" {
		policy = contracts.ConflictPolicyFail
	}
	plan := contracts.ImportPlan{
		BatchID:    im.newBatchID(),
		SourceRoot: filepath.Clean(strings.TrimSpace(sourceRoot)),
		DestRoot:   im.Layout.DataRoot,
		Policy:     policy,
	}
	if err := contracts.ValidateImportSourceRoot(plan.SourceRoot, plan.DestRoot); err != nil {
		return contracts.ImportPlan{}, err
	}
	if err := contracts.ValidateImportSourceForLayout(im.Layout, plan.SourceRoot); err != nil {
		return contracts.ImportPlan{}, err
	}
	if policy != contracts.ConflictPolicyFail && policy != contracts.ConflictPolicySkip {
		return contracts.ImportPlan{}, fmt.Errorf("未知冲突策略: %q", policy)
	}

	seen := make(map[contracts.ArtifactID]struct{}, len(selection))
	for _, id := range selection {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		artifact, ok := contracts.ImportArtifact(id)
		if !ok {
			return contracts.ImportPlan{}, fmt.Errorf("未知导入产物: %q", id)
		}
		if !artifact.Importable {
			return contracts.ImportPlan{}, fmt.Errorf("产物 %s 当前不可导入: %s", id, artifact.Reason)
		}
		plan.Artifacts = append(plan.Artifacts, artifact)
		if err := im.collectArtifact(&plan, artifact); err != nil {
			return contracts.ImportPlan{}, err
		}
	}
	if len(plan.Artifacts) == 0 {
		return contracts.ImportPlan{}, fmt.Errorf("未选择任何导入产物")
	}
	if err := plan.Validate(); err != nil {
		return contracts.ImportPlan{}, err
	}
	return plan, nil
}

func (im Importer) collectArtifact(plan *contracts.ImportPlan, artifact contracts.Artifact) error {
	sourcePath := filepath.Join(plan.SourceRoot, filepath.FromSlash(artifact.SourceRel))
	info, err := os.Lstat(sourcePath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			plan.SkippedMissing = append(plan.SkippedMissing, artifact.ID)
			return nil
		}
		return fmt.Errorf("读取原版产物失败 %s: %w", sourcePath, err)
	}

	destBase := filepath.Join(im.Layout.DataRoot, filepath.FromSlash(artifact.DestRel))
	if artifact.Kind == contracts.ArtifactKindFile {
		if info.IsDir() {
			return fmt.Errorf("产物 %s 期望文件但源是目录: %s", artifact.ID, sourcePath)
		}
		entry, err := im.newEntry(artifact.ID, sourcePath, destBase, info.Size())
		if err != nil {
			return err
		}
		plan.Entries = append(plan.Entries, entry)
		if entry.Conflict {
			plan.Conflicts = append(plan.Conflicts, entry)
		}
		return nil
	}

	if !info.IsDir() {
		return fmt.Errorf("产物 %s 期望目录但源是文件: %s", artifact.ID, sourcePath)
	}
	return filepath.WalkDir(sourcePath, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("遍历原版产物失败 %s: %w", path, walkErr)
		}
		if path == sourcePath {
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("跳过符号链接: %s", path))
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(sourcePath, path)
		if err != nil {
			return fmt.Errorf("计算相对路径失败 %s: %w", path, err)
		}
		fileInfo, err := entry.Info()
		if err != nil {
			return fmt.Errorf("读取原版文件信息失败 %s: %w", path, err)
		}
		entryMeta, err := im.newEntry(artifact.ID, path, filepath.Join(destBase, rel), fileInfo.Size())
		if err != nil {
			return err
		}
		plan.Entries = append(plan.Entries, entryMeta)
		if entryMeta.Conflict {
			plan.Conflicts = append(plan.Conflicts, entryMeta)
		}
		return nil
	})
}

func (im Importer) newEntry(id contracts.ArtifactID, sourcePath, destPath string, size int64) (contracts.ImportEntry, error) {
	entry := contracts.ImportEntry{
		ArtifactID: id,
		SourcePath: sourcePath,
		DestPath:   destPath,
		Size:       size,
	}
	_, err := os.Lstat(destPath)
	switch {
	case err == nil:
		entry.Conflict = true
	case errors.Is(err, fs.ErrNotExist):
	default:
		return contracts.ImportEntry{}, fmt.Errorf("检查目标路径失败 %s: %w", destPath, err)
	}
	return entry, nil
}

func (im Importer) newBatchID() string {
	now := time.Now
	if im.Now != nil {
		now = im.Now
	}
	suffix, err := im.randomSuffix()
	if err != nil {
		suffix = "00000000"
	}
	return now().UTC().Format("20060102T150405Z") + "-" + suffix
}

func (im Importer) randomSuffix() (string, error) {
	if im.RandomHex != nil {
		return im.RandomHex(4)
	}
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
