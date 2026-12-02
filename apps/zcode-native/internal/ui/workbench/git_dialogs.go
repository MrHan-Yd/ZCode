package workbench

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) gitDialogs(c *ui.Context, palette theme.Palette) {
	if v.deps.Git == nil {
		return
	}
	active, hasActive := v.deps.Workspaces.ActiveScope()
	for key, state := range v.state.git.workspaces {
		if !hasActive || key != active.Key() {
			if state.commitOpen {
				v.deps.Git.CloseCommit(key)
			}
			if state.discardOpen {
				v.deps.Git.CancelDiscard(key)
			}
			state.commitOpen, state.modelOpen, state.discardOpen, state.networkOpen, state.graphOpen = false, false, false, false, false
			state.commitSubmitting, state.discardSubmitting, state.networkSubmitting = false, false, false
			v.deps.Git.Suspend(key)
			continue
		}
		v.settleGitDialogs(key, state)
		if state.commitOpen {
			state.commitWasOpen = true
		} else if state.commitWasOpen {
			// 关闭弹层时作废未完成的预览/生成；已经提交的 Git 写操作不取消。
			state.commitWasOpen = false
			v.deps.Git.CloseCommit(key)
		}
		if state.discardOpen {
			v.gitDiscardDialog(c, palette, key)
		}
		if state.networkOpen {
			v.gitNetworkDialog(c, palette, key)
		}
		if state.commitOpen {
			v.gitCommitDialog(c, palette, key)
		}
		if state.graphOpen {
			v.gitGraphDialog(c, palette, key)
		}
		if !state.commitOpen && !state.discardOpen && !state.networkOpen && !state.graphOpen && !v.gitVisible(key) {
			v.deps.Git.Suspend(key)
		}
	}
}

// settleGitDialogs 在渲染前收尾已接受的写入：成功关闭弹层，失败保留并显示真实错误。
func (v *View) settleGitDialogs(key string, state *gitWorkspaceViewState) {
	if !state.commitSubmitting && !state.discardSubmitting && !state.networkSubmitting {
		return
	}
	view := v.deps.Git.View(key)
	if view.Busy != "" {
		return
	}
	success := view.OperationError == ""
	if state.commitSubmitting {
		state.commitSubmitting = false
		if success {
			state.commitOpen = false
		}
	}
	if state.discardSubmitting {
		state.discardSubmitting = false
		if success {
			state.discardOpen = false
		}
	}
	if state.networkSubmitting {
		state.networkSubmitting = false
		if success {
			state.networkOpen = false
		}
	}
}

func (v *View) gitDiscardDialog(c *ui.Context, palette theme.Palette, key string) {
	state, view := v.gitState(key), v.deps.Git.View(key)
	if view.Discard == nil {
		state.discardOpen = false
		return
	}
	controls.Dialog(c, controls.DialogOptions{Open: &state.discardOpen, Title: "丢弃文件的未暂存更改", Palette: &palette}, func() {
		ui.Column(c).Width(420).Gap(float32(tokens.Space2)).Children(func() {
			v.hint(c, palette, "此操作不可撤销，只作用于下面一个文件的未暂存更改。")
			ui.Text(c, view.Discard.Path).Font("monospace").FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).TextColor(palette.MustColor(tokens.ColorForeground))
			v.gitFeedback(c, palette, key, view)
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				if gitButton(c, palette, "取消", "取消丢弃", false) {
					state.discardOpen = false
				}
				ui.Column(c).Fill()
				if controls.Button(c, controls.ButtonOptions{Label: "确认丢弃", Disabled: view.Busy != "" || view.Loading, Variant: controls.ButtonDestructive, ParentRadius: tokens.RadiusXL, Palette: &palette}) {
					if err := v.deps.Git.ConfirmDiscard(key); err != nil {
						v.gitResult(key, err)
						state.discardOpen = false
					} else {
						state.discardSubmitting = true
					}
				}
			})
		})
	}).Background(palette.MustColor(tokens.ColorPopover))
	if !state.discardOpen {
		v.deps.Git.CancelDiscard(key)
	}
}

func (v *View) openGitNetwork(key, operation string) {
	state := v.gitState(key)
	state.network, state.networkOpen, state.error = operation, true, ""
	state.networkSubmitting = false
}

func (v *View) gitNetworkDialog(c *ui.Context, palette theme.Palette, key string) {
	state, view := v.gitState(key), v.deps.Git.View(key)
	label, allowed := "推送", view.Summary.CanPush()
	if state.network == "pull" {
		label, allowed = "拉取", view.Summary.CanPull()
	}
	title := "推送到远端"
	if state.network == "pull" {
		title = "从远端拉取"
	}
	// 标题与操作按钮名称必须不同，否则辅助技术和自动化会把确认命中到静态标题。
	controls.Dialog(c, controls.DialogOptions{Open: &state.networkOpen, Title: title, Palette: &palette}, func() {
		ui.Column(c).Width(400).Gap(float32(tokens.Space2)).Children(func() {
			v.hint(c, palette, "工作区："+view.Target.WorkspacePath)
			v.hint(c, palette, "当前分支："+contracts.GitString(view.Summary.BranchName))
			if upstream := contracts.GitString(view.Summary.TrackingBranchName); upstream != "" {
				v.hint(c, palette, "上游："+upstream)
			}
			v.hint(c, palette, "将通过 Git 服务执行"+label+"；不会强制推送或自动重试。")
			v.gitFeedback(c, palette, key, view)
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				if gitButton(c, palette, "取消", "取消网络操作", false) {
					state.networkOpen = false
				}
				ui.Column(c).Fill()
				if gitButton(c, palette, "确认"+label, "确认"+label, !allowed || view.Busy != "" || view.Loading) {
					var err error
					if state.network == "pull" {
						err = v.deps.Git.Pull(key)
					} else {
						err = v.deps.Git.Push(key)
					}
					if err != nil {
						v.gitResult(key, err)
					} else {
						state.networkSubmitting = true
					}
				}
			})
		})
	}).Background(palette.MustColor(tokens.ColorPopover))
}
