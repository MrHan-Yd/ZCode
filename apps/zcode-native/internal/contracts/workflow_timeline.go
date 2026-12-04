package contracts

import (
	"strconv"
	"strings"
)

// ND30 阶段/节点时间线视图模型：把实时 workflowRuns 投影与可选因果图
// 折叠成站点（阶段）→ Actor/Workspace 药丸 + pending 问题的只读结构。
//
// 这不是执行 DAG：站点状态只由投影里已发生的节点/阶段事实派生；
// 图只提供展示顺序与车道名。实时投影缺席时调用方应显式降级到 journal。

// WorkflowTimelineStatus 是站点/步骤状态。
type WorkflowTimelineStatus string

const (
	WorkflowStepPending WorkflowTimelineStatus = "pending"
	WorkflowStepRunning WorkflowTimelineStatus = "running"
	WorkflowStepDone    WorkflowTimelineStatus = "done"
	WorkflowStepFailed  WorkflowTimelineStatus = "failed"
)

// WorkflowTimelineActor 是一个子代理药丸。
type WorkflowTimelineActor struct {
	SiteID       string   `json:"siteId"`
	Ordinal      int64    `json:"ordinal"`
	Name         string   `json:"name,omitempty"`
	SessionID    string   `json:"sessionId,omitempty"`
	Status       string   `json:"status"`
	Asking       bool     `json:"asking,omitempty"`
	NodeCount    int64    `json:"nodeCount"`
	RunningNodes int64    `json:"runningNodes,omitempty"`
	FailedNodes  int64    `json:"failedNodes,omitempty"`
	StepIDs      []string `json:"stepIds,omitempty"`
	// TimelineStatus 是药丸颜色：由节点事实派生，与服务端 actor status 区分。
	TimelineStatus WorkflowTimelineStatus `json:"timelineStatus"`
}

// WorkflowTimelineStation 是一个阶段站点。
type WorkflowTimelineStation struct {
	ID              string                       `json:"id"`
	Name            string                       `json:"name"`
	Visited         bool                         `json:"visited"`
	Rounds          int64                        `json:"rounds,omitempty"`
	Status          WorkflowTimelineStatus       `json:"status"`
	Actors          []WorkflowTimelineActor      `json:"actors,omitempty"`
	HasWorkspace    bool                         `json:"hasWorkspace,omitempty"`
	WorkspaceNodes  int64                        `json:"workspaceNodes,omitempty"`
	Questions       []WorkflowRunPendingQuestion `json:"questions,omitempty"`
	Settled         int64                        `json:"settled"`
	Total           int64                        `json:"total"`
	UnlistedActors  int64                        `json:"unlistedActors,omitempty"`
	UnlistedSettled int64                        `json:"unlistedSettled,omitempty"`
	UnlistedFailed  int64                        `json:"unlistedFailed,omitempty"`
	UnlistedNodes   int64                        `json:"unlistedNodes,omitempty"`
}

// WorkflowTimelineModel 是一个 run 的完整时间线。
type WorkflowTimelineModel struct {
	Stations        []WorkflowTimelineStation    `json:"stations"`
	OrphanQuestions []WorkflowRunPendingQuestion `json:"orphanQuestions,omitempty"`
	RunningIndex    int                          `json:"runningIndex"`
	Live            bool                         `json:"live"`
	GraphPhased     bool                         `json:"graphPhased,omitempty"`
	// PhaseSource 说明站点来自图、run 声明还是出现过的阶段。
	PhaseSource string `json:"phaseSource"`
}

// BuildWorkflowTimeline 由实时 run 与可选因果图构建时间线。
func BuildWorkflowTimeline(run *WorkflowRunState, graph *WorkflowCausalityGraph) WorkflowTimelineModel {
	model := WorkflowTimelineModel{RunningIndex: -1, Live: run != nil, PhaseSource: "implicit"}
	if run == nil {
		return model
	}
	order, names, source := timelinePhaseOrder(run, graph)
	model.PhaseSource, model.GraphPhased = source, source == "graph"
	stations := make([]WorkflowTimelineStation, 0, len(order))
	indexByName := map[string]int{}
	for _, id := range order {
		name := names[id]
		stations = append(stations, WorkflowTimelineStation{ID: id, Name: name, Status: WorkflowStepPending})
		indexByName[id] = len(stations) - 1
		if name != id && name != "" {
			indexByName[name] = len(stations) - 1
		}
	}
	stationFor := func(phaseName string) *WorkflowTimelineStation {
		if phaseName == "" {
			if len(stations) == 0 {
				return nil
			}
			return &stations[0]
		}
		if index, ok := indexByName[phaseName]; ok {
			return &stations[index]
		}
		stations = append(stations, WorkflowTimelineStation{ID: phaseName, Name: phaseName, Status: WorkflowStepPending})
		indexByName[phaseName] = len(stations) - 1
		return &stations[len(stations)-1]
	}
	for _, phase := range run.Phases {
		station := stationFor(phase.Name)
		station.Visited = true
		station.Rounds = phase.Rounds
	}
	questionsByActor := map[string][]WorkflowRunPendingQuestion{}
	for _, question := range run.PendingQuestions {
		if question.ActorSiteID != "" && question.ActorOrdinal != nil {
			key := actorKey(question.ActorSiteID, *question.ActorOrdinal)
			questionsByActor[key] = append(questionsByActor[key], question)
			continue
		}
		model.OrphanQuestions = append(model.OrphanQuestions, question)
	}
	actorNodes := map[string][]WorkflowRunNode{}
	workspaceNodes := map[string][]WorkflowRunNode{}
	for _, node := range run.Nodes {
		if node.ActorSiteID != "" && node.ActorOrdinal != nil {
			key := actorKey(node.ActorSiteID, *node.ActorOrdinal)
			actorNodes[key] = append(actorNodes[key], node)
			continue
		}
		if node.Kind == "world-read" {
			workspaceNodes[node.PhaseName] = append(workspaceNodes[node.PhaseName], node)
		}
	}
	for _, actor := range run.Actors {
		station := stationFor(actor.PhaseName)
		key := actorKey(actor.SiteID, actor.Ordinal)
		nodes := actorNodes[key]
		pill := WorkflowTimelineActor{
			SiteID: actor.SiteID, Ordinal: actor.Ordinal, Name: actor.Name,
			SessionID: actor.SessionID, Status: actor.Status,
			Asking: len(questionsByActor[key]) > 0, TimelineStatus: WorkflowStepDone,
		}
		for _, node := range nodes {
			pill.NodeCount++
			if node.Outcome == "failed" {
				pill.FailedNodes++
			}
			if isRunningNodePhase(node.Phase) {
				pill.RunningNodes++
			}
		}
		pill.TimelineStatus = timelineActorStatus(pill, run)
		station.Actors = append(station.Actors, pill)
		station.Questions = append(station.Questions, questionsByActor[key]...)
		delete(questionsByActor, key)
	}
	for key, dropped := range questionsByActor {
		_ = key
		model.OrphanQuestions = append(model.OrphanQuestions, dropped...)
	}
	for phaseName, nodes := range workspaceNodes {
		station := stationFor(phaseName)
		station.HasWorkspace = true
		station.WorkspaceNodes += int64(len(nodes))
	}
	unlistedByName := map[string]WorkflowRunUnlistedPhase{}
	for _, unlisted := range run.UnlistedByPhase {
		unlistedByName[unlisted.PhaseName] = unlisted
	}
	for index := range stations {
		station := &stations[index]
		station.Total = int64(len(station.Actors))
		station.Settled = 0
		for _, actor := range station.Actors {
			if actor.FailedNodes == 0 && actor.RunningNodes == 0 {
				station.Settled++
			}
		}
		if unlisted, ok := unlistedByName[station.Name]; ok {
			station.UnlistedActors = unlisted.Actors
			station.UnlistedSettled = unlisted.ActorsSettled
			station.UnlistedFailed = unlisted.ActorsFailed
			station.UnlistedNodes = unlisted.Settled
			station.Total += unlisted.Actors
			station.Settled += unlisted.ActorsSettled
		}
		station.Status = timelineStationStatus(station, run)
		if station.Status == WorkflowStepRunning && model.RunningIndex < index {
			model.RunningIndex = index
		}
	}
	model.Stations = stations
	return model
}

func timelinePhaseOrder(run *WorkflowRunState, graph *WorkflowCausalityGraph) ([]string, map[string]string, string) {
	names := map[string]string{}
	var order []string
	seenIDs := map[string]struct{}{}
	seenNames := map[string]struct{}{}
	add := func(id, name string) {
		if id == "" {
			return
		}
		if _, ok := seenIDs[id]; ok {
			return
		}
		if name == "" {
			name = id
		}
		// 阶段显示名可能被 run.Phases 直接引用；同一名字不能再追加成第二个站点。
		if _, ok := seenNames[name]; ok {
			return
		}
		seenIDs[id] = struct{}{}
		seenNames[name] = struct{}{}
		order = append(order, id)
		names[id] = name
	}
	if graph != nil && len(graph.Phases) > 0 {
		for _, phase := range graph.Phases {
			add(phase.ID, firstNonEmptyString(phase.Name, phase.ID))
		}
		for _, phase := range run.Phases {
			add(phase.Name, phase.Name)
		}
		return order, names, "graph"
	}
	for _, name := range run.PhaseNames {
		add(name, name)
	}
	if len(order) > 0 {
		for _, phase := range run.Phases {
			add(phase.Name, phase.Name)
		}
		return order, names, "declared"
	}
	for _, phase := range run.Phases {
		add(phase.Name, phase.Name)
	}
	for _, actor := range run.Actors {
		add(actor.PhaseName, actor.PhaseName)
	}
	if len(order) == 0 {
		add("workflow", "工作流")
	}
	return order, names, "entered"
}

func timelineActorStatus(pill WorkflowTimelineActor, run *WorkflowRunState) WorkflowTimelineStatus {
	if pill.SiteID == "" {
		return WorkflowStepPending
	}
	if pill.FailedNodes > 0 {
		return WorkflowStepFailed
	}
	if pill.RunningNodes > 0 {
		return WorkflowStepRunning
	}
	switch pill.Status {
	case "running":
		if run != nil && (WorkflowRunStatus(run.Status) == WorkflowRunRunning || WorkflowRunStatus(run.Status) == WorkflowRunPending) {
			return WorkflowStepRunning
		}
		return WorkflowStepDone
	case "waiting":
		if run != nil && (WorkflowRunStatus(run.Status) == WorkflowRunRunning || WorkflowRunStatus(run.Status) == WorkflowRunPending) {
			return WorkflowStepPending
		}
		return WorkflowStepDone
	default:
		return WorkflowStepDone
	}
}

func timelineStationStatus(station *WorkflowTimelineStation, run *WorkflowRunState) WorkflowTimelineStatus {
	for _, actor := range station.Actors {
		if actor.FailedNodes > 0 {
			return WorkflowStepFailed
		}
	}
	for _, actor := range station.Actors {
		if actor.RunningNodes > 0 {
			return WorkflowStepRunning
		}
	}
	if WorkflowRunStatus(run.Status) == WorkflowRunRunning || WorkflowRunStatus(run.Status) == WorkflowRunPending {
		if run.CurrentPhase != "" && (run.CurrentPhase == station.ID || run.CurrentPhase == station.Name) {
			return WorkflowStepRunning
		}
	}
	if station.Visited && station.Total > 0 && station.Settled >= station.Total {
		return WorkflowStepDone
	}
	if station.Visited && station.Total == 0 {
		return WorkflowStepDone
	}
	return WorkflowStepPending
}

func isRunningNodePhase(phase string) bool {
	switch phase {
	case "executing", "repairing", "nudged":
		return true
	default:
		return false
	}
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// WorkflowRunStatusLabel 返回 run 状态的展示词。
func WorkflowRunStatusLabel(status string) string {
	switch WorkflowRunStatus(status) {
	case WorkflowRunPending:
		return "等待"
	case WorkflowRunRunning:
		return "运行中"
	case WorkflowRunCompleted:
		return "已完成"
	case WorkflowRunErrored:
		return "失败"
	case WorkflowRunStopped:
		return "已停止"
	default:
		return status
	}
}

// WorkflowTimelineStatusLabel 返回站点状态展示词。
func WorkflowTimelineStatusLabel(status WorkflowTimelineStatus) string {
	switch status {
	case WorkflowStepRunning:
		return "运行中"
	case WorkflowStepDone:
		return "已完成"
	case WorkflowStepFailed:
		return "失败"
	default:
		return "等待"
	}
}

// WorkflowRunQuestionWaitLabel 返回问题等待时长的有界展示。
func WorkflowRunQuestionWaitLabel(question WorkflowRunPendingQuestion) string {
	if question.AskedAt == nil || *question.AskedAt <= 0 {
		return ""
	}
	return "等待 " + strconv.FormatInt(*question.AskedAt, 10)
}
