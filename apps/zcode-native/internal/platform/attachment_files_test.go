package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileAttachmentFilesReadWrite(t *testing.T) {
	root := t.TempDir()
	files, err := NewFileAttachmentFiles(root)
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	path, err := files.WriteTemp("pasted-text-20261201-090807.txt", []byte("hello"))
	if err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	if !filepath.IsAbs(path) || !strings.Contains(filepath.ToSlash(path), "/tmp/attachments/") {
		t.Fatalf("临时路径非法: %q", path)
	}
	data, err := files.ReadFile(path)
	if err != nil || string(data) != "hello" {
		t.Fatalf("读取失败: %q %v", data, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("临时文件不存在: %v", err)
	}
	if _, err := files.ReadFile(filepath.Join(root, "missing.txt")); err == nil {
		t.Fatal("读取不存在文件应失败")
	}
	if _, err := files.ReadFile("  "); err == nil {
		t.Fatal("空路径应失败")
	}
}

func TestFileAttachmentFilesRequiresRoot(t *testing.T) {
	if _, err := NewFileAttachmentFiles("   "); err == nil {
		t.Fatal("空根目录应失败")
	}
}

func TestSafeTempPrefix(t *testing.T) {
	if got := safeTempPrefix("a b/../c.txt"); got != "c" {
		t.Fatalf("prefix = %q", got)
	}
	if got := safeTempPrefix("中文名.txt"); got != "___" {
		t.Fatalf("prefix = %q", got)
	}
	if got := safeTempPrefix(""); got != "attachment" {
		t.Fatalf("空 prefix = %q", got)
	}
	long := strings.Repeat("a", 64) + ".txt"
	if got := safeTempPrefix(long); len(got) != 32 {
		t.Fatalf("长 prefix = %q", got)
	}
}
