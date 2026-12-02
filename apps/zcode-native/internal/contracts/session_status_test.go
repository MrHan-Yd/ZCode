package contracts

import "testing"

func TestProjectionDecodesSessionStatus(t *testing.T) {
	frame := `{
		"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":5,
		"payload":{"kind":"snapshot","snapshot":{
			"protocolVersion":1,"sessionId":"s1","logEpoch":"e1","seq":5,"revision":7,
			"control":{"canStop":true,"activeWorks":[{"kind":"primaryTurn","foregroundExecutionId":"exec-1","startedAt":10}]},
			"inputRouting":{"mode":"enqueue"},
			"config":{"provider":"p","model":"m","thought":"high","thoughtLevels":["low","high"],
				"followupMode":"guide","mode":"plan","planEnabled":true,
				"modelSelection":{"providerId":"p","modelId":"m","options":{"reasoningLevel":"high"}}},
			"availability":{"pauseGoal":{"allowed":true},"resumeGoal":{"allowed":false,"reasonCode":"guard.goalNotPaused"}},
			"usage":{"contextWindow":{"usedTokens":100,"maxTokens":1000,"autoCompactThresholdTokens":800},
				"cumulative":{"inputTokens":10,"outputTokens":20,"cacheReadTokens":3,"cacheWriteTokens":4}},
			"goal":{"targetId":"t1","objective":"ship it","summaryTitle":null,"timeUsedSeconds":12,
				"activeRunStartedAtMs":1000,"status":"active","iteration":2,
				"verifications":[{"iteration":1,"outcome":"notSatisfied","at":5,"anchorRowId":3}],
				"iterations":[{"iteration":1,"items":[{"id":"a","content":"do","status":"completed"}],"updatedAt":5}]},
			"plan":{"items":[{"id":"i1","content":"first","status":"inProgress"}],"updatedAt":9},
			"subagents":{"revision":1,"childSessionIds":["c1","c2"],"endedTotal":1,
				"running":[{"childSessionId":"c1","agentId":"agent-1","subagentType":"explore","title":"T","status":"running"}]},
			"queue":{"items":[],"autoDrain":true},
			"rows":{"window":[],"totalCount":0,"firstRowId":null}
		}}}`

	projection := &ConversationProjection{}
	changed, err := projection.ApplyFrame([]byte(frame))
	if err != nil || !changed {
		t.Fatalf("应用 snapshot 失败: %v", err)
	}
	if projection.Config.Mode != "plan" || projection.Config.FollowupMode != FollowupGuide {
		t.Fatalf("配置解码错误: %+v", projection.Config)
	}
	if selection := projection.Config.EffectiveSelection(); selection == nil ||
		selection.ProviderID != "p" || selection.Options == nil || selection.Options.ReasoningLevel != "high" {
		t.Fatalf("有效模型选择错误: %+v", selection)
	}
	if !projection.Availability.PauseGoal.Allowed || projection.Availability.ResumeGoal.Allowed ||
		projection.Availability.ResumeGoal.ReasonCode != "guard.goalNotPaused" {
		t.Fatalf("可用性解码错误: %+v", projection.Availability)
	}
	if projection.Goal == nil || projection.Goal.Status != GoalActive || projection.Goal.Iteration != 2 ||
		len(projection.Goal.Verifications) != 1 || len(projection.Goal.Iterations) != 1 {
		t.Fatalf("目标解码错误: %+v", projection.Goal)
	}
	if projection.Plan == nil || len(projection.Plan.Items) != 1 ||
		projection.Plan.Items[0].Status != PlanInProgress {
		t.Fatalf("计划解码错误: %+v", projection.Plan)
	}
	if projection.Subagents == nil || projection.Subagents.EndedTotal != 1 ||
		len(projection.Subagents.Running) != 1 || projection.Subagents.Running[0].CancelWorkID() != "agent-1" {
		t.Fatalf("子代理解码错误: %+v", projection.Subagents)
	}
	if projection.Usage.ContextWindow == nil || projection.Usage.ContextWindow.UsedTokens != 100 ||
		projection.Usage.OutputTokens != 20 {
		t.Fatalf("用量解码错误: %+v", projection.Usage)
	}
	if got := ForegroundExecutionID(projection.ActiveWorks); got != "exec-1" {
		t.Fatalf("前台执行 id 错误: %q", got)
	}
}

func TestProjectionAppliesStatusDeltas(t *testing.T) {
	snapshot := `{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":1,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":1,"revision":1,"control":{"canStop":false},"inputRouting":{"mode":"startNow"},
		"config":{"followupMode":"queue","mode":"build"},"queue":{"items":[],"autoDrain":true},
		"rows":{"window":[],"totalCount":0,"firstRowId":null}}}}`
	projection := &ConversationProjection{}
	if _, err := projection.ApplyFrame([]byte(snapshot)); err != nil {
		t.Fatalf("snapshot 失败: %v", err)
	}
	deltas := `{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":1,"toSeq":2,
		"payload":{"kind":"deltas","deltas":[{"op":"state.updated","patch":{
			"revision":2,
			"control":{"canStop":true,"activeWorks":[{"kind":"primaryTurn","foregroundExecutionId":"exec-2","startedAt":1}]},
			"config":{"provider":"p2","model":"m2","thought":"low","followupMode":"guide","mode":"edit"},
			"goal":null,
			"plan":{"items":[{"id":"a","content":"x","status":"pending"}],"updatedAt":3},
			"subagents":{"revision":2,"childSessionIds":["c1"],"running":[],"endedTotal":2},
			"usage":{"contextWindow":null,"cumulative":{"inputTokens":1,"outputTokens":2,"cacheReadTokens":0,"cacheWriteTokens":0}}
		}}]}}`
	if _, err := projection.ApplyFrame([]byte(deltas)); err != nil {
		t.Fatalf("delta 失败: %v", err)
	}
	if projection.Config.Provider != "p2" || projection.State.FollowupMode != FollowupGuide {
		t.Fatalf("配置 delta 未应用: %+v %+v", projection.Config, projection.State)
	}
	if projection.Goal != nil || projection.Plan == nil || projection.Subagents == nil ||
		projection.Subagents.EndedTotal != 2 {
		t.Fatalf("状态 delta 未应用: goal=%+v plan=%+v subagents=%+v", projection.Goal, projection.Plan, projection.Subagents)
	}
	if got := ForegroundExecutionID(projection.ActiveWorks); got != "exec-2" || !projection.State.CanStop {
		t.Fatalf("活动执行 delta 未应用: %q %+v", got, projection.ActiveWorks)
	}
}

func TestProjectionRejectsInvalidGoalStatus(t *testing.T) {
	frame := `{"topic":"conversation/s1","subscriptionId":"sub","fromSeq":0,"toSeq":1,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1","logEpoch":"e1",
		"seq":1,"revision":1,"control":{"canStop":false},"inputRouting":{"mode":"startNow"},
		"config":{"followupMode":"queue","mode":"build"},"queue":{"items":[],"autoDrain":true},
		"goal":{"objective":"x","status":"bogus","iteration":1,"verifications":[],"iterations":[]},
		"rows":{"window":[],"totalCount":0,"firstRowId":null}}}}`
	projection := &ConversationProjection{}
	if _, err := projection.ApplyFrame([]byte(frame)); err == nil {
		t.Fatal("非法目标状态应拒绝整帧")
	}
}
