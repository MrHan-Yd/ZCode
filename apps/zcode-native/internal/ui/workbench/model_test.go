package workbench

import (
	"testing"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

func manyCommands(count int) []contracts.Command {
	commands := make([]contracts.Command, 0, count)
	for index := 0; index < count; index++ {
		commands = append(commands, contracts.Command{
			ID:      "c" + string(rune('a'+index)),
			Section: contracts.CommandSectionSuggested,
			Title:   "command",
		})
	}
	return commands
}

func manyTasks(count int) []contracts.TaskListItem {
	items := make([]contracts.TaskListItem, 0, count)
	for index := 0; index < count; index++ {
		items = append(items, contracts.TaskListItem{TaskMeta: contracts.TaskMeta{
			TaskID: "t" + string(rune('a'+index)), Title: "task", WorkspacePath: "/w",
		}})
	}
	return items
}

func manyFiles(count int) []contracts.FileEntry {
	files := make([]contracts.FileEntry, 0, count)
	for index := 0; index < count; index++ {
		files = append(files, contracts.FileEntry{Name: "f", RelativePath: "f", Type: "file"})
	}
	return files
}

func TestBuildCommandRowsPreviewsSections(t *testing.T) {
	view := app.CommandCenterView{
		HasQuery:    true,
		ActiveScope: contracts.SearchScopeAll,
		Commands:    manyCommands(5),
		TaskItems:   manyTasks(4),
		Files:       manyFiles(4),
	}
	rows := BuildCommandRows(view, nil)
	commands, tasks, files, more := 0, 0, 0, 0
	for _, row := range rows {
		switch row.Kind {
		case RowCommand:
			commands++
		case RowTask:
			tasks++
		case RowFile:
			files++
		case RowMore:
			more++
		}
	}
	if commands != 3 || tasks != 3 || files != 3 || more != 3 {
		t.Fatalf("全部范围应每区预览 3 条并各加一条更多: %d/%d/%d/%d", commands, tasks, files, more)
	}
}

func TestBuildCommandRowsExpandedAndExplicitScope(t *testing.T) {
	view := app.CommandCenterView{
		HasQuery:    true,
		ActiveScope: contracts.SearchScopeAll,
		Commands:    manyCommands(5),
	}
	rows := BuildCommandRows(view, map[string]bool{"commands": true})
	for _, row := range rows {
		if row.Kind == RowMore {
			t.Fatal("展开后不应再有更多行")
		}
	}
	if countRows(rows, RowCommand) != 5 {
		t.Fatalf("展开后应显示全部命令: %d", countRows(rows, RowCommand))
	}

	explicit := app.CommandCenterView{
		HasQuery:    true,
		ActiveScope: contracts.SearchScopeConversations,
		TaskItems:   manyTasks(6),
	}
	explicitRows := BuildCommandRows(explicit, nil)
	if countRows(explicitRows, RowTask) != 6 || countRows(explicitRows, RowMore) != 0 {
		t.Fatalf("显式分区应显示完整上限内结果: %+v", explicitRows)
	}
	if countRows(explicitRows, RowCommand) != 0 || countRows(explicitRows, RowFile) != 0 {
		t.Fatal("显式会话范围不应混入命令或文件")
	}
}

func TestBuildCommandRowsKeepsDisabledCommands(t *testing.T) {
	view := app.CommandCenterView{
		HasQuery:    true,
		ActiveScope: contracts.SearchScopeCommands,
		Commands: []contracts.Command{
			{ID: "disabled", Section: contracts.CommandSectionChat, Title: "新建任务", Disabled: true},
		},
	}
	rows := BuildCommandRows(view, nil)
	if len(rows) != 2 || rows[1].Kind != RowCommand || !rows[1].Disabled {
		t.Fatalf("禁用命令应可见且标记: %+v", rows)
	}
	if rows := BuildCommandRows(app.CommandCenterView{}, nil); len(rows) != 0 {
		t.Fatalf("空快照不应产生行: %+v", rows)
	}
}

func TestScopeTabsMapping(t *testing.T) {
	for index, scope := range scopeTabs {
		if got := scopeIndex(scope); got != index {
			t.Fatalf("scope %q 下标错误: %d", scope, got)
		}
		if got := scopeAt(index); got != scope {
			t.Fatalf("下标 %d 映射错误: %q", index, got)
		}
	}
	if got := scopeAt(99); got != contracts.SearchScopeAll {
		t.Fatalf("越界下标应回退全部: %q", got)
	}
}

func countRows(rows []Row, kind RowKind) int {
	count := 0
	for _, row := range rows {
		if row.Kind == kind {
			count++
		}
	}
	return count
}
