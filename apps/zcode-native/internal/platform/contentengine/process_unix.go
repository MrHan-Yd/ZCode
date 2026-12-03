//go:build !windows

package contentengine

import "os/exec"

func configureProcess(cmd *exec.Cmd) {}
