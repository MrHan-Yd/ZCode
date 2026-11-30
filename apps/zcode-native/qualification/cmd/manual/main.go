// Command manual is the ND01 manual qualification window.
//
// It is not product code. It gives a person a real native window to check
// the things headless tests cannot: Microsoft Pinyin composition and
// candidates, DPI and multi-monitor scaling, Narrator/NVDA, the system
// clipboard and drag-drop, and terminal wide-character selection/OSC 52.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

type state struct {
	win *mygo.Window

	draft      string
	submits    int
	guarded    int
	composing  bool
	events     []string
	dropped    []string
	clipText   string
	clipImage  string
	dpi        uint32
	bounds     string
	term       *terminal.Terminal
	termStatus string
}

func (s *state) logf(format string, args ...any) {
	line := time.Now().Format("15:04:05") + " " + fmt.Sprintf(format, args...)
	s.events = append(s.events, line)
	if len(s.events) > 40 {
		s.events = s.events[len(s.events)-40:]
	}
}

func (s *state) view(c *ui.Context) {
	if s.win != nil {
		s.dpi = windowDPI(s.win.NativeHandle())
		if b := s.win.Bounds(); b.Width > 0 {
			s.bounds = fmt.Sprintf("%dx%d", b.Width, b.Height)
		}
	}

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).Padding(16).Gap(12).Children(func() {
			ui.Text(c, "ND01 人工资格矩阵").Role(ui.RoleHeading).Level(1).FontSize(22).Bold()
			ui.Text(c, fmt.Sprintf("DPI=%d（%.0f%%）  窗口=%s", s.dpi, float64(s.dpi)/96*100, s.bounds))

			ui.Text(c, "输入法与提交 guard").FontSize(16).Bold()
			in := ui.TextInput(c, &s.draft).AutoFocus().Label("输入法与提交").Placeholder("用微软拼音选词、取消、切换焦点")
			s.composing = in.Composing()
			if in.Submitted() {
				if in.Composing() {
					s.guarded++
					s.logf("组合期间提交被拦截")
				} else {
					s.submits++
					s.logf("提交：%q", s.draft)
				}
			}
			ui.Text(c, fmt.Sprintf("草稿=%q  组词中=%v  提交=%d  拦截=%d", s.draft, s.composing, s.submits, s.guarded))

			ui.Text(c, "可访问性与 live region").FontSize(16).Bold()
			ui.Row(c).Gap(8).Children(func() {
				if ui.PrimaryButton(c, "公告一次").Clicked() {
					c.Announce("ND01 公告：按钮已触发")
					s.logf("live region 公告")
				}
				if ui.Button(c, "普通按钮").Clicked() {
					s.logf("普通按钮点击")
				}
			})

			ui.Text(c, "系统剪贴板").FontSize(16).Bold()
			svc := c.Services()
			ui.Row(c).Gap(8).Children(func() {
				if ui.PrimaryButton(c, "复制文本").Clicked() {
					svc.WriteClipboard("ND01 剪贴板文本")
					s.logf("写入文本剪贴板")
				}
				if ui.Button(c, "读回文本").Clicked() {
					s.clipText = svc.ReadClipboard()
					s.logf("读取文本剪贴板：%q", s.clipText)
				}
				if ui.Button(c, "复制图片").Clicked() {
					if d, err := imageData(); err == nil {
						svc.WriteClipboardData(d)
						s.logf("写入 PNG 剪贴板")
					}
				}
				if ui.Button(c, "读回图片").Clicked() {
					d := svc.ReadClipboardData(transfer.PNG)
					if b, err := d.Read(transfer.PNG); err == nil {
						s.clipImage = fmt.Sprintf("%d 字节", len(b))
					} else {
						s.clipImage = err.Error()
					}
					s.logf("读取 PNG 剪贴板：%s", s.clipImage)
				}
			})
			ui.Text(c, fmt.Sprintf("文本=%q  图片=%s", s.clipText, s.clipImage))

			ui.Text(c, "文件拖放").FontSize(16).Bold()
			zone := ui.Box(c).Size(420, 80).Children(func() {
				ui.Text(c, "把文件从资源管理器拖到这里")
			})
			if files := zone.DroppedFiles(); len(files) > 0 {
				s.dropped = append(s.dropped, files...)
				s.logf("拖放：%v", files)
			}
			display := s.dropped
			if len(display) > 4 {
				display = display[len(display)-4:]
			}
			ui.Text(c, fmt.Sprintf("已接收：%v", display))

			ui.Text(c, "终端（宽字符选区 / OSC 52 / 粘贴）").FontSize(16).Bold()
			if s.term != nil {
				ui.Column(c).Height(240).Children(func() {
					terminal.View(c, s.term).Fill()
				})
			} else {
				ui.Text(c, s.termStatus)
			}

			ui.Text(c, "事件日志").FontSize(16).Bold()
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, "保存日志").Clicked() {
					path := filepath.Join(os.TempDir(), "nd01-manual-events.log")
					_ = os.WriteFile(path, []byte(joinLines(s.events)), 0o644)
					s.logf("日志写入 %s", path)
				}
				if ui.Button(c, "清空").Clicked() {
					s.events = nil
				}
			})
			for _, line := range s.events {
				ui.Text(c, line).FontSize(12)
			}
		})
	})
}

func joinLines(lines []string) string {
	var b bytes.Buffer
	for _, line := range lines {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func imageData() (transfer.Data, error) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 60), G: uint8(y * 60), B: 180, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return transfer.Data{}, err
	}
	return transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.PNG, b.Bytes()),
		transfer.Bytes(transfer.Text, []byte("ND01 image")),
	)), nil
}

var procGetDpiForWindow = syscall.NewLazyDLL("user32.dll").NewProc("GetDpiForWindow")

func windowDPI(hwnd uintptr) uint32 {
	if hwnd == 0 {
		return 0
	}
	if r, _, _ := procGetDpiForWindow.Call(hwnd); r != 0 {
		return uint32(r)
	}
	return 0
}

// enableConsoleCtrlC clears an inherited ignore-Ctrl+C attribute, so the
// terminal's shell and its children raise CTRL_C_EVENT for 0x03.
func enableConsoleCtrlC() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	setHandler := kernel32.NewProc("SetConsoleCtrlHandler")
	setHandler.Call(0, 0)
}

func shell() []string {
	if runtime.GOOS == "windows" {
		return []string{"cmd.exe", "/d"}
	}
	return []string{"/bin/sh"}
}

func main() {
	enableConsoleCtrlC()
	s := &state{}
	if err := terminal.Load(); err != nil {
		s.termStatus = "Ghostty VT 不可用：" + err.Error()
	} else if term, err := terminal.New(terminal.Options{Command: shell(), NoExitMessage: true}); err != nil {
		s.termStatus = "终端启动失败：" + err.Error()
	} else {
		s.term = term
	}
	mygo.App.WhenReady(func() {
		s.win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "ND01 Manual Matrix",
			Width:   1000,
			Height:  900,
			Content: ui.View(s.view),
		})
		s.win.OnFileDrop(func(e *mygo.FileDropEvent) {
			s.dropped = append(s.dropped, e.Paths...)
			s.logf("窗口拖放：%v", e.Paths)
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
