package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"zcode-native/internal/contracts"
)

// FileSearchHistoryStore 把 Command Center 搜索历史写到隔离用户数据根。
//
// 文件名用 workspaceKey 的哈希，避免路径分隔符与大小写差异；
// 写入先落到同目录临时文件再 rename，避免半截 JSON。
type FileSearchHistoryStore struct {
	dir string
}

// NewFileSearchHistoryStore 在 userDataRoot 下建立历史目录句柄。
func NewFileSearchHistoryStore(userDataRoot string) (*FileSearchHistoryStore, error) {
	root := strings.TrimSpace(userDataRoot)
	if root == "" {
		return nil, fmt.Errorf("搜索历史存储缺少用户数据根")
	}
	return &FileSearchHistoryStore{dir: filepath.Join(root, "command-center-history")}, nil
}

// Load 读取并归一化历史；文件不存在视为空历史。
func (s *FileSearchHistoryStore) Load(workspaceKey string) ([]contracts.SearchHistoryEntry, error) {
	raw, err := os.ReadFile(s.path(workspaceKey))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var entries []contracts.SearchHistoryEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("解析搜索历史失败: %w", err)
	}
	return contracts.NormalizeSearchHistory(entries), nil
}

// Save 归一化后原子写入历史。
func (s *FileSearchHistoryStore) Save(workspaceKey string, entries []contracts.SearchHistoryEntry) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(contracts.NormalizeSearchHistory(entries))
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, "history-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, s.path(workspaceKey)); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func (s *FileSearchHistoryStore) path(workspaceKey string) string {
	sum := sha256.Sum256([]byte(workspaceKey))
	return filepath.Join(s.dir, hex.EncodeToString(sum[:8])+".json")
}
