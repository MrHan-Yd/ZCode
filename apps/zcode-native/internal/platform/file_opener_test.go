package platform

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type runRecord struct {
	name string
	args []string
}

func newTestOpener(goos string, available map[string]bool, isDirectory bool) (*FileOpener, *[]runRecord) {
	var runs []runRecord
	opener := &FileOpener{
		goos: goos,
		lookPath: func(command string) (string, error) {
			if available[command] {
				return command, nil
			}
			return "", errors.New("not found")
		},
		run: func(name string, args ...string) error {
			runs = append(runs, runRecord{name: name, args: args})
			return nil
		},
		isDir: func(string) (bool, error) { return isDirectory, nil },
	}
	return opener, &runs
}

func TestFileOpenerInstalledEditors(t *testing.T) {
	opener, _ := newTestOpener("windows", map[string]bool{"code": true}, false)
	editors, err := opener.InstalledEditors(context.Background())
	if err != nil {
		t.Fatalf("探测编辑器失败: %v", err)
	}
	if len(editors) != 2 {
		t.Fatalf("editors = %#v", editors)
	}
	if editors[0].ID != "vscode" || editors[0].IsFileManager {
		t.Fatalf("第一个编辑器 = %+v", editors[0])
	}
	if editors[1].ID != "explorer" || !editors[1].IsFileManager {
		t.Fatalf("文件管理器 = %+v", editors[1])
	}
}

func TestFileOpenerOpenInEditor(t *testing.T) {
	opener, runs := newTestOpener("windows", map[string]bool{"code": true}, false)
	if err := opener.OpenInEditor(context.Background(), "vscode", "/w/a.go"); err != nil {
		t.Fatalf("打开编辑器失败: %v", err)
	}
	if len(*runs) != 1 || (*runs)[0].name != "code" || (*runs)[0].args[0] != "/w/a.go" {
		t.Fatalf("runs = %#v", *runs)
	}
	if err := opener.OpenInEditor(context.Background(), "cursor", "/w/a.go"); err == nil {
		t.Fatal("未安装的编辑器应报错")
	}
	if err := opener.OpenInEditor(context.Background(), "unknown", "/w/a.go"); err == nil {
		t.Fatal("未知编辑器应报错")
	}
	if err := opener.OpenInEditor(context.Background(), "explorer", "/w/a.go"); err != nil {
		t.Fatalf("文件管理器打开失败: %v", err)
	}
	if (*runs)[len(*runs)-1].args[0] != `/select,\w\a.go` {
		t.Fatalf("文件管理器文件定位 = %#v", (*runs)[len(*runs)-1])
	}
}

func TestFileOpenerRevealPerPlatform(t *testing.T) {
	fileOpener, fileRuns := newTestOpener("windows", nil, false)
	if err := fileOpener.RevealInFileSystem(context.Background(), `C:\w\a.go`); err != nil {
		t.Fatalf("reveal 失败: %v", err)
	}
	if (*fileRuns)[0].name != "explorer.exe" || (*fileRuns)[0].args[0] != `/select,C:\w\a.go` {
		t.Fatalf("windows reveal = %#v", (*fileRuns)[0])
	}
	dirOpener, dirRuns := newTestOpener("windows", nil, true)
	_ = dirOpener.RevealInFileSystem(context.Background(), `C:\w`)
	if (*dirRuns)[0].args[0] != `C:\w` {
		t.Fatalf("windows 目录 reveal = %#v", (*dirRuns)[0])
	}
	// 控制器内部路径是正斜杠，落到 explorer 前必须转回反斜杠。
	_ = fileOpener.RevealInFileSystem(context.Background(), "C:/w/a.go")
	if (*fileRuns)[1].args[0] != `/select,C:\w\a.go` {
		t.Fatalf("windows 归一化路径 reveal = %#v", (*fileRuns)[1])
	}
	darwin, darwinRuns := newTestOpener("darwin", nil, false)
	_ = darwin.RevealInFileSystem(context.Background(), "/w/a.go")
	if (*darwinRuns)[0].name != "open" || (*darwinRuns)[0].args[0] != "-R" {
		t.Fatalf("darwin reveal = %#v", (*darwinRuns)[0])
	}
	linux, linuxRuns := newTestOpener("linux", nil, false)
	_ = linux.RevealInFileSystem(context.Background(), "/w/a.go")
	if (*linuxRuns)[0].name != "xdg-open" || !strings.HasSuffix((*linuxRuns)[0].args[0], "/w") {
		t.Fatalf("linux reveal = %#v", (*linuxRuns)[0])
	}
}

func TestIsBatchCommand(t *testing.T) {
	if !isBatchCommand("code.CMD") || !isBatchCommand("tool.bat") {
		t.Fatal("批处理命令应被识别")
	}
	if isBatchCommand("code") || isBatchCommand("code.exe") {
		t.Fatal("非批处理命令不应被识别")
	}
}
