//go:build !windows

package transport

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// ProcessRSSBytes 通过 ps 读取子进程常驻内存，仅用于开销记录。
func ProcessRSSBytes(pid int) (uint64, error) {
	output, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, err
	}
	text := strings.TrimSpace(string(output))
	kb, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ps rss %q: %w", text, err)
	}
	return kb * 1024, nil
}
