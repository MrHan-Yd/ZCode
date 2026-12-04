package app

import (
	"fmt"
	"zcode-native/internal/contracts"
)

// UpdateLocalePreference 以同一单写 admission 提交服务语言和客户端偏好，保留部分成功事实。
func (c *SettingsController) UpdateLocalePreference(preference, systemLocale string) bool {
	if preference != "system" && preference != "zh-CN" && preference != "en-US" {
		c.rejectSettingsWrite(fmt.Errorf("语言偏好无效"))
		return false
	}
	if c == nil {
		return false
	}
	c.mu.Lock()
	ready := c.snapshot.PreferencesLoaded && c.store != nil
	c.mu.Unlock()
	if !ready {
		return false
	}
	generation, ok := c.beginSettingsWrite(false)
	if !ok {
		return false
	}
	c.fireSettingsNotify()
	go func() {
		defer c.workers.Done()
		locale := contracts.ResolveSettingsLocale(preference, systemLocale)
		if err := c.gateway.Update(c.ctx, contracts.SettingsPatch{"locale": locale, "localePreference": preference}); err != nil {
			c.finishSettingsWrite(generation, false, err, nil, false)
			return
		}
		value, readErr := c.gateway.Get(c.ctx)
		if readErr == nil {
			readErr = value.Validate()
		}
		c.effects.Lock()
		c.mu.Lock()
		if !c.currentSettingsLocked(generation) {
			c.mu.Unlock()
			c.effects.Unlock()
			return
		}
		c.snapshot.Persisted = true
		c.snapshot.Error = settingsError(readErr)
		hook := c.settingsHook
		preferences := c.snapshot.Preferences
		if readErr == nil {
			c.snapshot.Settings = value.Clone()
		}
		c.mu.Unlock()
		if readErr == nil && hook != nil {
			hook(value.Clone())
		}
		c.effects.Unlock()
		if readErr != nil {
			c.finishSettingsWrite(generation, true, nil, nil, false)
			return
		}
		preferences.LocalePreference = preference
		prefErr := c.store.Save(c.ctx, preferences)
		c.mu.Lock()
		if !c.currentSettingsLocked(generation) {
			c.mu.Unlock()
			return
		}
		c.snapshot.PreferencesError = settingsError(prefErr)
		if prefErr == nil {
			c.snapshot.Preferences = preferences
		}
		c.mu.Unlock()
		c.finishSettingsWrite(generation, true, nil, prefErr, false)
	}()
	return true
}
