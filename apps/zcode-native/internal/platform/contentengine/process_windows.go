//go:build windows

package contentengine

import (
	"os/exec"
	"syscall"
)

// configureProcess 让内容进程不闪出控制台窗口。
func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
