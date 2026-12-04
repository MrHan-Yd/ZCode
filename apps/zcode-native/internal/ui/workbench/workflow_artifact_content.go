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

func (v *View) workflowArtifactContent(c *ui.Context, palette theme.Palette,
	artifact contracts.WorkflowRunArtifact, version contracts.WorkflowRunArtifactVersion,
	view app.WorkflowArtifactBytesView, versions []contracts.WorkflowRunArtifactVersion) {
	if view.Truncated {
		v.hint(c, palette, fmt.Sprintf("产物过大，仅加载前 %s（共 %s）。",
			formatByteSize(int64(len(view.Data))), formatByteSize(view.TotalBytes)))
	}
	mediaType := view.MediaType
	if mediaType == "" {
		mediaType = version.ContentType
	}
	if strings.HasPrefix(mediaType, "image/") {
		source, err := ui.DecodeImage(view.Data)
		if err != nil || source == nil {
			v.hint(c, palette, "图片解码失败。")
			return
		}
		ui.Column(c).Fill().FillWidth().Children(func() {
			ui.Image(c, source).Fill().Fit(ui.Contain)
		})
		return
	}
	if isWorkflowArtifactText(mediaType) {
		text := string(view.Data)
		if controls.Button(c, controls.ButtonOptions{
			Label: "复制内容", Name: "复制产物内容", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			c.WriteClipboard(text)
		}
		switch {
		case mediaType == "text/markdown":
			ui.Scroll(c).Fill().FillWidth().Children(func() {
				v.markdownMessage(c, palette, text)
			})
		default:
			ui.ScrollBoth(c).Fill().FillWidth().Children(func() {
				ui.Text(c, truncateWorkflowLines(text, 2000)).
					FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForeground))
			})
		}
		return
	}
	// PDF / Office / PPTX 的内嵌渲染随文件预览链路，不在产物标签里重复实现。
	detail := artifact.Kind + " · " + mediaType
	if len(versions) > 1 && version.Version != artifact.Version {
		detail += " · 旧版本不能直接在浏览器打开"
	}
	v.hint(c, palette, detail)
	v.hint(c, palette, "该类型不在产物标签内渲染；可打开源文件或在文件树中显示。")
}

// mergeWorkflowArtifacts 合并实时摘要与 journal 全量元数据。
func mergeWorkflowArtifacts(live []contracts.WorkflowRunArtifactSummary,
	journal []contracts.WorkflowRunArtifact) []contracts.WorkflowRunArtifact {
	byID := make(map[string]contracts.WorkflowRunArtifact, len(journal))
	for _, artifact := range journal {
		byID[artifact.ID] = artifact
	}
	merged := make([]contracts.WorkflowRunArtifact, 0, len(live)+len(journal))
	seen := map[string]struct{}{}
	for _, summary := range live {
		seen[summary.ID] = struct{}{}
		if artifact, ok := byID[summary.ID]; ok {
			merged = append(merged, artifact)
			continue
		}
		merged = append(merged, contracts.WorkflowRunArtifact{
			ID: summary.ID, Kind: summary.Kind, Title: summary.Title,
			Version: summary.Version, ContentType: summary.ContentType, Primary: summary.Primary,
			ItemCount: int64Value(summary.ItemCount),
			Versions: []contracts.WorkflowRunArtifactVersion{{
				Version: summary.Version, Title: summary.Title,
				ContentType: summary.ContentType, Primary: summary.Primary,
			}},
		})
	}
	for _, artifact := range journal {
		if _, ok := seen[artifact.ID]; ok {
			continue
		}
		merged = append(merged, artifact)
	}
	primary := -1
	for index, artifact := range merged {
		if artifact.Primary {
			primary = index
			break
		}
	}
	if primary > 0 {
		first := merged[primary]
		copy(merged[1:primary+1], merged[0:primary])
		merged[0] = first
	}
	return merged
}

func int64Value(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

func artifactVersionList(artifact contracts.WorkflowRunArtifact) []contracts.WorkflowRunArtifactVersion {
	if len(artifact.Versions) > 0 {
		return artifact.Versions
	}
	return []contracts.WorkflowRunArtifactVersion{{Version: artifact.Version, Title: artifact.Title,
		ContentType: artifact.ContentType, SourcePath: artifact.SourcePath, Spec: artifact.Spec}}
}

func (v *View) workflowSelectedVersion(tabID string, artifact contracts.WorkflowRunArtifact) int64 {
	if selected := v.state.workflow.version[tabID]; selected > 0 {
		return selected
	}
	return artifact.Version
}

func clampWorkflowVersion(selected int64, versions []contracts.WorkflowRunArtifactVersion) int64 {
	for _, version := range versions {
		if version.Version == selected {
			return selected
		}
	}
	if len(versions) > 0 {
		return versions[len(versions)-1].Version
	}
	return selected
}

func workflowVersionAt(artifact contracts.WorkflowRunArtifact, selected int64) *contracts.WorkflowRunArtifactVersion {
	versions := artifactVersionList(artifact)
	for index := range versions {
		if versions[index].Version == selected {
			// 顶层字段是“最新版”的镜像；选中旧版时以该版本自身字段为准。
			version := versions[index]
			if version.Title == "" {
				version.Title = artifact.Title
			}
			if version.ContentType == "" {
				version.ContentType = artifact.ContentType
			}
			if version.SourcePath == "" {
				version.SourcePath = artifact.SourcePath
			}
			if version.Spec == nil {
				version.Spec = artifact.Spec
			}
			return &version
		}
	}
	if len(versions) > 0 {
		return &versions[len(versions)-1]
	}
	return nil
}

func workflowArtifactTitle(artifact contracts.WorkflowRunArtifact) string {
	if strings.TrimSpace(artifact.Title) != "" {
		return artifact.Title
	}
	return artifact.ID
}
