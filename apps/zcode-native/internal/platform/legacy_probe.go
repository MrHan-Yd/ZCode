package platform

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"zcode-native/internal/contracts"
)

const sqliteHeaderSize = 100

// LegacyProbe 只读盘点原版数据根；任何路径都不以可写方式打开。
type LegacyProbe struct {
	HomeDir string
	GOOS    string
	Env     map[string]string
}

// NewLegacyProbe 使用当前进程环境构造探测器。
func NewLegacyProbe() LegacyProbe {
	return LegacyProbe{GOOS: runtime.GOOS, Env: EnvFromOS()}
}

// ProbeLegacy 实现 ports.LegacyProbe。
func (p LegacyProbe) ProbeLegacy() (contracts.LegacyReport, error) {
	home := p.HomeDir
	if strings.TrimSpace(home) == "" {
		home = resolveHome(p.GOOS, p.Env)
	}
	if strings.TrimSpace(home) == "" {
		return contracts.LegacyReport{}, fmt.Errorf("无法解析家用目录")
	}
	home = filepath.Clean(home)

	report := contracts.LegacyReport{HomeDir: home}
	report.BootstrapSettingsPath = filepath.Join(home, contracts.ClassicRootDirName, "v2", "setting.json")

	dataBaseDir, err := readClassicDataBaseDir(report.BootstrapSettingsPath)
	if err != nil {
		// 原版对损坏的设置文件是静默回退；探测保持同样语义，但记录警告。
		report.Warnings = append(report.Warnings, err.Error())
	}
	report.DataBaseDir = dataBaseDir

	roots, err := contracts.BuildLegacyRoots(home, dataBaseDir)
	if err != nil {
		// 原版设置里的自定义数据根若无效（例如相对路径），探测降级为只读家目录根并记录警告。
		report.Warnings = append(report.Warnings, fmt.Sprintf("原版自定义数据根无效，仅盘点家目录根: %v", err))
		roots = []contracts.LegacyRoot{{ID: "home", Path: filepath.Join(home, contracts.ClassicRootDirName)}}
	}
	for _, root := range roots {
		view, warnings := probeLegacyRoot(root)
		report.Roots = append(report.Roots, view)
		report.Warnings = append(report.Warnings, warnings...)
	}
	return report, nil
}

func resolveHome(goos string, env map[string]string) string {
	home := envValue(goos, env, EnvHomeDir)
	if home != "" {
		return home
	}
	if goos == "windows" {
		return firstNonEmpty(envValue(goos, env, "USERPROFILE"), envValue(goos, env, "HOME"))
	}
	return envValue(goos, env, "HOME")
}

func readClassicDataBaseDir(settingsPath string) (string, error) {
	data, err := os.ReadFile(settingsPath)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("读取原版设置失败 %s: %w", settingsPath, err)
	}
	var payload struct {
		DataBaseDir string `json:"dataBaseDir"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", fmt.Errorf("解析原版设置失败 %s: %w", settingsPath, err)
	}
	return strings.TrimSpace(payload.DataBaseDir), nil
}

func probeLegacyRoot(root contracts.LegacyRoot) (contracts.LegacyRootView, []string) {
	view := contracts.LegacyRootView{ID: root.ID, Path: root.Path}
	info, err := os.Stat(root.Path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return view, []string{fmt.Sprintf("原版根不可读 %s: %v", root.Path, err)}
		}
		return view, nil
	}
	if !info.IsDir() {
		return view, []string{fmt.Sprintf("原版根不是目录: %s", root.Path)}
	}
	view.Exists = true

	var warnings []string
	settingsPath := filepath.Join(root.Path, "v2", "setting.json")
	if settingsInfo, statErr := os.Stat(settingsPath); statErr == nil {
		view.SettingsPresent = true
		view.SettingsModifiedUnix = settingsInfo.ModTime().Unix()
	}

	view.TaskIndex = readSQLiteInventory(filepath.Join(root.Path, "v2", "tasks-index.sqlite"))
	view.SessionDB = readSQLiteInventory(filepath.Join(root.Path, "cli", "db", "db.sqlite"))

	contentRoots := []struct {
		id  contracts.ArtifactID
		rel string
	}{
		{contracts.ArtifactMemories, filepath.Join("cli", "memories", "projects")},
		{contracts.ArtifactSkills, "skills"},
		{contracts.ArtifactAgents, "agents"},
	}
	for _, content := range contentRoots {
		inventory, contentWarnings := probeContent(content.id, filepath.Join(root.Path, content.rel))
		view.Content = append(view.Content, inventory)
		warnings = append(warnings, contentWarnings...)
	}
	return view, warnings
}

func readSQLiteInventory(path string) contracts.SQLiteInventory {
	inventory := contracts.SQLiteInventory{Path: path}
	info, err := os.Stat(path)
	if err != nil {
		return inventory
	}
	inventory.Exists = true
	inventory.Size = info.Size()

	file, err := os.Open(path)
	if err != nil {
		return inventory
	}
	defer file.Close()

	header := make([]byte, sqliteHeaderSize)
	if _, err := io.ReadFull(file, header); err != nil {
		return inventory
	}
	if string(header[:16]) != "SQLite format 3\x00" {
		return inventory
	}
	inventory.HeaderValid = true
	inventory.UserVersion = binary.BigEndian.Uint32(header[60:64])
	inventory.VersionKnown = true
	return inventory
}

func probeContent(id contracts.ArtifactID, path string) (contracts.ContentInventory, []string) {
	inventory := contracts.ContentInventory{ArtifactID: id, Path: path}
	info, err := os.Stat(path)
	if err != nil {
		return inventory, nil
	}
	if !info.IsDir() {
		return inventory, []string{fmt.Sprintf("内容路径不是目录: %s", path)}
	}
	inventory.Exists = true

	entries, err := os.ReadDir(path)
	if err != nil {
		return inventory, []string{fmt.Sprintf("读取目录失败 %s: %v", path, err)}
	}
	for _, entry := range entries {
		if entry.IsDir() {
			inventory.DirCount++
		}
	}

	var warnings []string
	walkErr := filepath.WalkDir(path, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("遍历失败 %s: %v", current, err))
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			// 符号链接既不计入规模，也不作为导入来源。
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		entryInfo, infoErr := entry.Info()
		if infoErr != nil {
			warnings = append(warnings, fmt.Sprintf("读取文件信息失败 %s: %v", current, infoErr))
			return nil
		}
		inventory.FileCount++
		inventory.Bytes += entryInfo.Size()
		return nil
	})
	if walkErr != nil {
		warnings = append(warnings, fmt.Sprintf("遍历目录失败 %s: %v", path, walkErr))
	}
	return inventory, warnings
}
