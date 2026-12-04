package workbench

import (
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

func (v *View) providerModels(c *ui.Context, p theme.Palette, snapshot app.ProviderSettingsSnapshot, provider contracts.ModelProvider, s *providerSettingsUIState) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Column(c).Fill().Children(func() {
			v.settingsLabel(c, p, v.settingsText("模型列表", "Model list"), tokens.UIFontBase)
		})
		if v.settingsButton(c, p, v.settingsText("添加模型", "Add model"), "model-add:"+provider.ProviderID, snapshot.Saving) {
			v.openProviderModelEditor(snapshot, provider, nil)
		}
	})
	if len(provider.Models) == 0 {
		v.settingsLabel(c, p, v.settingsText("当前没有配置模型，添加模型后可在聊天中使用。", "No models are configured. Add a model to use it in chat."), tokens.UIFontSM)
		return
	}
	for _, model := range provider.Models {
		v.providerModelRow(c, p, snapshot, provider, model, s)
	}
}

func (v *View) providerModelRow(c *ui.Context, p theme.Palette, snapshot app.ProviderSettingsSnapshot, provider contracts.ModelProvider, model contracts.ModelProviderModel, s *providerSettingsUIState) {
	test := snapshot.Tests[app.ProviderTestKey(provider.ProviderID, model.ModelID)]
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Column(c).Fill().Gap(float32(tokens.Space1)).Children(func() {
				ui.Text(c, model.ModelID).FontSize(float32(v.uiFontSize(tokens.UIFontBase))).TextColor(p.MustColor(tokens.ColorForeground))
				badges := []string{}
				if model.ContextWindow() > 0 {
					badges = append(badges, fmt.Sprintf("%s %d", v.settingsText("上下文", "Context"), model.ContextWindow()))
				}
				if model.SupportsImage() {
					badges = append(badges, v.settingsText("图像", "Image"))
				}
				if !model.Builtin {
					badges = append(badges, v.settingsText("个人模型", "Personal"))
				}
				badges = append(badges, v.modelStatusText(model))
				ui.Text(c, strings.Join(badges, " · ")).FontSize(float32(v.uiFontSize(tokens.UIFontXS))).TextColor(p.MustColor(tokens.ColorForegroundSubtle))
			})
			enabled := model.Enabled
			controls.Toggle(c, &enabled, controls.ToggleOptions{
				Label: v.settingsText("启用模型", "Enable model"), Disabled: snapshot.Saving, ParentRadius: tokens.RadiusLG,
			})
			if enabled != model.Enabled && !snapshot.Saving {
				v.deps.ModelProvider.SetModelEnabled(provider.ProviderID, model.ModelID, enabled)
			}
			if test.Testing {
				if controls.Button(c, controls.ButtonOptions{
					Label: v.settingsText("取消测试", "Cancel test"), Name: "model:test:" + provider.ProviderID + ":" + model.ModelID,
					Variant: controls.ButtonSecondary, ParentRadius: tokens.RadiusLG, Palette: &p,
				}) {
					v.deps.ModelProvider.CancelConnectivity(provider.ProviderID, model.ModelID)
				}
			} else if controls.Button(c, controls.ButtonOptions{
				Label: v.settingsText("测试", "Test"), Name: "model:test:" + provider.ProviderID + ":" + model.ModelID,
				Variant: controls.ButtonSecondary, Tooltip: v.settingsText("测试模型连接", "Test model connectivity"),
				Disabled:     snapshot.Saving || !provider.Enabled,
				ParentRadius: tokens.RadiusLG, Palette: &p,
			}) {
				v.requestProviderTest(provider, model)
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: v.settingsText("编辑", "Edit"), Name: "model:edit:" + provider.ProviderID + ":" + model.ModelID,
				Variant: controls.ButtonSecondary, Disabled: snapshot.Saving, ParentRadius: tokens.RadiusLG, Palette: &p,
			}) {
				v.openProviderModelEditor(snapshot, provider, &model)
			}
			if !model.Builtin {
				if controls.Button(c, controls.ButtonOptions{
					Label: v.settingsText("删除", "Delete"), Name: "model:delete:" + provider.ProviderID + ":" + model.ModelID,
					Variant: controls.ButtonDestructive, Disabled: snapshot.Saving, ParentRadius: tokens.RadiusLG, Palette: &p,
				}) {
					v.deps.ModelProvider.DeleteModel(provider.ProviderID, model.ModelID)
				}
			}
		})
		if !model.Enabled {
			v.settingsLabel(c, p, v.settingsText("模型已禁用，不能用于发送。", "The model is disabled and cannot be used for sending."), tokens.UIFontSM)
		} else if !model.Executable {
			message := v.settingsText("模型配置不完整或不可执行。", "The model configuration is incomplete or unavailable.")
			if len(model.Issues) > 0 && model.Issues[0].Message != "" {
				message = model.Issues[0].Message
			}
			ui.Text(c, message).FontSize(float32(v.uiFontSize(tokens.UIFontSM))).TextColor(p.MustColor(tokens.ColorDestructive))
		}
		if test.Testing {
			v.settingsLabel(c, p, v.settingsText("正在测试连接…", "Testing connectivity…"), tokens.UIFontSM)
		} else if test.Message != "" {
			role := tokens.ColorForegroundSubtle
			if test.Success {
				role = tokens.ColorSuccess
			} else if !test.Cancelled {
				role = tokens.ColorDestructive
			}
			ui.Text(c, test.Message).FontSize(float32(v.uiFontSize(tokens.UIFontSM))).TextColor(p.MustColor(role))
		}
	})
}

func (v *View) modelStatusText(model contracts.ModelProviderModel) string {
	if !model.Enabled {
		return v.settingsText("已禁用", "Disabled")
	}
	if !model.Executable {
		return v.settingsText("不可用", "Unavailable")
	}
	if !model.Selectable {
		return v.settingsText("不可选择", "Not selectable")
	}
	return v.settingsText("可用", "Ready")
}

func (v *View) openProviderModelEditor(snapshot app.ProviderSettingsSnapshot, provider contracts.ModelProvider, model *contracts.ModelProviderModel) {
	editor := &providerModelEditor{providerID: provider.ProviderID, smart: true, enabled: true}
	if model == nil {
		editor.inherited = nil
	} else {
		editor.originalModelID = model.ModelID
		editor.modelID = model.ModelID
		editor.builtin = model.Builtin
		editor.smart = model.IsRecommended()
		editor.enabled = model.Enabled
		editor.applyModelConfig(model.EffectiveConfig)
		inherited := model.EffectiveBuiltinConfig.Clone()
		editor.inherited = &inherited
		if model.IsRecommended() && model.PersonalExactConfig != nil {
			personal := model.PersonalExactConfig.Clone()
			editor.personalExact = &personal
		}
	}
	v.state.settings.providers.editor = editor
}

func (e *providerModelEditor) applyModelConfig(config contracts.ModelConfig) {
	e.contextWindow = ""
	e.maxOutput = ""
	e.inputImage = false
	e.inputVideo = false
	e.inputPDF = false
	e.jsonSchema = false
	e.nativeWebSearch = false
	e.midSystem = false
	e.reasoningLevels = ""
	e.reasoningMap = ""
	if config.Properties != nil {
		if config.Properties.ContextWindow != nil {
			e.contextWindow = strconv.Itoa(*config.Properties.ContextWindow)
		}
		if config.Properties.InputFormat != nil {
			e.inputImage = boolValue(config.Properties.InputFormat.SupportsImage)
			e.inputVideo = boolValue(config.Properties.InputFormat.SupportsVideo)
			e.inputPDF = boolValue(config.Properties.InputFormat.SupportsPDF)
		}
		e.jsonSchema = boolValue(config.Properties.SupportsJSONSchemaOutput)
		e.nativeWebSearch = boolValue(config.Properties.SupportsNativeWebSearch)
		e.midSystem = boolValue(config.Properties.SupportsMidConversationSystem)
	}
	if config.OptionSpecs != nil && config.OptionSpecs.ReasoningLevel != nil {
		e.reasoningLevels = strings.Join(config.OptionSpecs.ReasoningLevel.Values, ", ")
		if config.OptionSpecs.ReasoningLevel.Map != nil {
			e.reasoningMap = *config.OptionSpecs.ReasoningLevel.Map
		}
	}
	if config.OptionSpecs != nil && config.OptionSpecs.MaxOutputTokens != nil && config.OptionSpecs.MaxOutputTokens.Max != nil {
		e.maxOutput = strconv.Itoa(*config.OptionSpecs.MaxOutputTokens.Max)
	}
}

func (e *providerModelEditor) materializeInherited() {
	if e.inherited == nil {
		return
	}
	if e.contextWindow == "" && e.inherited.Properties != nil && e.inherited.Properties.ContextWindow != nil {
		e.contextWindow = strconv.Itoa(*e.inherited.Properties.ContextWindow)
	}
	if e.inherited.Properties != nil {
		if e.inherited.Properties.InputFormat != nil {
			e.inputImage = boolValue(e.inherited.Properties.InputFormat.SupportsImage)
			e.inputVideo = boolValue(e.inherited.Properties.InputFormat.SupportsVideo)
			e.inputPDF = boolValue(e.inherited.Properties.InputFormat.SupportsPDF)
		}
		e.jsonSchema = boolValue(e.inherited.Properties.SupportsJSONSchemaOutput)
		e.nativeWebSearch = boolValue(e.inherited.Properties.SupportsNativeWebSearch)
		e.midSystem = boolValue(e.inherited.Properties.SupportsMidConversationSystem)
	}
	if e.reasoningLevels == "" && e.inherited.OptionSpecs != nil && e.inherited.OptionSpecs.ReasoningLevel != nil {
		e.reasoningLevels = strings.Join(e.inherited.OptionSpecs.ReasoningLevel.Values, ", ")
	}
	if e.reasoningMap == "" && e.inherited.OptionSpecs != nil && e.inherited.OptionSpecs.ReasoningLevel != nil && e.inherited.OptionSpecs.ReasoningLevel.Map != nil {
		e.reasoningMap = *e.inherited.OptionSpecs.ReasoningLevel.Map
	}
	if e.maxOutput == "" && e.inherited.OptionSpecs != nil && e.inherited.OptionSpecs.MaxOutputTokens != nil && e.inherited.OptionSpecs.MaxOutputTokens.Max != nil {
		e.maxOutput = strconv.Itoa(*e.inherited.OptionSpecs.MaxOutputTokens.Max)
	}
}

func (v *View) providerDialogs(c *ui.Context, p theme.Palette, snapshot app.ProviderSettingsSnapshot) {
	s := &v.state.settings.providers
	if s.deleteTarget != "" {
		name := s.deleteTarget
		if provider, ok := snapshot.View.Provider(s.deleteTarget); ok {
			name = provider.Label()
		}
		open := true
		controls.Dialog(c, controls.DialogOptions{Open: &open, Title: v.settingsText("删除供应商", "Delete provider"), Palette: &p}, func() {
			v.settingsLabel(c, p, v.settingsText("删除后将移除这条自定义供应商配置，无法自动恢复。", "Deleting removes this custom provider configuration; it cannot be restored automatically.")+" "+name, tokens.UIFontBase)
			ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
				if v.settingsButton(c, p, v.settingsText("确认删除", "Delete provider"), "provider-delete-confirm", snapshot.Saving) {
					if v.deps.ModelProvider.DeleteProvider(s.deleteTarget) {
						delete(v.state.settings.providers.drafts, s.deleteTarget)
						s.deleteTarget = ""
					}
				}
				if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "provider-delete-cancel", snapshot.Saving) {
					s.deleteTarget = ""
				}
			})
		})
	}
	if s.editor != nil {
		v.providerModelEditorDialog(c, p, snapshot, s.editor)
	}
}

func (v *View) providerModelEditorDialog(c *ui.Context, p theme.Palette, snapshot app.ProviderSettingsSnapshot, editor *providerModelEditor) {
	title := v.settingsText("编辑模型配置", "Edit model configuration")
	adding := editor.originalModelID == ""
	if adding {
		title = v.settingsText("添加模型", "Add model")
	}
	open := true
	controls.Dialog(c, controls.DialogOptions{Open: &open, Title: title, Palette: &p}, func() {
		ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			v.settingsLabel(c, p, v.settingsText("模型 ID", "Model ID"), tokens.UIFontSM)
			controls.TextInput(c, &editor.modelID, controls.InputOptions{
				Label: "model:editor:id", ReadOnly: !adding && editor.builtin, ParentRadius: tokens.RadiusLG, Palette: &p,
			})
			smart := editor.smart
			controls.Toggle(c, &smart, controls.ToggleOptions{
				Label: v.settingsText("智能配置", "Smart configuration"), Disabled: adding || snapshot.Saving, ParentRadius: tokens.RadiusLG,
			})
			if smart != editor.smart {
				editor.smart = smart
				if !smart {
					editor.materializeInherited()
				}
			}
			if editor.smart {
				v.settingsLabel(c, p, v.settingsText("跟随内置/智能配置；保存后可在编辑器中关闭智能配置以修改固定参数。", "Follows the built-in/smart configuration. Disable smart configuration after saving to edit fixed parameters."), tokens.UIFontSM)
				v.settingsLabel(c, p, v.modelConfigSummary(editor.inherited), tokens.UIFontSM)
			} else {
				v.providerModelFixedFields(c, p, editor, snapshot.Saving)
			}
			if editor.error != "" {
				ui.Text(c, editor.error).FontSize(float32(v.uiFontSize(tokens.UIFontSM))).TextColor(p.MustColor(tokens.ColorDestructive))
			}
			ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
				if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "model-editor-cancel", snapshot.Saving) {
					v.state.settings.providers.editor = nil
				}
				if v.settingsButton(c, p, v.settingsText("保存", "Save"), "model-editor-save", snapshot.Saving) {
					v.submitProviderModelEditor(snapshot, editor)
				}
			})
		})
	})
}

func (v *View) providerModelFixedFields(c *ui.Context, p theme.Palette, editor *providerModelEditor, disabled bool) {
	controls.TextInput(c, &editor.contextWindow, controls.InputOptions{
		Label: "model:editor:contextWindow", Placeholder: v.settingsText("上下文窗口", "Context window"),
		ReadOnly: disabled, ParentRadius: tokens.RadiusLG, Palette: &p,
	})
	controls.TextInput(c, &editor.maxOutput, controls.InputOptions{
		Label: "model:editor:maxOutputTokens", Placeholder: v.settingsText("最大输出 Token", "Max output tokens"),
		ReadOnly: disabled, ParentRadius: tokens.RadiusLG, Palette: &p,
	})
	v.settingsLabel(c, p, v.settingsText("输入类型", "Input types"), tokens.UIFontSM)
	ui.Checkbox(c, &editor.inputImage, v.settingsText("图像", "Image")).Disabled(disabled)
	ui.Checkbox(c, &editor.inputVideo, v.settingsText("视频", "Video")).Disabled(disabled)
	ui.Checkbox(c, &editor.inputPDF, "PDF").Disabled(disabled)
	v.settingsLabel(c, p, v.settingsText("模型能力", "Model capabilities"), tokens.UIFontSM)
	ui.Checkbox(c, &editor.jsonSchema, v.settingsText("结构化输出", "Structured output")).Disabled(disabled)
	ui.Checkbox(c, &editor.nativeWebSearch, v.settingsText("原生联网搜索", "Native web search")).Disabled(disabled)
	ui.Checkbox(c, &editor.midSystem, v.settingsText("对话中系统消息", "Mid-conversation system message")).Disabled(disabled)
	controls.TextInput(c, &editor.reasoningLevels, controls.InputOptions{
		Label: "model:editor:reasoningLevels", Placeholder: "low, medium, high",
		ReadOnly: disabled, ParentRadius: tokens.RadiusLG, Palette: &p,
	})
	controls.TextInput(c, &editor.reasoningMap, controls.InputOptions{
		Label: "model:editor:reasoningMap", Placeholder: `{"reasoning_effort": reasoningLevel}`,
		ReadOnly: disabled, ParentRadius: tokens.RadiusLG, Palette: &p,
	})
}

func (v *View) submitProviderModelEditor(snapshot app.ProviderSettingsSnapshot, editor *providerModelEditor) {
	s := &v.state.settings.providers
	modelID := strings.TrimSpace(editor.modelID)
	if modelID == "" {
		editor.error = v.settingsText("模型 ID 不能为空。", "Model ID cannot be empty.")
		return
	}
	input := contracts.ProviderModelConfigInput{Manual: false, Enabled: boolPointer(editor.enabled)}
	useRecommended := true
	if !editor.smart {
		contextWindow, ok := positiveInt(editor.contextWindow)
		if !ok {
			editor.error = v.settingsText("上下文窗口必须为正整数。", "Context window must be a positive integer.")
			return
		}
		maxOutput, ok := positiveInt(editor.maxOutput)
		if !ok {
			editor.error = v.settingsText("最大输出 Token 必须为正整数。", "Max output tokens must be a positive integer.")
			return
		}
		levels := splitReasoningLevels(editor.reasoningLevels)
		if len(levels) == 0 {
			editor.error = v.settingsText("推理等级不能为空。", "Reasoning levels cannot be empty.")
			return
		}
		reasoningMap := strings.TrimSpace(editor.reasoningMap)
		if reasoningMap == "" {
			editor.error = v.settingsText("推理参数映射不能为空。", "Reasoning mapping cannot be empty.")
			return
		}
		input = contracts.ProviderModelConfigInput{
			Manual: true, Enabled: boolPointer(editor.enabled),
			ContextWindow: &contextWindow, MaxOutputTokens: &maxOutput,
			InputImage: boolPointer(editor.inputImage), InputVideo: boolPointer(editor.inputVideo), InputPDF: boolPointer(editor.inputPDF),
			SupportsJSONSchemaOutput: boolPointer(editor.jsonSchema), SupportsNativeWebSearch: boolPointer(editor.nativeWebSearch),
			SupportsMidConversationSystem: boolPointer(editor.midSystem),
			ReasoningLevels:               levels, ReasoningMap: &reasoningMap,
		}
		useRecommended = false
	}
	var accepted bool
	if editor.originalModelID == "" {
		accepted = v.deps.ModelProvider.AddModel(contracts.ProviderAddModelRequest{
			ProviderID: editor.providerID, ModelID: modelID, UseRecommended: useRecommended, Config: input,
		})
	} else {
		accepted = v.deps.ModelProvider.SaveModelDraft(contracts.ProviderModelDraftRequest{
			ProviderID: editor.providerID, OriginalModelID: editor.originalModelID, ModelID: modelID,
			UseRecommended: useRecommended, BasedOnRevision: snapshot.View.Revision, Config: input,
			PersonalBase: editor.personalExact,
		})
	}
	if !accepted {
		editor.error = v.settingsText("未接受保存，请稍后重试。", "Save was not accepted; retry shortly.")
		return
	}
	editor.error = ""
	editor.submitted = true
	editor.submittedRev = snapshot.View.Revision
	s.notice = ""
}

func (v *View) reconcileProviderModelEditor(snapshot app.ProviderSettingsSnapshot) {
	s := &v.state.settings.providers
	editor := s.editor
	if editor == nil || !editor.submitted || snapshot.Saving {
		return
	}
	if snapshot.OperationError != "" {
		editor.error = snapshot.OperationError
		editor.submitted = false
		return
	}
	if snapshot.View.Revision <= editor.submittedRev {
		return
	}
	s.editor = nil
	s.notice = v.settingsText("模型配置已保存。", "Model configuration saved.")
}
