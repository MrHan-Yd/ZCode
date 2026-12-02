package workbench

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND19 分享导入与只读回放：导入复用 service 的 shareCode+workspace 去重，
// 成功后打开导入会话；只读回放不提供任何写命令。

func (v *View) shareImportDialog(c *ui.Context, palette theme.Palette, state *shareViewState) {
	if v.deps.Shares == nil {
		return
	}
	shareState := v.deps.Shares.State()
	controls.Dialog(c, controls.DialogOptions{
		Open: &state.importOpen, Title: "导入分享", Palette: &palette,
	}, func() {
		ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			v.hint(c, palette, "粘贴分享码或分享链接中的 code。")
			ui.TextArea(c, &state.importCode).FillWidth().Height(44)
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				if controls.Button(c, controls.ButtonOptions{
					Label: "导入", Name: "导入分享", Variant: controls.ButtonPrimary,
					Disabled: shareState.ImportBusy || strings.TrimSpace(state.importCode) == "",
					Loading:  shareState.ImportBusy, ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					v.runShareImport(state)
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "关闭", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					state.importOpen = false
				}
			})
			if shareState.ImportProgress != nil {
				progress := shareState.ImportProgress
				v.hint(c, palette, fmt.Sprintf("导入中：%s · 结果物 %d/%d",
					progress.Phase, progress.CompletedArtifacts, progress.TotalArtifacts))
			}
			if shareState.ImportFailure != nil {
				v.hint(c, palette, "导入失败："+shareState.ImportFailure.Describe())
				for _, issue := range shareState.ImportFailure.Issues {
					v.hint(c, palette, "· "+issue.Describe())
				}
			}
			if shareState.ImportResult != nil {
				result := shareState.ImportResult
				label := result.Title
				if label == "" {
					label = shortID(result.SessionID)
				}
				reused := ""
				if result.Reused {
					reused = "（已复用上次导入）"
				}
				v.hint(c, palette, "已导入："+label+reused)
				if result.FallbackReason != "" {
					v.hint(c, palette, "目标工作区回落："+result.FallbackReason)
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "打开导入会话", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					v.openImportedSession(*result)
				}
			}
			if state.message != "" {
				v.hint(c, palette, state.message)
			}
		})
	})
}

func (v *View) runShareImport(state *shareViewState) {
	code := strings.TrimSpace(state.importCode)
	if code == "" {
		state.message = "分享码不能为空"
		return
	}
	params := contracts.ImportParams{
		ShareCode: code, ClientRequestID: app.NewRequestID(), Locale: "zh-CN",
	}
	if scope, ok := v.activePaneScope(); ok {
		params.TargetWorkspacePath = scope.WorkspacePath
		params.TargetWorkspaceIdentity = scope.WorkspaceIdentity
		params.TargetWorkspaceKind = "local"
	}
	state.message = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
		defer cancel()
		_, err := v.deps.Shares.Import(ctx, params)
		if err != nil {
			state.message = "导入失败：" + contracts.ParseShareFailure(err).Describe()
		}
		v.redraw()
	}()
}

func (v *View) openImportedSession(result contracts.ShareImportResult) {
	scope := contracts.WorkspaceScope{
		WorkspacePath:     result.WorkspacePath,
		WorkspaceIdentity: result.WorkspaceIdentity,
		WorkspacePurpose:  contracts.WorkspacePurposeConversation,
	}
	if err := v.deps.Workspaces.AddScope(scope); err != nil {
		v.state.share.message = "打开导入工作区失败：" + err.Error()
		return
	}
	address := contracts.TaskAddress{
		TaskID:            result.SessionID,
		WorkspacePath:     result.WorkspacePath,
		WorkspaceIdentity: result.WorkspaceIdentity,
	}
	if err := v.deps.Navigation.VisitTask(address); err != nil {
		v.state.share.message = "打开导入会话失败：" + err.Error()
		return
	}
	v.state.share.importOpen = false
}

func (v *View) sharePreviewDialog(c *ui.Context, palette theme.Palette, state *shareViewState) {
	if v.deps.Shares == nil {
		return
	}
	shareState := v.deps.Shares.State()
	controls.Dialog(c, controls.DialogOptions{
		Open: &state.previewOpen, Title: "分享只读预览", Palette: &palette,
	}, func() {
		ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				ui.Column(c).Fill().Children(func() {
					ui.TextArea(c, &state.previewCode).FillWidth().Height(44)
				})
				if controls.Button(c, controls.ButtonOptions{
					Label: "预览", Name: "读取只读预览", Disabled: shareState.PreviewBusy,
					ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					v.runSharePreview(state)
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "关闭", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					state.previewOpen = false
					v.deps.Shares.ClearPreview()
				}
			})
			if shareState.PreviewErr != "" {
				v.hint(c, palette, "预览失败："+shareState.PreviewErr)
			}
			if shareState.Preview == nil {
				return
			}
			preview := shareState.Preview
			v.hint(c, palette, fmt.Sprintf("%s · %s", preview.Title,
				contracts.ShareAccessModeLabel(preview.AccessMode)))
			if preview.UnsupportedRowCount > 0 {
				v.hint(c, palette, fmt.Sprintf(
					"部分内容需要更新 ZCode 查看（%d 行未识别）。", preview.UnsupportedRowCount))
			}
			ui.Scroll(c).FillWidth().Height(460).Children(func() {
				v.conversationPreviewTimeline(c, palette, preview.Rows, "share-preview")
			})
		})
	})
}

func (v *View) runSharePreview(state *shareViewState) {
	code := strings.TrimSpace(state.previewCode)
	if code == "" {
		state.message = "分享码不能为空"
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		_, _ = v.deps.Shares.Preview(ctx, code)
		v.redraw()
	}()
}
