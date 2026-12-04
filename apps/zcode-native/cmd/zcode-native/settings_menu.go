package main

import (
	"sync"

	"github.com/egoist/mygo"
	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

type settingsMenu struct {
	mu        sync.Mutex
	shortcuts *app.ShortcutController
	recording bool
	items     map[contracts.ShortcutCommandID]*mygo.MenuItem
	pending   bool
}

func newSettingsMenu(shortcuts *app.ShortcutController) *settingsMenu {
	return &settingsMenu{shortcuts: shortcuts, items: map[contracts.ShortcutCommandID]*mygo.MenuItem{}}
}

func (m *settingsMenu) Install(dispatch func(contracts.ShortcutCommandID)) {
	entries := []struct {
		id    contracts.ShortcutCommandID
		label string
	}{
		{contracts.ShortcutCommandNewTask, "新建任务"},
		{contracts.ShortcutCommandOpenWorkspace, "打开文件夹"},
		{contracts.ShortcutCommandCloseActiveContext, "关闭当前上下文"},
		{contracts.ShortcutCommandZoomIn, "放大"},
		{contracts.ShortcutCommandZoomOut, "缩小"},
		{contracts.ShortcutCommandResetZoom, "恢复缩放"},
	}
	m.mu.Lock()
	var items []*mygo.MenuItem
	for _, entry := range entries {
		id := entry.id
		item := &mygo.MenuItem{ID: string(id), Label: entry.label, Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			m.mu.Lock()
			recording := m.recording
			m.mu.Unlock()
			if !recording {
				dispatch(id)
			}
		}}
		if bindings := m.shortcuts.BindingsFor(id); len(bindings) > 0 && !m.recording {
			item.Accelerator = bindings[0]
		}
		m.items[id] = item
		items = append(items, item)
	}
	m.mu.Unlock()
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "工作台", Submenu: items},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleWindowMenu},
	}))
}

func (m *settingsMenu) Refresh() {
	m.mu.Lock()
	m.pending = true
	m.mu.Unlock()
}

func (m *settingsMenu) Apply() {
	type update struct {
		item        *mygo.MenuItem
		accelerator string
	}
	m.mu.Lock()
	if !m.pending {
		m.mu.Unlock()
		return
	}
	m.pending = false
	changes := make([]update, 0, len(m.items))
	for id, item := range m.items {
		accelerator := ""
		if !m.recording {
			if bindings := m.shortcuts.BindingsFor(id); len(bindings) > 0 {
				accelerator = bindings[0]
			}
		}
		changes = append(changes, update{item, accelerator})
	}
	m.mu.Unlock()
	for _, change := range changes {
		change.item.SetAccelerator(change.accelerator)
	}
}
func (m *settingsMenu) SetRecording(recording bool) {
	m.mu.Lock()
	if m.recording == recording {
		m.mu.Unlock()
		return
	}
	m.recording = recording
	m.mu.Unlock()
	m.Refresh()
	m.Apply()
}
