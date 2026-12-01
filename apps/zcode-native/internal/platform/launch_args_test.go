package platform

import (
	"os"
	"path/filepath"
	"testing"

	"zcode-native/internal/contracts"
)

func TestParseLaunchArgsWithFilesystem(t *testing.T) {
	product := contracts.NativeIdentity()
	root := t.TempDir()
	dir := filepath.Join(root, "workspace")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建目录: %v", err)
	}
	file := filepath.Join(root, "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatalf("创建文件: %v", err)
	}

	result := ParseLaunchArgs(product, []string{"--open-workspace", dir, file}, root)
	if len(result.Requests) != 1 || result.Requests[0].Path != dir {
		t.Fatalf("目录请求错误: %+v", result)
	}
	if len(result.Rejected) != 1 {
		t.Fatalf("文件应被拒绝: %+v", result.Rejected)
	}

	link := "zcode-native://workspace/open?path=" + urlQueryEscape(dir)
	fromLink := ParseLaunchArgs(product, []string{link}, root)
	if len(fromLink.Requests) != 1 || fromLink.Requests[0].Source != contracts.LaunchFromDeepLink {
		t.Fatalf("深链请求错误: %+v", fromLink)
	}

	classic := ParseLaunchArgs(product, []string{"zcode://workspace/open?path=" + urlQueryEscape(dir)}, root)
	if len(classic.Requests) != 0 || len(classic.Rejected) != 1 {
		t.Fatalf("原版深链应被拒绝: %+v", classic)
	}
}

func TestParseLaunchArgsUsesWorkingDirectory(t *testing.T) {
	product := contracts.NativeIdentity()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatalf("创建目录: %v", err)
	}
	result := ParseLaunchArgs(product, []string{"sub"}, root)
	if len(result.Requests) != 1 || result.Requests[0].Path != filepath.Join(root, "sub") {
		t.Fatalf("相对路径错误: %+v", result)
	}
}
