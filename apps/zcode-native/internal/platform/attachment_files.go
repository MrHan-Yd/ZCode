package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FileAttachmentFiles 是 ND14 附件内容端口：读取本地文件与写入隔离临时文件。
//
// 临时文件落在 userDataRoot/tmp/attachments；文件名只用于生成安全扩展名，
// 展示名由 ComposerAttachment 单独持有。
type FileAttachmentFiles struct {
	root string
}

// NewFileAttachmentFiles 在隔离用户数据根下建立附件临时目录句柄。
func NewFileAttachmentFiles(userDataRoot string) (*FileAttachmentFiles, error) {
	root := strings.TrimSpace(userDataRoot)
	if root == "" {
		return nil, fmt.Errorf("附件临时目录缺少用户数据根")
	}
	return &FileAttachmentFiles{root: filepath.Join(root, "tmp", "attachments")}, nil
}

// ReadFile 读取附件内容；只在没有本地零拷贝引用时调用。
func (f *FileAttachmentFiles) ReadFile(path string) ([]byte, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, fmt.Errorf("附件路径为空")
	}
	return os.ReadFile(trimmed)
}

// WriteTemp 原子写入临时附件并返回绝对路径。
func (f *FileAttachmentFiles) WriteTemp(fileName string, data []byte) (string, error) {
	if err := os.MkdirAll(f.root, 0o755); err != nil {
		return "", fmt.Errorf("创建附件临时目录失败: %w", err)
	}
	prefix := safeTempPrefix(fileName)
	extension := filepath.Ext(filepath.Base(fileName))
	tmp, err := os.CreateTemp(f.root, prefix+"-*"+extension)
	if err != nil {
		return "", fmt.Errorf("创建附件临时文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("写入附件临时文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("关闭附件临时文件失败: %w", err)
	}
	absolute, err := filepath.Abs(tmpPath)
	if err != nil {
		return tmpPath, nil
	}
	return absolute, nil
}

func safeTempPrefix(fileName string) string {
	base := strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	if base == "." || base == string(filepath.Separator) {
		base = ""
	}
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		case r == '-', r == '_':
			return r
		default:
			return '_'
		}
	}, base)
	if cleaned == "" {
		return "attachment"
	}
	if len(cleaned) > 32 {
		return cleaned[:32]
	}
	return cleaned
}
