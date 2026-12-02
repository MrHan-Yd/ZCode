package contracts

import "testing"

func TestControlCommandRegistration(t *testing.T) {
	cases := []struct {
		typ     CommandType
		wantCAS bool
	}{
		{CommandSwitchModelConfig, true},
		{CommandSwitchCollaborationMode, true},
		{CommandPauseGoal, true},
		{CommandResumeGoal, true},
		{CommandCancelBackgroundWork, false},
	}
	for _, tc := range cases {
		if !IsValidCommandType(tc.typ) {
			t.Fatalf("%s 未注册", tc.typ)
		}
		if got := CommandRequiresBaseRevision(tc.typ); got != tc.wantCAS {
			t.Fatalf("%s CAS=%v，期望 %v", tc.typ, got, tc.wantCAS)
		}
	}
}

func TestControlPayloadValidation(t *testing.T) {
	if err := (SwitchModelConfigPayload{Provider: "p", Model: "m"}).Validate(); err == nil {
		t.Fatal("缺 thought 应拒绝")
	}
	if err := (SwitchModelConfigPayload{Provider: "p", Model: "m", Thought: "h"}).Validate(); err != nil {
		t.Fatalf("合法模型切换被拒绝: %v", err)
	}
	if err := (SwitchCollaborationModePayload{Mode: "auto"}).Validate(); err == nil {
		t.Fatal("auto 不可由用户切换")
	}
	if err := (SwitchCollaborationModePayload{Mode: "plan"}).Validate(); err != nil {
		t.Fatalf("plan 应可切换: %v", err)
	}
	if err := (CancelBackgroundWorkPayload{}).Validate(); err == nil {
		t.Fatal("缺 workId 应拒绝")
	}
}

func TestControlEnvelopeRequiresRevision(t *testing.T) {
	session := "s1"
	_, err := NewCommandEnvelope(CommandEnvelopeInput{
		CommandID: "c1", ClientID: "client", SessionID: &session,
		Type: CommandPauseGoal, Payload: EmptyPayload{}, IssuedAt: 1,
	})
	if err == nil {
		t.Fatal("pauseGoal 缺 baseRevision 应拒绝")
	}
	revision := int64(3)
	if _, err := NewCommandEnvelope(CommandEnvelopeInput{
		CommandID: "c2", ClientID: "client", SessionID: &session,
		BaseRevision: &revision, Type: CommandPauseGoal, Payload: EmptyPayload{}, IssuedAt: 1,
	}); err != nil {
		t.Fatalf("带 revision 的 pauseGoal 应通过: %v", err)
	}
}

func TestInterfaceModeIsDisplayOnly(t *testing.T) {
	if NormalizeInterfaceMode("OFFICE") != InterfaceModeOffice {
		t.Fatal("office 归一失败")
	}
	if NormalizeInterfaceMode("weird") != InterfaceModeCoding {
		t.Fatal("未知界面模式应回落 coding")
	}
	// 界面模式不改变提交模式闭集。
	for _, mode := range []string{"build", "edit", "plan", "yolo"} {
		if !IsValidComposerMode(ComposerMode(mode)) {
			t.Fatalf("提交模式不应受界面模式影响: %s", mode)
		}
	}
}
