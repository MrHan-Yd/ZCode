package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"zcode-native/internal/contracts"
)

// ErrImportConflicts 表示目标已存在且策略为 fail。
var ErrImportConflicts = errors.New("导入目标已存在")

type importManifest struct {
	SchemaVersion int                      `json:"schemaVersion"`
	BatchID       string                   `json:"batchId"`
	CreatedAt     time.Time                `json:"createdAt"`
	SourceRoot    string                   `json:"sourceRoot"`
	DestRoot      string                   `json:"destRoot"`
	Policy        contracts.ConflictPolicy `json:"conflictPolicy"`
	Artifacts     []contracts.Artifact     `json:"artifacts"`
	Entries       []contracts.ImportEntry  `json:"entries"`
	Skipped       []contracts.ImportEntry  `json:"skipped"`
	Warnings      []string                 `json:"warnings,omitempty"`
}

// Execute 执行计划：暂存复制、SHA-256 复核、独占提交，失败或取消时回滚本批次新建文件。
func (im Importer) Execute(ctx context.Context, plan contracts.ImportPlan) (contracts.ImportResult, error) {
	if err := plan.Validate(); err != nil {
		return contracts.ImportResult{}, err
	}
	if plan.Policy == contracts.ConflictPolicyFail && len(plan.Conflicts) > 0 {
		return contracts.ImportResult{}, fmt.Errorf("%w: %d 个目标文件已存在", ErrImportConflicts, len(plan.Conflicts))
	}

	stagingDir := filepath.Join(im.Layout.ImportsRoot(), plan.BatchID+".staging")
	if err := os.MkdirAll(im.Layout.ImportsRoot(), 0o755); err != nil {
		return contracts.ImportResult{}, fmt.Errorf("创建导入目录失败: %w", err)
	}
	if err := os.Mkdir(stagingDir, 0o755); err != nil {
		return contracts.ImportResult{}, fmt.Errorf("创建暂存目录失败: %w", err)
	}

	result := contracts.ImportResult{BatchID: plan.BatchID, StagingDir: stagingDir}
	pending := make([]contracts.ImportEntry, 0, len(plan.Entries))
	for _, entry := range plan.Entries {
		if entry.Conflict {
			result.Skipped = append(result.Skipped, entry)
			continue
		}
		pending = append(pending, entry)
	}

	staged, err := im.stage(ctx, stagingDir, plan, pending)
	if err != nil {
		return im.fail(ctx, result, stagingDir, nil, nil, err)
	}
	if err := writeManifest(filepath.Join(stagingDir, "manifest.json"), im.manifest(plan, staged)); err != nil {
		return im.fail(ctx, result, stagingDir, nil, nil, err)
	}

	var createdFiles []string
	var createdDirs []string
	for i, entry := range staged {
		if err := ctx.Err(); err != nil {
			return im.fail(ctx, result, stagingDir, createdFiles, createdDirs, err)
		}
		stagedPath := filepath.Join(stagingDir, stagedName(i))
		if err := im.commitOne(ctx, stagedPath, entry, &createdDirs, &createdFiles); err != nil {
			return im.fail(ctx, result, stagingDir, createdFiles, createdDirs, err)
		}
		result.Imported = append(result.Imported, entry)
	}

	manifestPath := filepath.Join(im.Layout.ImportsRoot(), plan.BatchID+".manifest.json")
	if err := writeManifest(manifestPath, im.manifest(plan, result.Imported)); err != nil {
		// 文件已提交；清单失败不回滚数据，避免把成功导入变成半失败。
		result.ManifestPath = ""
		_ = os.RemoveAll(stagingDir)
		return result, fmt.Errorf("写入导入清单失败: %w", err)
	}
	result.ManifestPath = manifestPath
	if err := os.RemoveAll(stagingDir); err != nil {
		result.Residual = append(result.Residual, stagingDir)
	}
	return result, nil
}

func (im Importer) stage(ctx context.Context, stagingDir string, plan contracts.ImportPlan, entries []contracts.ImportEntry) ([]contracts.ImportEntry, error) {
	staged := make([]contracts.ImportEntry, 0, len(entries))
	for i, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		stagedPath := filepath.Join(stagingDir, stagedName(i))
		digest, size, err := copyToNewFile(ctx, entry.SourcePath, stagedPath)
		if err != nil {
			return nil, fmt.Errorf("暂存失败 %s: %w", entry.SourcePath, err)
		}
		verified, verifySize, err := hashFile(stagedPath)
		if err != nil {
			return nil, fmt.Errorf("复核暂存文件失败 %s: %w", stagedPath, err)
		}
		if verified != digest || verifySize != size {
			return nil, fmt.Errorf("暂存文件校验不一致: %s", entry.SourcePath)
		}
		entry.Size = size
		entry.SHA256 = digest
		entry.Conflict = false
		staged = append(staged, entry)
	}
	return staged, nil
}

func (im Importer) commitOne(ctx context.Context, stagedPath string, entry contracts.ImportEntry, createdDirs, createdFiles *[]string) error {
	if err := ensureDir(filepath.Dir(entry.DestPath), createdDirs); err != nil {
		return fmt.Errorf("创建目标目录失败 %s: %w", filepath.Dir(entry.DestPath), err)
	}
	out, err := os.OpenFile(entry.DestPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%w: %s", ErrImportConflicts, entry.DestPath)
		}
		return fmt.Errorf("创建目标文件失败 %s: %w", entry.DestPath, err)
	}
	*createdFiles = append(*createdFiles, entry.DestPath)
	if err := copyInto(ctx, stagedPath, out); err != nil {
		out.Close()
		return fmt.Errorf("写入目标文件失败 %s: %w", entry.DestPath, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("关闭目标文件失败 %s: %w", entry.DestPath, err)
	}
	return nil
}

func (im Importer) fail(ctx context.Context, result contracts.ImportResult, stagingDir string, createdFiles, createdDirs []string, cause error) (contracts.ImportResult, error) {
	residual := rollback(createdFiles, createdDirs, stagingDir)
	result.RolledBack = true
	result.Residual = residual
	return result, fmt.Errorf("%w（已回滚导入批次）", cause)
}

func (im Importer) manifest(plan contracts.ImportPlan, entries []contracts.ImportEntry) importManifest {
	now := time.Now
	if im.Now != nil {
		now = im.Now
	}
	manifest := importManifest{
		SchemaVersion: 1,
		BatchID:       plan.BatchID,
		CreatedAt:     now().UTC(),
		SourceRoot:    plan.SourceRoot,
		DestRoot:      plan.DestRoot,
		Policy:        plan.Policy,
		Artifacts:     plan.Artifacts,
		Entries:       entries,
		Skipped:       plan.Conflicts,
		Warnings:      plan.Warnings,
	}
	if manifest.Entries == nil {
		manifest.Entries = []contracts.ImportEntry{}
	}
	if manifest.Skipped == nil {
		manifest.Skipped = []contracts.ImportEntry{}
	}
	return manifest
}

func stagedName(index int) string {
	return fmt.Sprintf("%05d.bin", index)
}

func copyToNewFile(ctx context.Context, src, dst string) (string, int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", 0, err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", 0, err
	}
	digest, size, copyErr := writeWithDigest(ctx, in, out)
	closeErr := out.Close()
	if copyErr != nil {
		return "", 0, copyErr
	}
	if closeErr != nil {
		return "", 0, closeErr
	}
	return digest, size, nil
}

func copyInto(ctx context.Context, src string, out io.Writer) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	_, _, err = writeWithDigest(ctx, in, out)
	return err
}

func writeWithDigest(ctx context.Context, in io.Reader, out io.Writer) (string, int64, error) {
	hasher := sha256.New()
	buffer := make([]byte, 64*1024)
	var size int64
	for {
		if err := ctx.Err(); err != nil {
			return "", size, err
		}
		read, readErr := in.Read(buffer)
		if read > 0 {
			hasher.Write(buffer[:read])
			written, writeErr := out.Write(buffer[:read])
			size += int64(written)
			if writeErr != nil {
				return "", size, writeErr
			}
			if written != read {
				return "", size, io.ErrShortWrite
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return "", size, readErr
		}
	}
	return hex.EncodeToString(hasher.Sum(nil)), size, nil
}

func hashFile(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hasher := sha256.New()
	size, err := io.Copy(hasher, file)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hasher.Sum(nil)), size, nil
}

func ensureDir(dir string, created *[]string) error {
	var missing []string
	current := dir
	for {
		info, err := os.Stat(current)
		if err == nil {
			if !info.IsDir() {
				return fmt.Errorf("路径已存在但不是目录: %s", current)
			}
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		missing = append(missing, current)
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	for i := len(missing) - 1; i >= 0; i-- {
		if err := os.Mkdir(missing[i], 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		*created = append(*created, missing[i])
	}
	return nil
}

func rollback(createdFiles, createdDirs []string, stagingDir string) []string {
	var residual []string
	for i := len(createdFiles) - 1; i >= 0; i-- {
		if err := os.Remove(createdFiles[i]); err != nil && !errors.Is(err, fs.ErrNotExist) {
			residual = append(residual, createdFiles[i])
		}
	}
	for i := len(createdDirs) - 1; i >= 0; i-- {
		if err := os.Remove(createdDirs[i]); err != nil && !errors.Is(err, fs.ErrNotExist) {
			residual = append(residual, createdDirs[i])
		}
	}
	if err := os.RemoveAll(stagingDir); err != nil {
		residual = append(residual, stagingDir)
	}
	return residual
}

func writeManifest(path string, manifest importManifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
