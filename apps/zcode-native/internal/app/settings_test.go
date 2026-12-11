package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"zcode-native/internal/contracts"
)

type settingsTestGateway struct {
	mu                         sync.Mutex
	value                      contracts.AppSettings
	readErr, writeErr          error
	entered, release           chan struct{}
	writeEntered, writeRelease chan struct{}
	updates                    int
}

func (f *settingsTestGateway) Get(ctx context.Context) (contracts.AppSettings, error) {
	f.mu.Lock()
	value, err, entered, release := f.value, f.readErr, f.entered, f.release
	f.entered = nil
	f.release = nil
	f.mu.Unlock()
	if entered != nil {
		close(entered)
		select {
		case <-release:
		case <-ctx.Done():
			return value, ctx.Err()
		}
	}
	return value, err
}
func (f *settingsTestGateway) Update(ctx context.Context, p contracts.SettingsPatch) error {
	f.mu.Lock()
	entered, release := f.writeEntered, f.writeRelease
	f.mu.Unlock()
	if entered != nil {
		close(entered)
		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates++
	if f.writeErr != nil {
		return f.writeErr
	}
	if v, ok := p["locale"].(string); ok {
		f.value.Locale = v
	}
	if v, ok := p["localePreference"].(string); ok {
		f.value.LocalePreference = v
	}
	if v, ok := p["memoryEnabled"].(bool); ok {
		f.value.MemoryEnabled = v
	}
	return nil
}
func (f *settingsTestGateway) UpdateDataBaseDir(context.Context, string) error { return nil }

type settingsTestStore struct {
	value contracts.ClientPreferences
	err   error
}

func (f *settingsTestStore) Load(context.Context) (contracts.ClientPreferences, error) {
	return f.value, f.err
}
func (f *settingsTestStore) Save(_ context.Context, p contracts.ClientPreferences) error {
	if f.err != nil {
		return f.err
	}
	f.value = p
	return nil
}
func settingsWait(t *testing.T, c *SettingsController, ready func(SettingsSnapshot) bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ready(c.Snapshot()) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("settings did not settle: %+v", c.Snapshot())
}
func TestSettingsControllerSaveFailuresAndPersistedSync(t *testing.T) {
	g := &settingsTestGateway{value: contracts.DefaultAppSettings()}
	store := &settingsTestStore{value: contracts.DefaultClientPreferences()}
	c := NewSettingsController(g, store, nil)
	defer c.Close()
	var hookMu sync.Mutex
	hooks := 0
	c.SetSettingsHook(func(contracts.AppSettings) { hookMu.Lock(); hooks++; hookMu.Unlock() })
	if !c.Load() {
		t.Fatal("load refused")
	}
	settingsWait(t, c, func(v SettingsSnapshot) bool { return v.Loaded && v.PreferencesLoaded && !v.Loading })
	hookMu.Lock()
	got := hooks
	hookMu.Unlock()
	if got != 1 {
		t.Fatal("load hook absent")
	}
	g.mu.Lock()
	g.writeErr = errors.New("service refused")
	g.mu.Unlock()
	if !c.Update(contracts.SettingsPatch{"locale": "en-US"}) {
		t.Fatal("update refused")
	}
	settingsWait(t, c, func(v SettingsSnapshot) bool { return !v.Saving })
	if c.Snapshot().Settings.Locale != "zh-CN" || c.Snapshot().Persisted || c.Snapshot().OperationError == "" {
		t.Fatal(c.Snapshot())
	}
	g.mu.Lock()
	g.writeErr = nil
	g.mu.Unlock()
	c.SetSyncHook(func(context.Context, contracts.AppSettings) error { return errors.New("platform unavailable") })
	c.Update(contracts.SettingsPatch{"locale": "en-US"})
	settingsWait(t, c, func(v SettingsSnapshot) bool { return !v.Saving })
	if v := c.Snapshot(); !v.Persisted || v.SyncError == "" || v.Settings.Locale != "en-US" {
		t.Fatal(v)
	}
	g.mu.Lock()
	g.readErr = errors.New("read failed")
	g.mu.Unlock()
	c.Refresh()
	settingsWait(t, c, func(v SettingsSnapshot) bool { return !v.Loading })
	if v := c.Snapshot(); v.Settings.Locale != "en-US" || v.Error == "" {
		t.Fatal(v)
	}
	store.err = errors.New("disk refused")
	p := c.Snapshot().Preferences
	p.Theme = "zai-dark"
	c.UpdatePreferences(p)
	settingsWait(t, c, func(v SettingsSnapshot) bool { return !v.Saving })
	if c.Snapshot().Preferences.Theme != "system" {
		t.Fatal("optimistic preferences")
	}
}

type settingsTestCatalog struct{}

func (settingsTestCatalog) GetModelCatalog(context.Context) (contracts.GitModelCatalog, error) {
	return contracts.GitModelCatalog{Models: []contracts.GitModelOption{{ProviderID: "p", ModelID: "m"}}}, nil
}
func (settingsTestCatalog) GetShellOptions(context.Context) ([]contracts.SettingsTerminalShell, error) {
	return []contracts.SettingsTerminalShell{{Mode: "shell", Dialect: "cmd", ID: "cmd", Label: "Command Prompt", Path: "C:/shell.exe"}}, nil
}
func TestSettingsControllerCatalogProjection(t *testing.T) {
	c := NewSettingsController(nil, nil, nil)
	defer c.Close()
	c.SetModelCatalogSource(settingsTestCatalog{})
	c.SetShellCatalogSource(settingsTestCatalog{})
	if !c.LoadCatalog() {
		t.Fatal("catalog refused")
	}
	settingsWait(t, c, func(v SettingsSnapshot) bool { return !v.CatalogLoading })
	v := c.Snapshot()
	if len(v.ModelCatalog.Models) != 1 || len(v.ShellOptions) != 1 || v.CatalogError != "" {
		t.Fatal(v)
	}
	v.ModelCatalog.Models[0].ModelID = "mutated"
	if c.Snapshot().ModelCatalog.Models[0].ModelID != "m" {
		t.Fatal("catalog snapshot aliases owner")
	}
}
func TestSettingsControllerHostPersistedSyncFailure(t *testing.T) {
	g := &settingsTestGateway{value: contracts.DefaultAppSettings()}
	c := NewSettingsController(g, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer c.Close()
	c.Load()
	settingsWait(t, c, func(v SettingsSnapshot) bool { return v.Loaded && !v.Loading })
	g.mu.Lock()
	g.value.Locale = "en-US"
	g.writeErr = errors.New(contracts.NativeSettingsSyncFailedPrefix + " 已保存、同步失败")
	g.mu.Unlock()
	c.Update(contracts.SettingsPatch{"locale": "en-US"})
	settingsWait(t, c, func(v SettingsSnapshot) bool { return !v.Saving })
	v := c.Snapshot()
	if !v.Persisted || v.SyncError == "" || v.OperationError != "" || v.Settings.Locale != "en-US" {
		t.Fatal(v)
	}
}
func TestSettingsControllerAppliedListenersLoadAndUpdateOrder(t *testing.T) {
	g := &settingsTestGateway{value: contracts.DefaultAppSettings()}
	c := NewSettingsController(g, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer c.Close()
	var mu sync.Mutex
	var order []string
	var memory []bool
	c.SetSettingsHook(func(contracts.AppSettings) { mu.Lock(); order = append(order, "hook"); mu.Unlock() })
	c.AddSettingsAppliedListener(func(v contracts.AppSettings) {
		mu.Lock()
		order = append(order, "listener-1")
		memory = append(memory, v.MemoryEnabled)
		mu.Unlock()
	})
	c.AddSettingsAppliedListener(func(contracts.AppSettings) { mu.Lock(); order = append(order, "listener-2"); mu.Unlock() })
	waitOrder := func(want int) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			got := len(order)
			mu.Unlock()
			if got >= want {
				return
			}
			time.Sleep(time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		t.Fatalf("监听器未按预期调用: %v", order)
	}
	if !c.Load() {
		t.Fatal("load refused")
	}
	settingsWait(t, c, func(v SettingsSnapshot) bool { return v.Loaded && v.PreferencesLoaded && !v.Loading })
	waitOrder(3)
	mu.Lock()
	if order[0] != "hook" || order[1] != "listener-1" || order[2] != "listener-2" {
		mu.Unlock()
		t.Fatalf("Load 调用顺序 = %v，要求 settingsHook 先于 listeners", order)
	}
	mu.Unlock()

	g.mu.Lock()
	g.value.MemoryEnabled = true
	g.mu.Unlock()
	if !c.Update(contracts.SettingsPatch{"memoryEnabled": true}) {
		t.Fatal("update refused")
	}
	settingsWait(t, c, func(v SettingsSnapshot) bool { return !v.Saving })
	waitOrder(6)
	mu.Lock()
	defer mu.Unlock()
	if order[3] != "hook" || order[4] != "listener-1" || order[5] != "listener-2" {
		t.Fatalf("Update 调用顺序 = %v", order)
	}
	if len(memory) != 2 || memory[0] || !memory[1] {
		t.Fatalf("listener 未收到重读快照: %v", memory)
	}
}

func TestSettingsControllerAppliedListenerRegisteredAfterLoadReceivesCurrentSnapshot(t *testing.T) {
	g := &settingsTestGateway{value: contracts.DefaultAppSettings()}
	c := NewSettingsController(g, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer c.Close()
	c.Load()
	settingsWait(t, c, func(v SettingsSnapshot) bool { return v.Loaded && !v.Loading })
	got := contracts.AppSettings{}
	called := 0
	c.AddSettingsAppliedListener(func(v contracts.AppSettings) { called++; got = v })
	if called != 1 || got.Locale != contracts.DefaultAppSettings().Locale {
		t.Fatalf("已加载后注册未补发当前快照: called=%d value=%+v", called, got)
	}
}

func TestSettingsControllerLateLoadAndClose(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	g := &settingsTestGateway{value: contracts.DefaultAppSettings(), entered: entered, release: release}
	c := NewSettingsController(g, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer c.Close()
	c.Load()
	<-entered
	c.Refresh()
	settingsWait(t, c, func(v SettingsSnapshot) bool { return v.Loaded && !v.Loading })
	close(release)
	c.Close()
	if c.Update(contracts.SettingsPatch{"locale": "en-US"}) || c.Load() {
		t.Fatal("closed accepts operations")
	}
	if c.Snapshot().Loading || c.Snapshot().Saving {
		t.Fatal("closed in-flight state")
	}
}
