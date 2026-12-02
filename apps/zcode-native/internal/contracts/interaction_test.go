package contracts

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const testDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func pendingRaw(t *testing.T, item string) []byte {
	t.Helper()
	return []byte("[" + item + "]")
}

func TestParsePendingInteractionsPermission(t *testing.T) {
	raw := pendingRaw(t, `{
		"interactionId":"i1","kind":"permission","anchorRowId":7,"createdAt":10,
		"payload":{"kind":"permission","toolCallId":"tc1","toolName":"Bash","summary":"运行命令",
			"detail":{"command":"npm test"},"freeText":true,
			"origin":{"kind":"subagent","agentId":"a1","agentType":"reviewer","childSessionId":"c1",
				"parentSessionId":"p1"},
			"fullAccessOption":{"optionId":"fullAccess","label":"完全访问","kind":"custom"},
			"options":[
				{"optionId":"allowOnce","label":"允许一次","kind":"allowOnce"},
				{"optionId":"deny","label":"拒绝","kind":"deny"}
			]}}`)
	interactions, err := ParsePendingInteractions(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(interactions) != 1 || interactions[0].Permission == nil {
		t.Fatalf("交互解析错误: %+v", interactions)
	}
	permission := interactions[0].Permission
	if permission.ToolName != "Bash" || !permission.FreeText || permission.FullAccessOption == nil ||
		len(permission.Options) != 2 || permission.Origin == nil || permission.Origin.AgentType != "reviewer" {
		t.Fatalf("权限载荷字段错误: %+v", permission)
	}
	if interactions[0].AnchorRowID == nil || *interactions[0].AnchorRowID != 7 {
		t.Fatalf("anchorRowId 错误: %+v", interactions[0].AnchorRowID)
	}
}

func TestParsePendingInteractionsUserInputQuestions(t *testing.T) {
	raw := pendingRaw(t, `{
		"interactionId":"i2","kind":"userInput","anchorRowId":null,"createdAt":11,
		"autoResolution":{"state":"visibleCountdown","startedAt":1,"visibleAt":2,"deadlineAt":3},
		"payload":{"kind":"userInput","prompt":"请选择","freeText":true,"sensitive":false,
			"toolName":"AskUserQuestion","questions":[{"question":"范围?","header":"范围","multiSelect":true,
				"options":[{"value":"a","label":"A","description":"第一项"}]}]}}`)
	interactions, err := ParsePendingInteractions(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	request := interactions[0].UserInput
	if request == nil || !request.HasQuestions() || !request.IsAskUserQuestion() ||
		len(request.Questions) != 1 || !request.Questions[0].MultiSelect ||
		request.Questions[0].Options[0].Value != "a" {
		t.Fatalf("userInput 解析错误: %+v", request)
	}
	if interactions[0].AutoResolution == nil ||
		interactions[0].AutoResolution.State != AutoResolutionVisibleCountdown {
		t.Fatalf("自动结束未解析: %+v", interactions[0].AutoResolution)
	}
	if remaining := interactions[0].AutoResolution.Remaining(time.UnixMilli(3)); remaining != 0 {
		t.Fatalf("过期倒计时应为 0: %v", remaining)
	}
}

func TestParsePendingInteractionsRejectsInvalid(t *testing.T) {
	cases := []string{
		`{"interactionId":"","kind":"permission","createdAt":1,"payload":{"kind":"permission"}}`,
		`{"interactionId":"i","kind":"permission","createdAt":1,"payload":{"kind":"userInput"}}`,
		`{"interactionId":"i","kind":"userInput","createdAt":1,"payload":{"kind":"userInput"},
			"autoResolution":{"state":"visibleCountdown","startedAt":1}}`,
		`{"interactionId":"i","kind":"permission","createdAt":1,"payload":{"kind":"permission",
			"options":[{"optionId":"x","kind":"unknown"}]}}`,
		`{"interactionId":"i","kind":"workspaceHookReview","createdAt":1,
			"autoResolution":{"state":"snoozed","startedAt":1,"snoozedAt":2},
			"payload":{"kind":"workspaceHookReview"}}`,
	}
	for index, item := range cases {
		if _, err := ParsePendingInteractions(pendingRaw(t, item)); err == nil {
			t.Fatalf("非法交互 %d 应拒绝", index)
		}
	}
}

func TestInteractionAnswerValidation(t *testing.T) {
	if err := (InteractionAnswer{}).Validate(); err == nil {
		t.Fatal("空应答应拒绝")
	}
	if err := (InteractionAnswer{Action: "maybe"}).Validate(); err == nil {
		t.Fatal("非法 action 应拒绝")
	}
	if err := (InteractionAnswer{Content: map[string]any{"a": 1}}).Validate(); err == nil {
		t.Fatal("content 缺 action 应拒绝")
	}
	if err := (InteractionAnswer{Action: InteractionActionAccept, Content: map[string]any{"answers": map[string]any{}}}).Validate(); err != nil {
		t.Fatalf("合法 elicitation 应答被拒绝: %v", err)
	}
	payload := ResolveInteractionPayload{InteractionID: "i1", Answer: InteractionAnswer{OptionID: "allowOnce"}}
	if err := payload.Validate(); err != nil {
		t.Fatalf("合法应答被拒绝: %v", err)
	}
	raw, err := json.Marshal(payload)
	if err != nil || !strings.Contains(string(raw), `"interactionId":"i1"`) ||
		!strings.Contains(string(raw), `"optionId":"allowOnce"`) {
		t.Fatalf("payload 序列化错误: %s %v", raw, err)
	}
}

func TestBuildElicitationContent(t *testing.T) {
	questions := []UserInputQuestion{
		{Question: "范围?", MultiSelect: true, Options: []UserInputOption{{Value: "a"}, {Value: "b"}}},
		{Question: "备注?", Options: []UserInputOption{{Value: "x"}}},
	}
	content := BuildElicitationContent(questions, map[string]ElicitationDraft{
		"范围?": {SelectedValues: []string{"a", "b"}},
		"备注?": {CustomAnswer: "  自定义  "},
	})
	answers, ok := content["answers"].(map[string]any)
	if !ok || answers["范围?"] != "a, b" || answers["备注?"] != "自定义" {
		t.Fatalf("answers 聚合错误: %#v", content)
	}
	if _, ok := content["answer_0"].([]string); !ok {
		t.Fatalf("多选应保留字符串数组: %#v", content["answer_0"])
	}
	if content["answer_1"] != "自定义" {
		t.Fatalf("单选应写首个答案: %#v", content["answer_1"])
	}
	if _, ok := content["answer"]; ok {
		t.Fatalf("多题不应写单题兼容键: %#v", content)
	}

	single := BuildElicitationContent([]UserInputQuestion{questions[1]}, map[string]ElicitationDraft{
		"备注?": {SelectedValues: []string{"x"}},
	})
	if single["answer"] != "x" {
		t.Fatalf("单题应写 answer: %#v", single)
	}

	empty := BuildElicitationContent(questions, map[string]ElicitationDraft{})
	emptyAnswers, ok := empty["answers"].(map[string]any)
	if !ok || len(emptyAnswers) != 0 {
		t.Fatalf("空答案不应伪造偏好: %#v", empty)
	}
	if _, ok := empty["answer"]; ok {
		t.Fatalf("空答案不应写单题兼容键: %#v", empty)
	}
}

func TestParseWorkspaceHookAdmission(t *testing.T) {
	if admission, err := ParseWorkspaceHookAdmission([]byte("null")); err != nil || admission != nil {
		t.Fatalf("null 应返回 nil: %+v %v", admission, err)
	}
	admission, err := ParseWorkspaceHookAdmission([]byte(`{"pendingCount":2,"bundleDigest":"` + testDigest + `","workspaceIdentity":"w1"}`))
	if err != nil || admission == nil || admission.PendingCount != 2 || admission.WorkspaceIdentity != "w1" {
		t.Fatalf("admission 解析错误: %+v %v", admission, err)
	}
	if _, err := ParseWorkspaceHookAdmission([]byte(`{"pendingCount":-1,"bundleDigest":"x"}`)); err == nil {
		t.Fatal("负 pendingCount 应拒绝")
	}
}
