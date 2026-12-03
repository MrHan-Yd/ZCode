//go:build integration

package app_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/transport"
)

func nd29HostEnv(t *testing.T) (runtimePath, bundlePath, version string) {
	t.Helper()
	runtimePath = os.Getenv("ZCODE_NATIVE_HOST_RUNTIME")
	bundlePath = os.Getenv("ZCODE_NATIVE_HOST_BUNDLE")
	version = os.Getenv("ZCODE_NATIVE_VERSION")
	if runtimePath == "" || bundlePath == "" || version == "" {
		t.Skip("set ZCODE_NATIVE_HOST_RUNTIME/BUNDLE/VERSION to run the ND29 integration test")
	}
	return runtimePath, bundlePath, version
}

// TestOrchestrationExecutionContractRealHost 验证 ND29：原生提交端与真实 Host 的
// 编排配置/状态查询/拒绝词表一致；不触发模型或工作流实际执行。
func TestOrchestrationExecutionContractRealHost(t *testing.T) {
	runtimePath, bundlePath, version := nd29HostEnv(t)
	host, err := transport.StartHost(transport.HostConfig{
		RuntimePath:   runtimePath,
		BundlePath:    bundlePath,
		WorkingDir:    t.TempDir(),
		DataBaseDir:   t.TempDir(),
		NativeVersion: version,
		ClientID:      "native-nd29",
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
	client, err := transport.NewCommandClient(channel)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	controller := app.NewSessionCommandController(client, nil, nil)

	workspace := t.TempDir()
	target := contracts.AttachmentTarget{WorkspacePath: workspace}
	created, err := controller.CreateSession(ctx, target, nil)
	if err != nil || created.Status != app.SubmitCreated || created.SessionID == "" {
		if strings.Contains(created.Message, "没有可用的模型供应商") ||
			strings.Contains(created.Message, "API Key") {
			// 无模型/凭据时不能创建真实会话；至少验证新版 Host 已注册编排状态方法，
			// 旧 runtime 的缺口由 app 层能力缺席测试覆盖。
			_, callErr := channel.Call(ctx, transport.ChannelAgent, "conversationOrchestrationStateV4", []any{
				map[string]any{"workspacePath": workspace, "sessionId": "missing"},
			})
			var serviceErr *contracts.BridgeError
			if errors.As(callErr, &serviceErr) && serviceErr.Code == contracts.ProtocolErrorMethodNotFound {
				t.Fatalf("Host 缺少 conversationOrchestrationStateV4")
			}
			t.Skipf("环境没有可用模型，跳过真实会话命令；创建结论: %s", created.Message)
		}
		t.Fatalf("创建会话失败: %+v %v", created, err)
	}
	target.SessionID = created.SessionID

	state, err := controller.OrchestrationState(ctx, target, nil)
	if err != nil {
		t.Fatalf("orchestrationState 查询失败: %v", err)
	}
	if state.Config.MaxConcurrency < 1 || state.Config.MaxConcurrency > contracts.OrchestrationMaxConcurrency {
		t.Fatalf("默认并发非法: %+v", state.Config)
	}

	outcome, err := controller.SetOrchestration(ctx, target, contracts.SetOrchestrationPayload{
		Enabled: true, Team: []string{"general-purpose", "Explore"},
	})
	if err != nil || outcome.Status != app.SubmitAccepted {
		t.Fatalf("setOrchestration 失败: %+v %v", outcome, err)
	}
	state, err = controller.OrchestrationState(ctx, target, nil)
	if err != nil {
		t.Fatalf("刷新编排状态失败: %v", err)
	}
	if !state.Config.Enabled || len(state.Config.Team) == 0 {
		t.Fatalf("编排配置未生效: %+v", state.Config)
	}

	cancelled, err := controller.CancelOrchestrationRun(ctx, target, "missing-run")
	if err != nil {
		t.Fatalf("取消未知 run 不应是传输错误: %v", err)
	}
	if cancelled.Status == app.SubmitUnknown {
		t.Fatalf("取消结果未知: %+v", cancelled)
	}

	resumed, err := controller.ResumeWorkflowRun(ctx, target, "missing-run", nil)
	if err != nil {
		t.Fatalf("恢复未知 run 不应是传输错误: %v", err)
	}
	if resumed.Status != app.SubmitRejected && !contracts.IsCapabilityUnsupported(resumed.ReasonCode) {
		t.Fatalf("未知 run 应按拒绝或能力缺席收口: %+v", resumed)
	}
	if resumed.Status == app.SubmitRejected &&
		!strings.HasPrefix(resumed.ReasonCode, contracts.WorkflowRunResumeRejectedPrefix) {
		t.Fatalf("恢复拒绝码前缀错误: %q", resumed.ReasonCode)
	}

	amend, err := controller.AmendWorkflowRunSettings(ctx, target, contracts.AmendWorkflowRunSettingsPayload{
		WorkID: "missing-run", SetMaxConcurrency: true, MaxConcurrency: intPointer(2),
	})
	if err != nil {
		t.Fatalf("修订未知 run 不应是传输错误: %v", err)
	}
	if amend.Status != app.SubmitRejected && !contracts.IsCapabilityUnsupported(amend.ReasonCode) {
		t.Fatalf("未知 run 修订应按拒绝或能力缺席收口: %+v", amend)
	}
	if amend.Status == app.SubmitRejected &&
		!strings.HasPrefix(amend.ReasonCode, contracts.WorkflowRunSettingsRejectedPrefix) {
		t.Fatalf("修订拒绝码前缀错误: %q", amend.ReasonCode)
	}
}

func intPointer(value int) *int { return &value }
