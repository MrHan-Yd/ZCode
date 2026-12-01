package contracts

import (
	"testing"
)

func TestExtractActiveMentionTriggerBoundaries(t *testing.T) {
	cases := []struct {
		text    string
		trigger MentionTrigger
		query   string
	}{
		{";", MentionTriggerPrompt, ""},
		{" ;", MentionTriggerPrompt, ""},
		{"\t;", MentionTriggerPrompt, ""},
		{"\n;", MentionTriggerPrompt, ""},
		{"\u3000;", MentionTriggerPrompt, ""},
		{";go", MentionTriggerPrompt, "go"},
		{"hello ;review", MentionTriggerPrompt, "review"},
		{"line1\nline2 ;abc_1", MentionTriggerPrompt, "abc_1"},
		{"；", MentionTriggerPrompt, ""},
		{"；rev", MentionTriggerPrompt, "rev"},
		{"\u3000；rev", MentionTriggerPrompt, "rev"},
		{"@foo;bar", MentionTriggerFile, "foo;bar"},
		{"/go", MentionTriggerSlash, "go"},
		{"@file", MentionTriggerFile, "file"},
		{"$skill", MentionTriggerSkill, "skill"},
		{"#sess", MentionTriggerSession, "sess"},
		{"¥skill", MentionTriggerSkill, "skill"},
		{"￥skill", MentionTriggerSkill, "skill"},
		{" /cmd", MentionTriggerSlash, "cmd"},
		{"@", MentionTriggerFile, ""},
	}
	for _, test := range cases {
		active, ok := ExtractActiveMentionTrigger(test.text)
		if !ok || active.Trigger != test.trigger || active.Query != test.query {
			t.Fatalf("%q 应为 %s:%q，实际 %+v ok=%v", test.text, test.trigger, test.query, active, ok)
		}
	}

	for _, text := range []string{
		"你好；世界", "你好;世界", "const a = 1;", "foo;bar", "https://a.com;x",
		"联系邮箱@example.com", "用户@例子.公司",
	} {
		if active, ok := ExtractActiveMentionTrigger(text); ok {
			t.Fatalf("%q 不应触发，实际 %+v", text, active)
		}
	}
	if active, ok := ExtractActiveMentionTrigger("看看，@foo.bar"); !ok || active.Trigger != MentionTriggerFile {
		t.Fatalf("中文标点后的 @ 应触发: %+v ok=%v", active, ok)
	}
}

func TestMentionTokenTailLength(t *testing.T) {
	token := MentionToken{Trigger: MentionTriggerPrompt, Query: "go"}
	if got := MentionTokenTailLength(token, "al", []string{"goal"}); got != 2 {
		t.Fatalf("应匹配 2 个尾部字符: %d", got)
	}
	if got := MentionTokenTailLength(token, "al", []string{";goal"}); got != 2 {
		t.Fatalf("候选带触发符也应剥离后比较: %d", got)
	}
	if got := MentionTokenTailLength(token, "al more", []string{"goal"}); got != 2 {
		t.Fatalf("空白处应停止: %d", got)
	}
	if got := MentionTokenTailLength(token, "a", []string{"goal"}); got != 1 {
		t.Fatalf("部分后缀应只删对应长度: %d", got)
	}
	if got := MentionTokenTailLength(token, "xx", []string{"goal"}); got != 0 {
		t.Fatalf("后缀对不上不应删除: %d", got)
	}
	empty := MentionToken{Trigger: MentionTriggerPrompt, Query: ""}
	if got := MentionTokenTailLength(empty, "anything", []string{"goal"}); got != 0 {
		t.Fatalf("空 query 不应吞尾部: %d", got)
	}
	if got := MentionTokenTailLength(token, "", []string{"goal"}); got != 0 {
		t.Fatalf("无尾部文本应返回 0: %d", got)
	}
	complete := MentionToken{Trigger: MentionTriggerPrompt, Query: "goal"}
	if got := MentionTokenTailLength(complete, "x", []string{"goal"}); got != 0 {
		t.Fatalf("完整候选不应吞尾部: %d", got)
	}
}

func TestMentionTokenReconcileAndReplacement(t *testing.T) {
	token, ok := CreateMentionToken("hi ;go", 6)
	if !ok || token.TokenText != ";go" || token.Query != "go" {
		t.Fatalf("应识别 token: %+v ok=%v", token, ok)
	}
	if got := MentionReplacementEnd("hi ;goal", token, []string{"goal"}); got != 8 {
		t.Fatalf("替换应覆盖匹配尾部: %d", got)
	}
	if got := MentionReplacementEnd("hi ;go more", token, []string{"goal"}); got != 6 {
		t.Fatalf("光标后空白不应被替换: %d", got)
	}

	kept, ok := ReconcileMentionToken(&token, "hi ;go", 6, true)
	if !ok || kept != token {
		t.Fatalf("仅移动光标应保留快照: %+v ok=%v", kept, ok)
	}
	if _, ok := ReconcileMentionToken(&token, "hi ;go", 3, true); ok {
		t.Fatal("光标移出 token 应关闭")
	}
	recomputed, ok := ReconcileMentionToken(&token, "hi ;gox", 7, false)
	if !ok || recomputed.Query != "gox" {
		t.Fatalf("文本变化应重算: %+v ok=%v", recomputed, ok)
	}
}
