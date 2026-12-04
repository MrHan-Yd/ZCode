//go:build darwin

package platform

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

func nativePowerAcquire(ctx context.Context) (io.Closer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// 固定系统程序且只用 -i：不阻止显示关闭、手动睡眠或合盖；无定时续租/重复进程。
	cmd := exec.CommandContext(ctx, "/usr/bin/caffeinate", "-i")
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &caffeinatePowerLease{cmd: cmd}, nil
}

type caffeinatePowerLease struct {
	once sync.Once
	cmd  *exec.Cmd
	err  error
}

func (l *caffeinatePowerLease) Close() error {
	l.once.Do(func() {
		killErr := l.cmd.Process.Kill()
		waitErr := l.cmd.Wait()
		// 主动 Kill 或 context 取消的退出是释放结果，不是假装获取成功；必须 Wait 回收子进程。
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			if status, ok := exitErr.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signal() == syscall.SIGKILL {
				waitErr = nil
			}
		}
		if errors.Is(killErr, os.ErrProcessDone) {
			killErr = nil
		}
		l.err = errors.Join(killErr, waitErr)
	})
	return l.err
}
