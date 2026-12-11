package contracts

import (
	"testing"
)

func mentionCandidate(id string, category MentionCategory, label, value string, keywords ...string) MentionCandidate {
	return MentionCandidate{
		ID: id, Category: category, Label: label, Value: value, Markdown: value, Keywords: keywords,
	}
}

func TestMentionCategoriesForTrigger(t *testing.T) {
	cases := map[MentionTrigger][]MentionCategory{
		MentionTriggerFile:    {MentionCategoryPlugins, MentionCategoryFiles, MentionCategoryWhiteboard},
		MentionTriggerSession: {MentionCategorySessions},
		MentionTriggerSkill:   {MentionCategorySkills},
		MentionTriggerSlash:   {MentionCategoryCommands},
		MentionTriggerPrompt:  {MentionCategoryPrompts},
	}
	for trigger, want := range cases {
		got := MentionCategoriesForTrigger(trigger)
		if len(got) != len(want) {
			t.Fatalf("%s 分组数量不一致: %v", trigger, got)
		}
		for index := range want {
			if got[index] != want[index] {
				t.Fatalf("%s 分组顺序不一致: %v", trigger, got)
			}
		}
	}
}

func TestFilterMentionCandidatesScoring(t *testing.T) {
	items := []MentionCandidate{
		mentionCandidate("1", MentionCategoryFiles, "goal.md", "docs/goal.md"),
		mentionCandidate("2", MentionCategoryFiles, "go.mod", "go.mod"),
		mentionCandidate("3", MentionCategoryFiles, "logo.svg", "assets/logo.svg"),
	}
	ordered := FilterMentionCandidates(items, "go")
	if len(ordered) != 3 || ordered[0].ID != "2" || ordered[1].ID != "1" || ordered[2].ID != "3" {
		t.Fatalf("前缀应优先于子串: %v", ordered)
	}
	subsequence := FilterMentionCandidates(items, "lgs")
	if len(subsequence) != 1 || subsequence[0].ID != "3" {
		t.Fatalf("子序列应命中 logo: %v", subsequence)
	}
	cjk := []MentionCandidate{
		mentionCandidate("a", MentionCategorySkills, "浏览器操作", "browser"),
		mentionCandidate("b", MentionCategorySkills, "打开浏览器", "open-browser"),
	}
	ordered = FilterMentionCandidates(cjk, "浏器")
	if len(ordered) != 0 {
		t.Fatalf("中文 query 不应做子序列匹配: %v", ordered)
	}
	ordered = FilterMentionCandidates(cjk, "浏览器")
	if len(ordered) != 2 || ordered[0].ID != "a" || ordered[1].ID != "b" {
		t.Fatalf("中文子串应命中且前缀优先: %v", ordered)
	}
	if best := BestMentionCandidateIndex(items, "go"); best != 1 {
		t.Fatalf("最佳候选应为 go.mod，实际 %d", best)
	}
	if best := BestMentionCandidateIndex(items, ""); best != 0 {
		t.Fatalf("空 query 默认第一个，实际 %d", best)
	}
}

func TestBuildMentionGroupsLimitsAndVisibility(t *testing.T) {
	items := []MentionCandidate{
		CandidateFromFile(FileEntry{Name: "a.ts", Path: "/w/a.ts", RelativePath: "a.ts", Type: "file"}),
		CandidateFromFile(FileEntry{Name: "b.ts", Path: "/w/b.ts", RelativePath: "b.ts", Type: "file"}),
		CandidateFromFile(FileEntry{Name: "c.ts", Path: "/w/c.ts", RelativePath: "c.ts", Type: "file"}),
		CandidateFromFile(FileEntry{Name: "d.ts", Path: "/w/d.ts", RelativePath: "d.ts", Type: "file"}),
	}
	groups := BuildMentionGroups(MentionTriggerFile, "", items)
	if len(groups) != 3 || groups[0].Category != MentionCategoryPlugins ||
		groups[1].Category != MentionCategoryFiles || groups[2].Category != MentionCategoryWhiteboard {
		t.Fatalf("分组顺序不一致: %+v", groups)
	}
	if len(groups[1].Items) != MentionGroupPreviewLimit {
		t.Fatalf("空 query 每组应只保留预览条数: %d", len(groups[1].Items))
	}
	if len(groups[0].Items) != 0 {
		t.Fatal("空分组不应有候选")
	}
	flat := FlattenMentionGroups(groups)
	if len(flat) != MentionGroupPreviewLimit {
		t.Fatalf("扁平候选只应包含可见分组: %d", len(flat))
	}
	all := BuildMentionGroups(MentionTriggerFile, "d", items)
	flat = FlattenMentionGroups(all)
	if len(flat) != 1 || flat[0].Label != "d.ts" {
		t.Fatalf("有 query 时应返回全部匹配: %+v", flat)
	}
}

func TestMentionCandidateMappingKeepsIdentity(t *testing.T) {
	file := CandidateFromFile(FileEntry{
		Name: "a.ts", Path: "/tmp/w/src/a.ts", RelativePath: "src/a.ts", Type: "file",
	})
	if file.Label != "a.ts" || file.Value != "src/a.ts" || file.RelativePath != "src/a.ts" {
		t.Fatalf("文件候选 label/value 不一致: %+v", file)
	}
	if file.InsertionText() != "@a.ts" {
		t.Fatalf("文件插入 token 应为 @basename: %q", file.InsertionText())
	}
	if file.ReferenceDestination() != "src/a.ts" {
		t.Fatalf("文件身份应为 relativePath: %q", file.ReferenceDestination())
	}
	if file.Validate() != nil {
		t.Fatalf("文件候选应合法: %v", file.Validate())
	}
	plugin := MentionCandidate{
		ID: "plugin:p@m", Category: MentionCategoryPlugins, Label: "P", Value: "p@m",
		Markdown: BuildPluginMentionMarkdown("P", "p@m"), PluginID: "p@m",
	}
	if plugin.InsertionText() != "@P" || plugin.ReferenceDestination() != "p@m" ||
		plugin.ReferenceKind() != ReferenceKindPlugin {
		t.Fatalf("plugin 候选身份映射不一致: %+v", plugin)
	}
	task := CandidateFromTask(TaskListItem{TaskMeta: TaskMeta{
		TaskID: "sess_1", Title: "修复登录", WorkspacePath: "/tmp/w",
	}})
	if task.InsertionText() != "#sess_1" || task.Markdown != "[#修复登录](#sess_1)" {
		t.Fatalf("会话候选应由 # 触发且 label 只展示: %+v", task)
	}
	prompt := MentionCandidate{
		ID: "prompt:p1", Category: MentionCategoryPrompts, Label: "Review", Value: "p1",
		Markdown: "请帮我审查代码",
	}
	if prompt.InsertionText() != "请帮我审查代码" || prompt.CanonicalMarkdown() != "" {
		t.Fatalf("提示词候选应直接插入正文: %+v", prompt)
	}
}

func TestCandidateFromPrompt(t *testing.T) {
	alias := "review"
	summary := PromptTemplateSummary{
		ID:             "pl_1",
		Title:          "代码审查",
		ContentPreview: "请审查这段代码",
		Tags:           []string{"review", "quality"},
		Alias:          &alias,
		CreatedAt:      1,
		UpdatedAt:      1,
	}
	candidate := CandidateFromPrompt(summary)
	if candidate.ID != "prompt:pl_1" || candidate.Category != MentionCategoryPrompts {
		t.Fatalf("prompt 候选身份错误: %+v", candidate)
	}
	if candidate.Label != "代码审查" || candidate.Description != "请审查这段代码" || candidate.Value != "pl_1" {
		t.Fatalf("prompt 候选字段错误: %+v", candidate)
	}
	if candidate.Markdown != "" {
		t.Fatalf("prompt 候选正文必须留空待异步 fetch: %q", candidate.Markdown)
	}
	if candidate.Source != "prompt-library" {
		t.Fatalf("prompt 候选来源错误: %q", candidate.Source)
	}
	if len(candidate.Keywords) != 4 || candidate.Keywords[0] != "代码审查" ||
		candidate.Keywords[1] != "review" || candidate.Keywords[2] != "review" ||
		candidate.Keywords[3] != "quality" {
		t.Fatalf("prompt 候选关键词错误: %#v", candidate.Keywords)
	}
	if err := candidate.Validate(); err != nil {
		t.Fatalf("prompt 候选应合法: %v", err)
	}
	noAlias := CandidateFromPrompt(PromptTemplateSummary{ID: "pl_2", Title: "T", CreatedAt: 1, UpdatedAt: 1})
	if len(noAlias.Keywords) != 1 || noAlias.Keywords[0] != "T" {
		t.Fatalf("无别名时关键词只保留标题: %#v", noAlias.Keywords)
	}
}
