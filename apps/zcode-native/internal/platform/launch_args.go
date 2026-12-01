package platform

import (
	"os"

	"zcode-native/internal/contracts"
)

// ParseLaunchArgs 用真实文件系统解析启动参数（目录必须存在且为目录）。
func ParseLaunchArgs(identity contracts.ProductIdentity, args []string, workingDir string) contracts.LaunchParseResult {
	if workingDir == "" {
		workingDir, _ = os.Getwd()
	}
	kind := func(path string) (bool, bool) {
		info, err := os.Stat(path)
		if err != nil {
			return false, false
		}
		return true, info.IsDir()
	}
	return contracts.ParseLaunchArgs(identity, args, workingDir, kind)
}
