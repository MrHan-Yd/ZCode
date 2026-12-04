package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// FileClientPreferenceStore 只写 native userData/settings/client-preferences.json。
// AppSettings 的持久化不在此处；调用由 SettingsController goroutine 执行。
type FileClientPreferenceStore struct {
	path string
	mu   sync.Mutex
}

func NewFileClientPreferenceStore(userDataRoot string) (*FileClientPreferenceStore, error) {
	root := strings.TrimSpace(userDataRoot)
	if root == "" || !filepath.IsAbs(root) || strings.ContainsRune(root, 0) {
		return nil, fmt.Errorf("客户端偏好需要明确的绝对 userData 根")
	}
	return &FileClientPreferenceStore{path: filepath.Join(root, "settings", "client-preferences.json")}, nil
}
func (s *FileClientPreferenceStore) Load(ctx context.Context) (contracts.ClientPreferences, error) {
	defaults := contracts.DefaultClientPreferences()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return defaults, err
	}
	raw, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return defaults, nil
	}
	if err != nil {
		return defaults, err
	}
	if err = ctx.Err(); err != nil {
		return defaults, err
	}
	var preferences contracts.ClientPreferences
	if err = json.Unmarshal(raw, &preferences); err != nil {
		return defaults, fmt.Errorf("读取客户端偏好失败: %w", err)
	}
	return preferences, nil
}
func (s *FileClientPreferenceStore) Save(ctx context.Context, preferences contracts.ClientPreferences) error {
	if err := preferences.Validate(); err != nil {
		return err
	}
	raw, err := json.Marshal(preferences)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, "client-preferences-*.tmp")
	if err != nil {
		return err
	}
	// 统一 defer 清理每条失败路径，rename 成功后原临时路径已不存在。
	defer os.Remove(temp.Name())
	defer temp.Close()
	if err = temp.Chmod(0o600); err != nil {
		return err
	}
	if _, err = temp.Write(raw); err != nil {
		return err
	}
	if err = temp.Sync(); err != nil {
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Rename(temp.Name(), s.path); err != nil {
		return err
	}
	return nil
}

var _ ports.ClientPreferenceStore = (*FileClientPreferenceStore)(nil)
