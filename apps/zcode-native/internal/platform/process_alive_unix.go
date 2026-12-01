//go:build !windows

package platform

import (
	"errors"
	"syscall"
)

// processAlive 用信号 0 探测 PID；EPERM 表示进程存在但属于其他用户。
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
