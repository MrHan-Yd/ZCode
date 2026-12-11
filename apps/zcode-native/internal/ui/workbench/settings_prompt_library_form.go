package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// promptFormState 是提示词编辑器的局部草稿；服务端事实仍由控制器 owner 写入。
type promptFormState struct {
	open      bool
	editingID string
	// loaded 表示编辑已有项时正文已从 Fetch 返回并填入表单。
	loaded bool
	// saving 期间只观察控制器 Busy/LastOp，不从返回值拼第二份列表。
	saving  bool
	title   string
	content *ui.TextBuffer
	tags    string
	alias   string
	// expectedUpdatedAt 来自 Fetch 到的正文版，update 时用于冲突检测。
	expectedUpdatedAt *float64
	baseline          string
	error             string
	conflict          bool
}

func (f *promptFormState) reset() { *f = promptFormState{} }

func (f *promptFormState) openNew() {
	f.reset()
	f.open = true
	f.loaded = true
	f.content = ui.NewTextBuffer("")
	f.baseline = f.snapshotText()
}

// openForSummary 打开编辑态；正文与 expectedUpdatedAt 等 Fetch(detail) 返回后补齐。
func (f *promptFormState) openForSummary(item *contracts.PromptTemplateSummary) {
	f.reset()
	f.open = true
	f.content = ui.NewTextBuffer("")
	if item == nil {
		f.loaded = true
		f.baseline = f.snapshotText()
		return
	}
	f.editingID = item.ID
	f.title = item.Title
	if item.Alias != nil {
		f.alias = strings.TrimSpace(*item.Alias)
	}
	f.tags = strings.Join(item.Tags, ", ")
}

func (f *promptFormState) snapshotText() string {
	if f == nil {
		return ""
	}
	content := ""
	if f.content != nil {
		content = f.content.String()
	}
	return strings.Join([]string{f.title, content, f.tags, f.alias}, "\x00")
}

func (f *promptFormState) dirty() bool {
	if f == nil || !f.open {
		return false
	}
	return f.snapshotText() != f.baseline
}

// settleSave 在控制器写操作结束后决定回列表还是保留草稿；冲突不清空本地输入。
func (f *promptFormState) settleSave(snapshot app.PromptLibrarySnapshot) {
	if f == nil || !f.saving || snapshot.Busy != "" {
		return
	}
	f.saving = false
	last := snapshot.LastOp
	if last.OK && (last.Kind == "create" || last.Kind == "update") {
		// 成功回列表；列表由控制器写后重读，不在本地拼第二份数据。
		f.reset()
		return
	}
	if last.Reason == contracts.PromptFailureConflict {
		f.conflict = true
	}
	switch {
	case strings.TrimSpace(snapshot.OperationError) != "":
		f.error = snapshot.OperationError
	case strings.TrimSpace(last.Message) != "":
		f.error = last.Message
	default:
		f.error = "保存失败，请稍后重试。"
	}
}

// resolve 读取编辑器所需的正文；返回 true 表示表单可以编辑。
func (f *promptFormState) resolve(snapshot app.PromptLibrarySnapshot) bool {
	if f == nil || !f.open {
		return false
	}
	if f.editingID == "" || f.loaded {
		return true
	}
	if snapshot.Fetching && snapshot.FetchedID == f.editingID && snapshot.FetchPurpose == contracts.PromptFetchDetail {
		return false
	}
	if snapshot.FetchError != "" && snapshot.FetchedID == f.editingID {
		f.loaded = true
		f.error = snapshot.FetchError
		return false
	}
	item := snapshot.Fetched
	if item == nil || snapshot.FetchedID != f.editingID || snapshot.FetchPurpose != contracts.PromptFetchDetail {
		return false
	}
	f.title = item.Title
	f.alias = ""
	if item.Alias != nil {
		f.alias = strings.TrimSpace(*item.Alias)
	}
	f.tags = strings.Join(item.Tags, ", ")
	if f.content == nil {
		f.content = ui.NewTextBuffer("")
	}
	f.content.Set(item.Content)
	updated := item.UpdatedAt
	f.expectedUpdatedAt = &updated
	f.loaded = true
	f.error = ""
	f.baseline = f.snapshotText()
	return true
}

// submitPromptForm 先用与服务端一致的客户端校验，再提交 Create/Update。
func (v *View) submitPromptForm() {
	form := &v.state.settings.promptLibrary.form
	if form.content == nil {
		form.content = ui.NewTextBuffer("")
	}
	input := contracts.PromptTemplateInput{
		Title:   form.title,
		Content: form.content.String(),
		Tags:    capabilitySplitList(form.tags),
		Alias:   form.alias,
	}
	existing := v.deps.Prompts.Snapshot().Items
	normalized, err := contracts.ValidatePromptTemplateInput(input, existing, form.editingID)
	if err != nil {
		form.error = err.Error()
		return
	}
	form.error = ""
	form.conflict = false
	form.saving = true
	if form.editingID != "" {
		v.deps.Prompts.Update(form.editingID, normalized, form.expectedUpdatedAt)
		return
	}
	v.deps.Prompts.Create(normalized)
}

func (v *View) promptFormView(c *ui.Context, p theme.Palette) {
	s := &v.state.settings.promptLibrary
	form := &s.form
	snapshot := v.deps.Prompts.Snapshot()
	// Fetch(detail) 失败（含 not-found）提示后回列表；列表重读由控制器发起。
	if form.editingID != "" && !form.loaded && !snapshot.Fetching && snapshot.FetchError != "" &&
		snapshot.FetchedID == form.editingID && snapshot.FetchPurpose == contracts.PromptFetchDetail {
		s.fetchNotice = snapshot.FetchError
		form.reset()
		return
	}
	form.settleSave(snapshot)
	if !form.open {
		// 保存成功后控制器写后重读；本帧直接回到列表。
		return
	}
	if !form.resolve(snapshot) {
		// 编辑已有项时正文尚未返回：只显示加载/错误，不暴露空正文表单。
		v.capabilityDialog(c, p, func() {
			v.settingsLabel(c, p, v.settingsText("编辑提示词", "Edit prompt"), tokens.UIFontBase)
			if form.error != "" {
				v.capabilityErrors(c, p, form.error)
				if v.settingsButton(c, p, v.settingsText("返回列表", "Back to list"), "", false) {
					form.reset()
				}
				return
			}
			v.settingsLabel(c, p, v.settingsText("正在读取正文…", "Loading content…"), tokens.UIFontSM)
		})
		return
	}
	v.capabilityDialog(c, p, func() {
		title := v.settingsText("新建提示词", "New prompt")
		if form.editingID != "" {
			title = v.settingsText("编辑提示词", "Edit prompt")
		}
		v.settingsLabel(c, p, title, tokens.UIFontBase)
		controls.TextInput(c, &form.title, controls.InputOptions{
			Label:       v.settingsText("标题（1–60）", "Title (1–60)"),
			Placeholder: v.settingsText("例如：代码审查", "e.g. Code review"),
			Palette:     &p,
		})
		controls.TextArea(c, form.content, controls.InputOptions{
			Label:    v.settingsText("正文（1–8000）", "Content (1–8000)"),
			MinLines: 4, MaxLines: 14, Palette: &p,
		})
		controls.TextInput(c, &form.tags, controls.InputOptions{
			Label:       v.settingsText("标签（逗号分隔，最多 5 个）", "Tags (comma separated, up to 5)"),
			Placeholder: "review, quality",
			Palette:     &p,
		})
		controls.TextInput(c, &form.alias, controls.InputOptions{
			Label:       v.settingsText("别名（;alias，可空）", "Alias (;alias, optional)"),
			Placeholder: "review",
			Palette:     &p,
		})
		if form.error != "" {
			v.capabilityErrors(c, p, form.error)
		}
		if form.conflict {
			v.settingsLabel(c, p, v.settingsText("提示词已被其他窗口修改；可刷新列表后重试。",
				"The prompt changed elsewhere; refresh and retry."), tokens.UIFontSM)
			if v.settingsButton(c, p, v.settingsText("刷新列表", "Refresh list"), "", form.saving) {
				form.conflict = false
				v.deps.Prompts.EnsureLoaded(true)
			}
		}
		if s.discardConfirm {
			v.settingsLabel(c, p, v.settingsText("放弃未保存的修改？", "Discard unsaved changes?"), tokens.UIFontSM)
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				if v.settingsButton(c, p, v.settingsText("放弃修改", "Discard"), "", false) {
					s.discardConfirm = false
					form.reset()
				}
				if v.settingsButton(c, p, v.settingsText("继续编辑", "Keep editing"), "", false) {
					s.discardConfirm = false
				}
			})
			return
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("保存", "Save"), "", form.saving) {
				v.submitPromptForm()
			}
			if v.settingsButton(c, p, v.settingsText("返回列表", "Back to list"), "", form.saving) {
				if form.dirty() {
					s.discardConfirm = true
				} else {
					form.reset()
				}
			}
		})
	})
}
