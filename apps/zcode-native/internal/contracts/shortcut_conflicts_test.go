package contracts

import "testing"

func TestShortcutConflictsPhysicalHiddenReservedAndSteal(t *testing.T) {
	if !IsSamePhysicalBinding("Ctrl+m", "CmdOrCtrl+m", false) || IsSamePhysicalBinding("Ctrl+m", "CmdOrCtrl+m", true) {
		t.Fatal("platform equivalence")
	}
	if c := CheckShortcutBindingConflict(ShortcutCommandOpenSettings, "CmdOrCtrl+Shift+u", nil, false); c == nil || c.OwnerCommandID != ShortcutCommandToggleInterfaceMode {
		t.Fatal("hidden command missed", c)
	}
	for _, b := range []string{"Ctrl+c", "Alt+F4", "Enter"} {
		if c := CheckShortcutBindingConflict(ShortcutCommandOpenSettings, b, nil, false); c == nil || c.Kind != "reserved" {
			t.Fatal("reserved key accepted", b, c)
		}
	}
	if c := CheckShortcutBindingConflict(ShortcutCommandComposerSend, "CmdOrCtrl+m", nil, true); c == nil || c.Kind != "reserved" {
		t.Fatal("mac minimize accepted")
	}
	o, err := BuildShortcutOverridesAfterSteal(nil, ShortcutCommandOpenSettings, "CmdOrCtrl+k", ShortcutStealOptions{Mode: "replace", BindingIndex: 0})
	if err != nil {
		t.Fatal(err)
	}
	if len(o[string(ShortcutCommandOpenCommandCenter)]) != 1 || o[string(ShortcutCommandOpenCommandCenter)][0] != "CmdOrCtrl+Shift+p" {
		t.Fatal("steal erased unrelated binding", o)
	}
	if _, err = BuildShortcutOverridesAfterSteal(nil, ShortcutCommandOpenCommandCenter, "Ctrl+k", ShortcutStealOptions{Mode: "add"}); err == nil {
		t.Fatal("physical duplicate accepted")
	}
	if len(VisibleShortcutCommands()) != 22 {
		t.Fatal("visible ledger")
	}
}
func TestShortcutRecordingNoiseAndPlatform(t *testing.T) {
	for _, e := range []ShortcutEvent{{Key: "k", Ctrl: true, Repeat: true}, {Key: "k", Ctrl: true, Composing: true}, {Key: "Shift"}} {
		if r := RecordShortcutBinding(e, false); r.Kind != "pending" {
			t.Fatal(r)
		}
	}
	if r := RecordShortcutBinding(ShortcutEvent{Key: "K", Ctrl: true}, false); r.Binding != "CmdOrCtrl+k" {
		t.Fatal(r)
	}
	if r := RecordShortcutBinding(ShortcutEvent{Key: "k", Meta: true}, false); r.Kind != "invalid" {
		t.Fatal("windows meta became bare key", r)
	}
	if RecordShortcutBinding(ShortcutEvent{Key: "Escape"}, false).Kind != "cancel" || RecordShortcutBinding(ShortcutEvent{Key: "Backspace"}, false).Kind != "reset" {
		t.Fatal("record controls")
	}
}
