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
