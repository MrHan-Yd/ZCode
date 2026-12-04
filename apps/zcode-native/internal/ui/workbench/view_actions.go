package workbench

import (
	"context"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
)

func (v *View) taskTitle(workspaceKey, taskID string) string {
	for _, kind := range []contracts.TaskListKind{contracts.TaskListTimeline, contracts.TaskListPinned, contracts.TaskListArchived} {
		view := v.loadSection(kind)
		for _, item := range view.Items {
			if item.TaskID == taskID && item.WorkspaceKey() == workspaceKey {
				return item.Title
			}
		}
	}
	return taskID
}

func (v *View) pickFolder() {
	if v.deps.OpenFolder == nil {
		return
	}
	go func() {
		path, ok := v.deps.OpenFolder()
		if !ok || path == "" {
			return
		}
		v.openPath(path)
	}()
}

func (v *View) openPath(path string) {
	_ = v.deps.Workspaces.AddScope(contracts.WorkspaceScope{
		WorkspacePath:    path,
		WorkspacePurpose: contracts.WorkspacePurposeProject,
	})
}

func (v *View) mutate(address contracts.TaskAddress, mutation contracts.TaskMutation) {
	go func() {
		_, _ = v.deps.Tasks.Mutate(context.Background(), address, mutation)
	}()
}

func (v *View) palette() theme.Palette {
	if v.deps.Settings != nil {
		switch v.settingsSnapshot().Preferences.Theme {
		case "zai-dark":
			return theme.ZaiDark()
		case "zai-light":
			return theme.ZaiLight()
		}
	}
	if v.deps.Palette != nil {
		return v.deps.Palette()
	}
	return currentPalette()
}
