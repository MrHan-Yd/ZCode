package workbench

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type mentionTestSource struct {
	files []contracts.FileEntry
	tasks []contracts.TaskListItem
}

func (s *mentionTestSource) ListTaskList(context.Context, contracts.TaskListQuery) (contracts.TaskListResult, error) {
	return contracts.TaskListResult{Items: s.tasks}, nil
}

func (s *mentionTestSource) MutateTask(context.Context, contracts.TaskAddress, contracts.TaskMutation) (contracts.TaskMeta, error) {
	return contracts.TaskMeta{}, nil
}

func (s *mentionTestSource) SearchWorkspaceFiles(context.Context, string, string, string, int) ([]contracts.FileEntry, error) {
	return s.files, nil
}

func (s *mentionTestSource) LoadWorkspaceSettings(context.Context) (contracts.WorkspaceSettings, error) {
	return contracts.WorkspaceSettings{}, nil
}

func (s *mentionTestSource) SaveRecentProjects(context.Context, []string) error { return nil }

func (s *mentionTestSource) SubscribeWorkspaceEvents(context.Context, contracts.WorkspaceScope) (ports.EventStream, error) {
	return nil, nil
}

type mentionTestCatalog struct {
	items map[contracts.MentionCategory][]contracts.MentionCandidate
}

func (c *mentionTestCatalog) ListMentionCandidates(
	_ context.Context,
	_ contracts.DraftScope,
	category contracts.MentionCategory,
	_ string,
	_ int,
) ([]contracts.MentionCandidate, bool, error) {
	return c.items[category], false, nil
}

func newMentionTestController(files []contracts.FileEntry, catalog app.MentionCatalog) *app.MentionController {
	return app.NewMentionController(&mentionTestSource{files: files}, catalog, nil)
}

func waitWorkbenchText(t *testing.T, tester *ui.Tester, text string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if tester.HasText(text) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待界面出现 %q 超时", text)
}

func TestDraftMentionPanelAcceptsFileWithKeyboard(t *testing.T) {
	file := contracts.FileEntry{Name: "a.ts", Path: "/tmp/nd13/src/a.ts", RelativePath: "src/a.ts", Type: "file"}
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.Mentions = newMentionTestController([]contracts.FileEntry{file}, nil)
	})
	tester.Type("@a")
	tester.Frame()
	waitWorkbenchText(t, tester, "a.ts")
	tester.Key(0, ui.KeyEnter)
	tester.Frame()

	if got := draftInputValue(t, tester); got != "@a.ts " {
		t.Fatalf("键盘接受后应替换 token 并补空格: %q", got)
	}
	references := draftSnapshot(view.deps, scope).References
	if len(references) != 1 || references[0].Kind != contracts.ReferenceKindFile ||
		references[0].Destination != "src/a.ts" || references[0].Token != "@a.ts" {
		t.Fatalf("应写入文件结构化引用: %+v", references)
	}
	tester.Frame()
	if !tester.HasText("引用") || !tester.HasText("移除") {
		t.Fatal("应显示引用 chip 与移除入口")
	}
}

func TestDraftMentionPanelClickAndRemoveReference(t *testing.T) {
	file := contracts.FileEntry{Name: "a.ts", Path: "/tmp/nd13/src/a.ts", RelativePath: "src/a.ts", Type: "file"}
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.Mentions = newMentionTestController([]contracts.FileEntry{file}, nil)
	})
	tester.Type("@")
	tester.Frame()
	waitWorkbenchText(t, tester, "a.ts")
	if err := tester.Click("a.ts"); err != nil {
		t.Fatalf("点击候选失败: %v", err)
	}
	tester.Frame()
	if got := draftInputValue(t, tester); got != "@a.ts " {
		t.Fatalf("点击候选应插入 token: %q", got)
	}
	if len(draftSnapshot(view.deps, scope).References) != 1 {
		t.Fatal("点击候选应写入引用")
	}
	tester.Frame()
	if err := tester.Click("移除"); err != nil {
		t.Fatalf("点击移除失败: %v", err)
	}
	tester.Frame()
	if len(draftSnapshot(view.deps, scope).References) != 0 {
		t.Fatal("移除后引用应清空")
	}
}

func TestDraftMentionEscapeClosesAndDoesNotSend(t *testing.T) {
	submits := 0
	file := contracts.FileEntry{Name: "a.ts", Path: "/tmp/nd13/a.ts", RelativePath: "a.ts", Type: "file"}
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.Mentions = newMentionTestController([]contracts.FileEntry{file}, nil)
		deps.SubmitDraft = func(contracts.ComposerDraft) error {
			submits++
			return nil
		}
	})
	tester.Type("@a")
	tester.Frame()
	waitWorkbenchText(t, tester, "a.ts")
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if tester.HasText("a.ts") && !tester.HasText("@a") {
		t.Fatal("Escape 应关闭候选面板")
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if submits != 1 {
		t.Fatalf("关闭面板后 Enter 应恢复发送，实际 %d", submits)
	}
	if len(draftSnapshot(view.deps, scope).References) != 0 {
		t.Fatal("Escape 不应写入引用")
	}
}

func TestDraftMentionTailReplacementAndPromptInsert(t *testing.T) {
	prompts := &mentionTestCatalog{items: map[contracts.MentionCategory][]contracts.MentionCandidate{
		contracts.MentionCategoryPrompts: {{
			ID: "prompt:goal", Category: contracts.MentionCategoryPrompts,
			Label: "Goal", Value: "goal", Markdown: "把目标写清楚",
		}},
	}}
	_, tester, _ := setupDraftView(t, func(deps *Deps) {
		deps.Mentions = newMentionTestController(nil, prompts)
	})
	tester.Type("x ;go")
	tester.Frame()
	waitWorkbenchText(t, tester, "Goal")
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := draftInputValue(t, tester); got != "x 把目标写清楚" {
		t.Fatalf("提示词应替换 token 并直接插入正文: %q", got)
	}
}

func TestDraftMentionSelectionMovesWithArrows(t *testing.T) {
	files := []contracts.FileEntry{
		{Name: "a.ts", Path: "/tmp/nd13/a.ts", RelativePath: "a.ts", Type: "file"},
		{Name: "b.ts", Path: "/tmp/nd13/b.ts", RelativePath: "b.ts", Type: "file"},
	}
	_, tester, _ := setupDraftView(t, func(deps *Deps) {
		deps.Mentions = newMentionTestController(files, nil)
	})
	tester.Type("@")
	tester.Frame()
	waitWorkbenchText(t, tester, "a.ts")
	tester.Key(0, ui.KeyDown)
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := draftInputValue(t, tester); got != "@b.ts " {
		t.Fatalf("Down 后应接受第二个候选: %q", got)
	}
}

func TestDraftMentionNotTriggeredInsideCodeSemicolon(t *testing.T) {
	prompts := &mentionTestCatalog{items: map[contracts.MentionCategory][]contracts.MentionCandidate{
		contracts.MentionCategoryPrompts: {{
			ID: "prompt:goal", Category: contracts.MentionCategoryPrompts,
			Label: "Goal", Value: "goal", Markdown: "content",
		}},
	}}
	_, tester, _ := setupDraftView(t, func(deps *Deps) {
		deps.Mentions = newMentionTestController(nil, prompts)
	})
	tester.Type("foo;bar")
	tester.Frame()
	tester.Frame()
	if tester.HasText("Goal") {
		t.Fatal("紧贴正文的分号不应打开提示词面板")
	}
}

func TestDraftMentionToolbarInsertsTrigger(t *testing.T) {
	file := contracts.FileEntry{Name: "a.ts", Path: "/tmp/nd13/a.ts", RelativePath: "a.ts", Type: "file"}
	_, tester, _ := setupDraftView(t, func(deps *Deps) {
		deps.Mentions = newMentionTestController([]contracts.FileEntry{file}, nil)
	})
	if err := tester.Click("＋"); err != nil {
		t.Fatalf("点击 + 入口失败: %v", err)
	}
	tester.Frame()
	if err := tester.Click("文件 @"); err != nil {
		t.Fatalf("点击文件分组失败: %v", err)
	}
	tester.Frame()
	if got := draftInputValue(t, tester); got != "@" {
		t.Fatalf("+ 入口应插入触发符: %q", got)
	}
	waitWorkbenchText(t, tester, "a.ts")
	if !tester.Focused("新任务草稿") {
		t.Log("toolbar 后草稿未获得焦点")
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := draftInputValue(t, tester); got != "@a.ts " {
		t.Fatalf("+ 入口后应可继续选择候选: %q", got)
	}
}

func TestDraftMentionComposingDoesNotOpenOrAccept(t *testing.T) {
	submits := 0
	file := contracts.FileEntry{Name: "a.ts", Path: "/tmp/nd13/a.ts", RelativePath: "a.ts", Type: "file"}
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.Mentions = newMentionTestController([]contracts.FileEntry{file}, nil)
		deps.SubmitDraft = func(contracts.ComposerDraft) error {
			submits++
			return nil
		}
	})
	tester.Type("@a")
	tester.Frame()
	waitWorkbenchText(t, tester, "a.ts")
	tester.Compose("中", 1)
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if submits != 0 {
		t.Fatalf("组合中 Enter 不应发送，实际 %d", submits)
	}
	if len(draftSnapshot(view.deps, scope).References) != 0 {
		t.Fatal("组合中 Enter 不应接受候选")
	}
	tester.Compose("", 0)
	tester.Frame()
}
