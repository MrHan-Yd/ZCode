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
