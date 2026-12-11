package transport

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"zcode-native/internal/contracts"
)

const modelSmartConfigViewFixture = `{"filePath":"C:/data/.zcode/v2/model-smart-config.json","remoteUrl":"https://gist.githubusercontent.com/MrHan-Yd/23347ceed833b414bd96e507facce432/raw/index.json","revision":"absent","present":false,"error":null,"entries":[]}`

func modelSmartConfigClientForTest(t *testing.T, conn *fakeGitConn) *ModelSmartConfigClient {
	t.Helper()
	client, err := NewModelSmartConfigClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestModelSmartConfigClientRead(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"model-smart-config.read": json.RawMessage(modelSmartConfigViewFixture),
	}}
	client := modelSmartConfigClientForTest(t, conn)
	view, err := client.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if view.FilePath != "C:/data/.zcode/v2/model-smart-config.json" ||
		view.RemoteURL != "https://gist.githubusercontent.com/MrHan-Yd/23347ceed833b414bd96e507facce432/raw/index.json" ||
		view.Revision != "absent" || view.Present || view.Error != nil || len(view.Entries) != 0 {
		t.Fatalf("本地视图解码错误: %+v", view)
	}
	call := conn.calls[0]
	if call.channel != "model-smart-config" || call.method != "read" || len(call.args) != 0 {
		t.Fatalf("读取调用=%#v", call)
	}
}

func TestModelSmartConfigClientReadDecodesEntries(t *testing.T) {
	raw := `{"filePath":"/data/model-smart-config.json","remoteUrl":"https://example.test/index.json","revision":"sha256:abc","present":true,"entries":[{"providerId":"openai","modelId":"gpt-5","contextWindow":400000,"reasoningLevels":["low","high"],"supportsPdf":true}]}`
	conn := &fakeGitConn{responses: map[string]json.RawMessage{"model-smart-config.read": json.RawMessage(raw)}}
	client := modelSmartConfigClientForTest(t, conn)
	view, err := client.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !view.Present || len(view.Entries) != 1 {
		t.Fatalf("规则解码错误: %+v", view)
	}
	entry := view.Entries[0]
	if entry.ProviderID == nil || *entry.ProviderID != "openai" || entry.ModelID == nil || *entry.ModelID != "gpt-5" ||
		entry.ContextWindow == nil || *entry.ContextWindow != 400000 || entry.SupportsPDF == nil || !*entry.SupportsPDF {
		t.Fatalf("规则字段解码错误: %+v", entry)
	}
}

func TestModelSmartConfigClientRejectsInvalidView(t *testing.T) {
	for _, raw := range []string{
		// filePath 缺失
		`{"remoteUrl":"r","revision":"x","present":false,"entries":[]}`,
		// 选择器三选一被破坏
		`{"filePath":"p","remoteUrl":"r","revision":"x","present":true,"entries":[{"providerId":"p","templateId":"t","modelId":"m"}]}`,
		// modelMatch 不得携带 modelId
		`{"filePath":"p","remoteUrl":"r","revision":"x","present":true,"entries":[{"modelMatch":"^gpt","modelId":"m"}]}`,
		// 已知字段类型不符
		`{"filePath":123}`,
	} {
		conn := &fakeGitConn{responses: map[string]json.RawMessage{"model-smart-config.read": json.RawMessage(raw)}}
		client := modelSmartConfigClientForTest(t, conn)
		_, err := client.Read(context.Background())
		if !errors.Is(err, contracts.ErrProtocol) {
			t.Fatalf("%s 应返回协议错误: %v", raw, err)
		}
	}
}

func TestModelSmartConfigClientSyncFromRemote(t *testing.T) {
	raw := `{"filePath":"/data/model-smart-config.json","remoteUrl":"https://example.test/index.json","revision":"sha256:new","present":true,"entries":[{"templateId":"anthropic","modelId":"claude"}]}`
	conn := &fakeGitConn{responses: map[string]json.RawMessage{"model-smart-config.syncFromRemote": json.RawMessage(raw)}}
	client := modelSmartConfigClientForTest(t, conn)
	view, err := client.SyncFromRemote(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if view.Revision != "sha256:new" || len(view.Entries) != 1 || view.Entries[0].TemplateID == nil {
		t.Fatalf("同步视图解码错误: %+v", view)
	}
	call := conn.calls[0]
	if call.channel != "model-smart-config" || call.method != "syncFromRemote" || len(call.args) != 0 {
		t.Fatalf("同步调用=%#v", call)
	}

	sentinel := errors.New("remote down")
	conn.err = sentinel
	if _, err = client.SyncFromRemote(context.Background()); !errors.Is(err, sentinel) {
		t.Fatalf("错误身份丢失: %v", err)
	}
	if _, err = NewModelSmartConfigClientFrom(nil); err == nil {
		t.Fatal("空 source 未被拒绝")
	}
}
