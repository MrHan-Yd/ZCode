package contracts

import (
	"fmt"
	"strings"
)

// 本文件定义工作台前后导航的纯模型，对应 packages/ui/src/lib/taskNavigationHistory.ts。
// 只有 cursor 栈，不含 UI 或服务调用。

// NavEntryKind 是导航条目类型。
type NavEntryKind string

const (
	// NavEntryTask 是任务条目。
	NavEntryTask NavEntryKind = "task"
	// NavEntryAutomations 是自动页面条目（ND40 使用）。
	NavEntryAutomations NavEntryKind = "automations"
	// NavEntryPluginStore 是插件商店条目（ND33 使用）。
	NavEntryPluginStore NavEntryKind = "plugin-store"
)

// DefaultNavigationLimit 与原版 MAX_HISTORY 一致。
const DefaultNavigationLimit = 50

// NavEntry 是一条导航目标。
type NavEntry struct {
	Kind              NavEntryKind `json:"kind"`
	WorkspacePath     string       `json:"workspacePath,omitempty"`
	WorkspaceIdentity string       `json:"workspaceIdentity,omitempty"`
	TaskID            string       `json:"taskId,omitempty"`
}

// Key 返回条目身份，用于相邻去重与删除匹配。
func (e NavEntry) Key() string {
	switch e.Kind {
	case NavEntryTask:
		return "task:" + IdentityKey(e.WorkspaceIdentity, e.WorkspacePath) + ":" + e.TaskID
	default:
		return string(e.Kind)
	}
}

// Validate 校验条目形状。
func (e NavEntry) Validate() error {
	switch e.Kind {
	case NavEntryTask:
		if strings.TrimSpace(e.TaskID) == "" {
			return fmt.Errorf("task 导航条目缺少 taskId")
		}
		if strings.TrimSpace(e.WorkspacePath) == "" {
			return fmt.Errorf("task 导航条目缺少 workspacePath")
		}
		return nil
	case NavEntryAutomations, NavEntryPluginStore:
		return nil
	default:
		return fmt.Errorf("未知导航条目类型 %q", e.Kind)
	}
}

// NavigationHistory 是 cursor 栈：Push 截断前进历史，相邻重复不重复入栈。
type NavigationHistory struct {
	entries []NavEntry
	cursor  int
	limit   int
}

// NewNavigationHistory 构造空历史；limit<=0 使用默认上限。
func NewNavigationHistory(limit int) *NavigationHistory {
	if limit <= 0 {
		limit = DefaultNavigationLimit
	}
	return &NavigationHistory{cursor: -1, limit: limit}
}

// Push 追加一个条目。
func (h *NavigationHistory) Push(entry NavEntry) error {
	if err := entry.Validate(); err != nil {
		return err
	}
	if h.cursor >= 0 && h.entries[h.cursor].Key() == entry.Key() {
		return nil
	}
	// 新导航截断前进历史，避免 back 进入已失效分支。
	if h.cursor+1 < len(h.entries) {
		h.entries = h.entries[:h.cursor+1]
	}
	h.entries = append(h.entries, entry)
	if len(h.entries) > h.limit {
		drop := len(h.entries) - h.limit
		h.entries = append([]NavEntry(nil), h.entries[drop:]...)
	}
	h.cursor = len(h.entries) - 1
	return nil
}

// Current 返回当前条目。
func (h *NavigationHistory) Current() (NavEntry, bool) {
	if h.cursor < 0 || h.cursor >= len(h.entries) {
		return NavEntry{}, false
	}
	return h.entries[h.cursor], true
}

// CanGoBack 判断是否存在更早条目。
func (h *NavigationHistory) CanGoBack() bool { return h.cursor > 0 }

// CanGoForward 判断是否存在更晚条目。
func (h *NavigationHistory) CanGoForward() bool { return h.cursor >= 0 && h.cursor+1 < len(h.entries) }

// Back 后退一格；已失效目标由 exists 判定并移除，直到找到有效条目。
func (h *NavigationHistory) Back(exists func(NavEntry) bool) (NavEntry, bool) {
	return h.step(-1, exists)
}

// Forward 前进一格；已失效目标由 exists 判定并移除。
func (h *NavigationHistory) Forward(exists func(NavEntry) bool) (NavEntry, bool) {
	return h.step(1, exists)
}

func (h *NavigationHistory) step(direction int, exists func(NavEntry) bool) (NavEntry, bool) {
	if h.cursor < 0 || h.cursor >= len(h.entries) {
		return NavEntry{}, false
	}
	index := h.cursor + direction
	for index >= 0 && index < len(h.entries) {
		if exists == nil || exists(h.entries[index]) {
			h.cursor = index
			return h.entries[index], true
		}
		// 目标已失效：先从历史移除，再继续同方向寻找。
		h.entries = append(h.entries[:index], h.entries[index+1:]...)
		if direction < 0 {
			h.cursor--
			index--
		}
		// 前进时后续元素前移到 index，下一次循环直接检查同一下标。
	}
	return NavEntry{}, false
}

// RemoveTask 删除与给定任务匹配的条目；当前条目被删时 cursor 前移。
func (h *NavigationHistory) RemoveTask(workspacePath, workspaceIdentity, taskID string) {
	target := NavEntry{
		Kind:              NavEntryTask,
		WorkspacePath:     workspacePath,
		WorkspaceIdentity: workspaceIdentity,
		TaskID:            taskID,
	}.Key()
	kept := make([]NavEntry, 0, len(h.entries))
	cursor := h.cursor
	for index, entry := range h.entries {
		if entry.Key() == target {
			if index <= cursor {
				cursor--
			}
			continue
		}
		kept = append(kept, entry)
	}
	h.entries = kept
	if cursor >= len(h.entries) {
		cursor = len(h.entries) - 1
	}
	h.cursor = cursor
}

// Entries 返回条目副本，供持久化或测试观察。
func (h *NavigationHistory) Entries() []NavEntry {
	return append([]NavEntry(nil), h.entries...)
}

// Cursor 返回当前下标，空历史为 -1。
func (h *NavigationHistory) Cursor() int { return h.cursor }
