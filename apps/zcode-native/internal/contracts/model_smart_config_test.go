package contracts

import (
	"encoding/json"
	"testing"
)

func TestModelSmartConfigEntryDecodeAndValidate(t *testing.T) {
	var entry ModelSmartConfigEntry
	raw := `{"modelMatch":"^gpt-5.*$","apiTypeMatch":"openai.*","baseUrlMatch":"^https://api\\.example\\.com","contextWindow":128000,"maxOutputTokens":8192,"reasoningLevels":["low","high"],"reasoningLevelMap":"map","maxOutputTokensMap":"map2","supportsText":true,"supportsPdf":true,"supportsJsonSchemaOutput":true,"supportsNativeWebSearch":false,"supportsMidConversationSystem":true}`
	if err := json.Unmarshal([]byte(raw), &entry); err != nil {
		t.Fatal(err)
	}
	if entry.ModelMatch == nil || *entry.ModelMatch != "^gpt-5.*$" ||
		entry.APITypeMatch == nil || entry.BaseURLMatch == nil ||
		entry.ContextWindow == nil || *entry.ContextWindow != 128000 ||
		entry.MaxOutputTokens == nil || *entry.MaxOutputTokens != 8192 ||
		entry.ReasoningLevelMap == nil || entry.MaxOutputTokensMap == nil ||
		entry.SupportsPDF == nil || !*entry.SupportsPDF ||
		entry.SupportsJSONSchemaOutput == nil || !*entry.SupportsJSONSchemaOutput ||
		entry.SupportsNativeWebSearch == nil || *entry.SupportsNativeWebSearch ||
		entry.SupportsMidConversationSystem == nil || !*entry.SupportsMidConversationSystem {
		t.Fatalf("条目字段/JSON tag 解码错误: %+v", entry)
	}
	if len(entry.ReasoningLevels) != 2 {
		t.Fatalf("reasoningLevels 解码错误: %+v", entry.ReasoningLevels)
	}
	if err := entry.Validate(); err != nil {
		t.Fatalf("合法 modelMatch 规则被拒绝: %v", err)
	}

	// providerId + modelId 精确规则。
	var providerRule ModelSmartConfigEntry
	if err := json.Unmarshal([]byte(`{"providerId":"fixture","modelId":"fixture-model","enabled":false}`), &providerRule); err != nil {
		t.Fatal(err)
	}
	if providerRule.ProviderID == nil || providerRule.ModelID == nil || providerRule.Enabled == nil || *providerRule.Enabled {
		t.Fatalf("精确规则解码错误: %+v", providerRule)
	}
	if err := providerRule.Validate(); err != nil {
		t.Fatalf("合法精确规则被拒绝: %v", err)
	}

	// templateId + modelId 模板规则。
	var templateRule ModelSmartConfigEntry
	if err := json.Unmarshal([]byte(`{"templateId":"template","modelId":"m"}`), &templateRule); err != nil {
		t.Fatal(err)
	}
	if err := templateRule.Validate(); err != nil {
		t.Fatalf("合法模板规则被拒绝: %v", err)
	}

	for _, invalid := range []string{
		`{}`,
		`{"apiTypeMatch":"openai.*"}`,
		`{"providerId":"p","templateId":"t","modelId":"m"}`,
		`{"modelMatch":"m","modelId":"x"}`,
		`{"providerId":"p"}`,
		`{"templateId":"t"}`,
		`{"modelMatch":"   "}`,
		`{"providerId":"p","modelId":"  "}`,
		`{"modelMatch":"m","reasoningLevelMap":" "}`,
		`{"modelMatch":"m","contextWindow":0}`,
		`{"modelMatch":"m","contextWindow":-1}`,
		`{"modelMatch":"m","maxOutputTokens":0}`,
		`{"modelMatch":"m","maxOutputTokens":-5}`,
		`{"modelMatch":"m","reasoningLevels":[]}`,
		`{"modelMatch":"m","reasoningLevels":["low","low"]}`,
		`{"modelMatch":"m","reasoningLevels":["  "]}`,
	} {
		var value ModelSmartConfigEntry
		if err := json.Unmarshal([]byte(invalid), &value); err != nil {
			t.Fatalf("解码 %s: %v", invalid, err)
		}
		if err := value.Validate(); err == nil {
			t.Errorf("接受了非法条目 %s", invalid)
		}
	}
}

func TestModelSmartConfigViewDecodeAndValidate(t *testing.T) {
	var view ModelSmartConfigView
	raw := `{"filePath":"C:/data/model-smart-config.json","remoteUrl":"https://gist.example/raw/index.json","revision":"absent","present":false,"error":null,"entries":[]}`
	if err := json.Unmarshal([]byte(raw), &view); err != nil {
		t.Fatal(err)
	}
	if view.FilePath == "" || view.RemoteURL == "" || view.Revision != "absent" || view.Present || view.Error != nil {
		t.Fatalf("视图解码错误: %+v", view)
	}
	if err := view.Validate(); err != nil {
		t.Fatalf("合法视图被拒绝: %v", err)
	}

	var withEntry ModelSmartConfigView
	withRaw := `{"filePath":"/tmp/model-smart-config.json","remoteUrl":"https://gist.example/raw/index.json","revision":"sha256:abc","present":true,"error":"本地文件损坏","entries":[{"providerId":"p","modelId":"m"}]}`
	if err := json.Unmarshal([]byte(withRaw), &withEntry); err != nil {
		t.Fatal(err)
	}
	if withEntry.Error == nil || *withEntry.Error != "本地文件损坏" {
		t.Fatalf("error 字段解码错误: %+v", withEntry)
	}
	if err := withEntry.Validate(); err != nil {
		t.Fatalf("带合法条目的视图被拒绝: %v", err)
	}

	for _, invalid := range []string{
		`{"remoteUrl":"u","revision":"r"}`,
		`{"filePath":"f","revision":"r"}`,
		`{"filePath":"f","remoteUrl":"u"}`,
		`{"filePath":"f","remoteUrl":"u","revision":"r","entries":[{"modelMatch":"m","modelId":"x"}]}`,
	} {
		var value ModelSmartConfigView
		if err := json.Unmarshal([]byte(invalid), &value); err != nil {
			t.Fatalf("解码 %s: %v", invalid, err)
		}
		if err := value.Validate(); err == nil {
			t.Errorf("接受了非法视图 %s", invalid)
		}
	}
}

// 同步配置分区在 ND33 交付后必须标记为已实现，且不改变分区总数（settings_test.go 断言 17 个）。
func TestSettingsModelSmartConfigSectionImplemented(t *testing.T) {
	found := false
	for _, section := range SettingsSections() {
		if section.ID != "modelSmartConfig" {
			continue
		}
		found = true
		if !section.Implemented {
			t.Fatal("modelSmartConfig 分区仍未标记为已实现")
		}
		if section.GroupID != "basics" || section.TitleID != "settings.syncConfig.title" {
			t.Fatalf("modelSmartConfig 分区导航元数据错误: %+v", section)
		}
	}
	if !found {
		t.Fatal("缺少 modelSmartConfig 分区")
	}
}
