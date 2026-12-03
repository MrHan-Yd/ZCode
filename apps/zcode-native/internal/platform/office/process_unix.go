//go:build !windows

package office

import "os/exec"

func configureProcess(_ *exec.Cmd) {}
