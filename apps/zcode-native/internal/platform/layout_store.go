package platform

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FileLayoutStore 把窗口布局文档写到隔离用户数据根。
//
// 写入先落到同目录临时文件再 rename，避免崩溃留下半截 JSON。
type FileLayoutStore struct {
	path string
}

// NewFileLayoutStore 在 userDataRoot/layout/workbench.json 建立布局文件句柄。
func NewFileLayoutStore(userDataRoot string) (*FileLayoutStore, error) {
	root := strings.TrimSpace(userDataRoot)
	if root == "" {
		return nil, fmt.Errorf("布局存储缺少用户数据根")
	}
	return &FileLayoutStore{path: filepath.Join(root, "layout", "workbench.json")}, nil
}

// Load 读取布局文档；文件不存在返回 nil, nil。
func (s *FileLayoutStore) Load(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return raw, nil
}

// Save 原子写入布局文档。
func (s *FileLayoutStore) Save(ctx context.Context, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "layout-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
