package workbench

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

func workflowNodeResultText(value any, diff bool) (string, string) {
	switch typed := value.(type) {
	case string:
		return truncateWorkflowLines(typed, workflowWorkspaceResultLines),
			truncateWorkflowLines(typed, workflowWorkspaceCopyLines)
	case []any:
		lines := make([]string, 0, len(typed))
		for index, item := range typed {
			if index >= workflowWorkspaceResultLines {
				break
			}
			lines = append(lines, workflowListItem(item))
		}
		text := strings.Join(lines, "\n")
		if len(typed) > workflowWorkspaceResultLines {
			text += fmt.Sprintf("\n… 另有 %d 条", len(typed)-workflowWorkspaceResultLines)
		}
		return text, strings.Join(lines, "\n")
	case map[string]any:
		if stdout, ok := typed["stdout"].(string); ok {
			stderr, _ := typed["stderr"].(string)
			text := truncateWorkflowLines(stdout, workflowWorkspaceResultLines)
			copyText := truncateWorkflowLines(stdout, workflowWorkspaceCopyLines)
			if strings.TrimSpace(stderr) != "" {
				text += "\n\n[stderr]\n" + truncateWorkflowLines(stderr, workflowWorkspaceResultLines)
			}
			return text, copyText
		}
		encoded, _ := json.MarshalIndent(typed, "", "  ")
		return truncateWorkflowLines(string(encoded), workflowWorkspaceResultLines),
			truncateWorkflowLines(string(encoded), workflowWorkspaceCopyLines)
	default:
		encoded, _ := json.Marshal(value)
		return truncateWorkflowLines(string(encoded), workflowWorkspaceResultLines),
			truncateWorkflowLines(string(encoded), workflowWorkspaceCopyLines)
	}
}

func workflowListItem(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case map[string]any:
		path, _ := typed["path"].(string)
		if path == "" {
			path, _ = typed["file"].(string)
		}
		line, _ := typed["line"].(float64)
		text, _ := typed["text"].(string)
		if text == "" {
			text, _ = typed["content"].(string)
		}
		if path != "" {
			if line > 0 {
				return fmt.Sprintf("%s:%d %s", path, int(line), text)
			}
			return strings.TrimSpace(path + " " + text)
		}
		encoded, _ := json.Marshal(typed)
		return string(encoded)
	default:
		encoded, _ := json.Marshal(value)
		return string(encoded)
	}
}

func truncateWorkflowLines(text string, limit int) string {
	lines := strings.Split(text, "\n")
	if len(lines) <= limit {
		return text
	}
	return strings.Join(lines[:limit], "\n") + fmt.Sprintf("\n… 已截断 %d 行", len(lines)-limit)
}

func formatWorkflowDuration(milliseconds int64) string {
	if milliseconds < 0 {
		return ""
	}
	duration := time.Duration(milliseconds) * time.Millisecond
	if duration < time.Second {
		return fmt.Sprintf("%dms", milliseconds)
	}
	if duration < time.Minute {
		return fmt.Sprintf("%.1fs", duration.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(duration.Minutes()), int(duration.Seconds())%60)
}

func joinWorkspacePath(root, relative string) string {
	return filepath.Join(root, relative)
}

func isAbsoluteWorkspacePath(path string) bool {
	return filepath.IsAbs(path)
}
