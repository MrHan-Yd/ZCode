package workbench

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

type wbSettingsGateway struct {
	mu    sync.Mutex
	value contracts.AppSettings
}

func (f *wbSettingsGateway) Get(context.Context) (contracts.AppSettings, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.value, nil
}

func (f *wbSettingsGateway) Update(_ context.Context, patch contracts.SettingsPatch) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if next, ok := patch["memoryEnabled"].(bool); ok {
		f.value.MemoryEnabled = next
	}
	return nil
}

func (f *wbSettingsGateway) UpdateDataBaseDir(context.Context, string) error { return nil }

func (f *wbSettingsGateway) memoryEnabled() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.value.MemoryEnabled
}

type wbPrefStore struct {
	mu    sync.Mutex
	value contracts.ClientPreferences
}

func (f *wbPrefStore) Load(context.Context) (contracts.ClientPreferences, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.value, nil
}

func (f *wbPrefStore) Save(_ context.Context, value contracts.ClientPreferences) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.value = value
	return nil
}

func (f *wbPrefStore) get() contracts.ClientPreferences {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.value
}

func waitWorkbenchCondition(t *testing.T, tester *ui.Tester, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("等待界面状态超时")
}

func newSettingsController(t *testing.T) (*app.SettingsController, *wbSettingsGateway, *wbPrefStore) {
	t.Helper()
	gateway := &wbSettingsGateway{value: contracts.DefaultAppSettings()}
	store := &wbPrefStore{value: contracts.DefaultClientPreferences()}
	settings := app.NewSettingsController(gateway, store, nil)
	settings.Load()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		snapshot := settings.Snapshot()
		if snapshot.Loaded && snapshot.PreferencesLoaded {
			break
		}
		time.Sleep(time.Millisecond)
	}
	return settings, gateway, store
}

// ---- Memory ----
