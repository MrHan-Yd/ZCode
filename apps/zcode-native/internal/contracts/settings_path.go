package contracts

import (
	"fmt"
	"path/filepath"
	"strings"
)

const NativeSettingsSyncFailedPrefix = "NATIVE_SETTINGS_SYNC_FAILED:"

// ValidateSettingsDataBaseDir 只检查跨平台输入形状；安装/原版根禁区由 native Host owner 校验。
func ValidateSettingsDataBaseDir(path string) error {
	if strings.TrimSpace(path) == "" || strings.ContainsRune(path, 0) {
		return fmt.Errorf("数据目录不能为空或包含 NUL")
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("数据目录必须为绝对路径")
	}
	return nil
}
