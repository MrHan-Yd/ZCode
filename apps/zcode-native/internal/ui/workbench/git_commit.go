package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) gitComposerSelection(key string) *contracts.DraftModelSelection {
	if v.deps.Drafts == nil || v.deps.Layout == nil {
		return nil
	}
	projection := v.projection()
	info := projection.info(projection.focused)
	scope, ok := v.draftScopeFor(projection.focused, info.Session)
	if !ok || scope.WorkspaceKey() != key {
		return nil
	}
	draft, _, _ := v.deps.Drafts.SnapshotWithRevision(scope)
	if draft.ModelSelection == nil {
		return nil
	}
	selection := *draft.ModelSelection
	return &selection
}

func (v *View) openGitCommit(key string) {
	// 原版 activeTaskChangeSummary 当前为 null：传 nil，不从工具行或 task meta 推断文件范围。
	if !v.deps.Git.OpenCommit(key, nil, v.gitComposerSelection(key), nil) {
		return
	}
	state := v.gitState(key)
	state.commitOpen, state.modelOpen, state.error = true, false, ""
	state.commitSubmitting = false
	state.autoSubmit = 0
	state.message = nil
}

// buffer 是输入控件投影；消息文本与版本仍由 GitController 唯一拥有。
func (v *View) syncGitMessage(key string, commit app.GitCommitView) *ui.TextBuffer {
	state := v.gitState(key)
	if state.message == nil {
		state.message = ui.NewTextBuffer(commit.Message)
		state.messageVersion, state.messageRevision = state.message.Version(), commit.MessageRevision
		return state.message
	}
	if state.message.Version() != state.messageVersion {
		v.deps.Git.SetCommitMessage(key, state.message.String())
		state.messageVersion = state.message.Version()
		state.messageRevision = v.deps.Git.View(key).Commit.MessageRevision
	} else if state.messageRevision != commit.MessageRevision {
		if state.message.String() != commit.Message {
			state.message.Set(commit.Message)
		}
		state.messageVersion, state.messageRevision = state.message.Version(), commit.MessageRevision
	}
	return state.message
}

func (v *View) gitCommitDialog(c *ui.Context, palette theme.Palette, key string) {
	state, view := v.gitState(key), v.deps.Git.View(key)
	title := "提交更改"
	if view.Commit.BranchAssist {
		title = "全工作区与索引提交辅助"
	}
	controls.Dialog(c, controls.DialogOptions{Open: &state.commitOpen, Title: title, Palette: &palette}, func() {
		ui.Column(c).Width(600).Gap(float32(tokens.Space2)).Children(func() {
			if view.Commit.BranchAssist {
				v.hint(c, palette, "此流程会提交整个工作区与索引并重试切换分支，不是普通会话范围提交。")
			}
			v.gitFeedback(c, palette, key, view)
			if view.Commit.Error != "" {
				v.hint(c, palette, view.Commit.Error)
			}
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				v.hint(c, palette, "本次提交文件")
				ui.Column(c).Fill()
				if gitButton(c, palette, "刷新", "刷新提交清单", view.Commit.Loading || view.Busy != "" || view.Commit.BranchAssist) {
					v.deps.Git.OpenCommit(key, nil, view.Commit.Selection, nil)
				}
			})
			if view.Commit.Loading {
				v.hint(c, palette, "正在刷新提交文件…")
			}
			v.gitCommitFiles(c, palette, key, view)
			v.gitCommitModel(c, palette, key, view.Commit, view.Busy != "")
			buffer := v.syncGitMessage(key, view.Commit)
			controls.TextArea(c, buffer, controls.InputOptions{
				Label: "提交信息", Placeholder: "填写提交信息，或使用独立模型生成", ReadOnly: view.Busy != "",
				MinLines: 3, MaxLines: 6, ParentRadius: tokens.RadiusXL, Palette: &palette,
			})
			v.syncGitMessage(key, v.deps.Git.View(key).Commit)
			v.gitCommitActions(c, palette, key)
			// 原版在空消息提交时会先生成再提交；这里保持同一顺序，但只有用户点击提交才触发。
			if state.autoSubmit != 0 && !v.deps.Git.View(key).Commit.Generating {
				push := state.autoSubmit == 2
				state.autoSubmit = 0
				if strings.TrimSpace(v.deps.Git.View(key).Commit.Message) != "" {
					if err := v.deps.Git.SubmitCommit(key, push); err == nil {
						state.commitSubmitting = true
					} else {
						v.gitResult(key, err)
					}
				}
			}
		})
	}).Background(palette.MustColor(tokens.ColorPopover))
}

func (v *View) gitCommitFiles(c *ui.Context, palette theme.Palette, key string, view app.GitView) {
	commit, disabled := view.Commit, view.Commit.Loading || view.Busy != ""
	mode := contracts.ResolveGitCommitMode(commit.Files, commit.Excluded)
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		v.hint(c, palette, fmt.Sprintf("已选 %d / %d", len(mode.Paths), len(commit.Files)))
		ui.Column(c).Fill()
		if gitButton(c, palette, "全选", "全选提交文件", disabled || commit.BranchAssist) {
			v.deps.Git.SelectAllCommitFiles(key, true)
		}
		if gitButton(c, palette, "全不选", "全不选提交文件", disabled || commit.BranchAssist) {
			v.deps.Git.SelectAllCommitFiles(key, false)
		}
	})
	if len(commit.Files) == 0 {
		v.hint(c, palette, "没有可提交的文件。")
		return
	}
	ui.Scroll(c).FillWidth().MaxHeight(220).Children(func() {
		ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			for _, group := range []struct{ id, label string }{{"staged", "已暂存"}, {"changes", "未暂存更改"}, {"untracked", "未跟踪"}} {
				shown := false
				for _, file := range commit.Files {
					if file.Group != group.id {
						continue
					}
					if !shown {
						v.sectionTitle(c, palette, group.label)
						shown = true
					}
					selected := !commit.Excluded[contracts.NormalizePathKey(file.Path)]
					before := selected
					ui.Checkbox(c, &selected, file.StatusLabel()+" "+gitChangeLabel(file.GitFileChange)).Label("选择提交文件 " + gitChangeLabel(file.GitFileChange)).Disabled(disabled || commit.BranchAssist).
						FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).TextColor(palette.MustColor(tokens.ColorForeground))
					if selected != before {
						v.gitResult(key, v.deps.Git.SetCommitExcluded(key, file.Path, !selected))
					}
					if file.HasUnstagedRemainder {
						ui.Text(c, "部分暂存：只提交索引内容，未暂存余量保留").FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).TextColor(palette.MustColor(tokens.ColorWarning))
					}
				}
			}
		})
	})
}

func (v *View) gitCommitActions(c *ui.Context, palette theme.Palette, key string) {
	state, view := v.gitState(key), v.deps.Git.View(key)
	mode := contracts.ResolveGitCommitMode(view.Commit.Files, view.Commit.Excluded)
	disabled := view.Commit.Loading || view.Busy != "" || len(mode.Paths) == 0
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		if view.Commit.Generating {
			v.hint(c, palette, "正在生成提交信息…")
			if gitButton(c, palette, "取消生成", "取消生成", false) {
				v.deps.Git.CancelGenerate(key)
			}
		} else if gitButton(c, palette, "AI 生成", "生成提交信息", disabled || view.Commit.BranchAssist) {
			v.gitResult(key, v.deps.Git.GenerateCommitMessage(key))
		}
		if view.Commit.GeneratedBy != "" {
			v.hint(c, palette, "生成模型："+view.Commit.GeneratedBy)
		}
	})
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		if gitButton(c, palette, "关闭", "关闭提交", false) {
			state.commitOpen = false
		}
		ui.Column(c).Fill()
		submitDisabled := disabled || view.Commit.Generating
		label := "提交"
		if view.Commit.BranchAssist {
			label = "提交整个工作区并切换"
		}
		if gitButton(c, palette, label, "确认提交", submitDisabled) {
			v.gitSubmitOrGenerate(key, false)
		}
		// 明确的“提交并推送”本身即最终确认，不额外隐式发出网络操作。
		if !view.Commit.BranchAssist && gitButton(c, palette, "提交并推送", "提交并推送", submitDisabled || view.Summary.HeadRefType != "branch" || contracts.GitString(view.Summary.BranchName) == "") {
			v.gitSubmitOrGenerate(key, true)
		}
	})
}

// gitSubmitOrGenerate 复刻原版空消息提交：先触发一次显式生成，成功后自动继续提交。
func (v *View) gitSubmitOrGenerate(key string, push bool) {
	state, view := v.gitState(key), v.deps.Git.View(key)
	if strings.TrimSpace(view.Commit.Message) == "" && !view.Commit.BranchAssist {
		if err := v.deps.Git.GenerateCommitMessage(key); err != nil {
			v.gitResult(key, err)
			return
		}
		state.autoSubmit = 1
		if push {
			state.autoSubmit = 2
		}
		return
	}
	if err := v.deps.Git.SubmitCommit(key, push); err == nil {
		state.commitSubmitting = true
	} else {
		v.gitResult(key, err)
	}
}

func gitModelLabel(model contracts.GitModelOption) string {
	provider := model.ProviderName
	if provider == "" {
		provider = model.ProviderID
	}
	return provider + " / " + model.ModelID
}

func (v *View) gitCommitModel(c *ui.Context, palette theme.Palette, key string, commit app.GitCommitView, disabled bool) {
	state := v.gitState(key)
	label := "选择提交模型"
	if commit.Selection != nil {
		label = commit.Selection.ProviderID + " / " + commit.Selection.ModelID
	}
	if commit.Catalog.ConfiguredSelection != nil {
		disabled = true
		label += " · 设置固定"
	}
	ui.Row(c).FillWidth().Children(func() {
		if gitButton(c, palette, label, "Git 提交模型", disabled || commit.Loading || commit.BranchAssist) {
			state.modelOpen = !state.modelOpen
		}
	})
	if !state.modelOpen {
		return
	}
	ui.Scroll(c).FillWidth().MaxHeight(140).Children(func() {
		ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			if len(commit.Catalog.Models) == 0 {
				v.hint(c, palette, "没有可用的提交模型。")
			}
			for _, model := range commit.Catalog.Models {
				if gitButton(c, palette, gitModelLabel(model), gitModelLabel(model), disabled) {
					v.gitResult(key, v.deps.Git.SetCommitSelection(key, &contracts.DraftModelSelection{ProviderID: model.ProviderID, ModelID: model.ModelID}))
					state.modelOpen = false
				}
			}
		})
	})
}
