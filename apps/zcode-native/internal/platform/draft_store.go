package platform

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FileDraftStore 把 composer 草稿文档写到隔离用户数据根。
//
// 写入先落到同目录临时文件再 rename，避免崩溃留下半截 JSON。
type FileDraftStore struct {
	path string
}

// NewFileDraftStore 在 userDataRoot/drafts/composer.json 建立草稿文件句柄。
func NewFileDraftStore(userDataRoot string) (*FileDraftStore, error) {
	root := strings.TrimSpace(userDataRoot)
	if root == "" {
		return nil, fmt.Errorf("草稿存储缺少用户数据根")
	}
	return &FileDraftStore{path: filepath.Join(root, "drafts", "composer.json")}, nil
}

// Load 读取草稿文档；文件不存在返回 nil, nil。
func (s *FileDraftStore) Load(ctx context.Context) ([]byte, error) {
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

// Save 原子写入草稿文档。
func (s *FileDraftStore) Save(ctx context.Context, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "composer-*.tmp")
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
