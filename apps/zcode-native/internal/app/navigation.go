package app

import (
	"sync"

	"zcode-native/internal/contracts"
)

// NavigationController 把纯 cursor 栈接到 workspace/任务选中上。
//
// 历史目标失效判定读取 TaskListController 缓存；未知任务不驱逐历史。
type NavigationController struct {
	workspaces *WorkspaceController
	tasks      *TaskListController
	notify     func()

	mu      sync.Mutex
	history *contracts.NavigationHistory
}

// NewNavigationController 构造导航控制器。
func NewNavigationController(workspaces *WorkspaceController, tasks *TaskListController, notify func()) *NavigationController {
	return &NavigationController{
		workspaces: workspaces,
		tasks:      tasks,
		notify:     notify,
		history:    contracts.NewNavigationHistory(contracts.DefaultNavigationLimit),
	}
}

// VisitTask 选中任务并写入历史。
func (n *NavigationController) VisitTask(address contracts.TaskAddress) error {
	if n == nil {
		return ErrWorkbenchUnavailable
	}
	if err := address.Validate(); err != nil {
		return err
	}
	entry := contracts.NavEntry{
		Kind:              contracts.NavEntryTask,
		WorkspacePath:     address.WorkspacePath,
		WorkspaceIdentity: address.WorkspaceIdentity,
		TaskID:            address.TaskID,
	}
	n.mu.Lock()
	err := n.history.Push(entry)
	n.mu.Unlock()
	if err != nil {
		return err
	}
	n.apply(entry)
	return nil
}

// Back 后退到上一个仍有效的目标。
func (n *NavigationController) Back() (contracts.NavEntry, bool) {
	return n.step(false)
}

// Forward 前进到下一个仍有效的目标。
func (n *NavigationController) Forward() (contracts.NavEntry, bool) {
	return n.step(true)
}

// CanGoBack 判断是否有更早条目。
func (n *NavigationController) CanGoBack() bool {
	if n == nil {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.history.CanGoBack()
}

// CanGoForward 判断是否有更晚条目。
func (n *NavigationController) CanGoForward() bool {
	if n == nil {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.history.CanGoForward()
}

// Current 返回当前导航目标。
func (n *NavigationController) Current() (contracts.NavEntry, bool) {
	if n == nil {
		return contracts.NavEntry{}, false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.history.Current()
}

// RemoveTask 从历史移除指定任务（例如软删除后）。
func (n *NavigationController) RemoveTask(address contracts.TaskAddress) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.history.RemoveTask(address.WorkspacePath, address.WorkspaceIdentity, address.TaskID)
	n.mu.Unlock()
}

// HistoryEntries 返回历史副本，供界面判断按钮可用性。
func (n *NavigationController) HistoryEntries() []contracts.NavEntry {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.history.Entries()
}

func (n *NavigationController) step(forward bool) (contracts.NavEntry, bool) {
	if n == nil {
		return contracts.NavEntry{}, false
	}
	exists := func(entry contracts.NavEntry) bool {
		if entry.Kind != contracts.NavEntryTask {
			return true
		}
		if n.tasks == nil {
			return true
		}
		return n.tasks.TargetExists(contracts.TaskAddress{
			TaskID:            entry.TaskID,
			WorkspacePath:     entry.WorkspacePath,
			WorkspaceIdentity: entry.WorkspaceIdentity,
		})
	}
	n.mu.Lock()
	var entry contracts.NavEntry
	var ok bool
	if forward {
		entry, ok = n.history.Forward(exists)
	} else {
		entry, ok = n.history.Back(exists)
	}
	n.mu.Unlock()
	if ok {
		n.apply(entry)
	}
	return entry, ok
}

func (n *NavigationController) apply(entry contracts.NavEntry) {
	if entry.Kind != contracts.NavEntryTask {
		return
	}
	if n.workspaces != nil {
		key := contracts.IdentityKey(entry.WorkspaceIdentity, entry.WorkspacePath)
		n.workspaces.SetActive(key)
		n.workspaces.SetActiveTask(contracts.TaskAddress{
			TaskID:            entry.TaskID,
			WorkspacePath:     entry.WorkspacePath,
			WorkspaceIdentity: entry.WorkspaceIdentity,
		})
	}
	if n.notify != nil {
		n.notify()
	}
}
