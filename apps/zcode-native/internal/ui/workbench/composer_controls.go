package workbench

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND20 composer 控制簇：模型/思考、模式/Plan、followup 与停止。
//
// 模型、思考、模式、Plan 只写草稿（下一次提交意图）；followupMode 是会话设置，
// 走 setFollowupMode CAS。两者不共用状态。

// ensureDraftIntent 在草稿尚未表达意图时，用当前会话配置做一次播种。
// 一旦用户选择过（Mode 或 ModelSelection 非空），不再用运行中配置覆盖。
func (v *View) ensureDraftIntent(scope contracts.DraftScope) {
	if v.deps.Drafts == nil || v.deps.Commands == nil || scope.IsRoot() {
		return
	}
	config, ok := v.deps.Commands.SessionConfig(scope.ScopeID())
	if !ok {
		return
	}
	draft, _, _ := v.deps.Drafts.SnapshotWithRevision(scope)
	if draft.Mode != "" || draft.ModelSelection != nil {
		return
	}
	selection := config.EffectiveSelection()
	v.deps.Drafts.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		if draft.Mode == "" {
			mode := config.Mode
			// auto 是 runtime 内部状态，不是用户可提交模式；草稿默认 build。
			if mode == "" || mode == "auto" {
				mode = string(contracts.ComposerModeBuild)
			}
			draft.Mode = contracts.ComposerMode(mode)
		}
		if draft.ModelSelection == nil && selection != nil {
			value := contracts.DraftModelSelection{
				ProviderID: selection.ProviderID, ModelID: selection.ModelID,
			}
			if selection.Options != nil {
				value.ReasoningLevel = selection.Options.ReasoningLevel
			}
			draft.ModelSelection = &value
		}
		if config.PlanEnabled != nil && draft.Mode != "" {
			draft.PlanEnabled = *config.PlanEnabled
		}
		return draft
	})
}

// intentFor 冻结下一次提交意图：草稿优先，缺失时回退会话有效配置。
func (v *View) intentFor(scope contracts.DraftScope, draft contracts.ComposerDraft) (contracts.SubmissionIntent, error) {
	var selection *contracts.CommandModelSelection
	if draft.ModelSelection != nil {
		value := contracts.CommandModelSelection{
			ProviderID: draft.ModelSelection.ProviderID, ModelID: draft.ModelSelection.ModelID,
		}
		if level := strings.TrimSpace(draft.ModelSelection.ReasoningLevel); level != "" {
			value.Options = &contracts.CommandSelectionOptions{ReasoningLevel: level}
		}
		if value.Validate() == nil {
			selection = &value
		}
	}
	mode := string(draft.Mode)
	planEnabled := draft.PlanEnabled
	if selection == nil && v.deps.Commands != nil && !scope.IsRoot() {
		if config, ok := v.deps.Commands.SessionConfig(scope.ScopeID()); ok {
			selection = config.EffectiveSelection()
		}
	}
	// 草稿尚未表达模式时沿用会话配置；模式一旦由用户选择就不再回读。
	if mode == "" && v.deps.Commands != nil && !scope.IsRoot() {
		if config, ok := v.deps.Commands.SessionConfig(scope.ScopeID()); ok {
			mode = config.Mode
			if config.PlanEnabled != nil {
				planEnabled = *config.PlanEnabled
			}
		}
	}
	if selection == nil {
		return contracts.SubmissionIntent{}, fmt.Errorf("尚未绑定模型；请在会话配置或草稿中填写 provider/model")
	}
	if mode == "" {
		mode = string(contracts.ComposerModeBuild)
	}
	if mode == "auto" {
		mode = string(contracts.ComposerModeBuild)
	}
	return contracts.NewSubmissionIntent(*selection, mode, planEnabled)
}

func (v *View) composerControls(c *ui.Context, palette theme.Palette, paneID string, scope contracts.DraftScope, sessionID string) {
	if v.deps.Drafts == nil || v.deps.Commands == nil {
		return
	}
	v.ensureDraftIntent(scope)
	draft, _, _ := v.deps.Drafts.SnapshotWithRevision(scope)
	var config contracts.SessionConfig
	hasConfig := false
	if !scope.IsRoot() {
		config, hasConfig = v.deps.Commands.SessionConfig(sessionID)
	}
	provider := ""
	modelID := ""
	thought := ""
	if draft.ModelSelection != nil {
		provider = draft.ModelSelection.ProviderID
		modelID = draft.ModelSelection.ModelID
		thought = draft.ModelSelection.ReasoningLevel
	} else if hasConfig {
		provider = config.Provider
		modelID = config.Model
		thought = config.Thought
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		v.hint(c, palette, "模型")
		ui.Column(c).Width(110).Children(func() {
			controls.TextInput(c, &provider, controls.InputOptions{
				Label: "provider", ParentRadius: tokens.RadiusLG, Palette: &palette,
			})
		})
		ui.Column(c).Width(140).Children(func() {
			controls.TextInput(c, &modelID, controls.InputOptions{
				Label: "model", ParentRadius: tokens.RadiusLG, Palette: &palette,
			})
		})
		levels := append([]string(nil), config.ThoughtLevels...)
		if len(levels) > 0 {
			selected := thought
			ui.Column(c).Width(120).Children(func() {
				controls.Select(c, &selected, levels, controls.SelectOptions{
					Label: "思考", ParentRadius: tokens.RadiusLG, Palette: &palette,
				})
			})
			thought = selected
		} else {
			ui.Column(c).Width(110).Children(func() {
				controls.TextInput(c, &thought, controls.InputOptions{
					Label: "思考", ParentRadius: tokens.RadiusLG, Palette: &palette,
				})
			})
		}
		ui.Column(c).Fill()
	})
	v.updateDraftModel(scope, draft, provider, modelID, thought)

	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		mode := string(draft.Mode)
		if mode == "" {
			mode = string(contracts.ComposerModeBuild)
		}
		displayMode := mode
		if displayMode == string(contracts.ComposerModePlan) || displayMode == "auto" {
			displayMode = string(contracts.ComposerModeBuild)
		}
		beforeMode := displayMode
		controls.Select(c, &displayMode, []string{
			string(contracts.ComposerModeBuild), string(contracts.ComposerModeEdit), string(contracts.ComposerModeYolo),
		}, controls.SelectOptions{Label: "模式", ParentRadius: tokens.RadiusLG, Palette: &palette})
		if displayMode != beforeMode && displayMode != mode {
			v.updateDraft(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
				draft.Mode = contracts.ComposerMode(displayMode)
				return draft
			})
		}
		plan := draft.PlanEnabled || mode == string(contracts.ComposerModePlan)
		beforePlan := plan
		controls.Toggle(c, &plan, controls.ToggleOptions{
			Label: "Plan", ParentRadius: tokens.RadiusLG,
		})
		if plan != beforePlan {
			v.updateDraft(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
				draft.PlanEnabled = plan
				if draft.Mode == "" || draft.Mode == contracts.ComposerModePlan {
					draft.Mode = contracts.ComposerModeBuild
				}
				return draft
			})
		}
		if hasConfig && config.FollowupMode != "" {
			followup := string(config.FollowupMode)
			beforeFollowup := followup
			controls.Select(c, &followup, []string{
				string(contracts.FollowupQueue), string(contracts.FollowupGuide),
			}, controls.SelectOptions{Label: "followup", ParentRadius: tokens.RadiusLG, Palette: &palette})
			if followup != beforeFollowup {
				v.switchFollowupMode(scope, contracts.FollowupMode(followup))
			}
		}
		ui.Column(c).Fill()
		if v.canStop(sessionID) {
			if controls.Button(c, controls.ButtonOptions{
				Label: "停止", Name: "停止当前执行", Variant: controls.ButtonSecondary,
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.stopSession(paneID, scope)
			}
		}
	})
}

func (v *View) updateDraft(stateScope contracts.DraftScope, mutate func(contracts.ComposerDraft) contracts.ComposerDraft) {
	v.deps.Drafts.Update(stateScope, mutate)
}

func (v *View) updateDraftModel(stateScope contracts.DraftScope, draft contracts.ComposerDraft, provider, modelID, thought string) {
	provider = strings.TrimSpace(provider)
	modelID = strings.TrimSpace(modelID)
	thought = strings.TrimSpace(thought)
	current := contracts.DraftModelSelection{}
	if draft.ModelSelection != nil {
		current = *draft.ModelSelection
	}
	if provider == current.ProviderID && modelID == current.ModelID &&
		thought == current.ReasoningLevel {
		return
	}
	v.updateDraft(stateScope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		if provider == "" || modelID == "" {
			draft.ModelSelection = nil
			return draft
		}
		draft.ModelSelection = &contracts.DraftModelSelection{
			ProviderID: provider, ModelID: modelID, ReasoningLevel: thought,
		}
		return draft
	})
}

func (v *View) switchFollowupMode(scope contracts.DraftScope, mode contracts.FollowupMode) {
	if v.deps.Commands == nil {
		return
	}
	target := v.targetFor(scope)
	v.state.command.hint = "正在切换 followup…"
	go func() {
		outcome, err := v.deps.Commands.SetFollowupMode(context.Background(), target, mode)
		switch {
		case err != nil:
			v.state.command.hint = "followup 切换失败：" + err.Error()
		case outcome.Status == app.SubmitAccepted || outcome.Status == app.SubmitNoop:
			v.state.command.hint = ""
		default:
			detail := outcome.Message
			if detail == "" {
				detail = outcome.ReasonCode
			}
			v.state.command.hint = "followup 切换被拒绝：" + detail
		}
		v.redraw()
	}()
}

func (v *View) stopSession(paneID string, scope contracts.DraftScope) {
	if v.deps.Commands == nil {
		return
	}
	target := v.targetFor(scope)
	v.state.command.hint = "正在停止…"
	go func() {
		outcome, err := v.deps.Commands.Stop(context.Background(), target)
		switch {
		case err != nil:
			v.state.command.hint = "停止失败：" + err.Error()
		case outcome.Status == app.SubmitAccepted:
			v.state.command.hint = "已发送停止"
		case outcome.Status == app.SubmitNoop:
			v.state.command.hint = "当前没有可停止的执行"
		default:
			detail := outcome.Message
			if detail == "" {
				detail = outcome.ReasonCode
			}
			v.state.command.hint = "停止被拒绝：" + detail
		}
		v.redraw()
	}()
}
