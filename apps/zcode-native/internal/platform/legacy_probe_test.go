package platform

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"zcode-native/internal/contracts"
)

func writeSQLiteFixture(t *testing.T, path string, userVersion uint32) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建 SQLite 目录失败: %v", err)
	}
	header := make([]byte, sqliteHeaderSize)
	copy(header, "SQLite format 3\x00")
	binary.BigEndian.PutUint32(header[60:64], userVersion)
	if err := os.WriteFile(path, header, 0o644); err != nil {
		t.Fatalf("写入 SQLite fixture 失败: %v", err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入文件失败 %s: %v", path, err)
	}
}

// snapshotTree 记录目录下每个文件的内容哈希，用于断言探测/导入没有改动源。
func snapshotTree(t *testing.T, root string) []string {
	t.Helper()
	var entries []string
	if _, err := os.Stat(root); err != nil {
		return entries
	}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		rel, _ := filepath.Rel(root, path)
		entries = append(entries, filepath.ToSlash(rel)+":"+hex.EncodeToString(sum[:]))
		return nil
	})
	if err != nil {
		t.Fatalf("快照失败: %v", err)
	}
	sort.Strings(entries)
	return entries
}

func TestProbeLegacyReportsWithoutWriting(t *testing.T) {
	home := t.TempDir()
	custom := t.TempDir()
	homeRoot := filepath.Join(home, contracts.ClassicRootDirName)
	customRoot := filepath.Join(custom, contracts.ClassicRootDirName)

	writeFile(t, filepath.Join(homeRoot, "v2", "setting.json"), `{"dataBaseDir":"`+escapeJSONPath(custom)+`"}`)
	writeSQLiteFixture(t, filepath.Join(customRoot, "v2", "tasks-index.sqlite"), 7)
	writeSQLiteFixture(t, filepath.Join(customRoot, "cli", "db", "db.sqlite"), 3)
	writeFile(t, filepath.Join(customRoot, "cli", "memories", "projects", "p1", "a.md"), "alpha")
	writeFile(t, filepath.Join(customRoot, "cli", "memories", "projects", "p1", "b.md"), "beta")
	writeFile(t, filepath.Join(customRoot, "cli", "memories", "projects", "p2", "c.md"), "gamma")
	writeFile(t, filepath.Join(customRoot, "skills", "s1", "SKILL.md"), "skill one")
	writeFile(t, filepath.Join(customRoot, "skills", "s2", "SKILL.md"), "skill two")
	writeFile(t, filepath.Join(customRoot, "agents", "reviewer.md"), "reviewer")

	homeBefore := snapshotTree(t, homeRoot)
	customBefore := snapshotTree(t, customRoot)

	probe := LegacyProbe{HomeDir: home, GOOS: "windows", Env: map[string]string{}}
	report, err := probe.ProbeLegacy()
	if err != nil {
		t.Fatalf("探测失败: %v", err)
	}
	if len(report.Roots) != 2 {
		t.Fatalf("应返回家目录根与自定义根: %+v", report.Roots)
	}
	if report.DataBaseDir != custom {
		t.Fatalf("未读取原版 dataBaseDir: %s", report.DataBaseDir)
	}
	if !report.Roots[0].Exists || !report.Roots[0].SettingsPresent {
		t.Fatalf("家目录根应存在且有设置: %+v", report.Roots[0])
	}
	root := report.Roots[1]
	if root.ID != "dataBaseDir" || root.Path != customRoot {
		t.Fatalf("自定义根错误: %+v", root)
	}
	if !root.TaskIndex.Exists || !root.TaskIndex.HeaderValid || root.TaskIndex.UserVersion != 7 {
		t.Fatalf("任务索引盘点错误: %+v", root.TaskIndex)
	}
	if !root.SessionDB.Exists || root.SessionDB.UserVersion != 3 {
		t.Fatalf("会话库盘点错误: %+v", root.SessionDB)
	}
	content := map[contracts.ArtifactID]contracts.ContentInventory{}
	for _, item := range root.Content {
		content[item.ArtifactID] = item
	}
	if got := content[contracts.ArtifactMemories]; got.DirCount != 2 || got.FileCount != 3 {
		t.Fatalf("记忆盘点错误: %+v", got)
	}
	if got := content[contracts.ArtifactSkills]; got.DirCount != 2 || got.FileCount != 2 {
		t.Fatalf("技能盘点错误: %+v", got)
	}
	if got := content[contracts.ArtifactAgents]; got.DirCount != 0 || got.FileCount != 1 {
		t.Fatalf("子代理盘点错误: %+v", got)
	}

	if got := snapshotTree(t, homeRoot); !equalStrings(homeBefore, got) {
		t.Fatalf("探测改动了原版家目录根")
	}
	if got := snapshotTree(t, customRoot); !equalStrings(customBefore, got) {
		t.Fatalf("探测改动了原版自定义根")
	}
}

func TestProbeLegacyMissingRoots(t *testing.T) {
	home := t.TempDir()
	probe := LegacyProbe{HomeDir: home, GOOS: "windows", Env: map[string]string{}}
	report, err := probe.ProbeLegacy()
	if err != nil {
		t.Fatalf("探测失败: %v", err)
	}
	if len(report.Roots) != 1 || report.Roots[0].Exists {
		t.Fatalf("缺失的原版根应静默跳过: %+v", report.Roots)
	}
	if len(report.Warnings) != 0 {
		t.Fatalf("缺失根不应产生警告: %v", report.Warnings)
	}
}

func TestProbeLegacyCorruptSettingsWarns(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, contracts.ClassicRootDirName, "v2", "setting.json"), "{")
	probe := LegacyProbe{HomeDir: home, GOOS: "windows", Env: map[string]string{}}
	report, err := probe.ProbeLegacy()
	if err != nil {
		t.Fatalf("损坏设置不应让探测失败: %v", err)
	}
	if report.DataBaseDir != "" {
		t.Fatalf("损坏设置应回退为空 dataBaseDir: %s", report.DataBaseDir)
	}
	if len(report.Warnings) == 0 {
		t.Fatalf("损坏设置必须记录警告")
	}
	if len(report.Roots) != 1 {
		t.Fatalf("应只返回家目录根: %+v", report.Roots)
	}
}

func TestProbeLegacyInvalidCustomRootDegrades(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, contracts.ClassicRootDirName, "v2", "setting.json"), `{"dataBaseDir":"relative/path"}`)
	probe := LegacyProbe{HomeDir: home, GOOS: "windows", Env: map[string]string{}}
	report, err := probe.ProbeLegacy()
	if err != nil {
		t.Fatalf("无效自定义根不应让探测失败: %v", err)
	}
	if len(report.Roots) != 1 || report.Roots[0].ID != "home" {
		t.Fatalf("应降级为家目录根: %+v", report.Roots)
	}
	if len(report.Warnings) == 0 {
		t.Fatalf("降级必须记录警告")
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
