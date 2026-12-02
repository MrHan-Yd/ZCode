package contracts

import (
	"errors"
	"testing"
)

func testQueue(ids ...string) []QueueItem {
	items := make([]QueueItem, 0, len(ids))
	for index, id := range ids {
		items = append(items, QueueItem{
			QueueItemID: id, Text: id, AdmissionSeq: int64(index + 1),
			DispatchState: QueueDispatchQueued,
		})
	}
	return items
}

func testSelection() CommandModelSelection {
	return CommandModelSelection{ProviderID: "p", ModelID: "m"}
}

func TestNewSubmissionIntent(t *testing.T) {
	intent, err := NewSubmissionIntent(testSelection(), "plan", false)
	if err != nil || intent.Mode != "build" || !intent.PlanEnabled {
		t.Fatalf("plan 应归一为 build + planEnabled: %+v %v", intent, err)
	}
	intent, err = NewSubmissionIntent(testSelection(), "edit", true)
	if err != nil || intent.Mode != "edit" || !intent.PlanEnabled {
		t.Fatalf("Plan 开关应独立于模式保留: %+v %v", intent, err)
	}
	if _, err := NewSubmissionIntent(testSelection(), "auto", false); err == nil {
		t.Fatal("未知模式应拒绝")
	}
	if _, err := NewSubmissionIntent(CommandModelSelection{}, "build", false); err == nil {
		t.Fatal("缺少模型应拒绝")
	}
}

func TestResolveDelivery(t *testing.T) {
	cases := []struct {
		routing  InputRoutingMode
		followup FollowupMode
		override Delivery
		want     Delivery
		wantErr  error
	}{
		{RoutingStartNow, FollowupQueue, "", DeliveryStartNow, nil},
		{RoutingEnqueue, FollowupQueue, "", DeliveryQueue, nil},
		{RoutingEnqueue, FollowupGuide, "", DeliveryQueue, nil},
		{RoutingGuide, FollowupQueue, "", DeliveryGuide, nil},
		{RoutingChoice, FollowupQueue, "", DeliveryStartNow, nil},
		{RoutingReject, FollowupQueue, "", "", ErrInputRejected},
		{RoutingEnqueue, FollowupQueue, DeliveryStartNow, DeliveryStartNow, nil},
		{RoutingStartNow, FollowupQueue, DeliveryQueue, DeliveryQueue, nil},
	}
	for _, tc := range cases {
		got, err := ResolveDelivery(tc.routing, tc.followup, tc.override)
		if tc.wantErr != nil {
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("%s/%s override=%s 应返回 %v: %v", tc.routing, tc.followup, tc.override, tc.wantErr, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("%s/%s override=%s 期望 %s，got %s err=%v", tc.routing, tc.followup, tc.override, tc.want, got, err)
		}
	}
}

func TestValidateHeldQueue(t *testing.T) {
	queue := testQueue("q1", "q2")
	if err := ValidateHeldQueue(RoutingStartNow, queue, nil); err != nil {
		t.Fatalf("非 choice 应忽略处置: %v", err)
	}
	if err := ValidateHeldQueue(RoutingChoice, queue, nil); !errors.Is(err, ErrHeldQueueConfirmationRequired) {
		t.Fatalf("choice 缺决策应要求确认: %v", err)
	}
	stale := []queueCase{
		{&HeldQueueDecision{Disposition: HeldQueueClear, ExpectedQueueItemIDs: []string{"q1"}}, ErrHeldQueueConfirmationStale},
		{&HeldQueueDecision{Disposition: HeldQueueClear, ExpectedQueueItemIDs: []string{"q1", "q3"}}, ErrHeldQueueConfirmationStale},
		{&HeldQueueDecision{Disposition: HeldQueueClear, ExpectedQueueItemIDs: []string{"q1", "q1", "q2"}}, nil},
	}
	for index, tc := range stale {
		err := ValidateHeldQueue(RoutingChoice, queue, tc.decision)
		if index == 2 {
			if err == nil {
				t.Fatal("重复期望 id 应拒绝")
			}
			continue
		}
		if !errors.Is(err, tc.want) {
			t.Fatalf("过期确认应返回 %v: %v", tc.want, err)
		}
	}
	ok := &HeldQueueDecision{Disposition: HeldQueueKeep, ExpectedQueueItemIDs: []string{"q2", "q1"}}
	if err := ValidateHeldQueue(RoutingChoice, queue, ok); err != nil {
		t.Fatalf("一致确认应通过: %v", err)
	}
}

type queueCase struct {
	decision *HeldQueueDecision
	want     error
}

func TestResolveQueueReorderAnchor(t *testing.T) {
	items := testQueue("a", "b", "c")
	before, ok := ResolveQueueReorderAnchor(items, "a", "b")
	if !ok || before == nil || *before != "c" {
		t.Fatalf("向下拖应插到目标之后: %v %v", before, ok)
	}
	before, ok = ResolveQueueReorderAnchor(items, "c", "a")
	if !ok || before == nil || *before != "a" {
		t.Fatalf("向上拖应插到目标之前: %v %v", before, ok)
	}
	before, ok = ResolveQueueReorderAnchor(items, "a", "c")
	if !ok || before != nil {
		t.Fatalf("拖到末项应移到队尾: %v %v", before, ok)
	}
	if _, ok := ResolveQueueReorderAnchor(items, "a", "a"); ok {
		t.Fatal("拖到自身应 no-op")
	}
	reserved := append([]QueueItem(nil), items...)
	reserved[0].DispatchState = QueueDispatchReserved
	if _, ok := ResolveQueueReorderAnchor(reserved, "a", "b"); ok {
		t.Fatal("reserved 项不可移动")
	}
}

func TestMergeSessionCommandState(t *testing.T) {
	current := SessionCommandState{
		SessionID: "s1", Revision: 5, LogEpoch: "e1",
		Routing: RoutingGuide, FollowupMode: FollowupGuide,
	}
	current.Queue.Items = testQueue("q1")
	next := SessionCommandState{SessionID: "s1", Revision: 4, LogEpoch: "e1"}
	merged := MergeSessionCommandState(&current, next)
	if merged.Routing != RoutingGuide || merged.FollowupMode != FollowupGuide || len(merged.Queue.Items) != 1 {
		t.Fatalf("旧 revision 应丢弃且空字段继承: %+v", merged)
	}
	epoch := MergeSessionCommandState(&current, SessionCommandState{
		SessionID: "s1", Revision: 0, LogEpoch: "e2", Routing: RoutingStartNow,
	})
	if epoch.LogEpoch != "e2" || epoch.Routing != RoutingStartNow {
		t.Fatalf("换代应整体替换: %+v", epoch)
	}
}

func TestSettledCommandIDs(t *testing.T) {
	state := SessionCommandState{
		SessionID:                     "s1",
		Queue:                         QueueState{Items: []QueueItem{{QueueItemID: "q", SourceCommandID: "c1"}, {QueueItemID: "q2", SourceCommandID: "c1"}}},
		UserInputSourceCommandIDs:     []string{"c2", "c1"},
		CompactMarkerSourceCommandIDs: []string{"c3"},
	}
	ids := state.SettledCommandIDs()
	if len(ids) != 3 {
		t.Fatalf("应去重为 3 个: %v", ids)
	}
}
