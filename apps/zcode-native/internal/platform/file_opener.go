package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"runtime"
	"strings"

	"zcode-native/internal/contracts"
)

// FileOpener 是 ND21 外部编辑器/文件管理器的平台实现。
//
// 只启动已探测到的命令；不执行任意 shell 脚本，也不把路径拼接进命令行字符串。
type FileOpener struct {
	goos     string
	lookPath func(string) (string, error)
	run      func(name string, args ...string) error
	isDir    func(path string) (bool, error)
}

type editorDefinition struct {
	id          string
	name        string
	command     string
	fileManager bool
}

var detectedEditorDefinitions = []editorDefinition{
	{id: "vscode", name: "VS Code", command: "code"},
	{id: "vscode-insiders", name: "VS Code Insiders", command: "code-insiders"},
	{id: "cursor", name: "Cursor", command: "cursor"},
	{id: "zed", name: "Zed", command: "zed"},
	{id: "sublime", name: "Sublime Text", command: "subl"},
	{id: "webstorm", name: "WebStorm", command: "webstorm"},
	{id: "idea", name: "IntelliJ IDEA", command: "idea"},
	{id: "pycharm", name: "PyCharm", command: "pycharm"},
	{id: "goland", name: "GoLand", command: "goland"},
}

// NewFileOpener 构造平台实现。
func NewFileOpener() *FileOpener {
	return &FileOpener{
		goos:     runtime.GOOS,
		lookPath: exec.LookPath,
		run:      runDetachedCommand,
		isDir:    pathIsDirectory,
	}
}

// InstalledEditors 返回 PATH 上可用的编辑器与当前平台文件管理器。
func (o *FileOpener) InstalledEditors(_ context.Context) ([]contracts.EditorInfo, error) {
	if o == nil {
		return nil, fmt.Errorf("文件打开器不可用")
	}
	editors := make([]contracts.EditorInfo, 0, len(detectedEditorDefinitions)+1)
	for _, definition := range detectedEditorDefinitions {
		if _, err := o.lookPath(definition.command); err != nil {
			continue
		}
		editors = append(editors, contracts.EditorInfo{ID: definition.id, Name: definition.name})
	}
	editors = append(editors, o.fileManagerInfo())
	return editors, nil
}

// OpenInEditor 用指定编辑器打开路径；文件管理器 id 走 reveal。
func (o *FileOpener) OpenInEditor(ctx context.Context, editorID, path string) error {
	if o == nil {
		return fmt.Errorf("文件打开器不可用")
	}
	_ = ctx
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return fmt.Errorf("打开文件需要路径")
	}
	if editorID == o.fileManagerInfo().ID {
		return o.openFileManager(trimmed)
	}
	for _, definition := range detectedEditorDefinitions {
		if definition.id != editorID {
			continue
		}
		resolved, err := o.lookPath(definition.command)
		if err != nil {
			return fmt.Errorf("编辑器 %s 不可用", definition.name)
		}
		// 使用解析后的真实路径：Windows 上的 .cmd 包装需要走 cmd.exe。
		if err := o.run(resolved, trimmed); err != nil {
			return fmt.Errorf("用 %s 打开失败: %w", definition.name, err)
		}
		return nil
	}
	return fmt.Errorf("未知编辑器 %q", editorID)
}

// RevealInFileSystem 在系统文件管理器中定位或打开路径。
func (o *FileOpener) RevealInFileSystem(_ context.Context, path string) error {
	if o == nil {
		return fmt.Errorf("文件打开器不可用")
	}
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return fmt.Errorf("定位文件需要路径")
	}
	return o.openFileManager(trimmed)
}

func (o *FileOpener) fileManagerInfo() contracts.EditorInfo {
	switch o.goos {
	case "windows":
		return contracts.EditorInfo{ID: "explorer", Name: "资源管理器", IsFileManager: true}
	case "darwin":
		return contracts.EditorInfo{ID: "finder", Name: "Finder", IsFileManager: true}
	default:
		return contracts.EditorInfo{ID: "filemanager", Name: "文件管理器", IsFileManager: true}
	}
}

func (o *FileOpener) openFileManager(target string) error {
	directory, err := o.isDir(target)
	if err != nil && o.goos != "windows" {
		return fmt.Errorf("读取路径状态失败: %w", err)
	}
	switch o.goos {
	case "windows":
		// 控制器内部统一正斜杠；explorer 的 /select 参数需要本地反斜杠路径。
		native := strings.ReplaceAll(target, "/", `\`)
		if len(native) == 2 && native[1] == ':' {
			native += `\`
		}
		if directory || err != nil {
			return o.run("explorer.exe", native)
		}
		return o.run("explorer.exe", "/select,"+native)
	case "darwin":
		return o.run("open", "-R", target)
	default:
		opened := target
		if !directory {
			opened = path.Dir(target)
		}
		return o.run("xdg-open", opened)
	}
}

func pathIsDirectory(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

// runDetachedCommand 启动外部程序并立即返回；不等待 GUI 进程退出。
func runDetachedCommand(name string, args ...string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("空命令")
	}
	command := name
	commandArgs := args
	// Windows 上 VS Code 等编辑器常以 .cmd 包装；CreateProcess 不能直接执行批处理。
	if runtime.GOOS == "windows" && isBatchCommand(name) {
		command = "cmd.exe"
		commandArgs = append([]string{"/c", name}, args...)
	}
	cmd := exec.Command(command, commandArgs...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func isBatchCommand(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".cmd") || strings.HasSuffix(lower, ".bat")
}

var _ interface {
	InstalledEditors(context.Context) ([]contracts.EditorInfo, error)
	OpenInEditor(context.Context, string, string) error
	RevealInFileSystem(context.Context, string) error
} = (*FileOpener)(nil)
