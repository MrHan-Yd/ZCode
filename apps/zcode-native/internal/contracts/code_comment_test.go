package contracts

import (
	"strings"
	"testing"
)

func TestCodeCommentValidate(t *testing.T) {
	valid := CodeComment{SourcePath: "/w/a.go", StartLine: 3, EndLine: 4,
		SelectedText: "func main() {}", Comment: "这里需要错误处理"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法评论被拒绝: %v", err)
	}
	cases := []CodeComment{
		{StartLine: 1, EndLine: 1, SelectedText: "x", Comment: "c"},
		{SourcePath: "/w/a.go", StartLine: 0, SelectedText: "x", Comment: "c"},
		{SourcePath: "/w/a.go", StartLine: 2, EndLine: 1, SelectedText: "x", Comment: "c"},
		{SourcePath: "/w/a.go", StartLine: 1, EndLine: 1, Comment: "c"},
		{SourcePath: "/w/a.go", StartLine: 1, EndLine: 1, SelectedText: "x"},
		{SourcePath: "/w/a.go", StartLine: 1, EndLine: 1,
			SelectedText: strings.Repeat("x", MaxContextReferenceTextSize+1), Comment: "c"},
	}
	for index, comment := range cases {
		if err := comment.Validate(); err == nil {
			t.Fatalf("非法评论 %d 应被拒绝: %+v", index, comment)
		}
	}
}

func TestBuildCodeCommentMarkdownMatchesUpstream(t *testing.T) {
	comment := CodeComment{SourcePath: "/w/a.go", StartLine: 3, EndLine: 5,
		SelectedText: "  a\n  b  ", Comment: " 需要修复 "}
	want := "## Comment\nFile: /w/a.go\nSide: R\nLines: 3-5\nSelected text:\n```\na\n  b\n```\nComment:\n需要修复\n"
	if got := comment.BuildCodeCommentMarkdown(); got != want {
		t.Fatalf("markdown = %q, want %q", got, want)
	}
}

func TestNewCodeCommentReference(t *testing.T) {
	scope := ReferenceScope{WorkspacePath: "/w", WorkspaceIdentity: "id-1"}
	record := NewCodeComment(scope, `C:\w\src\a.go`, 7, 7, "fmt.Println()", "不要打印")
	reference, err := NewCodeCommentReference(ReferenceScope{}, record)
	if err != nil {
		t.Fatalf("构造引用失败: %v", err)
	}
	if reference.Kind != ReferenceKindCodeComment {
		t.Fatalf("kind = %q", reference.Kind)
	}
	if reference.Destination != "C:/w/src/a.go" {
		t.Fatalf("destination = %q", reference.Destination)
	}
	if reference.Metadata.WorkspacePath != "/w" || reference.Metadata.WorkspaceIdentity != "id-1" {
		t.Fatalf("scope metadata = %+v", reference.Metadata)
	}
	if reference.Context == nil || reference.Context.StartLine != 7 ||
		reference.Context.EndLine != 7 || reference.Context.Comment != "不要打印" ||
		reference.Context.SourcePath != "C:/w/src/a.go" {
		t.Fatalf("context = %+v", reference.Context)
	}
	if err := reference.Validate(); err != nil {
		t.Fatalf("引用应通过校验: %v", err)
	}
	// 内容相同但工作区不同时 ID 必须不同，避免跨 scope 串评论。
	other := NewCodeComment(ReferenceScope{WorkspacePath: "/other"}, `/w/a.go`, 1, 1, "x", "y")
	first := NewCodeComment(scope, `/w/a.go`, 1, 1, "x", "y")
	if other.ID == first.ID {
		t.Fatal("不同 workspace 的评论 ID 不应相同")
	}
}

func TestNewCodeCommentReferenceRejectsEmptyComment(t *testing.T) {
	record := NewCodeComment(ReferenceScope{WorkspacePath: "/w"}, "/w/a.go", 1, 1, "code", "  ")
	if _, err := NewCodeCommentReference(ReferenceScope{}, record); err == nil {
		t.Fatal("空评论应被拒绝")
	}
}
