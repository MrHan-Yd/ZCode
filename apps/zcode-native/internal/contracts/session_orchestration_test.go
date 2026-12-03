package contracts

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSetOrchestrationPayloadValidation(t *testing.T) {
	maxConcurrency := 9
	cases := []struct {
		name    string
		payload SetOrchestrationPayload
		wantErr bool
	}{
		{name: "enabled with team", payload: SetOrchestrationPayload{Enabled: true, Team: []string{"general-purpose"}}},
		{name: "disabled without team", payload: SetOrchestrationPayload{Enabled: false}},
		{name: "enabled without team", payload: SetOrchestrationPayload{Enabled: true}, wantErr: true},
		{name: "duplicate role", payload: SetOrchestrationPayload{Enabled: true, Team: []string{"a", "a"}}, wantErr: true},
		{name: "empty role", payload: SetOrchestrationPayload{Enabled: true, Team: []string{" "}}, wantErr: true},
		{name: "too many roles", payload: SetOrchestrationPayload{Enabled: true, Team: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}}, wantErr: true},
		{name: "concurrency too high", payload: SetOrchestrationPayload{Enabled: true, Team: []string{"a"}, MaxConcurrency: &maxConcurrency}, wantErr: true},
	}
	for _, testCase := range cases {
		err := testCase.payload.Validate()
		if (err != nil) != testCase.wantErr {
			t.Fatalf("%s: err = %v, wantErr %v", testCase.name, err, testCase.wantErr)
		}
	}
}

func TestResolveOrchestrationInputForSend(t *testing.T) {
	if mode := ResolveOrchestrationInputForSend(0, DeliveryStartNow); mode != "" {
		t.Fatalf("无活动 run 应省略，实际 %q", mode)
	}
	if mode := ResolveOrchestrationInputForSend(1, ""); mode != OrchestrationInputQueue {
		t.Fatalf("活动 run 默认应排队，实际 %q", mode)
	}
	if mode := ResolveOrchestrationInputForSend(1, DeliveryQueue); mode != OrchestrationInputQueue {
		t.Fatalf("活动 run 显式队列应保持 queue，实际 %q", mode)
	}
	if mode := ResolveOrchestrationInputForSend(1, DeliveryStartNow); mode != OrchestrationInputInterrupt {
		t.Fatalf("显式立即发送应映射 interrupt，实际 %q", mode)
	}
}

func TestAmendWorkflowRunSettingsPayloadMarshalTriState(t *testing.T) {
	model := "provider/model$high"
	concurrency := 4

	raw, err := json.Marshal(AmendWorkflowRunSettingsPayload{WorkID: "r1"})
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	if string(raw) != `{"workId":"r1"}` {
		t.Fatalf("省略两项时应只带 workId: %s", raw)
	}

	raw, err = json.Marshal(AmendWorkflowRunSettingsPayload{
		WorkID: "r1", SetSubagentModel: true, SetMaxConcurrency: true,
	})
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	if string(raw) != `{"maxConcurrency":null,"subagentModel":null,"workId":"r1"}` {
		t.Fatalf("显式 null 应保留键: %s", raw)
	}

	raw, err = json.Marshal(AmendWorkflowRunSettingsPayload{
		WorkID: "r1", SubagentModel: &model, SetSubagentModel: true, MaxConcurrency: &concurrency, SetMaxConcurrency: true,
	})
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	if !strings.Contains(string(raw), `"subagentModel":"provider/model$high"`) ||
		!strings.Contains(string(raw), `"maxConcurrency":4`) {
		t.Fatalf("具体值未写出: %s", raw)
	}

	if err := (AmendWorkflowRunSettingsPayload{WorkID: "r1", SubagentModel: strPtr(" "), SetSubagentModel: true}).Validate(); err == nil {
		t.Fatal("空白模型串应拒绝")
	}
}

func TestStartSavedWorkflowPayloadValidation(t *testing.T) {
	if err := (StartSavedWorkflowPayload{Name: "wf", Scope: "project"}).Validate(); err != nil {
		t.Fatalf("合法载荷失败: %v", err)
	}
	if err := (StartSavedWorkflowPayload{Name: " "}).Validate(); err == nil {
		t.Fatal("空名称应拒绝")
	}
	if err := (StartSavedWorkflowPayload{Name: "wf", Scope: "elsewhere"}).Validate(); err == nil {
		t.Fatal("非法作用域应拒绝")
	}
}

func TestWorkflowCommandRejectionClassification(t *testing.T) {
	for _, reason := range []string{
		WorkflowRunResumeRejectedPrefix + "not_found",
		SavedWorkflowStartRejectedPrefix + "invalid_name",
		WorkflowRunSettingsRejectedPrefix + "unchanged",
		BackgroundWorkCancelRejectedPrefix + "not_running",
	} {
		if !IsWorkflowCommandRejection(reason) {
			t.Fatalf("%s 应归类为工作流拒绝", reason)
		}
	}
	if IsWorkflowCommandRejection("guard.heldQueueConfirmationStale") {
		t.Fatal("无关 reasonCode 不应归入工作流拒绝")
	}
	if !IsCapabilityUnsupported(CommandCapabilityUnsupportedReason) {
		t.Fatal("能力缺席应被识别")
	}
}

func strPtr(value string) *string { return &value }
