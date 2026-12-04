package app

import (
	"testing"
	"zcode-native/internal/contracts"
)

func TestSessionActivitiesReadOnlyProjectionFacts(t *testing.T) {
	controller := NewSessionCommandController(nil, nil, nil)
	controller.projections["busy"] = &contracts.ConversationProjection{State: contracts.SessionCommandState{SessionID: "busy", Revision: 4, LogEpoch: "epoch"}, ActiveWorks: []contracts.ActiveWork{{Kind: "foreground", ForegroundExecutionID: "work"}}}
	controller.projections["idle"] = &contracts.ConversationProjection{State: contracts.SessionCommandState{SessionID: "idle", Revision: 3, LogEpoch: "epoch"}}
	activities := controller.SessionActivities()
	if len(activities) != 2 || activities[0].SessionID != "busy" || !activities[0].Running || activities[1].Running {
		t.Fatalf("unexpected activities: %+v", activities)
	}
	activities[0].Running = false
	if !controller.SessionActivities()[0].Running {
		t.Fatal("snapshot changed owner")
	}
	controller.Close()
	if len(controller.SessionActivities()) != 0 {
		t.Fatal("closed owner must release activity")
	}
}

func TestSessionActivitiesDoNotInferRunningFromRouting(t *testing.T) {
	controller := NewSessionCommandController(nil, nil, nil)
	controller.IngestSessionState(contracts.SessionCommandState{SessionID: "s", Revision: 1, Routing: contracts.RoutingEnqueue, CanStop: true})
	if len(controller.SessionActivities()) != 0 {
		t.Fatal("routing skeleton is not execution evidence")
	}
}
