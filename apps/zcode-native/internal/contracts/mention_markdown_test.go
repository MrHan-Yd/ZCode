package contracts

import (
	"reflect"
	"testing"
)

func TestMCPMentionMarkdownKeepsDestinationIdentity(t *testing.T) {
	parts := ParseMentionMarkdown("请用 [@pgsql_9_nbtp_20261015](mcp://pgsql_9_nbtp_20261015) 查一下")
	want := []MentionPart{
		{Type: "text", Text: "请用 "},
		{Type: "mcp", Label: "pgsql_9_nbtp_20261015", Destination: "mcp://pgsql_9_nbtp_20261015", ServerName: "pgsql_9_nbtp_20261015"},
		{Type: "text", Text: " 查一下"},
	}
	if !reflect.DeepEqual(parts, want) {
		t.Fatalf("MCP 引用解析不一致:\n got %#v\nwant %#v", parts, want)
	}
	roundTrip := ParseMentionMarkdown(BuildMCPMentionMarkdown("mogo_9", "mogo_9"))
	if len(roundTrip) != 1 || roundTrip[0].Type != "mcp" || roundTrip[0].ServerName != "mogo_9" {
		t.Fatalf("MCP markdown 应无损往返: %#v", roundTrip)
	}
	invalid := ParseMentionMarkdown("[@bad](mcp://bad name)")
	if len(invalid) != 1 || invalid[0].Type != "mcp" || invalid[0].ServerName != "" {
		t.Fatalf("非法 mcp destination 应保持 display-only: %#v", invalid)
	}
}

func TestMentionMarkdownClassifiesFilePluginAndInlineTokens(t *testing.T) {
	if got := ParseMentionMarkdown("[@a.ts](./a.ts)"); len(got) != 1 || got[0].Type != "file" || got[0].Label != "a.ts" {
		t.Fatalf("普通文件引用解析失败: %#v", got)
	}
	plugin := ParseMentionMarkdown("[@Demo](plugin://demo@market)")
	if len(plugin) != 1 || plugin[0].Type != "plugin" || plugin[0].PluginID != "demo@market" {
		t.Fatalf("plugin 引用解析失败: %#v", plugin)
	}
	if !ValidatePluginStableID("demo@market") || ValidatePluginStableID("demo") {
		t.Fatal("plugin stable id 校验不一致")
	}
	inline := ParseMentionMarkdown("看 $review 和 /goal 还有 @planner 以及 #sess_abc")
	want := []MentionPart{
		{Type: "text", Text: "看 "},
		{Type: "skill", Label: "review"},
		{Type: "text", Text: " 和 "},
		{Type: "command", Label: "goal"},
		{Type: "text", Text: " 还有 "},
		{Type: "subagent", Label: "planner"},
		{Type: "text", Text: " 以及 "},
		{Type: "session", Label: "sess_abc"},
	}
	if !reflect.DeepEqual(inline, want) {
		t.Fatalf("行内 token 解析不一致:\n got %#v\nwant %#v", inline, want)
	}
}

func TestMentionMarkdownBuilders(t *testing.T) {
	file := BuildFileMentionMarkdown("src/a b.ts", "a b.ts", "file")
	if file != "[a b.ts](./src/a b.ts)" {
		t.Fatalf("文件 markdown 应补相对路径: %s", file)
	}
	dir := BuildFileMentionMarkdown("src/dir/", "dir", "directory")
	if dir != "[dir](./src/dir/)" {
		t.Fatalf("目录 markdown 应保留结尾斜杠: %s", dir)
	}
	if got := BuildSkillMentionMarkdown("review", ""); got != "$review" {
		t.Fatalf("无路径技能应退化为 $label: %s", got)
	}
	if got := BuildSkillMentionMarkdown("review", "skills/review"); got != "[$review](./skills/review)" {
		t.Fatalf("技能 markdown 不一致: %s", got)
	}
	if got := BuildSubagentMentionMarkdown("planner"); got != "@planner" {
		t.Fatalf("子代理 markdown 不一致: %s", got)
	}
	if got := BuildSessionMentionMarkdown("sess_1", ""); got != "#sess_1" {
		t.Fatalf("无 label 会话 markdown 不一致: %s", got)
	}
	if got := BuildSessionMentionMarkdown("sess_1", "修复登录"); got != "[#修复登录](#sess_1)" {
		t.Fatalf("会话 markdown 不一致: %s", got)
	}
	if got := BuildPluginMentionMarkdown("Demo", "demo@market"); got != "[@Demo](plugin://demo@market)" {
		t.Fatalf("plugin markdown 不一致: %s", got)
	}
	if got := BuildMCPMentionMarkdown("mogo", "mogo"); got != "[@mogo](mcp://mogo)" {
		t.Fatalf("mcp markdown 不一致: %s", got)
	}
	if got := BuildCommandMentionMarkdown("goal"); got != "/goal" {
		t.Fatalf("命令 markdown 不一致: %s", got)
	}
	escaped := ParseMentionMarkdown(BuildFileMentionMarkdown("a>b.ts", "a\\[b]c.ts", "file"))
	if len(escaped) != 1 || escaped[0].Label != "a\\[b]c.ts" {
		t.Fatalf("转义 label 应原样还原: %#v", escaped)
	}
}
