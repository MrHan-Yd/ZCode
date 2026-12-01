package transport

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// 本文件把 ND04 的 Host 进程适配为 ports.HostProcess，并解析 Host runtime/bundle 路径。
// 进程实现仍留在 transport；app 层只依赖 ports 接口，便于 fake 测试。

// Launcher 按固定配置拉起窗口级 Host 子进程。
type Launcher struct {
	cfg HostConfig
}

// NewLauncher 用给定配置构造 Launcher。
func NewLauncher(cfg HostConfig) *Launcher {
	return &Launcher{cfg: cfg}
}

// Launch 启动 Host 子进程但不等待握手。
func (l *Launcher) Launch(ctx context.Context) (ports.HostProcess, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	host, err := StartHost(l.cfg)
	if err != nil {
		return nil, err
	}
	return &hostProcessAdapter{host: host}, nil
}

// hostProcessAdapter 让 *Host 满足 ports.HostProcess。
type hostProcessAdapter struct {
	host *Host
}

func (a *hostProcessAdapter) Start(context.Context) error { return nil }

func (a *hostProcessAdapter) Handshake(ctx context.Context, _, _ string) (contracts.HelloMessage, error) {
	// 版本与 clientID 在 HostConfig 装配时固定，端口参数仅用于跨实现一致性。
	return a.host.Handshake(ctx)
}

func (a *hostProcessAdapter) Channel() (ports.ChannelConn, error) {
	channel, err := a.host.Channel()
	if err != nil {
		return nil, err
	}
	return channel, nil
}

func (a *hostProcessAdapter) Wait() (contracts.ExitStatus, error) {
	return a.host.Wait()
}

func (a *hostProcessAdapter) Close(ctx context.Context) (contracts.ExitStatus, error) {
	return a.host.Close(ctx)
}

func (a *hostProcessAdapter) CloseInput() error { return a.host.CloseInput() }

func (a *hostProcessAdapter) Terminate() error { return a.host.Terminate() }

func (a *hostProcessAdapter) Kill() error { return a.host.Kill() }

var (
	_ ports.HostLauncher = (*Launcher)(nil)
	_ ports.HostProcess  = (*hostProcessAdapter)(nil)
)

// ResolveHostPaths 解析 Host runtime 与 bundle 路径。
//
// 顺序：环境变量 ZCODE_NATIVE_HOST_RUNTIME / ZCODE_NATIVE_HOST_BUNDLE 优先，
// 其次探测可执行文件目录、工作目录下 bin/、仓库工作目录下的 apps/zcode-native/bin/。
// 找不到的字段返回空串，由调用方决定降级或报错，不 panic。
func ResolveHostPaths(executablePath, workingDir string) (runtimePath, bundlePath string) {
	runtimePath = strings.TrimSpace(os.Getenv("ZCODE_NATIVE_HOST_RUNTIME"))
	bundlePath = strings.TrimSpace(os.Getenv("ZCODE_NATIVE_HOST_BUNDLE"))
	if runtimePath != "" && bundlePath != "" {
		return runtimePath, bundlePath
	}
	for _, base := range hostPathBases(executablePath, workingDir) {
		candidateRuntime := filepath.Join(base, "host", "runtime", hostRuntimeName())
		candidateBundle := filepath.Join(base, "host", "bundle", "index.cjs")
		if runtimePath == "" && fileExists(candidateRuntime) {
			runtimePath = candidateRuntime
		}
		if bundlePath == "" && fileExists(candidateBundle) {
			bundlePath = candidateBundle
		}
		if runtimePath != "" && bundlePath != "" {
			return runtimePath, bundlePath
		}
	}
	return runtimePath, bundlePath
}

func hostPathBases(executablePath, workingDir string) []string {
	bases := make([]string, 0, 3)
	if executablePath != "" {
		bases = append(bases, filepath.Dir(executablePath))
	}
	if workingDir != "" {
		bases = append(bases, filepath.Join(workingDir, "bin"))
		bases = append(bases, filepath.Join(workingDir, "apps", "zcode-native", "bin"))
	}
	return bases
}

func hostRuntimeName() string {
	if runtime.GOOS == "windows" {
		return "node.exe"
	}
	return "node"
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
