package platform

import (
	"io"
	"os"

	"zcode-native/internal/contracts"
)

// DirectoryChecker 用文件系统检查 workspace 目录可用性。
type DirectoryChecker struct{}

// Check 返回目录存在/缺失/不可读；不跟随 workspace identity 做任何替换。
func (DirectoryChecker) Check(path string) contracts.WorkspaceAvailability {
	if path == "" {
		return contracts.WorkspaceAvailabilityMissing
	}
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return contracts.WorkspaceAvailabilityMissing
		}
		return contracts.WorkspaceAvailabilityUnreadable
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil || !info.IsDir() {
		return contracts.WorkspaceAvailabilityUnreadable
	}
	// 能打开目录不代表能列出；读一个名字验证读权限，空目录返回 io.EOF。
	if _, err := file.Readdirnames(1); err != nil && err != io.EOF {
		return contracts.WorkspaceAvailabilityUnreadable
	}
	return contracts.WorkspaceAvailabilityAvailable
}

var _ interface {
	Check(path string) contracts.WorkspaceAvailability
} = DirectoryChecker{}
