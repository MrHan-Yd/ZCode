//go:build integration

package transport

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

// TestWorkbenchRealHost 验证 ND09 数据面：任务列表、文件搜索、设置与 workspace 事件。
func TestWorkbenchRealHost(t *testing.T) {
	runtimePath, bundlePath, version := requireHostEnv(t)
	host, err := StartHost(HostConfig{
		RuntimePath:   runtimePath,
		BundlePath:    bundlePath,
		WorkingDir:    t.TempDir(),
		DataBaseDir:   t.TempDir(),
		NativeVersion: version,
		ClientID:      "native-nd09",
	})
	if err != nil {
		t.Fatalf("start host: %v", err)
	}
	t.Cleanup(func() { _, _ = host.Close(context.Background()) })

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if _, err := host.Handshake(ctx); err != nil {
		t.Fatalf("handshake: %v", err)
	}
	channel, err := host.Channel()
	if err != nil {
		t.Fatalf("channel: %v", err)
	}
	if err := channel.WaitInitialize(ctx); err != nil {
		t.Fatalf("wait initialize: %v", err)
	}
	client, err := NewWorkbenchClient(channel)
	if err != nil {
		t.Fatalf("client: %v", err)
	}

	workspace := t.TempDir()
	scope := contracts.WorkspaceScope{WorkspacePath: workspace, WorkspacePurpose: contracts.WorkspacePurposeProject}
	result, err := client.ListTaskList(ctx, contracts.TaskListQuery{
		Kind:   contracts.TaskListActive,
		Scopes: []contracts.WorkspaceScope{scope},
		SortBy: contracts.TaskListSortUpdated,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("listTaskList: %v", err)
	}
	if len(result.Items) != 0 {
		t.Fatalf("新 workspace 不应有任务: %+v", result.Items)
	}

	if err := os.WriteFile(filepath.Join(workspace, "hello.go"), []byte("package hello\n"), 0o644); err != nil {
		t.Fatalf("write workspace file: %v", err)
	}
	files, err := client.SearchWorkspaceFiles(ctx, workspace, "", "hello", 20)
	if err != nil {
		t.Fatalf("searchWorkspaceFiles: %v", err)
	}
	found := false
	for _, entry := range files {
		if entry.RelativePath == "hello.go" && entry.IsFile() {
			found = true
		}
	}
	if !found {
		t.Fatalf("文件搜索未命中 hello.go: %+v", files)
	}

	if _, err := client.LoadWorkspaceSettings(ctx); err != nil {
		t.Fatalf("load settings: %v", err)
	}
	if err := client.SaveRecentProjects(ctx, []string{workspace}); err != nil {
		t.Fatalf("save recent projects: %v", err)
	}
	settings, err := client.LoadWorkspaceSettings(ctx)
	if err != nil {
		t.Fatalf("reload settings: %v", err)
	}
	if len(settings.RecentProjects) == 0 || settings.RecentProjects[0] != workspace {
		t.Fatalf("recentProjects 未写回: %+v", settings.RecentProjects)
	}

	stream, err := client.SubscribeWorkspaceEvents(ctx, scope)
	if err != nil {
		t.Fatalf("subscribe workspace events: %v", err)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("close workspace stream: %v", err)
	}
}
