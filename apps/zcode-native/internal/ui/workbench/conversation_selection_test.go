package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

func TestConversationRowForSelectionMatchesRow(t *testing.T) {
	turn := conversationTurn{
		Inputs: []contracts.ConversationRow{{
			RowID: 3, Kind: contracts.RowUserInput, Text: "请解释这段代码",
		}},
		Work: []contracts.ConversationRow{{
			RowID: 4, Kind: contracts.RowAssistantText, Text: "这是解释正文",
		}},
	}
	row, ok := conversationRowForSelection(turn, "这是解释正文")
	if !ok || row.RowID != 4 {
		t.Fatalf("应匹配助手行: %+v %v", row, ok)
	}
	if _, ok := conversationRowForSelection(turn, "不存在的段落"); ok {
		t.Fatalf("未匹配段落不应返回行")
	}
}

func TestConversationRowForSelectionRejectsCrossRow(t *testing.T) {
	turn := conversationTurn{
		Work: []contracts.ConversationRow{
			{RowID: 1, Kind: contracts.RowAssistantText, Text: "共同前缀 A"},
			{RowID: 2, Kind: contracts.RowAssistantText, Text: "共同前缀 B"},
		},
	}
	if _, ok := conversationRowForSelection(turn, "共同前缀"); ok {
		t.Fatalf("跨行匹配应拒绝")
	}
}

func TestSelectedExcerptUsesRuneRange(t *testing.T) {
	part := ui.SelectedText{Text: "选中正文内容", Start: 1, End: 3}
	if excerpt := selectedExcerpt(part); excerpt != "中正" {
		t.Fatalf("选区截取错误: %q", excerpt)
	}
	if excerpt := selectedExcerpt(ui.SelectedText{Text: "abc", Start: 2, End: 2}); excerpt != "" {
		t.Fatalf("空选区应返回空串: %q", excerpt)
	}
}

func TestSelectionContentTypeMapping(t *testing.T) {
	cases := map[contracts.ConversationRowKind]contracts.SelectionContentType{
		contracts.RowUserInput:     contracts.SelectionContentUser,
		contracts.RowAssistantText: contracts.SelectionContentAssistant,
		contracts.RowReasoning:     contracts.SelectionContentReasoning,
		contracts.RowToolCall:      contracts.SelectionContentTool,
	}
	for kind, want := range cases {
		got, ok := selectionContentType(kind)
		if !ok || got != want {
			t.Fatalf("%s 映射错误: %s %v", kind, got, ok)
		}
	}
	if _, ok := selectionContentType(contracts.RowArtifact); ok {
		t.Fatalf("非正文行不应可引用")
	}
}
