package contracts

// CloneWorkflowRunsState 深拷贝投影，避免 UI 读取与帧归并竞争。
func CloneWorkflowRunsState(state *WorkflowRunsState) *WorkflowRunsState {
	if state == nil {
		return nil
	}
	clone := &WorkflowRunsState{Revision: state.Revision, Runs: make([]WorkflowRunState, len(state.Runs))}
	for index, run := range state.Runs {
		copied := run
		copied.Actors = append([]WorkflowRunActor(nil), run.Actors...)
		copied.Nodes = make([]WorkflowRunNode, len(run.Nodes))
		for i, node := range run.Nodes {
			copied.Nodes[i] = node
			if node.ActorOrdinal != nil {
				value := *node.ActorOrdinal
				copied.Nodes[i].ActorOrdinal = &value
			}
			if node.LastTool != nil {
				lastTool := *node.LastTool
				copied.Nodes[i].LastTool = &lastTool
			}
		}
		copied.Reports = append([]WorkflowRunReport(nil), run.Reports...)
		copied.PendingQuestions = make([]WorkflowRunPendingQuestion, len(run.PendingQuestions))
		for i, question := range run.PendingQuestions {
			copied.PendingQuestions[i] = question
			if question.ActorOrdinal != nil {
				value := *question.ActorOrdinal
				copied.PendingQuestions[i].ActorOrdinal = &value
			}
			if question.AskedAt != nil {
				value := *question.AskedAt
				copied.PendingQuestions[i].AskedAt = &value
			}
		}
		if run.Concurrency != nil {
			concurrency := *run.Concurrency
			if run.Concurrency.Limit != nil {
				value := *run.Concurrency.Limit
				concurrency.Limit = &value
			}
			copied.Concurrency = &concurrency
		}
		if run.ConcurrencyCeiling != nil {
			value := *run.ConcurrencyCeiling
			copied.ConcurrencyCeiling = &value
		}
		copied.Artifacts = make([]WorkflowRunArtifactSummary, len(run.Artifacts))
		for i, artifact := range run.Artifacts {
			copied.Artifacts[i] = artifact
			if artifact.Bytes != nil {
				value := *artifact.Bytes
				copied.Artifacts[i].Bytes = &value
			}
			if artifact.ItemCount != nil {
				value := *artifact.ItemCount
				copied.Artifacts[i].ItemCount = &value
			}
		}
		copied.Phases = append([]WorkflowRunPhase(nil), run.Phases...)
		copied.PhaseNames = append([]string(nil), run.PhaseNames...)
		copied.PhaseAlongside = make([][]int64, len(run.PhaseAlongside))
		for i, alongside := range run.PhaseAlongside {
			copied.PhaseAlongside[i] = append([]int64(nil), alongside...)
		}
		copied.UnlistedByPhase = append([]WorkflowRunUnlistedPhase(nil), run.UnlistedByPhase...)
		clone.Runs[index] = copied
	}
	return clone
}
