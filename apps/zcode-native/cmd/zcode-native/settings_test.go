package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

func TestNativeContentEnvironmentUsesOnlyBootstrapSettings(t *testing.T) {
	root := t.TempDir()
	classic := filepath.Join(root, ".zcode", "v2")
	if err := os.MkdirAll(classic, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := []byte(`{"desktopChromiumHardwareAccelerationEnabled":false}`)
	if err := os.WriteFile(filepath.Join(classic, "setting.json"), sentinel, 0600); err != nil {
		t.Fatal(err)
	}
	layout := contracts.RootPaths{HomeDir: root, BootstrapRoot: filepath.Join(root, ".zcode-native")}
	env, err := nativeContentEnvironment(layout)
	if err != nil || env["ZCODE_NATIVE_CHROMIUM_HARDWARE_ACCELERATION_ENABLED"] != "1" {
		t.Fatalf("env=%v err=%v", env, err)
	}
	if err := os.MkdirAll(filepath.Dir(layout.BootstrapSettingsFile()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(layout.BootstrapSettingsFile(), []byte(`{"desktopChromiumHardwareAccelerationEnabled":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	env, err = nativeContentEnvironment(layout)
	if err != nil || env["ZCODE_NATIVE_CHROMIUM_HARDWARE_ACCELERATION_ENABLED"] != "0" {
		t.Fatalf("env=%v err=%v", env, err)
	}
	after, err := os.ReadFile(filepath.Join(classic, "setting.json"))
	if err != nil || string(after) != string(sentinel) {
		t.Fatal("classic settings changed")
	}
	if err := os.WriteFile(layout.BootstrapSettingsFile(), []byte(`{"desktopChromiumHardwareAccelerationEnabled":"false"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = nativeContentEnvironment(layout); err == nil {
		t.Fatal("invalid field accepted")
	}
	if err := os.WriteFile(layout.BootstrapSettingsFile(), []byte(`{`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = nativeContentEnvironment(layout); err == nil {
		t.Fatal("corrupt JSON accepted")
	}
}

func TestCompletionNotificationsObserveEdgesAndPreferences(t *testing.T) {
	tracker := newCompletionTracker()
	prefs := contracts.DefaultClientPreferences()
	prefs.NotificationEnabled = true
	prefs.NotificationSoundEnabled = false
	activities := []app.SessionActivity{{SessionID: "s", LogEpoch: "epoch", Revision: 1, Running: true}}
	if len(tracker.Update(activities, prefs)) != 0 {
		t.Fatal("running must not notify")
	}
	activities[0].Running = false
	activities[0].Revision++
	notes := tracker.Update(activities, prefs)
	if len(notes) != 1 || !notes[0].Silent || notes[0].SessionID != "s" {
		t.Fatalf("notes=%+v", notes)
	}
	if len(tracker.Update(activities, prefs)) != 0 {
		t.Fatal("duplicate notification")
	}
	activities[0].Running = true
	tracker.Update(activities, prefs)
	activities[0].LogEpoch = "new"
	activities[0].Running = false
	if len(tracker.Update(activities, prefs)) != 0 {
		t.Fatal("stale run must not notify")
	}
	activities[0].Running = true
	tracker.Update(activities, prefs)
	prefs.NotificationEnabled = false
	activities[0].Running = false
	if len(tracker.Update(activities, prefs)) != 0 {
		t.Fatal("disabled notifications")
	}
	prefs.NotificationEnabled = true
	if len(tracker.Update(activities, prefs)) != 0 {
		t.Fatal("enabling must not replay completion")
	}
	tracker.Update(nil, prefs)
	if len(tracker.Update(activities, prefs)) != 0 {
		t.Fatal("removed session baseline must not notify")
	}
}

type settingsTestGateway struct{ value contracts.AppSettings }

func (g *settingsTestGateway) Get(context.Context) (contracts.AppSettings, error) {
	return g.value, nil
}
func (g *settingsTestGateway) Update(context.Context, contracts.SettingsPatch) error { return nil }
func (g *settingsTestGateway) UpdateDataBaseDir(context.Context, string) error       { return nil }

func TestSettingsRuntimeLoadsPersistedShortcutOverrides(t *testing.T) {
	shortcuts := app.NewShortcutController(nil)
	value := contracts.DefaultAppSettings()
	value.ShortcutBindings = map[string][]string{"openSettings": {"CmdOrCtrl+Shift+s"}}
	settings := newSettingsController(&settingsTestGateway{value}, t.TempDir(), shortcuts, func() {})
	defer settings.Close()
	if !settings.Load() {
		t.Fatal("load not admitted")
	}
	deadline := time.Now().Add(3 * time.Second)
	for !settings.Snapshot().Loaded && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	got := shortcuts.BindingsFor(contracts.ShortcutCommandOpenSettings)
	if len(got) != 1 || got[0] != "CmdOrCtrl+Shift+s" {
		t.Fatalf("shortcut not restored: %v", got)
	}
}
