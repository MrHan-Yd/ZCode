package workbench

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

const uiInteractionDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

type interactionUIGateway struct {
	mu        sync.Mutex
	envelopes []contracts.CommandEnvelope
	status    contracts.CommandAckStatus
	reason    string
}

func (g *interactionUIGateway) SubmitCommand(_ context.Context, _ contracts.AttachmentTarget, envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
	g.mu.Lock()
	g.envelopes = append(g.envelopes, envelope)
	status, reason := g.status, g.reason
	g.mu.Unlock()
	if status == "" {
		status = contracts.AckAccepted
	}
	return contracts.CommandAck{CommandID: envelope.CommandID, Status: status, ReasonCode: reason, RevisionAtDecision: 1}, nil
}

func (g *interactionUIGateway) QueryCommands(_ context.Context, _ contracts.AttachmentTarget, _ contracts.CommandsQueryParams) (contracts.CommandsQueryResult, error) {
	return contracts.CommandsQueryResult{}, nil
}

var _ ports.CommandGateway = (*interactionUIGateway)(nil)

func (g *interactionUIGateway) snapshot() []contracts.CommandEnvelope {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]contracts.CommandEnvelope(nil), g.envelopes...)
}

func interactionFrame(t *testing.T, interactions, admission string) []byte {
	t.Helper()
	return []byte(`{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":5,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":5,"revision":1,"control":{"canStop":false},"inputRouting":{"mode":"startNow"},
		"config":{"followupMode":"queue"},"queue":{"items":[],"autoDrain":true},
		"pendingInteractions":[` + interactions + `],
		"workspaceHookAdmission":` + admission + `,
		"rows":{"window":[]}}}}`)
}

func setupInteractionView(t *testing.T, gateway *interactionUIGateway, interactions, admission string) (*View, *ui.Tester) {
	t.Helper()
	controller := app.NewSessionCommandController(gateway, nil, nil)
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.Commands = controller
	})
	if !view.deps.Layout.BindDraftLeafSession(contracts.PrimaryPaneID,
		contracts.PaneWorkspaceScope{WorkspacePath: scope.WorkspacePath}, "s1") {
		t.Fatal("绑定会话失败")
	}
	if !controller.IngestConversationFrame("s1", interactionFrame(t, interactions, admission)) {
		t.Fatal("交互帧未生效")
	}
	tester.Frame()
	return view, tester
}

func waitForEnvelope(t *testing.T, gateway *interactionUIGateway, count int) []contracts.CommandEnvelope {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(gateway.snapshot()) >= count {
			return gateway.snapshot()
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待 %d 条命令超时: %d", count, len(gateway.snapshot()))
	return nil
}

func waitForEnvelopeType(t *testing.T, gateway *interactionUIGateway, typ contracts.CommandType) contracts.CommandEnvelope {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, envelope := range gateway.snapshot() {
			if envelope.Type == typ {
				return envelope
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待 %s 命令超时: %+v", typ, gateway.snapshot())
	return contracts.CommandEnvelope{}
}

func permissionInteractionJSON() string {
	return `{"interactionId":"i1","kind":"permission","anchorRowId":3,"createdAt":1,
		"payload":{"kind":"permission","toolCallId":"tc","toolName":"Bash","summary":"运行命令",
		"detail":{"command":"npm test"},"freeText":true,
		"fullAccessOption":{"optionId":"fullAccess","label":"完全访问","kind":"custom"},
		"options":[{"optionId":"allowOnce","label":"允许一次","kind":"allowOnce"},
			{"optionId":"deny","label":"拒绝","kind":"deny"}]}}`
}

func TestInteractionPermissionDialogSubmitsOnce(t *testing.T) {
	gateway := &interactionUIGateway{}
	_, tester := setupInteractionView(t, gateway, permissionInteractionJSON(), "null")
	for _, text := range []string{"权限请求 · Bash", "运行命令", "允许一次", "拒绝", "完全访问"} {
		if !tester.HasText(text) {
			t.Fatalf("缺少弹层文本 %q: %v", text, tester.Texts())
		}
	}
	if err := tester.Click("允许一次"); err != nil {
		t.Fatalf("点击允许失败: %v", err)
	}
	envelopes := waitForEnvelope(t, gateway, 1)
	var payload contracts.ResolveInteractionPayload
	if err := json.Unmarshal(envelopes[0].Payload, &payload); err != nil {
		t.Fatalf("payload 解码失败: %v", err)
	}
	if payload.InteractionID != "i1" || payload.Answer.OptionID != "allowOnce" {
		t.Fatalf("payload 字段错误: %+v", payload)
	}
	tester.Frame()
	if !tester.HasText("已提交，等待会话更新。") {
		t.Fatalf("缺少提交提示: %v", tester.Texts())
	}
	// 请求仍在投影中，重复点击只应被在途/成功状态约束为一条命令。
	if err := tester.Click("允许一次"); err == nil {
		tester.Frame()
	}
	if count := len(gateway.snapshot()); count != 1 {
		t.Fatalf("重复点击产生多余命令: %d", count)
	}
}

func TestInteractionRejectedKeepsDialog(t *testing.T) {
	gateway := &interactionUIGateway{status: contracts.AckRejected, reason: "guard.denied"}
	_, tester := setupInteractionView(t, gateway, permissionInteractionJSON(), "null")
	if err := tester.Click("拒绝"); err != nil {
		t.Fatalf("点击拒绝失败: %v", err)
	}
	waitForEnvelope(t, gateway, 1)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !tester.HasText("提交被拒绝：guard.denied") {
		time.Sleep(5 * time.Millisecond)
		tester.Frame()
	}
	if !tester.HasText("提交被拒绝：guard.denied") {
		t.Fatalf("缺少拒绝提示: %v", tester.Texts())
	}
	if !tester.HasText("运行命令") {
		t.Fatalf("拒绝后请求应仍在: %v", tester.Texts())
	}
}

func elicitationInteractionJSON() string {
	return `{"interactionId":"i2","kind":"userInput","anchorRowId":null,"createdAt":1,
		"autoResolution":{"state":"visibleCountdown","startedAt":1,"visibleAt":2,"deadlineAt":9999999999999},
		"payload":{"kind":"userInput","prompt":"请回答","freeText":true,"toolName":"AskUserQuestion",
		"questions":[
			{"question":"范围?","header":"范围","multiSelect":true,
			 "options":[{"value":"a","label":"选项A"},{"value":"b","label":"选项B"}]},
			{"question":"备注?","header":"备注",
			 "options":[{"value":"x","label":"选项X"}]}
		]}}`
}

func TestInteractionElicitationMultiQuestionSubmit(t *testing.T) {
	gateway := &interactionUIGateway{}
	_, tester := setupInteractionView(t, gateway, elicitationInteractionJSON(), "null")
	if !tester.HasText("第 1/2 题") || !tester.HasText("范围?") {
		t.Fatalf("缺少第一题: %v", tester.Texts())
	}
	if err := tester.Click("选项A"); err != nil {
		t.Fatalf("选择 A 失败: %v", err)
	}
	if err := tester.Click("选项B"); err != nil {
		t.Fatalf("选择 B 失败: %v", err)
	}
	tester.Frame()
	if !tester.HasText("✓ 选项A") {
		t.Fatalf("多选未保持选中: %v", tester.Texts())
	}
	if err := tester.Click("下一题"); err != nil {
		t.Fatalf("下一题失败: %v", err)
	}
	if !tester.HasText("第 2/2 题") || !tester.HasText("备注?") {
		t.Fatalf("未进入第二题: %v", tester.Texts())
	}
	// 最后一题单选点击后直接提交。
	if err := tester.Click("选项X"); err != nil {
		t.Fatalf("选择 X 失败: %v", err)
	}
	envelope := waitForEnvelopeType(t, gateway, contracts.CommandResolveInteraction)
	var payload contracts.ResolveInteractionPayload
	if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
		t.Fatalf("payload 解码失败: %v", err)
	}
	if payload.Answer.Action != contracts.InteractionActionAccept || payload.Answer.Content == nil {
		t.Fatalf("elicitation 应答形状错误: %+v", payload.Answer)
	}
	if payload.Answer.Content["answer_1"] != "x" {
		t.Fatalf("第二题答案错误: %#v", payload.Answer.Content)
	}
	answers, ok := payload.Answer.Content["answers"].(map[string]any)
	if !ok || answers["范围?"] != "a, b" {
		t.Fatalf("多选答案未聚合: %#v", payload.Answer.Content)
	}
}

func hookReviewInteractionJSON() string {
	return `{"interactionId":"hook-1","kind":"workspaceHookReview","anchorRowId":null,"createdAt":1,
		"payload":{"kind":"workspaceHookReview","reviewFlowId":"flow-1","generation":1,
		"interactionId":"hook-1","sessionId":"s1","taskId":"t1","runId":"r1",
		"workspaceIdentity":"w1","workspaceLabel":"demo","bundleDigest":"` + uiInteractionDigest + `",
		"createdAt":1,"deadlineAt":9999999999999,
		"sourceFiles":[{"path":"/w/hooks.json","displayPath":"hooks.json","editable":true}],
		"summary":{"eventCount":1,"hookCount":1,"pendingCount":1},
		"items":[{"reviewItemId":"item-1","event":"PreToolUse","type":"command","displayName":"lint",
			"displayCommand":"npm run lint","sourcePath":"/w/hooks.json","resolvedTimeoutMs":1000,
			"resolvedMaxOutputBytes":2048,"executionMode":"foreground","configuredEnabled":true,
			"editable":true,"trustState":"pending_trust"}],
		"warningCode":"workspace_hooks_execute_code"}}`
}

func TestInteractionHookBannerTrust(t *testing.T) {
	gateway := &interactionUIGateway{}
	admission := `{"pendingCount":1,"bundleDigest":"` + uiInteractionDigest + `","workspaceIdentity":"w1"}`
	_, tester := setupInteractionView(t, gateway, hookReviewInteractionJSON(), admission)
	if !tester.HasText("工作区 Hook 等待信任（1 项）") {
		t.Fatalf("缺少软门禁提示: %v", tester.Texts())
	}
	if tester.HasText("lint") {
		t.Fatalf("未点击去审核前不应弹出审查面板: %v", tester.Texts())
	}
	if err := tester.Click("去审核"); err != nil {
		t.Fatalf("点击去审核失败: %v", err)
	}
	if !tester.HasText("工作区 Hook 信任审查") || !tester.HasText("lint") {
		t.Fatalf("审查面板未出现: %v", tester.Texts())
	}
	if err := tester.Click("选择"); err != nil {
		t.Fatalf("选择 Hook 失败: %v", err)
	}
	if err := tester.Click("信任所选"); err != nil {
		t.Fatalf("点击信任失败: %v", err)
	}
	envelopes := waitForEnvelope(t, gateway, 1)
	if envelopes[0].Type != contracts.CommandRespondWorkspaceHookReview {
		t.Fatalf("命令类型错误: %s", envelopes[0].Type)
	}
	var payload contracts.RespondWorkspaceHookReviewPayload
	if err := json.Unmarshal(envelopes[0].Payload, &payload); err != nil {
		t.Fatalf("payload 解码失败: %v", err)
	}
	if len(payload.Decision.ReviewItemIDs) != 1 || payload.Decision.ReviewItemIDs[0] != "item-1" {
		t.Fatalf("信任项错误: %+v", payload.Decision)
	}
}

func TestInteractionSnoozeOnlyOnce(t *testing.T) {
	gateway := &interactionUIGateway{}
	_, tester := setupInteractionView(t, gateway, elicitationInteractionJSON(), "null")
	if err := tester.Click("选项A"); err != nil {
		t.Fatalf("选择失败: %v", err)
	}
	waitForEnvelope(t, gateway, 1)
	if err := tester.Click("选项B"); err != nil {
		t.Fatalf("选择失败: %v", err)
	}
	tester.Frame()
	snoozes := 0
	for _, envelope := range gateway.snapshot() {
		if envelope.Type == contracts.CommandSnoozeInteractionAutoResolution {
			snoozes++
		}
	}
	if snoozes != 1 {
		t.Fatalf("自动结束暂停应只发送一次: %d", snoozes)
	}
}
