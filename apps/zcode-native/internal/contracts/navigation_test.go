package contracts

import "testing"

func taskEntry(path, identity, taskID string) NavEntry {
	return NavEntry{Kind: NavEntryTask, WorkspacePath: path, WorkspaceIdentity: identity, TaskID: taskID}
}

func TestNavigationPushAndTruncateForward(t *testing.T) {
	history := NewNavigationHistory(0)
	for _, entry := range []NavEntry{taskEntry("/w", "id", "a"), taskEntry("/w", "id", "b"), taskEntry("/w", "id", "c")} {
		if err := history.Push(entry); err != nil {
			t.Fatalf("push 失败: %v", err)
		}
	}
	if !history.CanGoBack() || history.CanGoForward() {
		t.Fatal("初始应只能后退")
	}
	if _, ok := history.Back(nil); !ok {
		t.Fatal("应能后退")
	}
	if err := history.Push(taskEntry("/w", "id", "d")); err != nil {
		t.Fatalf("push 失败: %v", err)
	}
	if history.CanGoForward() {
		t.Fatal("新导航应截断前进历史")
	}
	current, _ := history.Current()
	if current.TaskID != "d" {
		t.Fatalf("当前应为 d: %+v", current)
	}
}

func TestNavigationAdjacentDedupe(t *testing.T) {
	history := NewNavigationHistory(0)
	entry := taskEntry("/w", "id", "a")
	for index := 0; index < 3; index++ {
		if err := history.Push(entry); err != nil {
			t.Fatalf("push 失败: %v", err)
		}
	}
	if len(history.Entries()) != 1 {
		t.Fatalf("相邻重复不应入栈: %v", history.Entries())
	}
}

func TestNavigationBackSkipsDeletedTarget(t *testing.T) {
	history := NewNavigationHistory(0)
	for _, id := range []string{"a", "b", "c"} {
		_ = history.Push(taskEntry("/w", "id", id))
	}
	exists := func(entry NavEntry) bool { return entry.TaskID != "b" }
	target, ok := history.Back(exists)
	if !ok || target.TaskID != "a" {
		t.Fatalf("应跳过已删除的 b 到 a: %+v %v", target, ok)
	}
	for _, entry := range history.Entries() {
		if entry.TaskID == "b" {
			t.Fatal("已删除目标应从历史移除")
		}
	}
	if _, ok := history.Back(exists); ok {
		t.Fatal("a 之前不应还有条目")
	}
}

func TestNavigationForwardSkipsDeletedTarget(t *testing.T) {
	history := NewNavigationHistory(0)
	for _, id := range []string{"a", "b", "c"} {
		_ = history.Push(taskEntry("/w", "id", id))
	}
	_, _ = history.Back(nil)
	_, _ = history.Back(nil)
	exists := func(entry NavEntry) bool { return entry.TaskID != "b" }
	target, ok := history.Forward(exists)
	if !ok || target.TaskID != "c" {
		t.Fatalf("应跳过已删除的 b 到 c: %+v %v", target, ok)
	}
}

func TestNavigationRemoveTask(t *testing.T) {
	history := NewNavigationHistory(0)
	_ = history.Push(taskEntry("/w", "id-a", "a"))
	_ = history.Push(taskEntry("/w", "id-a", "b"))
	history.RemoveTask("/w", "id-a", "b")
	current, _ := history.Current()
	if current.TaskID != "a" || len(history.Entries()) != 1 {
		t.Fatalf("删除当前条目后应回到 a: %+v", history.Entries())
	}
	// 同路径不同 identity 不受影响。
	_ = history.Push(taskEntry("/w", "id-b", "b"))
	history.RemoveTask("/w", "id-a", "b")
	if len(history.Entries()) != 2 {
		t.Fatalf("identity 不同的 b 不应被删: %v", history.Entries())
	}
}

func TestNavigationLimit(t *testing.T) {
	history := NewNavigationHistory(2)
	for _, id := range []string{"a", "b", "c"} {
		_ = history.Push(taskEntry("/w", "id", id))
	}
	if len(history.Entries()) != 2 {
		t.Fatalf("应保留上限内条目: %v", history.Entries())
	}
	current, _ := history.Current()
	if current.TaskID != "c" {
		t.Fatalf("当前应是最新条目: %+v", current)
	}
}
