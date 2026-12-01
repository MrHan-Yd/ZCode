package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"zcode-native/internal/contracts"
)

// 原生版只读自己的环境变量与固定启动根，不复用原版 ZCODE_DATA_BASE_DIR。
const (
	EnvHomeDir     = "ZCODE_NATIVE_HOME_DIR"
	EnvDataBaseDir = "ZCODE_NATIVE_DATA_BASE_DIR"
	EnvUserDataDir = "ZCODE_NATIVE_USER_DATA_DIR"
	EnvCacheDir    = "ZCODE_NATIVE_CACHE_DIR"
)

// RootResolver 按注入的环境与平台解析根布局，便于测试与后续平台接线。
type RootResolver struct {
	Identity contracts.ProductIdentity
	GOOS     string
	Env      map[string]string
}

// NewRootResolver 使用当前进程环境构造解析器。
func NewRootResolver(identity contracts.ProductIdentity) RootResolver {
	return RootResolver{Identity: identity, GOOS: runtime.GOOS, Env: EnvFromOS()}
}

// ResolveRootPaths 实现 ports.RootPathResolver。
func (r RootResolver) ResolveRootPaths() (contracts.RootPaths, error) {
	return ResolveRootPaths(r.Identity, r.GOOS, r.Env)
}

// EnvFromOS 把当前进程环境转为 map。
func EnvFromOS() map[string]string {
	pairs := os.Environ()
	env := make(map[string]string, len(pairs))
	for _, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		env[key] = value
	}
	return env
}

// ResolveRootPaths 解析固定启动根、数据根、用户数据根与缓存根。
// 自定义数据根来自原生自己的 bootstrap setting.json，绝不读取原版指针。
func ResolveRootPaths(identity contracts.ProductIdentity, goos string, env map[string]string) (contracts.RootPaths, error) {
	home := envValue(goos, env, EnvHomeDir)
	if home == "" {
		if goos == "windows" {
			home = firstNonEmpty(envValue(goos, env, "USERPROFILE"), envValue(goos, env, "HOME"))
		} else {
			home = envValue(goos, env, "HOME")
		}
	}
	if strings.TrimSpace(home) == "" {
		return contracts.RootPaths{}, fmt.Errorf("无法解析家用目录；请设置 %s", EnvHomeDir)
	}
	home = filepath.Clean(home)

	bootstrapSettings := filepath.Join(home, contracts.NativeRootDirName, "v2", "setting.json")
	dataBaseDir := envValue(goos, env, EnvDataBaseDir)
	if dataBaseDir == "" {
		fromDisk, err := ReadBootstrapDataBaseDir(bootstrapSettings)
		if err != nil {
			// 配置损坏时不能静默回落到家目录，否则会和用户以为的数据根分裂。
			return contracts.RootPaths{}, err
		}
		dataBaseDir = fromDisk
	}

	userDataRoot := envValue(goos, env, EnvUserDataDir)
	if userDataRoot == "" {
		userDataRoot = defaultUserDataRoot(goos, home, env, identity)
	}
	cacheRoot := envValue(goos, env, EnvCacheDir)
	if cacheRoot == "" {
		cacheRoot = defaultCacheRoot(goos, home, env, identity)
	}

	return contracts.BuildRootPaths(identity, contracts.RootInput{
		HomeDir:      home,
		DataBaseDir:  dataBaseDir,
		UserDataRoot: userDataRoot,
		CacheRoot:    cacheRoot,
	})
}

// ReadBootstrapDataBaseDir 只读取原生固定启动根里的 dataBaseDir 指针。
// 文件不存在返回空字符串；解析失败返回错误。
func ReadBootstrapDataBaseDir(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("读取原生启动设置失败 %s: %w", path, err)
	}
	var payload struct {
		DataBaseDir string `json:"dataBaseDir"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", fmt.Errorf("解析原生启动设置失败 %s: %w", path, err)
	}
	return strings.TrimSpace(payload.DataBaseDir), nil
}

func defaultUserDataRoot(goos, home string, env map[string]string, identity contracts.ProductIdentity) string {
	switch goos {
	case "windows":
		appData := envValue(goos, env, "APPDATA")
		if appData == "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(appData, identity.ProductName)
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", identity.ProductName)
	default:
		configHome := envValue(goos, env, "XDG_CONFIG_HOME")
		if configHome == "" {
			configHome = filepath.Join(home, ".config")
		}
		return filepath.Join(configHome, identity.ExecutableName)
	}
}

func defaultCacheRoot(goos, home string, env map[string]string, identity contracts.ProductIdentity) string {
	switch goos {
	case "windows":
		localAppData := envValue(goos, env, "LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(localAppData, identity.ProductName, "Cache")
	case "darwin":
		return filepath.Join(home, "Library", "Caches", identity.ProductName)
	default:
		cacheHome := envValue(goos, env, "XDG_CACHE_HOME")
		if cacheHome == "" {
			cacheHome = filepath.Join(home, ".cache")
		}
		return filepath.Join(cacheHome, identity.ExecutableName)
	}
}

func envValue(goos string, env map[string]string, key string) string {
	if value, ok := env[key]; ok {
		return strings.TrimSpace(value)
	}
	if goos != "windows" {
		return ""
	}
	for candidate, value := range env {
		if strings.EqualFold(candidate, key) {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
