package platform

import (
	"os"
	"path/filepath"
	"testing"

	"zcode-native/internal/contracts"
)

func TestResolveRootPathsWindowsDefaults(t *testing.T) {
	home := t.TempDir()
	appData := filepath.Join(home, "AppData", "Roaming")
	localAppData := filepath.Join(home, "AppData", "Local")
	env := map[string]string{
		EnvHomeDir:     home,
		"APPDATA":      appData,
		"LOCALAPPDATA": localAppData,
	}
	layout, err := ResolveRootPaths(contracts.NativeIdentity(), "windows", env)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if layout.DataRoot != filepath.Join(home, contracts.NativeRootDirName) {
		t.Fatalf("默认数据根错误: %s", layout.DataRoot)
	}
	if layout.UserDataRoot != filepath.Join(appData, contracts.NativeProductName) {
		t.Fatalf("用户数据根错误: %s", layout.UserDataRoot)
	}
	if layout.CacheRoot != filepath.Join(localAppData, contracts.NativeProductName, "Cache") {
		t.Fatalf("缓存根错误: %s", layout.CacheRoot)
	}
}

func TestResolveRootPathsIgnoresClassicEnv(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{
		EnvHomeDir:            home,
		"ZCODE_DATA_BASE_DIR": filepath.Join(home, "classic-data"),
		"APPDATA":             filepath.Join(home, "appdata"),
		"LOCALAPPDATA":        filepath.Join(home, "localappdata"),
	}
	layout, err := ResolveRootPaths(contracts.NativeIdentity(), "windows", env)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if layout.DataBaseDir != home {
		t.Fatalf("原生版不得读取原版 ZCODE_DATA_BASE_DIR: %s", layout.DataBaseDir)
	}
}

func TestResolveRootPathsReadsNativeBootstrap(t *testing.T) {
	home := t.TempDir()
	custom := t.TempDir()
	settingsDir := filepath.Join(home, contracts.NativeRootDirName, "v2")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatalf("创建设置目录失败: %v", err)
	}
	body := `{"dataBaseDir":"` + escapeJSONPath(custom) + `"}`
	if err := os.WriteFile(filepath.Join(settingsDir, "setting.json"), []byte(body), 0o644); err != nil {
		t.Fatalf("写入设置失败: %v", err)
	}
	env := map[string]string{
		EnvHomeDir:     home,
		"APPDATA":      filepath.Join(home, "appdata"),
		"LOCALAPPDATA": filepath.Join(home, "localappdata"),
	}
	layout, err := ResolveRootPaths(contracts.NativeIdentity(), "windows", env)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if layout.DataBaseDir != custom {
		t.Fatalf("未读取原生 bootstrap: %s", layout.DataBaseDir)
	}
	if layout.DataRoot != filepath.Join(custom, contracts.NativeRootDirName) {
		t.Fatalf("数据根错误: %s", layout.DataRoot)
	}
	if layout.BootstrapRoot != filepath.Join(home, contracts.NativeRootDirName) {
		t.Fatalf("固定启动根必须留在 home: %s", layout.BootstrapRoot)
	}
}

func TestResolveRootPathsCorruptBootstrapFails(t *testing.T) {
	home := t.TempDir()
	settingsDir := filepath.Join(home, contracts.NativeRootDirName, "v2")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatalf("创建设置目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "setting.json"), []byte("{"), 0o644); err != nil {
		t.Fatalf("写入设置失败: %v", err)
	}
	env := map[string]string{
		EnvHomeDir:     home,
		"APPDATA":      filepath.Join(home, "appdata"),
		"LOCALAPPDATA": filepath.Join(home, "localappdata"),
	}
	if _, err := ResolveRootPaths(contracts.NativeIdentity(), "windows", env); err == nil {
		t.Fatalf("损坏的启动设置必须报错，不能静默回落到家目录")
	}
}

func TestResolveRootPathsLinuxAndDarwinDefaults(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{EnvHomeDir: home}
	linux, err := ResolveRootPaths(contracts.NativeIdentity(), "linux", env)
	if err != nil {
		t.Fatalf("linux 解析失败: %v", err)
	}
	if linux.UserDataRoot != filepath.Join(home, ".config", contracts.NativeExecutableName) {
		t.Fatalf("linux 用户数据根错误: %s", linux.UserDataRoot)
	}
	if linux.CacheRoot != filepath.Join(home, ".cache", contracts.NativeExecutableName) {
		t.Fatalf("linux 缓存根错误: %s", linux.CacheRoot)
	}

	darwin, err := ResolveRootPaths(contracts.NativeIdentity(), "darwin", env)
	if err != nil {
		t.Fatalf("darwin 解析失败: %v", err)
	}
	if darwin.UserDataRoot != filepath.Join(home, "Library", "Application Support", contracts.NativeProductName) {
		t.Fatalf("darwin 用户数据根错误: %s", darwin.UserDataRoot)
	}
	if darwin.CacheRoot != filepath.Join(home, "Library", "Caches", contracts.NativeProductName) {
		t.Fatalf("darwin 缓存根错误: %s", darwin.CacheRoot)
	}
}

func escapeJSONPath(path string) string {
	out := make([]byte, 0, len(path))
	for i := 0; i < len(path); i++ {
		if path[i] == '\\' {
			out = append(out, '\\', '\\')
			continue
		}
		out = append(out, path[i])
	}
	return string(out)
}
