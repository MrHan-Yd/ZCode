package transport

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

const pluginOverviewFixture = `{
  "marketplaces": [{"id":"zcode-plugins-official","name":"Official","pluginCount":1,"featured":["pdf"]}],
  "availablePlugins": [{"id":"pdf@zcode-plugins-official","name":"pdf","marketplace":"zcode-plugins-official","installed":true}],
  "installedPlugins": [{"id":"pdf@zcode-plugins-official","name":"pdf","marketplace":"zcode-plugins-official","enabled":true,"scope":"user"}],
  "restorableBuiltins": [],
  "diagnostics": [],
  "capability": {"supported": true}
}`

const pluginListFixture = `{
  "plugins": [{"id":"pdf@zcode-plugins-official","name":"pdf","marketplace":"zcode-plugins-official","enabled":true,"source":"cache","rootPath":"C:/plugins/pdf"}],
  "diagnostics": [{"code":"warn","message":"warning","severity":"warning","pluginId":"pdf@zcode-plugins-official"}]
}`

func pluginStoreClientForTest(t *testing.T, conn *fakeGitConn) *PluginStoreClient {
	t.Helper()
	client, err := NewPluginStoreClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func pluginStoreTestTarget() contracts.PluginStoreTarget {
	return contracts.PluginStoreTarget{WorkspacePath: "C:/workspace", WorkspaceIdentity: "ws-1"}
}

func TestPluginStoreClientOverviewMergesRuntimeInfos(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"plugin-management.getPluginsOverview": json.RawMessage(pluginOverviewFixture),
		"plugin-management.listPlugins":        json.RawMessage(pluginListFixture),
	}}
	overview, known, err := pluginStoreClientForTest(t, conn).Overview(context.Background(), pluginStoreTestTarget())
	if err != nil {
		t.Fatal(err)
	}
	if !known || len(overview.Marketplaces) != 1 || len(overview.RuntimeInfos) != 1 {
		t.Fatalf("概览合并错误: known=%v %+v", known, overview)
	}
	if len(overview.Diagnostics) != 1 || overview.Diagnostics[0].Code != "warn" {
		t.Fatalf("诊断合并错误: %+v", overview.Diagnostics)
	}
	// 两次调用都必须固定 user scope 并携带 workspace identity。
	for _, call := range conn.calls {
		args := call.args[0].(map[string]any)
		if args["workspacePath"] != "C:/workspace" || args["workspaceIdentity"] != "ws-1" || args["configScope"] != "user" {
			t.Fatalf("调用参数错误: %#v", args)
		}
	}
}

func TestPluginStoreClientOverviewFallsBackToListOnly(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"plugin-management.getPluginsOverview": json.RawMessage(`{`),
		"plugin-management.listPlugins":        json.RawMessage(pluginListFixture),
	}}
	overview, known, err := pluginStoreClientForTest(t, conn).Overview(context.Background(), pluginStoreTestTarget())
	if err != nil {
		t.Fatalf("overview 失败应降级到 list: %v", err)
	}
	if known {
		t.Fatal("降级时来源存在性必须未知")
	}
	if len(overview.Marketplaces) != 0 || len(overview.RuntimeInfos) != 1 {
		t.Fatalf("降级结果错误: %+v", overview)
	}
}

func TestPluginStoreClientLifecycleParameterShapes(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"plugin-management.installPlugin":           json.RawMessage(`{"installedPlugins":[],"dependencyClosure":[],"diagnostics":[]}`),
		"plugin-management.setPluginEnabled":        json.RawMessage(`{"plugin":{"id":"pdf@zcode-plugins-official","name":"pdf","marketplace":"zcode-plugins-official","enabled":false},"enabled":false}`),
		"plugin-management.configurePlugin":         json.RawMessage(`{"pluginId":"pdf@zcode-plugins-official","diagnostics":[]}`),
		"plugin-management.updatePluginMarketplace": json.RawMessage(`{"marketplaces":[]}`),
		"plugin-management.cancelPluginOperation":   json.RawMessage(`{"operationId":"op-1","cancelled":true}`),
	}}
	client := pluginStoreClientForTest(t, conn)
	target := pluginStoreTestTarget()
	if _, err := client.Install(context.Background(), target, "pdf", "zcode-plugins-official", "op-1"); err != nil {
		t.Fatal(err)
	}
	args := conn.calls[0].args[0].(map[string]any)
	if args["pluginName"] != "pdf" || args["marketplace"] != "zcode-plugins-official" || args["scope"] != "user" || args["operationId"] != "op-1" {
		t.Fatalf("安装参数错误: %#v", args)
	}
	if _, err := client.SetEnabled(context.Background(), target, "pdf@zcode-plugins-official", false, "op-2"); err != nil {
		t.Fatal(err)
	}
	args = conn.calls[1].args[0].(map[string]any)
	if args["enabled"] != false || args["scope"] != "user" || args["operationId"] != "op-2" {
		t.Fatalf("启停参数错误: %#v", args)
	}
	if _, err := client.Configure(context.Background(), target, "pdf@zcode-plugins-official", map[string]any{"token": "x"}, []string{"name"}); err != nil {
		t.Fatal(err)
	}
	args = conn.calls[2].args[0].(map[string]any)
	options, ok := args["options"].(map[string]any)
	if !ok || options["token"] != "x" {
		t.Fatalf("配置参数错误: %#v", args)
	}
	if clears, ok := args["clearOptionKeys"].([]string); !ok || len(clears) != 1 || clears[0] != "name" {
		t.Fatalf("清空参数错误: %#v", args)
	}
	if _, err := client.UpdateMarketplace(context.Background(), target, "", "op-3"); err != nil {
		t.Fatal(err)
	}
	args = conn.calls[3].args[0].(map[string]any)
	if _, exists := args["marketplace"]; exists {
		t.Fatalf("刷新全部来源不应发送 marketplace: %#v", args)
	}
	if cancelled, err := client.CancelOperation(context.Background(), "op-1"); err != nil || !cancelled {
		t.Fatalf("取消失败: %v %v", cancelled, err)
	}
}

func TestPluginStoreClientRejectsInvalidIdentityAndProgressSubscription(t *testing.T) {
	conn := &fakeGitConn{}
	client := pluginStoreClientForTest(t, conn)
	if _, _, err := client.Overview(context.Background(), contracts.PluginStoreTarget{}); err == nil {
		t.Fatal("空 workspacePath 应被拒绝")
	}
	if _, err := client.Install(context.Background(), pluginStoreTestTarget(), "", "m", "op"); err == nil {
		t.Fatal("空 pluginName 应被拒绝")
	}
	if _, err := client.Describe(context.Background(), pluginStoreTestTarget(), "pdf", ""); err == nil {
		t.Fatal("空 marketplace 应被拒绝")
	}
	if _, err := client.WatchProgress(context.Background(), "op-9"); err != nil {
		// fake 返回 nil stream 但调用本身应成功并记录订阅。
		t.Fatal(err)
	}
	if len(conn.listens) != 1 || conn.listens[0].channel != "plugin-management" ||
		conn.listens[0].event != "onDynamicPluginOperationProgress" || conn.listens[0].arg != "op-9" {
		t.Fatalf("进度订阅参数错误: %#v", conn.listens)
	}
}

func TestPluginStoreClientRejectsInvalidResult(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"plugin-management.getPluginsOverview": json.RawMessage(pluginOverviewFixture),
		"plugin-management.listPlugins":        json.RawMessage(`{"plugins":[{"id":"","name":"x","marketplace":"m"}],"diagnostics":[]}`),
	}}
	_, _, err := pluginStoreClientForTest(t, conn).Overview(context.Background(), pluginStoreTestTarget())
	if err == nil {
		t.Fatal("空插件 id 应被拒绝")
	}
	if !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("应返回协议错误: %v", err)
	}
	if strings.Contains(err.Error(), "\"plugins\"") {
		t.Fatal("错误信息不应回显原始载荷")
	}
}
