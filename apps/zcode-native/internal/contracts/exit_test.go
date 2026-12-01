package contracts

import "testing"

func TestExitStepsFor(t *testing.T) {
	quit := ExitStepsFor(ExitQuit)
	want := []ExitStep{ExitBlockNewWork, ExitDetachAttachments, ExitPersistState, ExitStopChildren}
	if len(quit) != len(want) {
		t.Fatalf("quit 步骤数 = %d", len(quit))
	}
	for index := range want {
		if quit[index] != want[index] {
			t.Fatalf("第 %d 步 = %s want %s", index, quit[index], want[index])
		}
	}
	if len(ExitStepsFor(ExitReconnect)) != 2 {
		t.Fatalf("reconnect 只解除 attachment")
	}
	if len(ExitStepsFor(ExitCloseWindow)) != 0 || len(ExitStepsFor(ExitHideToTray)) != 0 {
		t.Fatalf("关窗/隐藏不应执行退出清理")
	}
	if len(ExitStepsFor(ExitIntent("unknown"))) != 0 {
		t.Fatalf("未知意图不应返回步骤")
	}
	if restart := ExitStepsFor(ExitRestart); len(restart) != len(want) {
		t.Fatalf("重启应与退出同样清理")
	}
}

func TestExitPlanValidate(t *testing.T) {
	plan := NewExitPlan(ExitQuit, true)
	if !plan.SessionEnding {
		t.Fatalf("SessionEnding 未保留")
	}
	if err := plan.Validate(); err != nil {
		t.Fatalf("规范计划应通过校验: %v", err)
	}

	reordered := ExitPlan{Intent: ExitQuit, Steps: []ExitStep{ExitPersistState, ExitBlockNewWork, ExitDetachAttachments, ExitStopChildren}}
	if err := reordered.Validate(); err == nil {
		t.Fatalf("错误顺序应校验失败")
	}

	missing := ExitPlan{Intent: ExitQuit, Steps: []ExitStep{ExitBlockNewWork}}
	if err := missing.Validate(); err == nil {
		t.Fatalf("缺少步骤应校验失败")
	}

	unknown := ExitPlan{Intent: ExitIntent("crash")}
	if err := unknown.Validate(); err == nil {
		t.Fatalf("未知意图应校验失败")
	}

	if err := (&ExitPlan{Intent: ExitCloseWindow}).Validate(); err != nil {
		t.Fatalf("关窗计划应通过校验: %v", err)
	}
}
