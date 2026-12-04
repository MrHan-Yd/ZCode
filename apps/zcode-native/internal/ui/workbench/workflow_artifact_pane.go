package workbench

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND30 产物标签：元数据（journal 全量 + 实时摘要）、版本步进、内容字节与看板分页。
//
// 标签身份是 (session, run, artifactId)，版本只决定初始视图；再次打开回到最新版。

func (v *View) workflowArtifactPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab) {
	sessionID := firstNonEmptyValue(tab.ParentSessionID, tab.SessionID)
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space2)).Children(func() {
		metadata := app.WorkflowArtifactsView{Unavailable: v.deps.Workflow == nil}
		if v.deps.Workflow != nil {
			metadata = v.deps.Workflow.ArtifactsView(sessionID, tab.RunID)
		}
		live, _ := v.workflowRunByID(sessionID, tab.RunID)
		var liveArtifacts []contracts.WorkflowRunArtifactSummary
		if live != nil {
			liveArtifacts = live.Artifacts
		}
		if v.deps.Workflow != nil && !metadata.Loading && !metadata.Unavailable {
			if target, ok := v.workflowTarget(sessionID); ok {
				key := tab.ID + ":artifacts"
				trigger := fmt.Sprintf("initial:%d", len(liveArtifacts))
				if v.state.workflow.triggers[key] != trigger || !metadata.Loaded {
					v.workflowEnsure(key, trigger, func() { v.deps.Workflow.LoadArtifacts(target, tab.RunID) })
				}
			}
		}
		artifacts := mergeWorkflowArtifacts(liveArtifacts, metadata.Artifacts)
		var artifact *contracts.WorkflowRunArtifact
		for index := range artifacts {
			if artifacts[index].ID == tab.ArtifactID {
				artifact = &artifacts[index]
				break
			}
		}
		if artifact == nil {
			v.hint(c, palette, "未找到该产物；可能已被清理或尚未发布。")
			if metadata.Loading {
				v.hint(c, palette, "正在读取产物元数据…")
			}
			if metadata.Error != "" {
				v.hint(c, palette, "读取产物失败："+metadata.Error)
			}
			return
		}
		if _, ok := v.state.workflow.version[tab.ID]; !ok && tab.WorkflowVersion > 0 {
			// 打开标签时显式指定的版本只在首次生效；之后步进器写同一份状态。
			v.state.workflow.version[tab.ID] = tab.WorkflowVersion
		}
		versions := artifactVersionList(*artifact)
		selected := v.workflowSelectedVersion(tab.ID, *artifact)
		selected = clampWorkflowVersion(selected, versions)
		version := workflowVersionAt(*artifact, selected)
		v.workflowArtifactHeader(c, palette, tab, *artifact, version, versions)
		switch {
		case metadata.Loading && !metadata.Loaded:
			v.hint(c, palette, "正在读取产物元数据…")
		case metadata.Unavailable:
			v.hint(c, palette, "产物元数据查询能力不可用；当前只有实时摘要。")
		case metadata.Error != "":
			v.hint(c, palette, "读取产物元数据失败："+metadata.Error)
		}
		v.workflowArtifactBody(c, palette, tab, sessionID, *artifact, *version, versions)
	})
}

func (v *View) workflowArtifactHeader(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	artifact contracts.WorkflowRunArtifact, version *contracts.WorkflowRunArtifactVersion,
	versions []contracts.WorkflowRunArtifactVersion) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Wrap().Children(func() {
		ui.Text(c, workflowArtifactTitle(artifact)).
			Bold().
			FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		v.hint(c, palette, workflowArtifactKindLabel(artifact.Kind))
		if len(versions) > 1 {
			v.workflowVersionStepper(c, palette, tab.ID, artifact, version, versions)
		}
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: "Reveal", Name: "在工作区显示产物", Disabled: !v.workflowArtifactRevealable(artifact),
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.revealWorkflowArtifact(artifact)
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "打开源文件", Name: "打开产物源文件", Disabled: artifact.SourcePath == "",
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.openWorkflowArtifactSource(artifact)
		}
	})
	if artifact.Description != "" {
		v.hint(c, palette, artifact.Description)
	}
	detail := fmt.Sprintf("版本 %d", artifact.Version)
	if version != nil {
		detail = fmt.Sprintf("版本 %d", version.Version)
		if version.Bytes != nil {
			detail += " · " + formatByteSize(*version.Bytes)
		}
		if version.PublishedAt > 0 {
			detail += " · " + formatEpoch(version.PublishedAt)
		}
	}
	if artifact.ItemCount > 0 {
		detail += fmt.Sprintf(" · %d 条数据", artifact.ItemCount)
	}
	v.hint(c, palette, detail)
}

func (v *View) workflowVersionStepper(c *ui.Context, palette theme.Palette, tabID string,
	artifact contracts.WorkflowRunArtifact, version *contracts.WorkflowRunArtifactVersion,
	versions []contracts.WorkflowRunArtifactVersion) {
	current := artifact.Version
	if version != nil {
		current = version.Version
	}
	index := 0
	for i, candidate := range versions {
		if candidate.Version == current {
			index = i
			break
		}
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: "‹", Name: "上一个产物版本", Disabled: index <= 0,
		ParentRadius: tokens.RadiusLG, Palette: &palette,
	}) {
		v.state.workflow.version[tabID] = versions[index-1].Version
	}
	v.hint(c, palette, fmt.Sprintf("v%d / %d", current, len(versions)))
	if controls.Button(c, controls.ButtonOptions{
		Label: "›", Name: "下一个产物版本", Disabled: index >= len(versions)-1,
		ParentRadius: tokens.RadiusLG, Palette: &palette,
	}) {
		v.state.workflow.version[tabID] = versions[index+1].Version
	}
}

func (v *View) workflowArtifactBody(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	sessionID string, artifact contracts.WorkflowRunArtifact, version contracts.WorkflowRunArtifactVersion,
	versions []contracts.WorkflowRunArtifactVersion) {
	if contracts.IsWorkflowArtifactPresetKind(artifact.Kind) {
		v.workflowArtifactBoard(c, palette, tab, sessionID, artifact, version)
		return
	}
	if v.deps.Workflow == nil {
		v.hint(c, palette, "产物字节读取能力不可用。")
		return
	}
	target, ok := v.workflowTarget(sessionID)
	if !ok {
		v.hint(c, palette, "找不到该产物的 workspace。")
		return
	}
	key := tab.ID + ":bytes"
	trigger := fmt.Sprintf("%s:%d", artifact.ID, version.Version)
	if v.state.workflow.triggers[key] != trigger {
		v.state.workflow.triggers[key] = trigger
		v.deps.Workflow.LoadArtifactBytes(target, tab.RunID, artifact.ID, version.Version)
	}
	view := v.deps.Workflow.ArtifactBytesView(sessionID, tab.RunID, artifact.ID, version.Version)
	switch {
	case view.Loading:
		v.hint(c, palette, "正在读取产物字节…")
	case view.Unavailable:
		v.hint(c, palette, "产物字节读取能力不可用。")
	case view.Error != "":
		v.hint(c, palette, "读取产物失败："+view.Error)
	case !view.Loaded:
		v.hint(c, palette, "等待产物字节…")
	default:
		v.workflowArtifactContent(c, palette, artifact, version, view, versions)
	}
}

func workflowArtifactKindLabel(kind string) string {
	switch contracts.WorkflowRunArtifactKind(kind) {
	case contracts.WorkflowArtifactFile:
		return "文件"
	case contracts.WorkflowArtifactMarkdown:
		return "Markdown"
	case contracts.WorkflowArtifactChart:
		return "图表"
	case contracts.WorkflowArtifactTable:
		return "表格"
	case contracts.WorkflowArtifactMetrics:
		return "指标"
	case contracts.WorkflowArtifactBoard:
		return "看板"
	default:
		return kind
	}
}

func isWorkflowArtifactText(mediaType string) bool {
	return strings.HasPrefix(mediaType, "text/") || mediaType == "application/json"
}

func (v *View) workflowArtifactRevealable(artifact contracts.WorkflowRunArtifact) bool {
	return artifact.SourcePath != "" && v.deps.Files != nil
}

func (v *View) revealWorkflowArtifact(artifact contracts.WorkflowRunArtifact) {
	scope, ok := v.deps.Workspaces.ActiveScope()
	if !ok || artifact.SourcePath == "" || v.deps.Files == nil {
		return
	}
	v.deps.Files.Open(scope)
	v.deps.Files.Reveal(scope.Key(), filepath.Join(scope.WorkspacePath, artifact.SourcePath), false)
}

func (v *View) openWorkflowArtifactSource(artifact contracts.WorkflowRunArtifact) {
	if artifact.SourcePath == "" {
		return
	}
	scope, ok := v.deps.Workspaces.ActiveScope()
	if !ok || v.deps.Preview == nil {
		return
	}
	v.openFilePreview(scope, filepath.Join(scope.WorkspacePath, artifact.SourcePath), 0)
}
