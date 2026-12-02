package workbench

import (
	"encoding/json"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

func TestInteractionScopedToFocusedPane(t *testing.T) {
	gateway := &interactionUIGateway{}
	view, tester := setupInteractionView(t, gateway, permissionInteractionJSON(), "null")
	scope, ok := view.deps.Workspaces.ActiveScope()
	if !ok {
		t.Fatal("缺少活动 workspace")
	}
	workspace := contracts.PaneWorkspaceScope{WorkspacePath: scope.WorkspacePath}
	if !view.deps.Layout.SplitPane(contracts.PrimaryPaneID, contracts.SplitRow, workspace, "s2") {
		t.Fatal("拆分 pane 失败")
	}
	second := ""
	for id, binding := range view.deps.Layout.PaneLayout().Panes {
		if id != contracts.PrimaryPaneID && binding.SessionID == "s2" {
			second = id
		}
	}
	if second == "" {
		t.Fatal("未找到第二 pane")
	}
	tester.Frame()
	if tester.HasText("权限请求 · Bash") {
		t.Fatalf("非聚焦 pane 的会话不应弹出交互: %v", tester.Texts())
	}
	if !view.deps.Layout.FocusPane(contracts.PrimaryPaneID) {
		t.Fatal("聚焦主 pane 失败")
	}
	tester.Frame()
	if !tester.HasText("权限请求 · Bash") {
		t.Fatalf("聚焦会话的交互应显示: %v", tester.Texts())
	}
}

func TestInteractionDisappearsWithProjection(t *testing.T) {
	gateway := &interactionUIGateway{}
	view, tester := setupInteractionView(t, gateway, permissionInteractionJSON(), "null")
	if !tester.HasText("权限请求 · Bash") {
		t.Fatalf("弹层未出现: %v", tester.Texts())
	}
	delta := []byte(`{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":5,"toSeq":6,
		"payload":{"kind":"deltas","deltas":[{"op":"state.updated","patch":{"revision":2,
		"pendingInteractions":[]}}]}}`)
	if !view.deps.Commands.IngestConversationFrame("s1", delta) {
		t.Fatal("交互移除补丁应生效")
	}
	tester.Frame()
	if tester.HasText("权限请求 · Bash") {
		t.Fatalf("投影移除后弹层应消失: %v", tester.Texts())
	}
	if len(gateway.snapshot()) != 0 {
		t.Fatalf("未操作不应提交命令: %d", len(gateway.snapshot()))
	}
}

func TestHookBannerRequestsReviewWithoutInteraction(t *testing.T) {
	gateway := &interactionUIGateway{}
	admission := `{"pendingCount":1,"bundleDigest":"` + uiInteractionDigest + `","workspaceIdentity":"w1"}`
	_, tester := setupInteractionView(t, gateway, "", admission)
	if !tester.HasText("工作区 Hook 等待信任（1 项）") {
		t.Fatalf("缺少软门禁提示: %v", tester.Texts())
	}
	if err := tester.Click("去审核"); err != nil {
		t.Fatalf("点击去审核失败: %v", err)
	}
	envelope := waitForEnvelopeType(t, gateway, contracts.CommandRequestWorkspaceHookReview)
	var payload contracts.RequestWorkspaceHookReviewPayload
	if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
		t.Fatalf("payload 解码失败: %v", err)
	}
	if payload.SessionID != "s1" || payload.WorkspaceIdentity != "w1" ||
		payload.BundleDigest != uiInteractionDigest {
		t.Fatalf("请求审核 payload 错误: %+v", payload)
	}
}

func TestElicitationInvalidSchemaStillRendersPrompt(t *testing.T) {
	frame := strings.Replace(elicitationInteractionJSON(), `"freeText":true`,
		`"freeText":true,"schema":42`, 1)
	gateway := &interactionUIGateway{}
	_, tester := setupInteractionView(t, gateway, frame, "null")
	if !tester.HasText("范围?") {
		t.Fatalf("schema 无效时应退化为题面渲染: %v", tester.Texts())
	}
	if _, ok := tester.Find("需要你的选择"); !ok {
		t.Fatalf("缺少问答标题: %v", tester.Texts())
	}
}

func TestInteractionQueueShowsFirstThenNext(t *testing.T) {
	first := `{"interactionId":"i1","kind":"permission","anchorRowId":1,"createdAt":1,
		"payload":{"kind":"permission","toolCallId":"tc1","toolName":"Bash","summary":"第一个请求",
		"options":[{"optionId":"allowOnce","label":"允许一次","kind":"allowOnce"}]}}`
	second := `{"interactionId":"i2","kind":"permission","anchorRowId":2,"createdAt":2,
		"payload":{"kind":"permission","toolCallId":"tc2","toolName":"Read","summary":"第二个请求",
		"options":[{"optionId":"allowOnce","label":"允许一次","kind":"allowOnce"}]}}`
	gateway := &interactionUIGateway{}
	view, tester := setupInteractionView(t, gateway, first+","+second, "null")
	if !tester.HasText("第一个请求") || tester.HasText("第二个请求") {
		t.Fatalf("应只展示投影顺序中的首个请求: %v", tester.Texts())
	}
	delta := []byte(`{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":5,"toSeq":6,
		"payload":{"kind":"deltas","deltas":[{"op":"state.updated","patch":{"revision":2,
		"pendingInteractions":[` + second + `]}}]}}`)
	if !view.deps.Commands.IngestConversationFrame("s1", delta) {
		t.Fatal("交互替换补丁应生效")
	}
	tester.Frame()
	if tester.HasText("第一个请求") || !tester.HasText("第二个请求") {
		t.Fatalf("首个请求移除后应展示下一条: %v", tester.Texts())
	}
}

func TestHookReviewToggleSendsItemCommand(t *testing.T) {
	gateway := &interactionUIGateway{}
	admission := `{"pendingCount":1,"bundleDigest":"` + uiInteractionDigest + `","workspaceIdentity":"w1"}`
	_, tester := setupInteractionView(t, gateway, hookReviewInteractionJSON(), admission)
	if err := tester.Click("去审核"); err != nil {
		t.Fatalf("点击去审核失败: %v", err)
	}
	if err := tester.Click("停用"); err != nil {
		t.Fatalf("点击停用失败: %v", err)
	}
	envelope := waitForEnvelopeType(t, gateway, contracts.CommandToggleWorkspaceHookReviewItem)
	var payload contracts.ToggleWorkspaceHookReviewItemPayload
	if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
		t.Fatalf("payload 解码失败: %v", err)
	}
	if payload.ReviewItemID != "item-1" || payload.Enabled || payload.InteractionID != "hook-1" {
		t.Fatalf("启停 payload 错误: %+v", payload)
	}
}
