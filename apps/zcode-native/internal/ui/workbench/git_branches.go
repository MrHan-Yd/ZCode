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

func (v *View) gitBranches(c *ui.Context, palette theme.Palette, key string, view app.GitView) {
	state := v.gitState(key)
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		controls.TextInput(c, &state.branchSearch, controls.InputOptions{Label: "搜索 Git 分支", Placeholder: "搜索分支", ParentRadius: tokens.RadiusXL, Palette: &palette}).Fill()
		if gitButton(c, palette, "刷新", "刷新 Git 分支", view.BranchesLoading || view.Busy != "") {
			v.deps.Git.LoadBranches(key, true)
		}
	})
	if view.BranchesLoading {
		v.hint(c, palette, "正在读取分支…")
	}
	if view.BranchError != "" {
		v.hint(c, palette, view.BranchError)
	}
	if view.Branches.HeadRefType == "detached" {
		v.hint(c, palette, "当前为 detached HEAD")
	}
	ui.Scroll(c).Fill().FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			for _, branch := range view.Branches.Branches {
				if state.branchSearch != "" && !strings.Contains(strings.ToLower(branch.Name), strings.ToLower(state.branchSearch)) {
					continue
				}
				ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
					ui.Column(c).Fill().Children(func() {
						name := branch.Name
						if branch.IsCurrent {
							name += " · 当前"
						}
						ui.Text(c, name).Font("monospace").FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).TextColor(palette.MustColor(tokens.ColorForeground))
						if upstream := contracts.GitString(branch.UpstreamName); upstream != "" {
							v.hint(c, palette, upstream)
						}
					})
					if gitButton(c, palette, "切换", "切换分支 "+branch.Name, branch.IsCurrent || view.Busy != "" || view.Loading) {
						v.gitResult(key, v.deps.Git.SwitchBranch(key, branch.Name))
					}
				})
			}
			v.gitBranchIssues(c, palette, key, view)
		})
	})
	ui.Divider(c)
	v.sectionTitle(c, palette, "创建并切换分支")
	controls.TextInput(c, &state.branchName, controls.InputOptions{Label: "新 Git 分支名称", Placeholder: "分支名称", ParentRadius: tokens.RadiusXL, Palette: &palette}).FillWidth()
	if gitButton(c, palette, "创建并切换", "创建并切换 Git 分支", strings.TrimSpace(state.branchName) == "" || view.Busy != "" || view.Loading) {
		v.gitResult(key, v.deps.Git.CreateBranch(key, state.branchName, ""))
	}
}

func (v *View) gitBranchIssues(c *ui.Context, palette theme.Palette, key string, view app.GitView) {
	assist := false
	for _, issue := range view.BranchIssues {
		ui.Text(c, issue.Message).FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).TextColor(palette.MustColor(tokens.ColorWarning))
		v.hint(c, palette, issue.Code)
		if detail := contracts.GitString(issue.Detail); detail != "" {
			v.hint(c, palette, detail)
		}
		for _, path := range issue.Paths {
			v.hint(c, palette, path)
		}
		if issue.Code == "tracked-changes-would-be-overwritten" || issue.Code == "untracked-changes-would-be-overwritten" {
			assist = true
		}
	}
	if assist && gitButton(c, palette, "先提交工作区再切换", "先提交工作区再切换", view.Busy != "" || view.Loading) {
		if v.deps.Git.OpenBranchAssist(key) {
			state := v.gitState(key)
			state.commitOpen, state.error = true, ""
			state.message = nil
		}
	}
}
