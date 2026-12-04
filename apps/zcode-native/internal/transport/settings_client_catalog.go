package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// GetShellOptions 使用公开 system.listIntegratedTerminalShells，而非自行探测或执行 shell。
func (c *SettingsClient) GetShellOptions(ctx context.Context) ([]contracts.SettingsTerminalShell, error) {
	raw, err := c.channelCall(ctx, ChannelSystem, "listIntegratedTerminalShells", []any{})
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(raw)) == 0 || bytes.TrimSpace(raw)[0] != '[' {
		return nil, fmt.Errorf("%w: shell 目录必须为数组", contracts.ErrProtocol)
	}
	var rows []json.RawMessage
	if err = json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
	}
	result := make([]contracts.SettingsTerminalShell, 0, len(rows))
	for _, row := range rows {
		var fields map[string]json.RawMessage
		if err = json.Unmarshal(row, &fields); err != nil || fields == nil {
			return nil, fmt.Errorf("%w: shell 必须为对象", contracts.ErrProtocol)
		}
		for _, name := range []string{"dialect", "id", "label", "path"} {
			var text string
			value, ok := fields[name]
			if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) || json.Unmarshal(value, &text) != nil || strings.TrimSpace(text) == "" {
				return nil, fmt.Errorf("%w: shell.%s 无效", contracts.ErrProtocol, name)
			}
		}
		var shell contracts.SettingsTerminalShell
		if err = json.Unmarshal(row, &shell); err != nil {
			return nil, err
		}
		shell.Mode = "shell"
		projected := contracts.DefaultAppSettings()
		projected.IntegratedTerminalShell = &shell
		if err = projected.Validate(); err != nil {
			return nil, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
		}
		result = append(result, shell)
	}
	return result, nil
}

var _ ports.SettingsShellCatalogSource = (*SettingsClient)(nil)
