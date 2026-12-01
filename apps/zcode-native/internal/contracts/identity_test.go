package contracts

import (
	"path/filepath"
	"testing"
)

func TestIdentityIsolation(t *testing.T) {
	native := NativeIdentity()
	classic := ClassicIdentity()
	preview := PreviewNativeIdentity()

	if native.AppID == classic.AppID || native.ProductName == classic.ProductName {
		t.Fatalf("原生身份不得与原版共享 AppID 或产品名")
	}
	if native.DeepLinkScheme == classic.DeepLinkScheme {
		t.Fatalf("原生深链 scheme 不得与原版相同")
	}
	if native.InstanceLockName == classic.InstanceLockName {
		t.Fatalf("原生单实例锁名不得与原版相同")
	}
	if preview.AppID == native.AppID || preview.DeepLinkScheme == native.DeepLinkScheme {
		t.Fatalf("Preview 身份必须与正式身份不同")
	}
	if _, err := ResolveIdentity(Flavor("unknown")); err == nil {
		t.Fatalf("未知 flavor 必须报错")
	}
}

func TestBuildRootPathsDefaults(t *testing.T) {
	home := t.TempDir()
	userData := filepath.Join(home, "appdata")
	cache := filepath.Join(home, "cache")
	paths, err := BuildRootPaths(NativeIdentity(), RootInput{HomeDir: home, UserDataRoot: userData, CacheRoot: cache})
	if err != nil {
		t.Fatalf("BuildRootPaths 失败: %v", err)
	}
	if paths.BootstrapRoot != filepath.Join(home, NativeRootDirName) {
		t.Fatalf("BootstrapRoot = %s", paths.BootstrapRoot)
	}
	if paths.DataBaseDir != home || paths.DataRoot != filepath.Join(home, NativeRootDirName) {
		t.Fatalf("默认数据根应在 home/.zcode-native: %s", paths.DataRoot)
	}
	if paths.BootstrapSettingsFile() != filepath.Join(home, NativeRootDirName, "v2", "setting.json") {
		t.Fatalf("启动设置路径错误: %s", paths.BootstrapSettingsFile())
	}
	if paths.MemoriesRoot() != filepath.Join(paths.DataRoot, "cli", "memories", "projects") {
		t.Fatalf("记忆根错误: %s", paths.MemoriesRoot())
	}
	if paths.InstanceLockFile() != filepath.Join(userData, InstanceLockFileName) {
		t.Fatalf("实例锁路径错误: %s", paths.InstanceLockFile())
	}
	if PathsOverlap(paths.DataRoot, paths.UserDataRoot) || PathsOverlap(paths.DataRoot, paths.CacheRoot) {
		t.Fatalf("数据根与用户数据/缓存根不得重叠")
	}
}

func TestBuildRootPathsCustomDataBaseDir(t *testing.T) {
	home := t.TempDir()
	dataBase := filepath.Join(home, "data")
	paths, err := BuildRootPaths(NativeIdentity(), RootInput{
		HomeDir:      home,
		DataBaseDir:  dataBase,
		UserDataRoot: filepath.Join(home, "appdata"),
		CacheRoot:    filepath.Join(home, "cache"),
	})
	if err != nil {
		t.Fatalf("BuildRootPaths 失败: %v", err)
	}
	if paths.DataRoot != filepath.Join(dataBase, NativeRootDirName) {
		t.Fatalf("自定义数据根错误: %s", paths.DataRoot)
	}
	if paths.BootstrapRoot != filepath.Join(home, NativeRootDirName) {
		t.Fatalf("固定启动根必须留在家目录: %s", paths.BootstrapRoot)
	}
}

func TestBuildRootPathsRejectsBadInputs(t *testing.T) {
	home := t.TempDir()
	base := RootInput{HomeDir: home, UserDataRoot: filepath.Join(home, "appdata"), CacheRoot: filepath.Join(home, "cache")}
	if _, err := BuildRootPaths(NativeIdentity(), RootInput{UserDataRoot: base.UserDataRoot, CacheRoot: base.CacheRoot}); err == nil {
		t.Fatalf("缺少 homeDir 必须报错")
	}
	relative := base
	relative.UserDataRoot = "relative-appdata"
	if _, err := BuildRootPaths(NativeIdentity(), relative); err == nil {
		t.Fatalf("相对路径必须报错")
	}
	nested := base
	nested.UserDataRoot = filepath.Join(home, NativeRootDirName, "userdata")
	if _, err := BuildRootPaths(NativeIdentity(), nested); err == nil {
		t.Fatalf("用户数据根嵌套在数据根内必须报错")
	}
}

func TestPathContainment(t *testing.T) {
	base := filepath.Join("root", ".zcode")
	if !IsPathWithin(base, filepath.Join(base, "v2")) {
		t.Fatalf("子路径应判定在根内")
	}
	if !IsPathWithin(base, base) {
		t.Fatalf("相同路径应判定在根内")
	}
	if IsPathWithin(base, filepath.Join("root", ".zcode-native")) {
		t.Fatalf("兄弟目录不得判定在根内")
	}
	if IsPathWithin(base, filepath.Join("root", ".zcode-evil")) {
		t.Fatalf("前缀伪装目录不得判定在根内")
	}
	if IsPathWithin(base, filepath.Join("root")) {
		t.Fatalf("父目录不得判定在根内")
	}
}

func TestBuildLegacyRoots(t *testing.T) {
	home := t.TempDir()
	roots, err := BuildLegacyRoots(home, home)
	if err != nil {
		t.Fatalf("BuildLegacyRoots 失败: %v", err)
	}
	if len(roots) != 1 || roots[0].ID != "home" {
		t.Fatalf("同一位置只应返回家目录根: %+v", roots)
	}

	custom := filepath.Join(home, "data")
	roots, err = BuildLegacyRoots(home, custom)
	if err != nil {
		t.Fatalf("BuildLegacyRoots 失败: %v", err)
	}
	if len(roots) != 2 || roots[1].ID != "dataBaseDir" {
		t.Fatalf("自定义数据根应追加一个候选: %+v", roots)
	}
	if roots[1].Path != filepath.Join(custom, ClassicRootDirName) {
		t.Fatalf("候选根路径错误: %s", roots[1].Path)
	}
}
