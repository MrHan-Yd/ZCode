//go:build integration

package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/transport"
)

// TestWorkflowJournalQueryContractRealHost 验证 ND30：真实 Host 已注册七条
// 工作流 journal 查询方法。没有可用模型时无法创建真实 run，因此只验证方法存在与
// 参数形状被接受；业务结果由假 gateway/合同测试覆盖。
func TestWorkflowJournalQueryContractRealHost(t *testing.T) {
	runtimePath, bundlePath, version := nd29HostEnv(t)
	host, err := transport.StartHost(transport.HostConfig{
		RuntimePath:   runtimePath,
		BundlePath:    bundlePath,
		WorkingDir:    t.TempDir(),
		DataBaseDir:   t.TempDir(),
		NativeVersion: version,
		ClientID:      "native-nd30",
	})
	if err != nil {
		t.Fatalf("start host: %v", err)
	}
	t.Cleanup(func() { _, _ = host.Close(context.Background()) })

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if _, err := host.Handshake(ctx); err != nil {
		t.Fatalf("handshake: %v", err)
	}
	channel, err := host.Channel()
	if err != nil {
		t.Fatalf("channel: %v", err)
	}
	if err := channel.WaitInitialize(ctx); err != nil {
		t.Fatalf("wait initialize: %v", err)
	}

	workspace := t.TempDir()
	base := map[string]any{"workspacePath": workspace, "sessionId": "missing-session"}
	methods := []struct {
		name string
		args map[string]any
	}{
		{"conversationWorkflowRunEventsV4", map[string]any{"runId": "missing-run", "limit": 10}},
		{"conversationWorkflowRunsV4", map[string]any{"limit": 10}},
		{"conversationWorkflowRunArtifactsV4", map[string]any{"runId": "missing-run"}},
		{"conversationWorkflowRunArtifactDataV4", map[string]any{
			"runId": "missing-run", "artifactId": "missing-artifact", "limit": 10,
		}},
		{"conversationWorkflowRunArtifactReadV4", map[string]any{
			"runId": "missing-run", "artifactId": "missing-artifact", "version": 1, "offset": 0, "limit": 1024,
		}},
		{"conversationWorkflowRunWorkspaceV4", map[string]any{"runId": "missing-run"}},
		{"conversationWorkflowRunNodeResultV4", map[string]any{
			"runId": "missing-run", "siteId": "missing-site", "ordinal": 0,
		}},
	}
	for _, method := range methods {
		args := make(map[string]any, len(base)+len(method.args))
		for key, value := range base {
			args[key] = value
		}
		for key, value := range method.args {
			args[key] = value
		}
		_, callErr := channel.Call(ctx, transport.ChannelAgent, method.name, []any{args})
		var serviceErr *contracts.BridgeError
		if errors.As(callErr, &serviceErr) && serviceErr.Code == contracts.ProtocolErrorMethodNotFound {
			t.Fatalf("Host 缺少 %s", method.name)
		}
	}
}
