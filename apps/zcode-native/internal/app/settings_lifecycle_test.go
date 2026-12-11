package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"zcode-native/internal/contracts"
)

func TestSettingsControllerSingleWriteAdmissionAndCloseCancellation(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	g := &settingsTestGateway{value: contracts.DefaultAppSettings(), writeEntered: entered, writeRelease: release}
	c := NewSettingsController(g, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer c.Close()
	c.Load()
	settingsWait(t, c, func(v SettingsSnapshot) bool { return v.Loaded && !v.Loading })
	if !c.Update(contracts.SettingsPatch{"locale": "en-US"}) {
		t.Fatal("first write rejected")
	}
	<-entered
	p := c.Snapshot().Preferences
	p.Theme = "zai-dark"
	if c.UpdatePreferences(p) || c.Update(contracts.SettingsPatch{"locale": "zh-CN"}) || c.Refresh() {
		t.Fatal("concurrent write/load admitted")
	}
	c.Close()
	close(release)
	if v := c.Snapshot(); v.Saving || v.Settings.Locale != "zh-CN" {
		t.Fatal("closed write changed projection", v)
	}
}
func TestSettingsControllerAppliedListenerDoesNotFireAfterClose(t *testing.T) {
	g := &settingsTestGateway{value: contracts.DefaultAppSettings()}
	c := NewSettingsController(g, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer c.Close()
	c.Load()
	settingsWait(t, c, func(v SettingsSnapshot) bool { return v.Loaded && !v.Loading })
	c.Close()
	called := 0
	c.AddSettingsAppliedListener(func(contracts.AppSettings) { called++ })
	if called != 0 {
		t.Fatalf("Close 后注册仍触发监听器: %d", called)
	}
}

func TestSettingsControllerAppliedListenerNotCalledForCanceledLoad(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	g := &settingsTestGateway{value: contracts.DefaultAppSettings(), entered: entered, release: release}
	c := NewSettingsController(g, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer c.Close()
	var mu sync.Mutex
	calls := 0
	c.AddSettingsAppliedListener(func(contracts.AppSettings) { mu.Lock(); calls++; mu.Unlock() })
	c.Load()
	<-entered
	c.Close()
	close(release)
	mu.Lock()
	defer mu.Unlock()
	if calls != 0 {
		t.Fatalf("Close 后仍触发监听器: %d", calls)
	}
}

func TestSettingsControllerSavedReadFailureKeepsKnownProjection(t *testing.T) {
	g := &settingsTestGateway{value: contracts.DefaultAppSettings()}
	c := NewSettingsController(g, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer c.Close()
	c.Load()
	settingsWait(t, c, func(v SettingsSnapshot) bool { return v.Loaded && !v.Loading })
	g.mu.Lock()
	g.readErr = errors.New("read-after-write unavailable")
	g.mu.Unlock()
	c.Update(contracts.SettingsPatch{"locale": "en-US"})
	settingsWait(t, c, func(v SettingsSnapshot) bool { return !v.Saving })
	v := c.Snapshot()
	if !v.Persisted || v.Error == "" || v.OperationError != "" || v.Settings.Locale != "zh-CN" {
		t.Fatal(v)
	}
}

type settingsLateGateway struct {
	mu                         sync.Mutex
	calls                      int
	entered, release, finished chan struct{}
}

func (f *settingsLateGateway) Get(context.Context) (contracts.AppSettings, error) {
	f.mu.Lock()
	f.calls++
	call := f.calls
	f.mu.Unlock()
	v := contracts.DefaultAppSettings()
	if call == 1 {
		close(f.entered)
		<-f.release
		close(f.finished)
	} else {
		v.Locale = "en-US"
	}
	return v, nil
}
func (*settingsLateGateway) Update(context.Context, contracts.SettingsPatch) error { return nil }
func (*settingsLateGateway) UpdateDataBaseDir(context.Context, string) error       { return nil }
func TestSettingsControllerRejectsLateLoadProjectionAndHook(t *testing.T) {
	g := &settingsLateGateway{entered: make(chan struct{}), release: make(chan struct{}), finished: make(chan struct{})}
	c := NewSettingsController(g, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer c.Close()
	var mu sync.Mutex
	var values []string
	c.SetSettingsHook(func(v contracts.AppSettings) { mu.Lock(); values = append(values, v.Locale); mu.Unlock() })
	c.Load()
	<-g.entered
	c.Refresh()
	settingsWait(t, c, func(v SettingsSnapshot) bool { return v.Loaded && !v.Loading && v.Settings.Locale == "en-US" })
	close(g.release)
	<-g.finished
	// Close 与 hook 门禁共锁；迟到的旧代际不得在关闭后再改生效表。
	c.Close()
	if c.Snapshot().Settings.Locale != "en-US" {
		t.Fatal("late result won")
	}
	mu.Lock()
	defer mu.Unlock()
	for _, value := range values {
		if value != "en-US" {
			t.Fatal("late hook applied", values)
		}
	}
}
func TestSettingsControllerStartupFieldsRequireRestart(t *testing.T) {
	g := &settingsTestGateway{value: contracts.DefaultAppSettings()}
	c := NewSettingsController(g, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer c.Close()
	c.Load()
	settingsWait(t, c, func(v SettingsSnapshot) bool { return v.Loaded && !v.Loading })
	c.Update(contracts.SettingsPatch{"httpProxy": ""})
	settingsWait(t, c, func(v SettingsSnapshot) bool { return !v.Saving })
	if !c.Snapshot().RestartRequired {
		t.Fatal("startup proxy change lacked restart notice")
	}
}
func TestSettingsControllerSnapshotClonesShortcutOverrides(t *testing.T) {
	value := contracts.DefaultAppSettings()
	value.ShortcutBindings = map[string][]string{"openSettings": {}, "openCommandCenter": {"CmdOrCtrl+k"}}
	g := &settingsTestGateway{value: value}
	c := NewSettingsController(g, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer c.Close()
	c.Load()
	settingsWait(t, c, func(v SettingsSnapshot) bool { return v.Loaded && !v.Loading })
	v := c.Snapshot()
	v.Settings.ShortcutBindings["openCommandCenter"][0] = "mutated"
	if c.Snapshot().Settings.ShortcutBindings["openCommandCenter"][0] != "CmdOrCtrl+k" {
		t.Fatal("snapshot aliases owner")
	}
	if v.Settings.ShortcutBindings["openSettings"] == nil {
		t.Fatal("explicit [] became null")
	}
}
