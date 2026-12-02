package transport

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

func TestGitClientModelCatalogProjectsOnlyPublicOptions(t *testing.T) {
	conn := &fakeGitConn{responses: gitResponses()}
	conn.responses["model-selection.getView"] = json.RawMessage(`{"revision":7,"providers":[
		{"providerId":"fixture-provider","providerName":"Fixture Provider","templateId":"fixture-template","config":{"apiKey":"synthetic-not-a-credential","nested":{"token":"synthetic"}},"models":[{"modelId":"fixture-model","config":{"apiKey":"synthetic","reasoningLevels":["high"]}},{"modelId":"second-model","config":{}}]},
		{"providerId":"second-provider","providerName":null,"config":{},"models":[{"modelId":"third-model","config":{}}]}
	],"preferredSelection":{"providerId":"fixture-provider","modelId":"fixture-model","options":{"reasoningLevel":"high"}}}`)
	conn.responses["setting.get"] = json.RawMessage(`{"otherSetting":{"token":"synthetic"},"gitCommitMessageModelSelection":{"providerId":"second-provider","modelId":"third-model","options":{"reasoningLevel":"low"}}}`)
	catalog, err := gitClientForTest(t, conn).GetModelCatalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if catalog.Revision != 7 || len(catalog.Models) != 3 || catalog.Models[0].ProviderName != "Fixture Provider" || catalog.Models[2].ProviderID != "second-provider" {
		t.Fatalf("catalog 投影 = %+v", catalog)
	}
	if catalog.PreferredSelection == nil || catalog.PreferredSelection.ReasoningLevel != "high" || catalog.ConfiguredSelection == nil || catalog.ConfiguredSelection.ReasoningLevel != "low" {
		t.Fatalf("Host 偏好和独立 Git 设置不能混淆: %+v", catalog)
	}
	if len(conn.calls) != 2 || len(conn.listens) != 0 {
		t.Fatalf("模型目录只读取公开 view 和设置: calls=%v listens=%v", conn.calls, conn.listens)
	}
	gitAssertCall(t, conn.calls[0], "model-selection", "getView", `[]`)
	gitAssertCall(t, conn.calls[1], "setting", "get", `[]`)
	public, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"synthetic", "apiKey", "token", "config", "template"} {
		if strings.Contains(string(public), forbidden) {
			t.Fatalf("目录泄露未投影字段 %s: %s", forbidden, public)
		}
	}
}

func TestGitClientModelCatalogAbsentConfiguredSelection(t *testing.T) {
	for _, settings := range []string{`{}`, `{"gitCommitMessageModelSelection":null}`} {
		conn := &fakeGitConn{responses: gitResponses()}
		conn.responses["setting.get"] = json.RawMessage(settings)
		catalog, err := gitClientForTest(t, conn).GetModelCatalog(context.Background())
		if err != nil || catalog.ConfiguredSelection != nil {
			t.Fatalf("未配置选择应该是 nil: %+v err=%v", catalog, err)
		}
	}
}

func TestGitClientSelectionUsesNestedOptionsAndNullReset(t *testing.T) {
	conn := &fakeGitConn{responses: gitResponses()}
	client := gitClientForTest(t, conn)
	ctx := context.Background()
	selection := &contracts.DraftModelSelection{ProviderID: " fixture-provider ", ModelID: " fixture-model ", ReasoningLevel: " high "}
	if err := client.SetCommitMessageSelection(ctx, selection); err != nil {
		t.Fatal(err)
	}
	gitAssertCall(t, conn.calls[0], "setting", "update", `[{"gitCommitMessageModelSelection":{"providerId":"fixture-provider","modelId":"fixture-model","options":{"reasoningLevel":"high"}}}]`)
	if selection.ProviderID != " fixture-provider " || selection.ReasoningLevel != " high " {
		t.Fatal("编码不能修改调用方 selection")
	}
	if err := client.SetCommitMessageSelection(ctx, &contracts.DraftModelSelection{ProviderID: "fixture-provider", ModelID: "fixture-model"}); err != nil {
		t.Fatal(err)
	}
	gitAssertCall(t, conn.calls[1], "setting", "update", `[{"gitCommitMessageModelSelection":{"providerId":"fixture-provider","modelId":"fixture-model"}}]`)
	if err := client.SetCommitMessageSelection(ctx, nil); err != nil {
		t.Fatal(err)
	}
	gitAssertCall(t, conn.calls[2], "setting", "update", `[{"gitCommitMessageModelSelection":null}]`)
}

func TestGitClientRejectsMalformedModelCatalog(t *testing.T) {
	cases := []struct {
		name    string
		view    string
		setting string
	}{
		{name: "null view", view: `null`},
		{name: "missing revision", view: `{"providers":[]}`},
		{name: "negative revision", view: `{"revision":-1,"providers":[]}`},
		{name: "fractional revision", view: `{"revision":1.5,"providers":[]}`},
		{name: "nonfinite revision", view: `{"revision":1e999,"providers":[]}`},
		{name: "null providers", view: `{"revision":1,"providers":null}`},
		{name: "empty provider ID", view: `{"revision":1,"providers":[{"providerId":" ","config":{},"models":[]}]}`},
		{name: "missing model ID", view: `{"revision":1,"providers":[{"providerId":"p","config":{},"models":[{"config":{}}]}]}`},
		{name: "null models", view: `{"revision":1,"providers":[{"providerId":"p","config":{},"models":null}]}`},
		{name: "flat preferred options", view: `{"revision":1,"providers":[],"preferredSelection":{"providerId":"p","modelId":"m","reasoningLevel":"high"}}`},
		{name: "null preferred", view: `{"revision":1,"providers":[],"preferredSelection":null}`},
		{name: "null settings", setting: `null`},
		{name: "array settings", setting: `[]`},
		{name: "invalid configured", setting: `{"gitCommitMessageModelSelection":{"providerId":"p"}}`},
		{name: "flat configured options", setting: `{"gitCommitMessageModelSelection":{"providerId":"p","modelId":"m","reasoningLevel":"high"}}`},
		{name: "empty configured reasoning", setting: `{"gitCommitMessageModelSelection":{"providerId":"p","modelId":"m","options":{"reasoningLevel":" "}}}`},
		{name: "null configured options", setting: `{"gitCommitMessageModelSelection":{"providerId":"p","modelId":"m","options":null}}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			conn := &fakeGitConn{responses: gitResponses()}
			if test.view != "" {
				conn.responses["model-selection.getView"] = json.RawMessage(test.view)
			}
			if test.setting != "" {
				conn.responses["setting.get"] = json.RawMessage(test.setting)
			}
			catalog, err := gitClientForTest(t, conn).GetModelCatalog(context.Background())
			if err == nil || catalog.Models != nil || catalog.ConfiguredSelection != nil {
				t.Fatalf("无效 DTO 不能返回部分目录: %+v err=%v", catalog, err)
			}
		})
	}
}

func TestGitClientCatalogAndSettingsPreserveServiceErrors(t *testing.T) {
	serviceErr := contracts.NewServiceError(-32603, "Fixture settings unavailable", json.RawMessage(`{"code":"fixture-code"}`))
	conn := &fakeGitConn{err: serviceErr}
	client := gitClientForTest(t, conn)
	if _, err := client.GetModelCatalog(context.Background()); !errors.Is(err, serviceErr) {
		t.Fatalf("catalog service error = %v", err)
	}
	if err := client.SetCommitMessageSelection(context.Background(), nil); !errors.Is(err, serviceErr) {
		t.Fatalf("setting update service error = %v", err)
	}
	if len(conn.calls) != 2 {
		t.Fatal("读失败后不能继续，也不自动重放 setting.update")
	}
}

func TestGitClientCatalogSettingsFailureReturnsNoPartialCatalog(t *testing.T) {
	serviceErr := contracts.NewServiceError(-32602, "Fixture settings failure", json.RawMessage(`{"code":"fixture-setting-code"}`))
	first := &fakeGitConn{responses: gitResponses()}
	second := &fakeGitConn{err: serviceErr}
	client, _ := NewGitClientFrom(&gitSequenceSource{connections: []*fakeGitConn{first, second}})
	catalog, err := client.GetModelCatalog(context.Background())
	var got *contracts.BridgeError
	if !errors.As(err, &got) || got != serviceErr || catalog.Models != nil || catalog.PreferredSelection != nil {
		t.Fatalf("settings 失败须保留错误且不能返回半份目录: %+v err=%v", catalog, err)
	}
	if len(first.calls) != 1 || len(second.calls) != 1 {
		t.Fatal("settings 失败不能自动重放两次读取")
	}
}

func TestGitClientCatalogResolvesEachRPC(t *testing.T) {
	first := &fakeGitConn{responses: gitResponses()}
	second := &fakeGitConn{responses: gitResponses()}
	source := &gitSequenceSource{connections: []*fakeGitConn{first, second}}
	client, _ := NewGitClientFrom(source)
	if _, err := client.GetModelCatalog(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(first.calls) != 1 || len(second.calls) != 1 || source.next != 2 {
		t.Fatalf("目录的每条 RPC 都应按需解析连接: first=%v second=%v next=%d", first.calls, second.calls, source.next)
	}
	gitAssertCall(t, first.calls[0], "model-selection", "getView", `[]`)
	gitAssertCall(t, second.calls[0], "setting", "get", `[]`)
}
