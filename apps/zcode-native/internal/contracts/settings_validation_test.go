package contracts

import (
	"encoding/json"
	"testing"
)

func TestSettingsModelOptionsAndPatchTypeValidation(t *testing.T) {
	for _, p := range []SettingsPatch{
		{"taskAutoArchiveOlderThanDays": 1.5}, {"shortcutBindings": map[string]any{"openSettings": nil}},
		{"gitCommitMessageModelSelection": map[string]any{"providerId": "p", "modelId": "m", "options": map[string]any{"reasoningLevel": ""}}},
		{"gitCommitMessageModelSelection": map[string]any{"providerId": "p", "modelId": "m", "options": map[string]any{"reasoningLevel": false}}},
	} {
		if p.Validate() == nil {
			t.Errorf("invalid patch accepted: %v", p)
		}
	}
	valid := SettingsPatch{"gitCommitMessageModelSelection": SettingsModelSelection{ProviderID: "p", ModelID: "m", Options: &SettingsModelOptions{ReasoningLevel: "high"}}, "shortcutBindings": map[string][]string{"openSettings": {}}}
	clone, err := valid.Clone()
	if err != nil {
		t.Fatal(err)
	}
	if err = clone.Validate(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(clone)
	if err != nil {
		t.Fatal(err)
	}
	var result AppSettings
	if err = json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result.GitCommitMessageModelSelection.Options.ReasoningLevel != "high" || result.ShortcutBindings["openSettings"] == nil {
		t.Fatal(result)
	}
}

func TestSettingsPatchAcceptsMemoryEnabledBoolean(t *testing.T) {
	for _, value := range []bool{true, false} {
		patch := SettingsPatch{"memoryEnabled": value}
		if err := patch.Validate(); err != nil {
			t.Errorf("memoryEnabled=%v 被拒绝: %v", value, err)
		}
		clone, err := patch.Clone()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(clone)
		if err != nil {
			t.Fatal(err)
		}
		var decoded AppSettings
		if err = json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.MemoryEnabled != value {
			t.Errorf("patch 往返丢失: want %v got %v", value, decoded.MemoryEnabled)
		}
	}
	for _, invalid := range []SettingsPatch{{"memoryEnabled": "true"}, {"memoryEnabled": nil}, {"memoryEnabled": 1}} {
		if invalid.Validate() == nil {
			t.Errorf("非法 memoryEnabled patch 被接受: %v", invalid)
		}
	}
	// 与既有字段混用时仍按整包严格校验。
	if err := (SettingsPatch{"memoryEnabled": true, "locale": "en-US"}).Validate(); err != nil {
		t.Fatal(err)
	}
}
