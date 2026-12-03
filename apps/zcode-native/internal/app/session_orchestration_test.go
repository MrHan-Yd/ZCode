package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

type fakeOrchestrationQueryGateway struct {
	fakeCommandGateway
	result   contracts.OrchestrationStateResult
	queryErr error
	queried  []contracts.OrchestrationStateParams
}

func (f *fakeOrchestrationQueryGateway) OrchestrationState(_ context.Context, _ contracts.AttachmentTarget, params contracts.OrchestrationStateParams) (contracts.OrchestrationStateResult, error) {
	f.queried = append(f.queried, params)
	return f.result, f.queryErr
}

func (f *fakeOrchestrationQueryGateway) RowsRange(context.Context, contracts.AttachmentTarget, contracts.RowsRangeParams) (contracts.RowsRangeResult, error) {
	return contracts.RowsRangeResult{}, nil
}

func (f *fakeOrchestrationQueryGateway) PreviewFileRewind(context.Context, contracts.AttachmentTarget, string, contracts.ConversationRowTarget, int64, string) (contracts.FileRewindPreview, error) {
	return contracts.FileRewindPreview{}, nil
}

func orchestrationTarget() contracts.AttachmentTarget {
	return contracts.AttachmentTarget{WorkspacePath: "/w", WorkspaceIdentity: "id-1", SessionID: "s1"}
}

func TestSetOrchestrationSubmitsValidatedPayload(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	maxConcurrency := 4
	outcome, err := controller.SetOrchestration(context.Background(), orchestrationTarget(), contracts.SetOrchestrationPayload{
		Enabled: true, Team: []string{"general-purpose", "Explore"}, MaxConcurrency: &maxConcurrency,
	})
	if err != nil || outcome.Status != SubmitAccepted {
		t.Fatalf("提交失败: %+v %v", outcome, err)
	}
	if len(gateway.submits) != 1 || gateway.submits[0].envelope.Type != contracts.CommandSetOrchestration {
		t.Fatalf("命令类型错误: %+v", gateway.submits)
	}
	raw := string(gateway.submits[0].envelope.Payload)
	for _, want := range []string{`"enabled":true`, `"team":["general-purpose","Explore"]`, `"maxConcurrency":4`} {
		if !strings.Contains(raw, want) {
			t.Fatalf("payload 缺少 %s: %s", want, raw)
		}
	}
}

func TestSetOrchestrationRejectsInvalidBeforeSubmit(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	if _, err := controller.SetOrchestration(context.Background(), orchestrationTarget(), contracts.SetOrchestrationPayload{Enabled: true}); err == nil {
		t.Fatal("开启但无团队应本地拒绝")
	}
	if len(gateway.submits) != 0 {
		t.Fatal("非法载荷不应提交")
	}
	if _, err := controller.SetOrchestration(context.Background(), contracts.AttachmentTarget{WorkspacePath: "/w"}, contracts.SetOrchestrationPayload{Enabled: false}); err == nil {
		t.Fatal("缺少 sessionId 应拒绝")
	}
}

func TestWorkflowCommandsPreserveRejectionReason(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{
			CommandID: envelope.CommandID, Status: contracts.AckRejected, RevisionAtDecision: 1,
			ReasonCode: contracts.WorkflowRunResumeRejectedPrefix + "not_resumable",
			Message:    "not resumable",
		}, nil
	}
	controller := newTestController(gateway, nil)
	outcome, err := controller.ResumeWorkflowRun(context.Background(), orchestrationTarget(), "r1", nil)
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if outcome.Status != SubmitRejected ||
		outcome.ReasonCode != contracts.WorkflowRunResumeRejectedPrefix+"not_resumable" {
		t.Fatalf("拒绝码应原样保留: %+v", outcome)
	}
	if len(gateway.submits) != 1 || gateway.submits[0].envelope.Type != contracts.CommandResumeWorkflowRun {
		t.Fatalf("命令类型错误: %+v", gateway.submits)
	}
}

func TestWorkflowCommandTransportErrorIsUnknown(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{}, errors.New("connection reset")
	}
	controller := newTestController(gateway, nil)
	outcome, err := controller.CancelOrchestrationRun(context.Background(), orchestrationTarget(), "r1")
	if err != nil {
		t.Fatalf("传输错误应返回 unknown: %v", err)
	}
	if outcome.Status != SubmitUnknown || outcome.CommandID == "" || outcome.ReasonCode != "transport.error" {
		t.Fatalf("未知结论错误: %+v", outcome)
	}
	if pending := controller.PendingFor(orchestrationTarget(), nil); len(pending) != 0 {
		t.Fatalf("非输入命令不应写待对账账本: %+v", pending)
	}
}

func TestStartSavedWorkflowCarriesRunKeys(t *testing.T) {
	gateway := &fakeCommandGateway{}
	gateway.submit = func(envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
		return contracts.CommandAck{
			CommandID: envelope.CommandID, Status: contracts.AckAccepted, RevisionAtDecision: 1,
			Result: &contracts.CommandResult{Type: "startSavedWorkflow", RunID: "run-9", ToolCallID: "tool-9"},
		}, nil
	}
	controller := newTestController(gateway, nil)
	outcome, err := controller.StartSavedWorkflow(context.Background(), orchestrationTarget(), contracts.StartSavedWorkflowPayload{
		Name: "daily-report", Scope: "project",
	})
	if err != nil || outcome.Status != SubmitAccepted {
		t.Fatalf("提交失败: %+v %v", outcome, err)
	}
	if outcome.RunID != "run-9" || outcome.ToolCallID != "tool-9" {
		t.Fatalf("run 联接键丢失: %+v", outcome)
	}
}

func TestAmendWorkflowRunSettingsTriStatePayload(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	concurrency := 2
	outcome, err := controller.AmendWorkflowRunSettings(context.Background(), orchestrationTarget(), contracts.AmendWorkflowRunSettingsPayload{
		WorkID: "r1", SetSubagentModel: true, SetMaxConcurrency: true, MaxConcurrency: &concurrency,
	})
	if err != nil || outcome.Status != SubmitAccepted {
		t.Fatalf("提交失败: %+v %v", outcome, err)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(gateway.submits[0].envelope.Payload, &payload); err != nil {
		t.Fatalf("解析 payload 失败: %v", err)
	}
	if string(payload["subagentModel"]) != "null" || string(payload["maxConcurrency"]) != "2" {
		t.Fatalf("三态载荷错误: %s", gateway.submits[0].envelope.Payload)
	}
}

func TestOrchestrationStateCachesAndFailsClosed(t *testing.T) {
	gateway := &fakeOrchestrationQueryGateway{result: contracts.OrchestrationStateResult{
		Config: contracts.OrchestrationConfigState{Enabled: true, Team: []string{"general-purpose"}, MaxConcurrency: 3},
		Runs: []contracts.OrchestrationRunProjection{{
			RunID: "run1", PlanID: "plan1", Status: "running", Team: []string{"general-purpose"},
			MaxConcurrency: 3, Active: true,
		}},
	}}
	controller := newTestController(gateway, nil)
	result, err := controller.OrchestrationState(context.Background(), orchestrationTarget(), nil)
	if err != nil || !result.Config.Enabled || len(result.Runs) != 1 {
		t.Fatalf("查询失败: %+v %v", result, err)
	}
	if len(gateway.queried) != 1 || gateway.queried[0].SessionID != "s1" {
		t.Fatalf("查询参数错误: %+v", gateway.queried)
	}
	if count := controller.ActiveOrchestrationRunCount("s1"); count != 1 {
		t.Fatalf("活动 run 计数错误: %d", count)
	}
	cached, ok := controller.CachedOrchestrationState("s1")
	if !ok || cached.Runs[0].RunID != "run1" {
		t.Fatalf("缓存未命中: %+v", cached)
	}
	cached.Runs[0].RunID = "mutated"
	again, _ := controller.CachedOrchestrationState("s1")
	if again.Runs[0].RunID != "run1" {
		t.Fatal("缓存应返回深拷贝")
	}

	gateway.queryErr = &contracts.BridgeError{
		Kind: contracts.ErrorKindService, Code: contracts.ProtocolErrorMethodNotFound, Message: "Method not found",
	}
	if _, err := controller.OrchestrationState(context.Background(), orchestrationTarget(), nil); !errors.Is(err, ErrOrchestrationStateUnavailable) {
		t.Fatalf("方法缺席应映射为不可用: %v", err)
	}
	if _, ok := controller.CachedOrchestrationState("s1"); ok {
		t.Fatal("查询失败应清缓存")
	}
	if count := controller.ActiveOrchestrationRunCount("s1"); count != 0 {
		t.Fatalf("清缓存后活动 run 应为 0: %d", count)
	}
}

func TestSubmitCarriesOrchestrationInputAndCreateConfig(t *testing.T) {
	gateway := &fakeCommandGateway{}
	controller := newTestController(gateway, nil)
	controller.IngestSessionState(contracts.SessionCommandState{
		SessionID: "s1", Revision: 1, Routing: contracts.RoutingStartNow,
	})
	intent := testIntent(t)
	intent.Orchestration = &contracts.OrchestrationConfig{Enabled: true, Team: []string{"general-purpose"}}
	intent.DynamicWorkflowEnabled = true
	_, err := controller.Submit(context.Background(), SubmitRequest{
		Target: orchestrationTarget(), Text: "hi", Intent: intent,
		OrchestrationInput: contracts.OrchestrationInputQueue,
	})
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	payload := string(gateway.submits[0].envelope.Payload)
	if !strings.Contains(payload, `"orchestrationInput":"queue"`) {
		t.Fatalf("sendText 应携带 orchestrationInput: %s", payload)
	}

	gateway.submits = nil
	newIntent := testIntent(t)
	newIntent.Orchestration = &contracts.OrchestrationConfig{Enabled: true, Team: []string{"general-purpose"}}
	newIntent.DynamicWorkflowEnabled = true
	if _, err := controller.Submit(context.Background(), SubmitRequest{
		Target: contracts.AttachmentTarget{WorkspacePath: "/w"}, Text: "first", Intent: newIntent,
	}); err != nil {
		t.Fatalf("新建失败: %v", err)
	}
	createPayload := string(gateway.submits[0].envelope.Payload)
	if !strings.Contains(createPayload, `"dynamicWorkflowEnabled":true`) ||
		!strings.Contains(createPayload, `"orchestration":{"enabled":true,"team":["general-purpose"]}`) {
		t.Fatalf("createSession 应透传编排与 dwf 开关: %s", createPayload)
	}
}
