package workbench

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) modelProviderSettings(c *ui.Context, p theme.Palette) {
	if v.deps.ModelProvider == nil {
		v.settingsLabel(c, p, v.settingsText("模型供应商服务不可用。", "Model provider settings are unavailable."), tokens.UIFontBase)
		return
	}
	snapshot := v.deps.ModelProvider.Snapshot()
	s := &v.state.settings.providers
	personal := s.syncSelection(snapshot.View, snapshot.LastCreatedProviderID)
	v.reconcileProviderPendingTest(snapshot)
	v.reconcileProviderModelEditor(snapshot)

	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Column(c).Fill().Children(func() {
			v.settingsLabel(c, p, v.settingsText("管理自定义模型供应商；配置后可在聊天时选择使用。", "Manage custom model providers; configured models are available in chat."), tokens.UIFontSM)
		})
		if v.settingsButton(c, p, v.settingsText("刷新", "Refresh"), "provider-refresh", snapshot.Loading || snapshot.Saving) {
			v.deps.ModelProvider.Refresh("settings:manual")
		}
		if v.settingsButton(c, p, v.settingsText("添加供应商", "Add provider"), "provider-add", snapshot.Loading || snapshot.Saving) {
			s.templatePicker = true
			s.notice = ""
		}
	})
	// 模型供应商页顶部展示 Provider 配置同步入口。状态、busy 与弹窗全部来自
	// 「同步配置」分区的同一 SyncConfigController；这里只做一次幂等补齐读取，
	// 避免另建控制器或弹窗状态。已有错误时不逐帧重试，交由用户手动刷新。
	if v.deps.SyncConfig != nil {
		syncSnapshot := v.deps.SyncConfig.Snapshot().Provider
		if !syncSnapshot.StatusLoaded && !syncSnapshot.Loading && syncSnapshot.Error == "" {
			v.deps.SyncConfig.EnsureLoaded()
		}
	}
	v.providerConfigSyncCard(c, p)
	if snapshot.Loading {
		v.settingsLabel(c, p, v.settingsText("正在加载模型供应商…", "Loading model providers…"), tokens.UIFontSM)
	}
	if snapshot.Saving {
		v.settingsLabel(c, p, v.settingsText("正在保存…", "Saving…"), tokens.UIFontSM)
	}
	for _, message := range []string{snapshot.Error, snapshot.OperationError, s.notice} {
		if message != "" {
			ui.Text(c, message).FontSize(float32(v.uiFontSize(tokens.UIFontSM))).TextColor(p.MustColor(tokens.ColorDestructive))
		}
	}
	if s.templatePicker {
		v.providerTemplatePicker(c, p, snapshot)
		v.providerDialogs(c, p, snapshot)
		return
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space3)).Children(func() {
		ui.Column(c).Width(220).Gap(float32(tokens.Space1)).Children(func() {
			if len(personal) > 0 {
				v.settingsLabel(c, p, v.settingsText("自定义供应商", "Custom providers"), tokens.UIFontSM)
			}
			for _, provider := range personal {
				v.providerNavRow(c, p, provider, s)
			}
		})
		ui.Column(c).Width(1).Background(p.MustColor(tokens.ColorBorder))
		ui.Column(c).Fill().Gap(float32(tokens.Space3)).Children(func() {
			provider, ok := snapshot.View.Provider(s.selected)
			if !ok {
				if !snapshot.Loaded && !snapshot.Loading && snapshot.Error != "" {
					v.settingsLabel(c, p, v.settingsText("无法加载模型供应商。", "Could not load model providers."), tokens.UIFontSM)
				} else if snapshot.Loaded && len(personal) == 0 {
					v.settingsLabel(c, p, v.settingsText("暂无自定义模型供应商", "No custom model providers yet"), tokens.UIFontBase)
					v.settingsLabel(c, p, v.settingsText("通过“添加供应商”创建模板供应商或自定义供应商。", "Use “Add provider” to create a template or custom provider."), tokens.UIFontSM)
				} else {
					v.settingsLabel(c, p, v.settingsText("正在加载…", "Loading…"), tokens.UIFontSM)
				}
				return
			}
			v.providerDetail(c, p, snapshot, provider, s)
		})
	})
	v.providerDialogs(c, p, snapshot)
}

func (v *View) providerNavRow(c *ui.Context, p theme.Palette, provider contracts.ModelProvider, s *providerSettingsUIState) {
	selected := s.selected == provider.ProviderID
	variant := controls.ButtonSecondary
	if selected {
		variant = controls.ButtonPrimary
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: provider.Label(), Name: "provider-nav:" + provider.ProviderID, Variant: variant,
		ParentRadius: tokens.RadiusLG, Palette: &p,
	}) {
		if !selected {
			s.selected = provider.ProviderID
			s.notice = ""
		}
	}
	status := v.providerStatusText(provider)
	role := tokens.ColorForegroundSubtle
	if provider.Enabled && !provider.Executable {
		role = tokens.ColorDestructive
	}
	ui.Text(c, "· "+status).FontSize(float32(v.uiFontSize(tokens.UIFontXS))).TextColor(p.MustColor(role))
}

func (v *View) providerStatusText(provider contracts.ModelProvider) string {
	if !provider.Enabled {
		return v.settingsText("已禁用", "Disabled")
	}
	if !provider.Executable {
		return v.settingsText("不可用", "Unavailable")
	}
	return v.settingsText("可用", "Ready")
}

func (v *View) providerDetail(c *ui.Context, p theme.Palette, snapshot app.ProviderSettingsSnapshot, provider contracts.ModelProvider, s *providerSettingsUIState) {
	draft := v.providerDraft(provider)
	dirty := providerDraftDirty(draft, provider)
	ui.Column(c).FillWidth().Gap(float32(tokens.Space3)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Column(c).Width(260).Children(func() {
				v.settingsLabel(c, p, v.settingsText("供应商名称", "Provider name"), tokens.UIFontSM)
				input := controls.TextInput(c, &draft.name, controls.InputOptions{
					Label: "provider:name:" + provider.ProviderID, ParentRadius: tokens.RadiusLG, Palette: &p,
				})
				if input.Submitted() && !snapshot.Saving {
					v.saveProviderDraft(provider, nil)
				}
			})
			enabled := provider.Enabled
			controls.Toggle(c, &enabled, controls.ToggleOptions{Label: v.settingsText("启用", "Enabled"), ParentRadius: tokens.RadiusLG})
			if enabled != provider.Enabled && !snapshot.Saving {
				v.saveProviderDraft(provider, &enabled)
			}
			ui.Column(c).Fill()
			if controls.Button(c, controls.ButtonOptions{
				Label: v.settingsText("删除供应商", "Delete provider"), Name: "provider-delete:" + provider.ProviderID,
				Variant: controls.ButtonDestructive, Disabled: snapshot.Saving, ParentRadius: tokens.RadiusLG, Palette: &p,
			}) {
				s.deleteTarget = provider.ProviderID
			}
		})
		status := v.providerStatusText(provider)
		v.settingsLabel(c, p, v.settingsText("状态：", "Status: ")+status, tokens.UIFontSM)
		if len(provider.Issues) > 0 {
			for i, issue := range provider.Issues {
				if i >= 3 {
					break
				}
				text := issue.Message
				if text == "" {
					text = issue.Code
				}
				ui.Text(c, "· "+text).FontSize(float32(v.uiFontSize(tokens.UIFontSM))).TextColor(p.MustColor(tokens.ColorDestructive))
			}
		}
		if provider.EffectiveAccessType() == "zhipu-account" {
			v.settingsLabel(c, p, v.settingsText("该供应商使用账号登录，API Key 与连接信息由账号服务管理。", "This provider uses account sign-in; API key and connection details are managed by the account service."), tokens.UIFontSM)
		} else {
			v.providerConnectionForm(c, p, snapshot, provider, draft, dirty)
		}
		v.providerModels(c, p, snapshot, provider, s)
	})
}

func (v *View) providerConnectionForm(c *ui.Context, p theme.Palette, snapshot app.ProviderSettingsSnapshot, provider contracts.ModelProvider, draft *providerFormDraft, dirty bool) {
	v.settingsLabel(c, p, v.settingsText("连接", "Connection"), tokens.UIFontBase)
	baseURLInput := controls.TextInput(c, &draft.baseURL, controls.InputOptions{
		Label: "provider:baseUrl:" + provider.ProviderID, Placeholder: "https://api.example.com/v1",
		ParentRadius: tokens.RadiusLG, Palette: &p,
	})
	if baseURLInput.Submitted() && !snapshot.Saving {
		v.saveProviderDraft(provider, nil)
	}
	ui.Column(c).Width(360).Children(func() {
		v.settingsLabel(c, p, v.settingsText("API 格式", "API format"), tokens.UIFontSM)
		choices := providerAPIChoices()
		labels := make([]string, 0, len(choices))
		byLabel := map[string]string{}
		selected := ""
		for _, choice := range choices {
			label := v.providerAPIChoiceLabel(choice)
			labels = append(labels, label)
			byLabel[label] = choice.value
			if choice.value == draft.apiType {
				selected = label
			}
		}
		if selected == "" && len(labels) > 0 {
			selected = labels[0]
		}
		controls.Select(c, &selected, labels, controls.SelectOptions{
			Label: "provider:apiType:" + provider.ProviderID, ParentRadius: tokens.RadiusLG, Palette: &p,
		})
		if value := byLabel[selected]; value != "" {
			draft.apiType = value
		}
	})
	ui.Column(c).Width(420).Children(func() {
		v.settingsLabel(c, p, "API Key", tokens.UIFontSM)
		key := controls.TextInput(c, &draft.apiKey, controls.InputOptions{
			Label: "provider:apiKey:" + provider.ProviderID, Placeholder: v.settingsText("输入 API Key", "Enter API key"),
			ParentRadius: tokens.RadiusLG, Palette: &p,
		})
		if !draft.secretShown {
			key.Password()
		}
		if key.Submitted() && !snapshot.Saving {
			v.saveProviderDraft(provider, nil)
		}
	})
	show := draft.secretShown
	controls.Toggle(c, &show, controls.ToggleOptions{Label: v.settingsText("显示 Key", "Show key"), ParentRadius: tokens.RadiusLG})
	draft.secretShown = show
	if url := providerKeyManagementURL(provider); url != "" {
		v.settingsLabel(c, p, v.settingsText("获取 API Key：", "Get API key: ")+url, tokens.UIFontSM)
	}
	ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
		if v.settingsButton(c, p, v.settingsText("保存", "Save"), "provider-save:"+provider.ProviderID, snapshot.Saving || !dirty) {
			v.saveProviderDraft(provider, nil)
		}
		if v.settingsButton(c, p, v.settingsText("撤销", "Reset"), "provider-reset:"+provider.ProviderID, snapshot.Saving || !dirty) {
			delete(v.state.settings.providers.drafts, provider.ProviderID)
			v.state.settings.providers.notice = v.settingsText("已撤销未保存的连接信息。", "Unsaved connection changes were reset.")
		}
	})
	if draft.error != "" {
		ui.Text(c, draft.error).FontSize(float32(v.uiFontSize(tokens.UIFontSM))).TextColor(p.MustColor(tokens.ColorDestructive))
	}
	v.settingsLabel(c, p, v.settingsText("切换 API 格式不会重写已有 Base URL、Key 或 headers；清空 Key 后保存即删除。", "Changing API format preserves the existing base URL, key and headers. Saving an empty key clears it."), tokens.UIFontSM)
}
