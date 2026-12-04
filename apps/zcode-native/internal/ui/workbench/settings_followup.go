package workbench

import (
	"context"
	"fmt"
	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

type settingsFollowupSync struct {
	mode            contracts.FollowupMode
	epoch           string
	revision        int64
	pending         bool
	settledRevision int64
}
type settingsFollowupResult struct {
	key      string
	mode     contracts.FollowupMode
	epoch    string
	revision int64
	notice   string
}

func (v *View) syncSettingsFollowup() {
	v.drainSettingsFollowupResults()
	if v.deps.Layout == nil || v.deps.Commands == nil {
		return
	}
	projection := v.projection()
	var visit func(*contracts.PaneLayoutNode)
	visit = func(node *contracts.PaneLayoutNode) {
		if node == nil {
			return
		}
		if node.Type != contracts.PaneNodeLeaf {
			visit(node.First)
			visit(node.Second)
			return
		}
		info := projection.info(node.PaneID)
		if info.Session == "" {
			return
		}
		if scope, ok := v.draftScopeFor(node.PaneID, info.Session); ok {
			v.syncSettingsFollowupTarget(v.targetFor(scope))
		}
	}
	visit(projection.root)
}
func (v *View) syncSettingsFollowupTarget(target contracts.AttachmentTarget) {
	if v.deps.Settings == nil || v.deps.Commands == nil || !v.settingsSnapshot().Loaded || target.SessionID == "" {
		return
	}
	snapshot, ok := v.deps.Commands.SessionState(target.SessionID)
	if !ok || snapshot.LogEpoch == "" || snapshot.FollowupMode == "" {
		return
	}
	mode := contracts.FollowupMode(v.settingsSnapshot().Settings.ZcodeInteractionBehavior)
	if !contracts.IsValidFollowupMode(mode) || snapshot.FollowupMode == mode {
		return
	}
	key := fmt.Sprintf("%s\x00%s\x00%s", contracts.WorkspaceScope{WorkspacePath: target.WorkspacePath, WorkspaceIdentity: target.WorkspaceIdentity}.Key(), target.RemoteSessionID, target.SessionID)
	s := &v.state.settings
	if s.followup == nil {
		s.followup = map[string]settingsFollowupSync{}
	}
	previous, exists := s.followup[key]
	// ACK 可推进 CAS revision，但不代表已收到新的 followup 投影；不能把 ACK-only 当重试事件。
	if exists && previous.mode == mode && previous.epoch == snapshot.LogEpoch && (previous.pending || previous.revision == snapshot.Revision || previous.settledRevision == snapshot.Revision) {
		return
	}
	s.followup[key] = settingsFollowupSync{mode: mode, epoch: snapshot.LogEpoch, revision: snapshot.Revision, pending: true}
	results := s.followupResults
	if results == nil {
		results = make(chan settingsFollowupResult, 64)
		s.followupResults = results
	}
	commands := v.deps.Commands
	go func() {
		outcome, err := commands.SetFollowupMode(context.Background(), target, mode)
		notice := ""
		if err != nil {
			notice = "followup 同步失败：" + err.Error()
		} else if outcome.Status != app.SubmitAccepted && outcome.Status != app.SubmitNoop {
			notice = "followup 同步未完成：" + firstNonEmptyUI(outcome.Message, outcome.ReasonCode)
		}
		revision := snapshot.Revision
		if latest, ok := commands.SessionState(target.SessionID); ok && latest.LogEpoch == snapshot.LogEpoch {
			revision = latest.Revision
		}
		results <- settingsFollowupResult{key: key, mode: mode, epoch: snapshot.LogEpoch, revision: revision, notice: notice}
		v.redraw()
	}()
}
func (v *View) drainSettingsFollowupResults() {
	s := &v.state.settings
	for {
		select {
		case result := <-s.followupResults:
			current, ok := s.followup[result.key]
			if !ok || current.mode != result.mode || current.epoch != result.epoch {
				continue
			}
			current.pending = false
			current.settledRevision = result.revision
			s.followup[result.key] = current
			if result.notice != "" {
				select {
				case v.state.command.notices <- result.notice:
				default:
				}
			}
		default:
			return
		}
	}
}
