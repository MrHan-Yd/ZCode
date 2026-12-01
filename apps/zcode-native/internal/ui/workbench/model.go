package workbench

import (
	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

// RowKind 是命令中心结果行的类型。
type RowKind string

const (
	// RowHeader 是分区标题行。
	RowHeader RowKind = "header"
	// RowCommand 是命令行。
	RowCommand RowKind = "command"
	// RowTask 是会话行。
	RowTask RowKind = "task"
	// RowFile 是文件行。
	RowFile RowKind = "file"
	// RowMore 是“显示更多”行。
	RowMore RowKind = "more"
)

// Row 是命令中心的一行结果。
type Row struct {
	Kind      RowKind
	Label     string
	Detail    string
	Disabled  bool
	CommandID string
	Task      contracts.TaskListItem
	File      contracts.FileEntry
	Section   string
}

// BuildCommandRows 把命令中心快照展开为分区行。
//
// 全部范围只预览前 3 条并按需追加“更多”；显式分区显示完整上限内结果。
func BuildCommandRows(view app.CommandCenterView, expanded map[string]bool) []Row {
	rows := make([]Row, 0, len(view.Commands)+len(view.TaskItems)+len(view.Files)+6)
	all := view.ActiveScope == contracts.SearchScopeAll

	preview := func(section string, total int) (int, bool) {
		if !all || expanded[section] || total <= app.CommandSectionPreview {
			return total, false
		}
		return app.CommandSectionPreview, true
	}

	if len(view.Commands) > 0 {
		visible, more := preview("commands", len(view.Commands))
		rows = append(rows, Row{Kind: RowHeader, Label: "命令", Section: "commands"})
		for _, command := range view.Commands[:visible] {
			rows = append(rows, Row{
				Kind:      RowCommand,
				Label:     command.Title,
				Detail:    command.Shortcut,
				Disabled:  command.Disabled,
				CommandID: command.ID,
				Section:   "commands",
			})
		}
		if more {
			rows = append(rows, Row{Kind: RowMore, Label: "显示更多命令", Section: "commands"})
		}
	}

	if len(view.TaskItems) > 0 {
		visible, more := preview("conversations", len(view.TaskItems))
		rows = append(rows, Row{Kind: RowHeader, Label: "会话", Section: "conversations"})
		for _, item := range view.TaskItems[:visible] {
			rows = append(rows, Row{
				Kind:    RowTask,
				Label:   item.Title,
				Detail:  item.DisplaySnippet(),
				Task:    item,
				Section: "conversations",
			})
		}
		if more {
			rows = append(rows, Row{Kind: RowMore, Label: "显示更多会话", Section: "conversations"})
		}
	}

	if len(view.Files) > 0 {
		visible, more := preview("files", len(view.Files))
		rows = append(rows, Row{Kind: RowHeader, Label: "文件", Section: "files"})
		for _, entry := range view.Files[:visible] {
			rows = append(rows, Row{
				Kind:    RowFile,
				Label:   entry.RelativePath,
				Detail:  entry.Name,
				File:    entry,
				Section: "files",
			})
		}
		if more {
			rows = append(rows, Row{Kind: RowMore, Label: "显示更多文件", Section: "files"})
		}
	}

	return rows
}
