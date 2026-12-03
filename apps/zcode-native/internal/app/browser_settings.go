package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// 浏览器设置：Agent 浏览器启停、证书策略、清数据与 Chrome 导入。
// 只持久化派生偏好，不写 Host/CLI 的会话事实。

// BrowserSettings 是原生浏览器自己的设置文件模型。
type BrowserSettings struct {
	BrowserUse bool   `json:"browserUse"`
	CertMode   string `json:"certMode"`
}

// ReadBrowserSettings 读取设置；缺失或损坏时回落到默认值。
func ReadBrowserSettings(path string) BrowserSettings {
	settings := BrowserSettings{BrowserUse: true, CertMode: "system"}
	if path == "" {
		return settings
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return settings
	}
	var decoded BrowserSettings
	if json.Unmarshal(raw, &decoded) == nil {
		if decoded.CertMode == "system" || decoded.CertMode == "accept-all" {
			settings.CertMode = decoded.CertMode
		}
		settings.BrowserUse = decoded.BrowserUse
	}
	return settings
}

// SetSettings 绑定设置文件路径并载入当前值。
func (c *BrowserController) SetSettings(path string) {
	if c == nil {
		return
	}
	settings := ReadBrowserSettings(path)
	c.mu.Lock()
	c.settingsPath = path
	c.settings = settings
	c.certMode = settings.CertMode
	c.mu.Unlock()
}

// UseAgentBrowser 返回 Agent 浏览器是否启用（影响 Host 是否注入 executor）。
func (c *BrowserController) UseAgentBrowser() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.settings.BrowserUse
}

// SetUseAgentBrowser 持久化 Agent 浏览器开关；下一次启动 Host 生效。
func (c *BrowserController) SetUseAgentBrowser(enabled bool) error {
	c.mu.Lock()
	c.settings.BrowserUse = enabled
	c.settingsNotice = "Agent 浏览器开关已保存，重启应用后生效"
	err := c.persistSettingsLocked()
	c.mu.Unlock()
	c.invalidate()
	return err
}

// SetCertificateMode 持久化证书策略并重启内容进程；现有标签挂起等待恢复。
func (c *BrowserController) SetCertificateMode(mode string) error {
	if c == nil || c.engine == nil {
		return ports.ErrBrowserEngineUnavailable
	}
	if mode != "system" && mode != "accept-all" {
		return fmt.Errorf("未知证书策略")
	}
	ctx, cancel := context.WithTimeout(context.Background(), contracts.BrowserCommandTimeout)
	defer cancel()
	if _, err := c.engine.SetCertMode(ctx, mode); err != nil {
		return err
	}
	c.mu.Lock()
	c.certMode = mode
	c.settings.CertMode = mode
	for _, tab := range c.tabs {
		tab.pageClosed = true
		tab.frameJPEG = nil
		tab.frameSeq = 0
		tab.shell.Residency = contracts.BrowserResidencySuspended
	}
	c.settingsNotice = "证书策略已更新，页面将在激活时按新策略重新加载"
	err := c.persistSettingsLocked()
	c.mu.Unlock()
	c.invalidate()
	return err
}

// ClearBrowserData 清理缓存（all=false）或全部浏览器数据（all=true）。
func (c *BrowserController) ClearBrowserData(ctx context.Context, all bool) error {
	if c == nil || c.engine == nil {
		return ports.ErrBrowserEngineUnavailable
	}
	callCtx, cancel := context.WithTimeout(ctx, contracts.BrowserCommandTimeout)
	defer cancel()
	var err error
	if all {
		_, err = c.engine.ClearAll(callCtx)
	} else {
		_, err = c.engine.ClearCache(callCtx)
	}
	if err != nil {
		return err
	}
	c.mu.Lock()
	if all {
		c.tabs = map[string]*browserTab{}
		c.order = nil
		c.activeByScope = map[string]string{}
		c.preferences = map[string]BrowserViewportPreference{}
		c.visibleTabID = ""
		c.focusRequest = ""
		c.downloadNotices = nil
		c.pendingDownloads = nil
		c.settingsNotice = "已清除浏览器全部数据"
	} else {
		c.settingsNotice = "已清除浏览器缓存，登录状态保留"
	}
	c.mu.Unlock()
	c.invalidate()
	return nil
}

// ImportChromeData 导入 Chrome Cookie；返回值与共享导入结果同形。
func (c *BrowserController) ImportChromeData(ctx context.Context) (json.RawMessage, error) {
	if c == nil || c.engine == nil {
		return nil, ports.ErrBrowserEngineUnavailable
	}
	callCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	raw, err := c.engine.ImportChromeData(callCtx)
	if err != nil {
		return nil, err
	}
	var result struct {
		Success bool `json:"success"`
		Cookies struct {
			Imported int `json:"imported"`
			Failed   int `json:"failed"`
		} `json:"cookies"`
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &result) == nil {
		c.mu.Lock()
		if result.Success {
			c.settingsNotice = fmt.Sprintf("已导入 %d 个 Chrome Cookie", result.Cookies.Imported)
		} else {
			message := result.Error
			if strings.TrimSpace(message) == "" {
				message = "Chrome 数据导入失败"
			}
			c.settingsNotice = "Chrome 导入失败：" + message
		}
		c.mu.Unlock()
		c.invalidate()
	}
	return raw, nil
}

// TakeSettingsNotice 返回并清空一次设置操作提示。
func (c *BrowserController) TakeSettingsNotice() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	message := c.settingsNotice
	c.settingsNotice = ""
	return message
}

func (c *BrowserController) persistSettingsLocked() error {
	if c.settingsPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(c.settingsPath), 0o755); err != nil {
		return err
	}
	payload, err := json.Marshal(c.settings)
	if err != nil {
		return err
	}
	temp := c.settingsPath + ".tmp"
	if err := os.WriteFile(temp, payload, 0o644); err != nil {
		return err
	}
	return os.Rename(temp, c.settingsPath)
}
