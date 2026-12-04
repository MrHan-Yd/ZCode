package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func environmentMap(env []string) map[string]string {
	result := make(map[string]string)
	for _, entry := range env {
		if key, value, ok := strings.Cut(entry, "="); ok {
			result[key] = value
		}
	}
	return result
}

func TestHostSettingsEnvironmentIsolated(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ZCODE_NATIVE_SETTINGS_FILE", filepath.Join(root, "classic", "setting.json"))
	cfg := HostConfig{DataBaseDir: root, Env: map[string]string{"ZCODE_NATIVE_SETTINGS_FILE": "ignored", "ZCODE_DATA_BASE_DIR": "ignored"}}
	env := environmentMap(buildEnv(cfg))
	if env["ZCODE_NATIVE_SETTINGS_FILE"] != filepath.Join(root, "native-settings", "setting.json") || env["ZCODE_DATA_BASE_DIR"] != root {
		t.Fatalf("settings/data roots not owned by HostConfig: %#v", env)
	}
	cfg.SettingsFile = filepath.Join(root, "bootstrap", "v2", "setting.json")
	env = environmentMap(buildEnv(cfg))
	if env["ZCODE_NATIVE_SETTINGS_FILE"] != cfg.SettingsFile || env["ZCODE_NATIVE_BOOTSTRAP_ROOT"] != filepath.Join(root, "bootstrap") {
		t.Fatal("explicit bootstrap settings/root not passed")
	}
	if environmentMap(buildEnv(HostConfig{}))["ZCODE_NATIVE_SETTINGS_FILE"] != "" {
		t.Fatal("empty config must not inherit a settings file")
	}
}

func TestHostSettingsNetworkEnvironment(t *testing.T) {
	root := t.TempDir()
	settings := filepath.Join(root, "v2", "setting.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(`{"httpProxy":" proxy.invalid:8080 ","httpProxyNoProxy":" localhost, 127.0.0.1 ","httpProxyCaCertPath":" cert.pem "}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HTTPS_PROXY", "inherited.invalid")
	t.Setenv("NODE_EXTRA_CA_CERTS", "inherited.pem")
	env := environmentMap(buildEnv(HostConfig{DataBaseDir: root, SettingsFile: settings}))
	if env["ZCODE_HTTP_PROXY"] != "http://proxy.invalid:8080" || env["HTTPS_PROXY"] != "http://proxy.invalid:8080" || env["ZCODE_NO_PROXY"] != "localhost,127.0.0.1" || env["NODE_EXTRA_CA_CERTS"] != "cert.pem" || env["ZCODE_AGENT_CA_CERT"] != "cert.pem" {
		t.Fatal("native network fields not applied before Node startup")
	}
	if err := os.WriteFile(settings, []byte(`{broken`), 0o600); err != nil {
		t.Fatal(err)
	}
	env = environmentMap(buildEnv(HostConfig{DataBaseDir: root, SettingsFile: settings}))
	if env["HTTPS_PROXY"] != "" || env["NODE_EXTRA_CA_CERTS"] != "" {
		t.Fatal("invalid native settings inherited network configuration")
	}
}

type settingsTestStderr struct {
	mu    sync.Mutex
	value bytes.Buffer
}

func (b *settingsTestStderr) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.value.Write(data)
}
func (b *settingsTestStderr) contains(value string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Contains(b.value.String(), value)
}

// TestNativeHostSettingsIntegration 仅在显式提供独立 Host 产物时执行；全部根来自临时目录。
func TestNativeHostSettingsIntegration(t *testing.T) {
	runtimePath, bundlePath, version := os.Getenv("ZCODE_NATIVE_HOST_RUNTIME"), os.Getenv("ZCODE_NATIVE_HOST_BUNDLE"), os.Getenv("ZCODE_NATIVE_VERSION")
	if runtimePath == "" || bundlePath == "" || version == "" {
		t.Skip("set native Host runtime/bundle/version to run settings integration")
	}
	root := t.TempDir()
	home, data := filepath.Join(root, "home"), filepath.Join(root, "data")
	classic := filepath.Join(home, ".zcode", "v2", "setting.json")
	if err := os.MkdirAll(filepath.Dir(classic), 0o700); err != nil {
		t.Fatal(err)
	}
	sentinel := []byte(`{"locale":"en-US","httpProxy":"classic.invalid","secret":"nd31-secret-sentinel"}`)
	if err := os.WriteFile(classic, sentinel, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	stderr := &settingsTestStderr{}
	start := func() (*Host, *Channel) {
		t.Helper()
		host, err := StartHost(HostConfig{RuntimePath: runtimePath, BundlePath: bundlePath, WorkingDir: root, DataBaseDir: data, NativeVersion: version, ClientID: "nd31-settings", Stderr: stderr, Env: map[string]string{"HOME": home, "USERPROFILE": home, "ZCODE_NATIVE_USER_HOME": home, "ZCODE_CUA_PRODUCT_HELPER": "0"}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = host.Close(context.Background()) })
		if _, err := host.Handshake(ctx); err != nil {
			t.Fatal(err)
		}
		channel, err := host.Channel()
		if err != nil {
			t.Fatal(err)
		}
		if err := channel.WaitInitialize(ctx); err != nil {
			t.Fatal(err)
		}
		return host, channel
	}
	get := func(channel *Channel) map[string]any {
		t.Helper()
		body, err := channel.Call(ctx, ChannelSetting, "get", nil)
		if err != nil {
			t.Fatal(err)
		}
		var value map[string]any
		if err := json.Unmarshal(body, &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	host, channel := start()
	if get(channel)["locale"] != "zh-CN" {
		t.Fatal("classic settings were read")
	}
	patches := []map[string]any{{"locale": "en-US"}, {"messageStreamShowTodos": true}, {"keepAwakeWhileRunning": true}}
	var wg sync.WaitGroup
	for _, patch := range patches {
		wg.Add(1)
		go func(patch map[string]any) {
			defer wg.Done()
			if _, err := channel.Call(ctx, ChannelSetting, "update", []any{patch}); err != nil {
				t.Error(err)
			}
		}(patch)
	}
	wg.Wait()
	if _, err := channel.Call(ctx, ChannelSetting, "update", []any{map[string]any{"locale": "invalid"}}); err == nil {
		t.Fatal("invalid setting accepted")
	}
	blocked := filepath.Join(root, "blocked")
	if err := os.WriteFile(blocked, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := channel.Call(ctx, ChannelSetting, "updateDataBaseDir", []any{blocked}); err == nil {
		t.Fatal("failed migration accepted")
	}
	if _, ok := get(channel)["dataBaseDir"]; ok {
		t.Fatal("failed migration committed pointer")
	}
	if _, err := host.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, channel = start()
	value := get(channel)
	if value["locale"] != "en-US" || value["localePreference"] != "en-US" || value["messageStreamShowTodos"] != true || value["keepAwakeWhileRunning"] != true {
		t.Fatal("concurrent patches not durable")
	}
	body, err := os.ReadFile(classic)
	if err != nil || !bytes.Equal(body, sentinel) {
		t.Fatal("classic settings sentinel modified")
	}
	if _, err := os.Stat(filepath.Join(data, "native-settings", "setting.json")); err != nil {
		t.Fatal("settings not persisted in HostConfig default root")
	}
	if stderr.contains("nd31-secret-sentinel") || stderr.contains(`"recentProjects"`) {
		t.Fatal("settings/credentials leaked into Host log")
	}
}
