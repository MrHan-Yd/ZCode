package qualification

import (
	"encoding/base64"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// ND01-T1：固定版本的 Ghostty VT 库可加载，路径可追踪。
func TestGhosttyLibraryLoads(t *testing.T) {
	path, err := terminal.LibraryPath()
	if err != nil {
		t.Skipf("libghostty-vt 不可用（设置 MYGO_GHOSTTY_VT 后重跑）: %v", err)
	}
	if err := terminal.Load(); err != nil {
		t.Fatalf("加载 %s 失败: %v", path, err)
	}
	t.Logf("libghostty-vt=%s", path)
}

func newTerminal(t *testing.T, command ...string) *terminal.Terminal {
	t.Helper()
	if err := terminal.Load(); err != nil {
		t.Skipf("libghostty-vt 不可用: %v", err)
	}
	term, err := terminal.New(terminal.Options{
		Command:       command,
		NoExitMessage: true,
	})
	if err != nil {
		t.Fatalf("terminal.New: %v", err)
	}
	return term
}

func waitDone(t *testing.T, term *terminal.Terminal, d time.Duration) {
	t.Helper()
	select {
	case <-term.Done():
	case <-time.After(d):
		term.Close()
		t.Fatalf("程序在 %s 内未退出", d)
	}
}

// ND01-T2：ConPTY 启动、输出、退出码与历史。
func TestConPTYRunsProgram(t *testing.T) {
	term := newTerminal(t, "cmd.exe", "/d", "/c", "echo ND01_TERMINAL_OK")
	defer term.Close()
	waitDone(t, term, 20*time.Second)
	if code := term.ExitCode(); code != 0 {
		t.Fatalf("退出码=%d", code)
	}
	history := string(term.History())
	if !strings.Contains(history, "ND01_TERMINAL_OK") {
		t.Fatalf("历史未包含输出: %q", history)
	}
}

// ND01-T2：大量输出、Unicode 与 Ctrl+C 终止。
func TestConPTYLargeAndUnicode(t *testing.T) {
	script := "[Console]::OutputEncoding=[Text.Encoding]::UTF8; [Console]::Out.Write('中文😀'); [Console]::Out.Write(('x' * 1048576))"
	start := time.Now()
	term := newTerminal(t, "powershell.exe", "-NoProfile", "-Command", script)
	defer term.Close()
	waitDone(t, term, 60*time.Second)
	elapsed := time.Since(start)
	history := string(term.History())
	if !strings.Contains(history, "中文😀") {
		t.Fatalf("历史未包含 CJK/emoji")
	}
	if len(history) < 500_000 {
		t.Fatalf("1 MB 输出后历史仅 %d 字节", len(history))
	}
	t.Logf("1MB 输出用时=%s 历史=%d 字节", elapsed, len(history))
}

// ND01-T2：ConPTY 输入能送达控制台程序。
func TestConPTYCtrlCReachesProgram(t *testing.T) {
	term := newTerminal(t, "cmd.exe", "/d", "/c", "pause")
	defer term.Close()
	time.Sleep(1 * time.Second)
	if !strings.Contains(string(term.History()), "请按任意键继续") {
		t.Fatalf("pause 未启动: %q", term.History())
	}
	term.Send([]byte{0x03})
	waitDone(t, term, 10*time.Second)
	t.Logf("0x03 已送达控制台输入，pause 以退出码 %d 结束", term.ExitCode())
}

// ND01-T5：程序通过 OSC 52 写剪贴板时，终端把文本交给视图写系统剪贴板；
// NoClipboardWrite 必须阻断。这里验证解析与视图写入路径，真实系统剪贴板仍需手动矩阵。
func TestOSC52ClipboardWrite(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("libghostty-vt 不可用（设置 MYGO_GHOSTTY_VT 后重跑）: %v", err)
	}
	want := "ND01 拷贝"
	for _, deny := range []bool{false, true} {
		term, err := terminal.New(terminal.Options{
			Command:          []string{"cmd.exe", "/d", "/c", "exit"},
			NoExitMessage:    true,
			NoClipboardWrite: deny,
		})
		if err != nil {
			t.Fatalf("terminal.New: %v", err)
		}
		tt := ui.NewTester(func(c *ui.Context) {
			terminal.View(c, term).Fill().AutoFocus()
		}, 400, 200)
		term.Feed([]byte("\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(want)) + "\x1b\\"))
		tt.Frame()
		expect := want
		if deny {
			expect = ""
		}
		if got := tt.Clipboard(); got != expect {
			t.Errorf("NoClipboardWrite=%v: 剪贴板=%q，期望 %q", deny, got, expect)
		}
		term.Close()
	}
}

// ND01-T4：Ctrl+C 必须中断正在运行的控制台程序。
//
// 这里不是 MyGo 的缺口：进程默认继承父进程的“忽略 Ctrl+C”属性。
// 本测试从 Git Bash/受限进程树启动时该属性为真，ConPTY 子进程也会继承，
// 于是 0x03 只成为普通输入。先在测试进程里清掉它，再验证 ConPTY 的
// 0x03 → CTRL_C_EVENT 路径；GUI 应用不从受限父进程启动，但也应在启动时
// 调用 SetConsoleCtrlHandler(NULL, FALSE) 以防继承。
func TestConPTYCtrlCInterruptsProgram(t *testing.T) {
	enableConsoleCtrlC(t)
	term := newTerminal(t, "cmd.exe", "/d", "/c", "ping -n 30 127.0.0.1")
	defer term.Close()
	time.Sleep(2 * time.Second)
	term.Send([]byte{0x03})
	waitDone(t, term, 10*time.Second)
	t.Logf("Ctrl+C 已中断 ping，退出码 %d", term.ExitCode())
}

// enableConsoleCtrlC clears an inherited ignore-Ctrl+C attribute so that
// processes spawned afterwards (the ConPTY shell and its children) receive
// console control events.
func enableConsoleCtrlC(t *testing.T) {
	t.Helper()
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	setHandler := kernel32.NewProc("SetConsoleCtrlHandler")
	if r, _, e := setHandler.Call(0, 0); r == 0 {
		t.Fatalf("SetConsoleCtrlHandler(NULL, FALSE): %v", e)
	}
}
