package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"sync"

	"github.com/egoist/mygo"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/platform"
	"zcode-native/internal/ports"
	"zcode-native/internal/transport"
)

func nativeContentEnvironment(layout contracts.RootPaths) (map[string]string, error) {
	value := contracts.DefaultAppSettings()
	raw, err := os.ReadFile(layout.BootstrapSettingsFile())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err = json.Unmarshal(raw, &value); err != nil {
			return nil, err
		}
	}
	enabled := "1"
	if !value.DesktopChromiumHardwareAccelerationEnabled {
		enabled = "0"
	}
	return map[string]string{"ZCODE_NATIVE_CHROMIUM_HARDWARE_ACCELERATION_ENABLED": enabled}, nil
}

func newSettingsController(gateway ports.SettingsGateway, userDataRoot string, shortcuts *app.ShortcutController, notify func()) *app.SettingsController {
	var preferenceStore ports.ClientPreferenceStore
	store, err := platform.NewFileClientPreferenceStore(userDataRoot)
	if err != nil {
		log.Printf("原生偏好存储不可用: %v", err)
	} else {
		preferenceStore = store
	}
	controller := app.NewSettingsController(gateway, preferenceStore, notify)
	controller.SetSettingsHook(func(value contracts.AppSettings) { shortcuts.SetOverrides(value.ShortcutBindings) })
	return controller
}

func buildSettingsController(host *app.HostManager, userDataRoot string, shortcuts *app.ShortcutController, notify func()) *app.SettingsController {
	var gateway ports.SettingsGateway
	if host != nil {
		if client, err := transport.NewSettingsClientFrom(host); err != nil {
			log.Printf("设置服务不可用: %v", err)
		} else {
			gateway = client
		}
	}
	controller := newSettingsController(gateway, userDataRoot, shortcuts, notify)
	if source, ok := gateway.(ports.SettingsShellCatalogSource); ok {
		controller.SetShellCatalogSource(source)
	}
	if host != nil {
		if source, err := transport.NewGitClientFrom(host); err == nil {
			controller.SetModelCatalogSource(source)
		}
	}
	return controller
}

// newModelProviderController 只接窗口 base Host 的 provider-settings 服务。
//
// 同时返回同一个 transport client：ND33 的 ProviderConfigSyncGateway 与
// ModelProviderGateway 共用 provider-settings channel，client 本身无状态，
// 复用同一实例可避免重复装配连接来源和分裂的事实入口。
func newModelProviderController(host *app.HostManager, notify func()) (*app.ProviderSettingsController, *transport.ProviderSettingsClient) {
	var client *transport.ProviderSettingsClient
	if host != nil {
		created, err := transport.NewProviderSettingsClientFrom(host)
		if err != nil {
			log.Printf("模型供应商服务不可用: %v", err)
		} else {
			client = created
		}
	}
	// 显式 nil 判定：不能把 nil *ProviderSettingsClient 装进非空接口。
	var gateway ports.ModelProviderGateway
	if client != nil {
		gateway = client
	}
	return app.NewProviderSettingsController(gateway, notify), client
}

type completionNotification struct {
	SessionID string
	Silent    bool
	English   bool
}
type completionTracker struct {
	mu       sync.Mutex
	previous map[string]app.SessionActivity
}

func newCompletionTracker() *completionTracker {
	return &completionTracker{previous: map[string]app.SessionActivity{}}
}
func (t *completionTracker) Update(activities []app.SessionActivity, prefs contracts.ClientPreferences) []completionNotification {
	t.mu.Lock()
	defer t.mu.Unlock()
	next := make(map[string]app.SessionActivity, len(activities))
	var notes []completionNotification
	for _, activity := range activities {
		previous, known := t.previous[activity.SessionID]
		if known && previous.Running && !activity.Running && previous.LogEpoch == activity.LogEpoch && activity.Revision >= previous.Revision && prefs.NotificationEnabled {
			notes = append(notes, completionNotification{SessionID: activity.SessionID, Silent: !prefs.NotificationSoundEnabled, English: prefs.LocalePreference == "en-US"})
		}
		next[activity.SessionID] = activity
	}
	t.previous = next
	return notes
}

func wireSettingsRuntime(runtime *workbenchRuntime, window *app.WindowManager) {
	if runtime == nil || runtime.settings == nil {
		return
	}
	runtime.power = app.NewPowerController(runtime.settingsCtx, platform.NewPowerInhibitor())
	tracker := newCompletionTracker()
	syncPower := func() {
		snapshot := runtime.settings.Snapshot()
		activities := runtime.commands.SessionActivities()
		running := false
		for _, activity := range activities {
			running = running || activity.Running
		}
		runtime.power.SetState(snapshot.Loaded && snapshot.Settings.KeepAwakeWhileRunning, running)
	}
	runtime.settingsMenu.Install(runtime.view.DispatchShortcut)
	runtime.settings.SetSettingsHook(func(value contracts.AppSettings) {
		runtime.shortcuts.SetOverrides(value.ShortcutBindings)
		window.SetCloseToTray(value.CloseToTrayOnWindows)
		runtime.settingsMenu.Refresh()
		syncPower()
	})
	runtime.settings.SetSyncHook(func(ctx context.Context, _ contracts.AppSettings) error {
		syncPower()
		if err := runtime.power.WaitSettled(ctx); err != nil {
			return err
		}
		return runtime.power.Err()
	})
	runtime.commands.SetNotify(func() {
		syncPower()
		snapshot := runtime.settings.Snapshot()
		if snapshot.PreferencesLoaded {
			for _, note := range tracker.Update(runtime.commands.SessionActivities(), snapshot.Preferences) {
				go showCompletion(runtime.settingsCtx, note)
			}
		}
		if runtime.notify != nil {
			runtime.notify()
		}
	})
	runtime.settings.Load()
	runtime.settings.LoadCatalog()
}

func showCompletion(ctx context.Context, note completionNotification) {
	title, body := "ZCode Native", "任务执行已结束。"
	if note.English {
		body = "Task execution has ended."
	}
	notification := mygo.NewNotification(mygo.NotificationOptions{ID: "native-task:" + note.SessionID, Title: title, Body: body, Silent: note.Silent, Group: "native-tasks"})
	if err := notification.ShowContext(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("任务通知未送达: %v", err)
	}
}
