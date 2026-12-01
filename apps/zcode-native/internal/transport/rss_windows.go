//go:build windows

package transport

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// ProcessRSSBytes 通过 tasklist 读取子进程常驻内存，仅用于开销记录。
func ProcessRSSBytes(pid int) (uint64, error) {
	output, err := exec.Command(
		"tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH",
	).Output()
	if err != nil {
		return 0, err
	}
	line := strings.TrimSpace(string(output))
	fields := strings.Split(line, `","`)
	if len(fields) < 5 {
		return 0, fmt.Errorf("unexpected tasklist output: %q", line)
	}
	mem := strings.Trim(fields[4], `" `)
	mem = strings.TrimSuffix(mem, "K")
	mem = strings.ReplaceAll(mem, ",", "")
	mem = strings.TrimSpace(mem)
	kb, err := strconv.ParseUint(mem, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse tasklist memory %q: %w", mem, err)
	}
	return kb * 1024, nil
}
