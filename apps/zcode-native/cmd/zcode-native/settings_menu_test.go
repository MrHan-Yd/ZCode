package main

import (
	"github.com/egoist/mygo"
	"testing"
	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

func TestSettingsMenuRebindingAndRecordingExclusivity(t *testing.T) {
	shortcuts := app.NewShortcutController(nil)
	menu := newSettingsMenu(shortcuts)
	item := &mygo.MenuItem{}
	menu.items[contracts.ShortcutCommandOpenWorkspace] = item
	menu.Refresh()
	menu.Apply()
	if item.Accelerator != "CmdOrCtrl+o" {
		t.Fatal(item.Accelerator)
	}
	menu.SetRecording(true)
	if item.Accelerator != "" {
		t.Fatal("recording did not remove accelerator")
	}
	shortcuts.SetOverrides(map[string][]string{"openWorkspace": {"Ctrl+Shift+w"}})
	menu.Refresh()
	menu.Apply()
	if item.Accelerator != "" {
		t.Fatal("refresh reinstalled accelerator during recording")
	}
	menu.SetRecording(false)
	if item.Accelerator != "Ctrl+Shift+w" {
		t.Fatal("recording did not restore latest binding")
	}
	shortcuts.SetOverrides(map[string][]string{"openWorkspace": {}})
	menu.Refresh()
	menu.Apply()
	if item.Accelerator != "" {
		t.Fatal("explicit unassigned reverted to default")
	}
}
