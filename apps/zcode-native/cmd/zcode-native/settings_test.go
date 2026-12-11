package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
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

// TestBuildWorkbenchRuntimeAssemblesSyncConfig 确认 ND33 控制器进入运行时就绪，
// 且无 Host 时不会伪造登录态或同步状态。
func TestBuildWorkbenchRuntimeAssemblesSyncConfig(t *testing.T) {
	layout := contracts.RootPaths{HomeDir: t.TempDir(), UserDataRoot: t.TempDir()}
	runtime := buildWorkbenchRuntime(nil, layout, nil, nil, nil, nil, func() {})
	if runtime == nil || runtime.view == nil {
		t.Fatal("workbench runtime not built")
	}
	if runtime.syncConfig == nil {
		t.Fatal("runtime.syncConfig not assembled")
	}
	snapshot := runtime.syncConfig.Snapshot()
	if snapshot.Github.Connected || snapshot.Github.Phase != contracts.GithubAuthPhaseIdle {
		t.Fatalf("no host must not fake GitHub login: %+v", snapshot.Github)
	}
	if snapshot.Provider.StatusLoaded || snapshot.Provider.Status.Connected {
		t.Fatalf("no host must not fake provider sync status: %+v", snapshot.Provider)
	}
	// nil 网关不应发起 RPC，也不应把「无 Host」投影成已加载。
	if runtime.syncConfig.EnsureLoaded() {
		t.Fatal("nil gateways must not start sync RPC")
	}
	runtime.Close()
	// Close 必须幂等：退出路径可能被多次触发。
	runtime.Close()
}

// TestBuildWorkbenchRuntimeWiresSyncConfigWithHost 覆盖有 Host 的装配分支：
// 三个 channel 的 client 都能构造，控制器仍可安全关闭。
func TestBuildWorkbenchRuntimeWiresSyncConfigWithHost(t *testing.T) {
	layout := contracts.RootPaths{HomeDir: t.TempDir(), UserDataRoot: t.TempDir()}
	host := app.NewHostManager(hostRefusingLauncher{}, "0.0.0-test", "zcode-native")
	runtime := buildWorkbenchRuntime(host, layout, nil, nil, nil, nil, func() {})
	if runtime == nil {
		t.Fatal("workbench runtime not built")
	}
	if runtime.syncConfig == nil {
		t.Fatal("runtime.syncConfig (Deps.SyncConfig) not assembled with host")
	}
	runtime.Close()
	runtime.Close()
}

// hostRefusingLauncher 只满足 HostLauncher 端口；测试不启动 Host。
type hostRefusingLauncher struct{}

func (hostRefusingLauncher) Launch(context.Context) (ports.HostProcess, error) {
	return nil, errors.New("test host not launchable")
}
