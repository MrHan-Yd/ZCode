package app

import (
	"fmt"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// Identity 是一次成功启动所需的身份与根布局，持有单实例锁。
type Identity struct {
	Layout contracts.RootPaths
	Guard  ports.InstanceGuard
}

// Report 是诊断输出，不含凭据与业务数据。
type Report struct {
	AppID          string `json:"appId"`
	ProductName    string `json:"productName"`
	DeepLinkScheme string `json:"deepLinkScheme"`
	UpdateChannel  string `json:"updateChannel"`
	HomeDir        string `json:"homeDir"`
	DataBaseDir    string `json:"dataBaseDir"`
	BootstrapRoot  string `json:"bootstrapRoot"`
	DataRoot       string `json:"dataRoot"`
	UserDataRoot   string `json:"userDataRoot"`
	CacheRoot      string `json:"cacheRoot"`
	InstanceLock   string `json:"instanceLock"`
}

// GuardFactory 把已解析的根布局交给平台层构造单实例守卫。
type GuardFactory func(contracts.RootPaths) ports.InstanceGuard

// Start 解析根布局并获取单实例锁；失败时不返回可用的 Identity。
func Start(resolver ports.RootPathResolver, newGuard GuardFactory) (Identity, error) {
	layout, err := resolver.ResolveRootPaths()
	if err != nil {
		return Identity{}, fmt.Errorf("解析原生根布局失败: %w", err)
	}
	identity := Identity{Layout: layout}
	if newGuard == nil {
		return identity, nil
	}
	guard := newGuard(layout)
	if guard == nil {
		return Identity{}, fmt.Errorf("单实例守卫未构造")
	}
	if err := guard.Acquire(); err != nil {
		return Identity{}, err
	}
	identity.Guard = guard
	return identity, nil
}

// Close 释放单实例锁；重复调用安全。
func (i Identity) Close() error {
	if i.Guard == nil {
		return nil
	}
	return i.Guard.Release()
}

// Describe 生成可打印的身份与根布局报告。
func Describe(layout contracts.RootPaths) Report {
	return Report{
		AppID:          layout.Identity.AppID,
		ProductName:    layout.Identity.ProductName,
		DeepLinkScheme: layout.Identity.DeepLinkScheme,
		UpdateChannel:  layout.Identity.UpdateChannel,
		HomeDir:        layout.HomeDir,
		DataBaseDir:    layout.DataBaseDir,
		BootstrapRoot:  layout.BootstrapRoot,
		DataRoot:       layout.DataRoot,
		UserDataRoot:   layout.UserDataRoot,
		CacheRoot:      layout.CacheRoot,
		InstanceLock:   layout.InstanceLockFile(),
	}
}
