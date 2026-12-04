package workbench

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND30 配置修订：子代理模型与并发上限的三态提交。
//
// 空模型 = 回到会话默认模型（显式 null）；空并发 = 回到本机上限（显式 null）。
// 未改动的字段省略，避免把“没动”写成一次修订。

func (v *View) workflowRunSettingsForm(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	sessionID string, live *contracts.WorkflowRunState) {
	if live == nil || v.deps.Commands == nil {
		v.hint(c, palette, "实时 run 不可用，配置修订需要实时状态。")
		return
	}
	settings := v.workflowSettingsState(tab.ID, live)
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).
		Padding(float32(tokens.Space2)).Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorSurface)).Children(func() {
		v.hint(c, palette, "子代理模型（留空 = 会话默认）")
		controls.TextInput(c, &settings.model, controls.InputOptions{
			Label: "子代理模型", Placeholder: "provider/model", ParentRadius: tokens.RadiusMD,
			Palette: &palette,
		})
		ceiling := ""
		if live.ConcurrencyCeiling != nil {
			ceiling = strconv.FormatInt(*live.ConcurrencyCeiling, 10)
		} else if live.Concurrency != nil && live.Concurrency.Ceiling > 0 {
			ceiling = strconv.FormatInt(live.Concurrency.Ceiling, 10)
		}
		label := "并发上限（留空 = 本机上限"
		if ceiling != "" {
			label += " " + ceiling
		}
		label += "）"
		v.hint(c, palette, label)
		controls.TextInput(c, &settings.concurrency, controls.InputOptions{
			Label: "工作流并发上限", Placeholder: ceiling, ParentRadius: tokens.RadiusMD,
			Palette: &palette,
		})
		if settings.notice != "" {
			v.hint(c, palette, settings.notice)
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if controls.Button(c, controls.ButtonOptions{
				Label: "应用配置", Name: "应用工作流配置", Disabled: settings.busy,
				Variant: controls.ButtonPrimary, ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.applyWorkflowSettings(tab, sessionID, live, settings)
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "关闭", Name: "关闭工作流配置", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				settings.open = false
			}
		})
		v.hint(c, palette, "配置会以同一脚本修订出一个新 run；活动 run 不会被直接改写。")
	})
}

func (v *View) applyWorkflowSettings(tab contracts.SidePaneTab, sessionID string,
	live *contracts.WorkflowRunState, settings *workflowSettingsViewState) {
	if settings.busy {
		return
	}
	payload := contracts.AmendWorkflowRunSettingsPayload{WorkID: live.RunID}
	model := strings.TrimSpace(settings.model)
	if model != settings.initialModel {
		payload.SetSubagentModel = true
		if model != "" {
			payload.SubagentModel = &model
		}
	}
	concurrency := strings.TrimSpace(settings.concurrency)
	if concurrency != settings.initialConcurrency {
		payload.SetMaxConcurrency = true
		if concurrency != "" {
			value, err := strconv.Atoi(concurrency)
			if err != nil || value < 1 {
				settings.notice = "并发上限必须是正整数。"
				return
			}
			payload.MaxConcurrency = &value
		}
	}
	if !payload.SetSubagentModel && !payload.SetMaxConcurrency {
		settings.notice = "没有改动。"
		return
	}
	if err := payload.Validate(); err != nil {
		settings.notice = err.Error()
		return
	}
	target, ok := v.workflowTarget(sessionID)
	if !ok {
		settings.notice = "找不到该运行的 workspace。"
		return
	}
	settings.busy = true
	settings.notice = "正在提交配置…"
	v.redraw()
	go func() {
		outcome, err := v.deps.Commands.AmendWorkflowRunSettings(context.Background(), target, payload)
		settings.busy = false
		settings.notice = workflowOutcomeNotice("配置修订", outcome, err)
		if outcome.Status == app.SubmitAccepted {
			settings.initialModel = model
			settings.initialConcurrency = concurrency
			if outcome.RunID != "" && outcome.RunID != live.RunID {
				settings.notice += "，新 run " + shortID(outcome.RunID)
			}
			if outcome.SupersededRunID != "" {
				settings.notice += "（替代 " + shortID(outcome.SupersededRunID) + "）"
			}
		}
		v.redraw()
	}()
}

func (s *workflowSettingsViewState) initialValues(live *contracts.WorkflowRunState) {
	if s.initialized || live == nil {
		return
	}
	s.model = live.SubagentModel
	s.initialModel = live.SubagentModel
	if live.Concurrency != nil && live.Concurrency.Limit != nil {
		s.concurrency = fmt.Sprintf("%d", *live.Concurrency.Limit)
	}
	s.initialConcurrency = s.concurrency
	s.initialized = true
}
