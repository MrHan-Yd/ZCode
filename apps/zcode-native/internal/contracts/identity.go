// Package contracts 定义原生应用与各层共享的纯合同与类型。
//
// 只允许依赖标准库；不依赖 UI、平台适配、应用编排或第三方库。
package contracts

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

// Flavor 标识产品身份变体。flavor 决定应用名、AppID、深链与更新通道。
type Flavor string

const (
	// FlavorProduction 是正式身份。
	FlavorProduction Flavor = "production"
	// FlavorPreview 是与正式版并排安装的预览身份。
	FlavorPreview Flavor = "preview"
)

const (
	// ClassicRootDirName 是原版数据根目录名；导入源必须使用该名称。
	ClassicRootDirName = ".zcode"
	// NativeRootDirName 是原生数据根与固定启动根目录名。
	NativeRootDirName = ".zcode-native"

	// ClassicAppID 与原版保持一致，仅用于身份对照与只读识别。
	ClassicAppID = "dev.zcode.app"
	// ClassicProductName 是原版产品名。
	ClassicProductName = "ZCode"
	// ClassicExecutableName 是原版 Linux 可执行名。
	ClassicExecutableName = "zcode"
	// ClassicDeepLinkScheme 是原版深链 scheme；原生版不得注册。
	ClassicDeepLinkScheme = "zcode"

	// NativeAppID 是原生版 AppID；安装与注册项不得与原版重合。
	NativeAppID = "dev.zcode.native"
	// NativeProductName 是原生版产品名。
	NativeProductName = "ZCode Native"
	// NativeExecutableName 是原生版可执行名。
	NativeExecutableName = "zcode-native"
	// NativeDeepLinkScheme 是原生版深链 scheme。
	NativeDeepLinkScheme = "zcode-native"
	// NativeUpdateChannel 是原生版更新通道标识。
	NativeUpdateChannel = "native"
	// InstanceLockFileName 是原生版单实例锁文件名，位于用户数据根。
	InstanceLockFileName = "instance.lock"
)

// ProductIdentity 描述一套互不共享的应用身份。
type ProductIdentity struct {
	Flavor           Flavor `json:"flavor"`
	AppID            string `json:"appId"`
	ProductName      string `json:"productName"`
	ExecutableName   string `json:"executableName"`
	DeepLinkScheme   string `json:"deepLinkScheme"`
	UpdateChannel    string `json:"updateChannel"`
	InstanceLockName string `json:"instanceLockName"`
}

// NativeIdentity 返回原生版正式身份。
func NativeIdentity() ProductIdentity {
	return ProductIdentity{
		Flavor:           FlavorProduction,
		AppID:            NativeAppID,
		ProductName:      NativeProductName,
		ExecutableName:   NativeExecutableName,
		DeepLinkScheme:   NativeDeepLinkScheme,
		UpdateChannel:    NativeUpdateChannel,
		InstanceLockName: InstanceLockFileName,
	}
}

// PreviewNativeIdentity 返回原生版预览身份，可与正式版并排安装。
func PreviewNativeIdentity() ProductIdentity {
	return ProductIdentity{
		Flavor:           FlavorPreview,
		AppID:            NativeAppID + ".preview",
		ProductName:      NativeProductName + " Preview",
		ExecutableName:   NativeExecutableName + "-preview",
		DeepLinkScheme:   NativeDeepLinkScheme + "-preview",
		UpdateChannel:    NativeUpdateChannel + "-preview",
		InstanceLockName: InstanceLockFileName,
	}
}

// ClassicIdentity 返回原版身份，仅用于只读识别与隔离校验。
func ClassicIdentity() ProductIdentity {
	return ProductIdentity{
		Flavor:           FlavorProduction,
		AppID:            ClassicAppID,
		ProductName:      ClassicProductName,
		ExecutableName:   ClassicExecutableName,
		DeepLinkScheme:   ClassicDeepLinkScheme,
		UpdateChannel:    "desktop",
		InstanceLockName: "SingletonLock",
	}
}

// ResolveIdentity 按 flavor 返回原生身份；未知 flavor 直接报错。
func ResolveIdentity(flavor Flavor) (ProductIdentity, error) {
	switch flavor {
	case FlavorProduction:
		return NativeIdentity(), nil
	case FlavorPreview:
		return PreviewNativeIdentity(), nil
	default:
		return ProductIdentity{}, fmt.Errorf("unknown native product flavor %q", flavor)
	}
}

// RootInput 是根布局解析的输入路径。
type RootInput struct {
	HomeDir      string
	DataBaseDir  string
	UserDataRoot string
	CacheRoot    string
}

// RootPaths 是原生版全部根路径，供各层只读消费。
type RootPaths struct {
	Identity      ProductIdentity `json:"identity"`
	HomeDir       string          `json:"homeDir"`
	DataBaseDir   string          `json:"dataBaseDir"`
	BootstrapRoot string          `json:"bootstrapRoot"`
	DataRoot      string          `json:"dataRoot"`
	UserDataRoot  string          `json:"userDataRoot"`
	CacheRoot     string          `json:"cacheRoot"`
}

// BuildRootPaths 校验并构造根布局。DataBaseDir 为空时回退 HomeDir。
// 数据根、用户数据根与缓存根必须互不相等且互不嵌套。
func BuildRootPaths(identity ProductIdentity, in RootInput) (RootPaths, error) {
	home, err := requireAbsPath("homeDir", in.HomeDir)
	if err != nil {
		return RootPaths{}, err
	}
	dataBase := home
	if strings.TrimSpace(in.DataBaseDir) != "" {
		dataBase, err = requireAbsPath("dataBaseDir", in.DataBaseDir)
		if err != nil {
			return RootPaths{}, err
		}
	}
	userData, err := requireAbsPath("userDataRoot", in.UserDataRoot)
	if err != nil {
		return RootPaths{}, err
	}
	cache, err := requireAbsPath("cacheRoot", in.CacheRoot)
	if err != nil {
		return RootPaths{}, err
	}

	paths := RootPaths{
		Identity:      identity,
		HomeDir:       home,
		DataBaseDir:   dataBase,
		BootstrapRoot: filepath.Join(home, NativeRootDirName),
		DataRoot:      filepath.Join(dataBase, NativeRootDirName),
		UserDataRoot:  userData,
		CacheRoot:     cache,
	}

	// 三个根各有唯一 owner：混用会让 UI 草稿或缓存被当成业务事实，或反之。
	ownerRoots := []struct {
		name string
		path string
	}{
		{"dataRoot", paths.DataRoot},
		{"userDataRoot", paths.UserDataRoot},
		{"cacheRoot", paths.CacheRoot},
	}
	for i := range ownerRoots {
		for j := i + 1; j < len(ownerRoots); j++ {
			if PathsOverlap(ownerRoots[i].path, ownerRoots[j].path) {
				return RootPaths{}, fmt.Errorf(
					"%s (%s) 与 %s (%s) 不得相同或互相嵌套",
					ownerRoots[i].name, ownerRoots[i].path,
					ownerRoots[j].name, ownerRoots[j].path,
				)
			}
		}
	}

	return paths, nil
}

// ConfigDir 返回数据根下的设置与索引目录。
func (p RootPaths) ConfigDir() string { return filepath.Join(p.DataRoot, "v2") }

// BootstrapSettingsFile 返回固定启动根下的 setting.json。
func (p RootPaths) BootstrapSettingsFile() string {
	return filepath.Join(p.BootstrapRoot, "v2", "setting.json")
}

// DataSettingsFile 返回数据根下的 setting.json。
func (p RootPaths) DataSettingsFile() string {
	return filepath.Join(p.ConfigDir(), "setting.json")
}

// CLIDir 返回数据根下的 CLI 状态目录。
func (p RootPaths) CLIDir() string { return filepath.Join(p.DataRoot, "cli") }

// MemoriesRoot 返回项目记忆根，与设置页同根。
func (p RootPaths) MemoriesRoot() string {
	return filepath.Join(p.DataRoot, "cli", "memories", "projects")
}

// SkillsRoot 返回用户级技能根。
func (p RootPaths) SkillsRoot() string { return filepath.Join(p.DataRoot, "skills") }

// AgentsRoot 返回用户级子代理根。
func (p RootPaths) AgentsRoot() string { return filepath.Join(p.DataRoot, "agents") }

// WorkspaceDefaultDir 返回非项目会话共享工作目录。
func (p RootPaths) WorkspaceDefaultDir() string {
	return filepath.Join(p.DataRoot, "workspace", "default")
}

// ImportsRoot 返回导入批次与暂存目录。
func (p RootPaths) ImportsRoot() string { return filepath.Join(p.DataRoot, "imports") }

// InstanceLockFile 返回原生版单实例锁文件。
func (p RootPaths) InstanceLockFile() string {
	return filepath.Join(p.UserDataRoot, p.Identity.InstanceLockName)
}

// LegacyRoot 是一个只读的原版数据根候选。
type LegacyRoot struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

// BuildLegacyRoots 复刻原版「家目录根永远存在 + 自定义数据根」规则。
// 两个位置相同时只返回一个根，避免自己对自己的重复探测。
func BuildLegacyRoots(homeDir, dataBaseDir string) ([]LegacyRoot, error) {
	home, err := requireAbsPath("homeDir", homeDir)
	if err != nil {
		return nil, err
	}
	base := home
	if strings.TrimSpace(dataBaseDir) != "" {
		base, err = requireAbsPath("dataBaseDir", dataBaseDir)
		if err != nil {
			return nil, err
		}
	}

	homeRoot := LegacyRoot{ID: "home", Path: filepath.Join(home, ClassicRootDirName)}
	if SamePath(home, base) {
		return []LegacyRoot{homeRoot}, nil
	}
	return []LegacyRoot{
		homeRoot,
		{ID: "dataBaseDir", Path: filepath.Join(base, ClassicRootDirName)},
	}, nil
}

// SamePath 判断两个路径是否指向同一位置；Windows 下大小写不敏感。
func SamePath(a, b string) bool {
	ca, cb := cleanAbs(a), cleanAbs(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

// IsPathWithin 判断 target 是否等于 base 或位于 base 之下。
// Windows 下按大小写不敏感比较，避免 filepath.Rel 的元素级比较漏判。
func IsPathWithin(base, target string) bool {
	cb, ct := cleanAbs(base), cleanAbs(target)
	separator := string(filepath.Separator)
	if runtime.GOOS == "windows" {
		lb := strings.TrimSuffix(strings.ToLower(cb), separator)
		lt := strings.ToLower(ct)
		return lt == lb || strings.HasPrefix(lt, lb+separator)
	}
	if cb == ct {
		return true
	}
	rel, err := filepath.Rel(cb, ct)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+separator)
}

// PathsOverlap 判断两个路径是否相等或存在嵌套。
func PathsOverlap(a, b string) bool {
	return IsPathWithin(a, b) || IsPathWithin(b, a)
}

func requireAbsPath(name, value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("%s 不能为空", name)
	}
	cleaned := filepath.Clean(trimmed)
	if !filepath.IsAbs(cleaned) {
		return "", fmt.Errorf("%s 必须是绝对路径: %s", name, trimmed)
	}
	return cleaned, nil
}

func cleanAbs(value string) string {
	cleaned := filepath.Clean(strings.TrimSpace(value))
	if abs, err := filepath.Abs(cleaned); err == nil {
		return abs
	}
	return cleaned
}
