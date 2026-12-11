package contracts

import (
	"encoding/json"
	"testing"
)

func TestSettingsDecodeDefaultsAndStrictKnownTypes(t *testing.T) {
	var s AppSettings
	if err := json.Unmarshal([]byte(`{"future":{"enabled":true},"messageStreamShowReasoning":false}`), &s); err != nil {
		t.Fatal(err)
	}
	if s.MessageStreamShowReasoning || !s.TerminalInheritSystemProfile || s.TaskAutoArchiveOlderThanDays != 7 {
		t.Fatalf("defaults/explicit false lost: %+v", s)
	}
	for _, raw := range []string{`null`, `[]`, `{"locale":null}`, `{"messageStreamShowReasoning":"false"}`, `{"shortcutBindings":{"openSettings":null}}`, `{"taskAutoArchiveOlderThanDays":1.5}`, `{"integratedTerminalShell":{"mode":"shell","dialect":"cmd"}}`, `{"gitCommitMessageModelSelection":{"providerId":"p","modelId":"m","options":{"unknown":true}}}`} {
		if json.Unmarshal([]byte(raw), &s) == nil {
			t.Errorf("accepted invalid settings %s", raw)
		}
	}
	for _, p := range []SettingsPatch{{"future": true}, {"locale": "fr"}, {"taskAutoArchiveOlderThanDays": 366}, {"dataBaseDir": "/tmp/data"}, {"messageStreamShowTodos": nil}} {
		if p.Validate() == nil {
			t.Errorf("accepted patch %v", p)
		}
	}
	if err := (SettingsPatch{"messageStreamShowTodos": false, "gitCommitMessageModelSelection": nil, "httpProxy": "", "httpProxyCaCertPath": "", "terminalFontFamily": ""}).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsPreferencesDefaultsValidationAndNavigation(t *testing.T) {
	var p ClientPreferences
	if err := json.Unmarshal([]byte(`{"notificationEnabled":false,"codePreviewSettings":{"wrapLongLines":true}}`), &p); err != nil {
		t.Fatal(err)
	}
	if p.NotificationEnabled || !p.NotificationSoundEnabled || !p.CodePreviewSettings.ShowLineNumbers || p.UIFontSizePx != 14 || p.Theme != "system" {
		t.Fatalf("preferences defaults: %+v", p)
	}
	for _, raw := range []string{`null`, `{"notificationEnabled":null}`, `{"uiFontSizePx":21}`, `{"theme":"dark"}`, `{"codePreviewSettings":{"fontSizePx":11}}`, `{"codePreviewSettings":{"showLineNumbers":"true"}}`} {
		if json.Unmarshal([]byte(raw), &p) == nil {
			t.Errorf("accepted preferences %s", raw)
		}
	}
	if len(SettingsSections()) != 17 || len(SettingsSectionGroups()) != 3 {
		t.Fatal("navigation ledger differs")
	}
	for raw, want := range map[string]string{"plugins": "plugin", "skills": "skill", "codePreview": "appearance", "computerUse": "general", "automations": "general", "migration": "general", "invalid": "general"} {
		if got := ResolveSettingsSection(raw, "general"); got != want {
			t.Errorf("%s -> %s, want %s", raw, got, want)
		}
	}
	if got := ResolveSettingsSection("workspaceFileSearch", "appearance"); got != "appearance" {
		t.Fatal(got)
	}
}

func TestSettingsMemoryEnabledDefaultsAndDecode(t *testing.T) {
	if DefaultAppSettings().MemoryEnabled {
		t.Fatal("记忆必须默认关闭")
	}
	var s AppSettings
	if err := json.Unmarshal([]byte(`{}`), &s); err != nil {
		t.Fatal(err)
	}
	if s.MemoryEnabled {
		t.Fatal("缺省 memoryEnabled 必须为 false")
	}
	if err := json.Unmarshal([]byte(`{"memoryEnabled":true}`), &s); err != nil || !s.MemoryEnabled {
		t.Fatalf("memoryEnabled 未生效: %v %+v", err, s)
	}
	if err := json.Unmarshal([]byte(`{"future":true,"memoryEnabled":false}`), &s); err != nil || s.MemoryEnabled {
		t.Fatalf("显式 false 丢失: %v %+v", err, s)
	}
}

func TestSettingsPromptLibrarySortModeDefaultsAndValidation(t *testing.T) {
	if DefaultClientPreferences().PromptLibrarySortMode != "recentUsed" {
		t.Fatal("排序偏好默认必须为 recentUsed")
	}
	var p ClientPreferences
	if err := json.Unmarshal([]byte(`{}`), &p); err != nil {
		t.Fatal(err)
	}
	if p.PromptLibrarySortMode != "recentUsed" {
		t.Fatalf("缺省排序偏好: %q", p.PromptLibrarySortMode)
	}
	for _, mode := range []string{"recentUsed", "recentUpdated", "name"} {
		value := DefaultClientPreferences()
		value.PromptLibrarySortMode = mode
		if err := value.Validate(); err != nil {
			t.Errorf("合法排序 %q 被拒绝: %v", mode, err)
		}
		if err := json.Unmarshal([]byte(`{"promptLibrarySortMode":"`+mode+`"}`), &p); err != nil || p.PromptLibrarySortMode != mode {
			t.Errorf("排序 %q 解码失败: %v %q", mode, err, p.PromptLibrarySortMode)
		}
	}
	// 旧文件缺失/空串在解码时归一为 recentUsed；直接 Validate 仍只接受三个枚举值。
	if err := json.Unmarshal([]byte(`{"promptLibrarySortMode":""}`), &p); err != nil || p.PromptLibrarySortMode != "recentUsed" {
		t.Fatalf("空串未归一: %v %q", err, p.PromptLibrarySortMode)
	}
	// 未知持久值按规范回落 recentUsed；程序化写入仍由 Validate 严格拒绝（见下）。
	if err := json.Unmarshal([]byte(`{"promptLibrarySortMode":"bogus"}`), &p); err != nil || p.PromptLibrarySortMode != "recentUsed" {
		t.Fatalf("未知排序值未回落: %v %q", err, p.PromptLibrarySortMode)
	}
	for _, raw := range []string{"", "NAME", "recent-used"} {
		if got := ResolvePromptLibrarySortMode(raw); got != "recentUsed" {
			t.Errorf("%q -> %q, want recentUsed", raw, got)
		}
	}
	p.PromptLibrarySortMode = ""
	if p.Validate() == nil {
		t.Fatal("Validate 必须拒绝空排序枚举")
	}
	p.PromptLibrarySortMode = "bogus"
	if p.Validate() == nil {
		t.Fatal("Validate 必须拒绝未知排序枚举")
	}
}
