package platform

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FilePendingCommandStore 把 ND15 待对账账本写到隔离用户数据根。
//
// 全部身份共用单文件（账本条目自带 workspace/session 归属由 app 层维护）；
// 写入先落同目录临时文件再 rename，空账本删除文件。
type FilePendingCommandStore struct {
	path string
}

// NewFilePendingCommandStore 在 userDataRoot 下建立账本文件。
func NewFilePendingCommandStore(userDataRoot string) (*FilePendingCommandStore, error) {
	root := strings.TrimSpace(userDataRoot)
	if root == "" {
		return nil, fmt.Errorf("待对账账本存储缺少用户数据根")
	}
	return &FilePendingCommandStore{path: filepath.Join(root, "v4-pending-commands.json")}, nil
}

// Load 读取账本原始 JSON；文件不存在返回 nil, nil。
func (s *FilePendingCommandStore) Load(ctx context.Context) ([]byte, error) {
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

// Save 原子替换账本；空数据删除文件。
func (s *FilePendingCommandStore) Save(ctx context.Context, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(data) == 0 {
		if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "pending-commands-*.tmp")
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
