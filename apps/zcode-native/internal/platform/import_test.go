package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

type importFixture struct {
	Layout     contracts.RootPaths
	Home       string
	SourceRoot string
}

func newImportFixture(t *testing.T) importFixture {
	t.Helper()
	home := t.TempDir()
	layout, err := contracts.BuildRootPaths(contracts.NativeIdentity(), contracts.RootInput{
		HomeDir:      home,
		UserDataRoot: filepath.Join(home, "appdata"),
		CacheRoot:    filepath.Join(home, "cache"),
	})
	if err != nil {
		t.Fatalf("构造布局失败: %v", err)
	}
	sourceRoot := filepath.Join(home, contracts.ClassicRootDirName)
	writeFile(t, filepath.Join(sourceRoot, "cli", "memories", "projects", "p1", "a.md"), "alpha")
	writeFile(t, filepath.Join(sourceRoot, "cli", "memories", "projects", "p1", "b.md"), "beta")
	writeFile(t, filepath.Join(sourceRoot, "skills", "s1", "SKILL.md"), "skill one")
	writeFile(t, filepath.Join(sourceRoot, "agents", "reviewer.md"), "reviewer")
	return importFixture{Layout: layout, Home: home, SourceRoot: sourceRoot}
}

func (f importFixture) newImporter() Importer {
	counter := 0
	return Importer{
		Layout: f.Layout,
		Now:    func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
		RandomHex: func(int) (string, error) {
			counter++
			return fmt.Sprintf("beef%04d", counter), nil
		},
	}
}

func TestImportPlanAndExecute(t *testing.T) {
	fixture := newImportFixture(t)
	importer := fixture.newImporter()
	sourceBefore := snapshotTree(t, fixture.SourceRoot)

	plan, err := importer.Plan(fixture.SourceRoot, []contracts.ArtifactID{contracts.ArtifactMemories, contracts.ArtifactSkills}, contracts.ConflictPolicyFail)
	if err != nil {
		t.Fatalf("计划失败: %v", err)
	}
	if len(plan.Entries) != 3 || len(plan.Conflicts) != 0 {
		t.Fatalf("计划条目错误: entries=%d conflicts=%d", len(plan.Entries), len(plan.Conflicts))
	}

	result, err := importer.Execute(context.Background(), plan)
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if len(result.Imported) != 3 || len(result.Skipped) != 0 {
		t.Fatalf("导入结果错误: imported=%d skipped=%d", len(result.Imported), len(result.Skipped))
	}
	if result.ManifestPath == "" {
		t.Fatalf("缺少导入清单")
	}

	for _, entry := range result.Imported {
		got, err := os.ReadFile(entry.DestPath)
		if err != nil {
			t.Fatalf("读取导入文件失败 %s: %v", entry.DestPath, err)
		}
		want, err := os.ReadFile(entry.SourcePath)
		if err != nil {
			t.Fatalf("读取源文件失败: %v", err)
		}
		if string(got) != string(want) {
			t.Fatalf("导入内容不一致: %s", entry.DestPath)
		}
		digest, _, err := hashFile(entry.DestPath)
		if err != nil {
			t.Fatalf("计算哈希失败: %v", err)
		}
		if entry.SHA256 == "" || digest != entry.SHA256 {
			t.Fatalf("清单哈希与文件不一致: %s", entry.DestPath)
		}
	}

	data, err := os.ReadFile(result.ManifestPath)
	if err != nil {
		t.Fatalf("读取清单失败: %v", err)
	}
	var manifest importManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("解析清单失败: %v", err)
	}
	if manifest.BatchID != plan.BatchID || len(manifest.Entries) != 3 {
		t.Fatalf("清单内容错误: %+v", manifest)
	}
	if manifest.SourceRoot != plan.SourceRoot || manifest.DestRoot != plan.DestRoot {
		t.Fatalf("清单根路径错误: %+v", manifest)
	}
	if _, err := os.Stat(result.StagingDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("暂存目录应在成功后清理: %v", err)
	}
	if got := snapshotTree(t, fixture.SourceRoot); !equalStrings(sourceBefore, got) {
		t.Fatalf("导入改动了原版源目录")
	}
}

func TestImportConflictsNeverOverwrite(t *testing.T) {
	fixture := newImportFixture(t)
	importer := fixture.newImporter()
	selection := []contracts.ArtifactID{contracts.ArtifactMemories, contracts.ArtifactSkills}

	first, err := importer.Plan(fixture.SourceRoot, selection, contracts.ConflictPolicyFail)
	if err != nil {
		t.Fatalf("首次计划失败: %v", err)
	}
	if _, err := importer.Execute(context.Background(), first); err != nil {
		t.Fatalf("首次导入失败: %v", err)
	}
	destBefore := snapshotTree(t, fixture.Layout.DataRoot)

	second, err := importer.Plan(fixture.SourceRoot, selection, contracts.ConflictPolicyFail)
	if err != nil {
		t.Fatalf("二次计划失败: %v", err)
	}
	if len(second.Conflicts) != 3 {
		t.Fatalf("重复导入应全部冲突: %+v", second.Conflicts)
	}
	if _, err := importer.Execute(context.Background(), second); !errors.Is(err, ErrImportConflicts) {
		t.Fatalf("冲突策略 fail 应拒绝执行: %v", err)
	}

	skipPlan, err := importer.Plan(fixture.SourceRoot, selection, contracts.ConflictPolicySkip)
	if err != nil {
		t.Fatalf("skip 计划失败: %v", err)
	}
	result, err := importer.Execute(context.Background(), skipPlan)
	if err != nil {
		t.Fatalf("skip 执行失败: %v", err)
	}
	if len(result.Imported) != 0 || len(result.Skipped) != 3 {
		t.Fatalf("skip 应只跳过: imported=%d skipped=%d", len(result.Imported), len(result.Skipped))
	}

	destAfter := snapshotTree(t, fixture.Layout.DataRoot)
	// 清单目录会新增批次文件，内容文件必须保持不变。
	if !containsAll(destAfter, destBefore) {
		t.Fatalf("跳过冲突时改动了已有内容")
	}
}

func TestImportCancelRollsBack(t *testing.T) {
	fixture := newImportFixture(t)
	importer := fixture.newImporter()
	plan, err := importer.Plan(fixture.SourceRoot, []contracts.ArtifactID{contracts.ArtifactMemories}, contracts.ConflictPolicyFail)
	if err != nil {
		t.Fatalf("计划失败: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := importer.Execute(ctx, plan)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("应返回取消错误: %v", err)
	}
	if !result.RolledBack {
		t.Fatalf("取消必须回滚")
	}
	if _, err := os.Stat(filepath.Join(fixture.Layout.MemoriesRoot(), "p1", "a.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("取消后不应留下目标文件: %v", err)
	}
	if _, err := os.Stat(result.StagingDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("取消后暂存目录应清理: %v", err)
	}
}

func TestImportRaceConflictRollsBackCommittedFiles(t *testing.T) {
	fixture := newImportFixture(t)
	importer := fixture.newImporter()
	plan, err := importer.Plan(fixture.SourceRoot, []contracts.ArtifactID{contracts.ArtifactMemories, contracts.ArtifactSkills}, contracts.ConflictPolicyFail)
	if err != nil {
		t.Fatalf("计划失败: %v", err)
	}
	// 计划完成后才出现的冲突文件，模拟并发写入。
	raceFile := filepath.Join(fixture.Layout.SkillsRoot(), "s1", "SKILL.md")
	writeFile(t, raceFile, "pre-existing")

	result, err := importer.Execute(context.Background(), plan)
	if !errors.Is(err, ErrImportConflicts) {
		t.Fatalf("提交期冲突应失败: %v", err)
	}
	if !result.RolledBack {
		t.Fatalf("提交期冲突必须回滚")
	}
	if _, err := os.Stat(filepath.Join(fixture.Layout.MemoriesRoot(), "p1", "a.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("已提交文件应被回滚: %v", err)
	}
	content, err := os.ReadFile(raceFile)
	if err != nil || string(content) != "pre-existing" {
		t.Fatalf("导入不得覆盖冲突文件: %q %v", content, err)
	}
}

func TestImportPlanRejectsUnsafeSources(t *testing.T) {
	fixture := newImportFixture(t)
	importer := fixture.newImporter()
	for _, source := range []string{fixture.Layout.DataRoot, fixture.Home, filepath.Join(fixture.Home, contracts.NativeRootDirName)} {
		if _, err := importer.Plan(source, []contracts.ArtifactID{contracts.ArtifactMemories}, contracts.ConflictPolicyFail); err == nil {
			t.Fatalf("不安全导入源应被拒绝: %s", source)
		}
	}
}

func TestImportSkipsMissingArtifact(t *testing.T) {
	fixture := newImportFixture(t)
	if err := os.RemoveAll(filepath.Join(fixture.SourceRoot, "agents")); err != nil {
		t.Fatalf("移除 agents fixture 失败: %v", err)
	}
	importer := fixture.newImporter()
	plan, err := importer.Plan(fixture.SourceRoot, []contracts.ArtifactID{contracts.ArtifactAgents}, contracts.ConflictPolicyFail)
	if err != nil {
		t.Fatalf("计划失败: %v", err)
	}
	if len(plan.Entries) != 0 || len(plan.SkippedMissing) != 1 || plan.SkippedMissing[0] != contracts.ArtifactAgents {
		t.Fatalf("缺失产物应记入提醒: %+v", plan)
	}
	result, err := importer.Execute(context.Background(), plan)
	if err != nil {
		t.Fatalf("空计划执行失败: %v", err)
	}
	if len(result.Imported) != 0 {
		t.Fatalf("不应导入任何文件: %+v", result.Imported)
	}
}

func containsAll(haystack, needles []string) bool {
	set := make(map[string]struct{}, len(haystack))
	for _, item := range haystack {
		set[item] = struct{}{}
	}
	for _, item := range needles {
		if _, ok := set[item]; !ok {
			return false
		}
	}
	return true
}
