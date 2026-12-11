package transport

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// modelSmartConfigRemoteURL 是 Host 固定展示的远端入口；集成测试只断言，不联网。
const modelSmartConfigRemoteURL = "https://gist.githubusercontent.com/MrHan-Yd/23347ceed833b414bd96e507facce432/raw/index.json"

// TestNativeHostSyncSettingsIntegration 复用真实 native Host 产物验证 ND33 的只读/本地路径：
// GitHub 账号态、空设备码本地拒绝、退出清理、模型智能配置读取与配置同步状态。
// 未提供 ZCODE_NATIVE_HOST_RUNTIME/BUNDLE/VERSION 时跳过。
//
// 禁止在此调用 BeginDeviceAuth / SyncFromRemote / 上传 / 下载：它们会访问网络。
func TestNativeHostSyncSettingsIntegration(t *testing.T) {
	runtimePath, bundlePath, version := os.Getenv("ZCODE_NATIVE_HOST_RUNTIME"), os.Getenv("ZCODE_NATIVE_HOST_BUNDLE"), os.Getenv("ZCODE_NATIVE_VERSION")
	if runtimePath == "" || bundlePath == "" || version == "" {
		t.Skip("set native Host runtime/bundle/version to run sync settings integration")
	}
	root := t.TempDir()
	home, data := filepath.Join(root, "home"), filepath.Join(root, "data")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	stderr := &settingsTestStderr{}
	source := &settingsSource{}
	host, err := StartHost(HostConfig{
		RuntimePath: runtimePath, BundlePath: bundlePath, WorkingDir: root, DataBaseDir: data,
		NativeVersion: version, ClientID: "nd33-sync-settings", Stderr: stderr,
		Env: map[string]string{"HOME": home, "USERPROFILE": home, "ZCODE_NATIVE_USER_HOME": home, "ZCODE_CUA_PRODUCT_HELPER": "0"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = host.Close(context.Background()) })
	if _, err = host.Handshake(ctx); err != nil {
		t.Fatal(err)
	}
	channel, err := host.Channel()
	if err != nil {
		t.Fatal(err)
	}
	if err = channel.WaitInitialize(ctx); err != nil {
		t.Fatal(err)
	}
	source.conn = channel

	// GitHub：无凭据时 connected=false；空设备码本地拒绝且不发网络；退出可清理空凭据。
	githubClient, err := NewGithubAuthClientFrom(source)
	if err != nil {
		t.Fatal(err)
	}
	state, err := githubClient.GetAccount(ctx)
	if err != nil {
		t.Fatalf("读取 GitHub 账号态失败: %v", err)
	}
	if state.Connected {
		t.Fatalf("隔离凭据库不应已连接: %+v", state)
	}
	if _, err = githubClient.PollDeviceAuth(ctx, "", 0); err == nil {
		t.Fatal("空 deviceCode 应本地拒绝")
	}
	if err = githubClient.SignOut(ctx); err != nil {
		t.Fatalf("退出登录失败: %v", err)
	}
	if state, err = githubClient.GetAccount(ctx); err != nil || state.Connected {
		t.Fatalf("退出后账号态未清理: %+v err=%v", state, err)
	}

	// 模型智能配置：只读本地；隔离数据根没有文件时 present=false、规则为空。
	modelClient, err := NewModelSmartConfigClientFrom(source)
	if err != nil {
		t.Fatal(err)
	}
	view, err := modelClient.Read(ctx)
	if err != nil {
		t.Fatalf("读取模型智能配置失败: %v", err)
	}
	if filepath.Base(view.FilePath) != "model-smart-config.json" {
		t.Fatalf("本地路径错误: %q", view.FilePath)
	}
	if view.RemoteURL != modelSmartConfigRemoteURL {
		t.Fatalf("remoteUrl=%q, want %q", view.RemoteURL, modelSmartConfigRemoteURL)
	}
	if view.Revision == "" {
		t.Fatal("revision 不能为空")
	}
	if view.Present || view.Error != nil || len(view.Entries) != 0 {
		t.Fatalf("隔离数据根的本地视图应缺失且无错误: %+v", view)
	}

	// Provider 配置同步状态：无凭据 connected=false，本地指纹始终非空，隔离目录没有备份。
	providerClient, err := NewProviderSettingsClientFrom(source)
	if err != nil {
		t.Fatal(err)
	}
	status, err := providerClient.ConfigSyncStatus(ctx)
	if err != nil {
		t.Fatalf("读取同步状态失败: %v", err)
	}
	if status.Connected {
		t.Fatalf("隔离凭据库不应已连接: %+v", status)
	}
	if strings.TrimSpace(status.LocalFingerprint) == "" {
		t.Fatalf("localFingerprint 不能为空: %+v", status)
	}
	if status.BackupCount != 0 || len(status.SkippedLocalFiles) != 0 {
		t.Fatalf("隔离数据根不应有备份或跳过文件: %+v", status)
	}
	backups, err := providerClient.ListConfigSyncBackups(ctx)
	if err != nil {
		t.Fatalf("读取备份列表失败: %v", err)
	}
	if strings.TrimSpace(backups.BackupRoot) == "" {
		t.Fatalf("backupRoot 不能为空: %+v", backups)
	}
	if len(backups.Backups) != 0 {
		t.Fatalf("隔离数据根不应有备份: %+v", backups.Backups)
	}
}
