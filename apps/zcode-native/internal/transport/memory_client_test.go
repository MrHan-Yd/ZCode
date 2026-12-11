package transport

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

const projectMemoryListFixture = `[
  {"id":"ws-1","label":"ws","updatedAt":1700000000000,"files":[
    {"name":"MEMORY.md","path":"/root/ws-1/memory/MEMORY.md","kind":"index","size":128,"updatedAt":1700000000000},
    {"name":"note.md","path":"/root/ws-1/memory/note.md","kind":"item","size":0,"updatedAt":1699999999999}
  ]},
  {"id":"ws-2","label":"second","updatedAt":1600000000000,"files":[
    {"name":"MEMORY.md","path":"/root/ws-2/memory/MEMORY.md","kind":"index","size":1,"updatedAt":1600000000000}
  ]}
]`

const projectMemoryRootsFixture = `{
  "activeRootPath":"/data/cli/memories/projects",
  "inactiveRoots":[{"rootId":"home","path":"/home/u/.zcode/cli/memories/projects","workspaceCount":1,"fileCount":2}]
}`

func TestMemoryClientListDescribeReadDelete(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"memory.listProjectMemories":        json.RawMessage(projectMemoryListFixture),
		"memory.describeProjectMemoryRoots": json.RawMessage(projectMemoryRootsFixture),
		"memory.readProjectMemoryFile":      json.RawMessage(`{"content":"# 记忆","updatedAt":1700000000123}`),
		"memory.deleteProjectMemoryFile":    json.RawMessage(`null`),
	}}
	client, err := NewMemoryClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	workspaces, err := client.ListProjectMemories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(workspaces) != 2 || workspaces[0].ID != "ws-1" || len(workspaces[0].Files) != 2 ||
		workspaces[0].Files[0].Kind != contracts.ProjectMemoryKindIndex {
		t.Fatalf("记忆列表解码错误: %+v", workspaces)
	}
	if call := conn.calls[0]; call.channel != ChannelMemory || call.method != "listProjectMemories" || len(call.args) != 0 {
		t.Fatalf("list 参数错误: %#v", call)
	}

	roots, err := client.DescribeProjectMemoryRoots(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if roots.ActiveRootPath != "/data/cli/memories/projects" || len(roots.InactiveRoots) != 1 ||
		roots.InactiveRoots[0].RootID != contracts.ProjectMemoryRootHome {
		t.Fatalf("roots 解码错误: %+v", roots)
	}
	if call := conn.calls[1]; call.method != "describeProjectMemoryRoots" || len(call.args) != 0 {
		t.Fatalf("describe 参数错误: %#v", call)
	}

	content, err := client.ReadProjectMemoryFile(ctx, "ws-1", "MEMORY.md")
	if err != nil {
		t.Fatal(err)
	}
	if content.Content != "# 记忆" || content.UpdatedAt != 1700000000123 {
		t.Fatalf("正文解码错误: %+v", content)
	}
	readArgs := conn.calls[2].args
	if len(readArgs) != 1 {
		t.Fatalf("read 应只有一个参数对象: %#v", readArgs)
	}
	readMap, ok := readArgs[0].(map[string]any)
	if !ok || readMap["workspaceId"] != "ws-1" || readMap["fileName"] != "MEMORY.md" {
		t.Fatalf("read 参数错误: %#v", readArgs)
	}

	if err := client.DeleteProjectMemoryFile(ctx, "ws-1", "note.md"); err != nil {
		t.Fatal(err)
	}
	deleteArgs := conn.calls[3].args
	if len(deleteArgs) != 1 {
		t.Fatalf("delete 应只有一个参数对象: %#v", deleteArgs)
	}
	deleteMap, ok := deleteArgs[0].(map[string]any)
	if !ok || deleteMap["workspaceId"] != "ws-1" || deleteMap["fileName"] != "note.md" {
		t.Fatalf("delete 参数错误: %#v", deleteArgs)
	}
	// 参数里不得混入 workspace/remote 目标。
	if _, exists := deleteMap["workspacePath"]; exists {
		t.Fatalf("delete 参数混入 workspacePath: %#v", deleteMap)
	}
}

func TestMemoryClientRejectsBadResults(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"memory.listProjectMemories":        json.RawMessage(`[{"id":"a/b","label":"ws","files":[]}]`),
		"memory.describeProjectMemoryRoots": json.RawMessage(`{"activeRootPath":"/x","inactiveRoots":[{"rootId":"remote","path":"/y"}]}`),
		"memory.readProjectMemoryFile":      json.RawMessage(`{"content":"x","updatedAt":-1}`),
	}}
	client, err := NewMemoryClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := client.ListProjectMemories(ctx); !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("非法 workspace 未被协议错误拒绝: %v", err)
	}
	if _, err := client.DescribeProjectMemoryRoots(ctx); !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("非法 roots 未被协议错误拒绝: %v", err)
	}
	if _, err := client.ReadProjectMemoryFile(ctx, "ws-1", "MEMORY.md"); !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("非法正文未被协议错误拒绝: %v", err)
	}
}

func TestMemoryClientValidatesParametersBeforeRPC(t *testing.T) {
	conn := &fakeGitConn{}
	client, err := NewMemoryClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, tc := range []struct{ workspace, file string }{
		{"", "MEMORY.md"}, {"..", "MEMORY.md"}, {"a/b", "MEMORY.md"}, {"ws-1", ""}, {"ws-1", `a\b`},
	} {
		if _, err := client.ReadProjectMemoryFile(ctx, tc.workspace, tc.file); err == nil {
			t.Fatalf("非法 read 参数 %q/%q 未被拒绝", tc.workspace, tc.file)
		}
		if err := client.DeleteProjectMemoryFile(ctx, tc.workspace, tc.file); err == nil {
			t.Fatalf("非法 delete 参数 %q/%q 未被拒绝", tc.workspace, tc.file)
		}
	}
	if len(conn.calls) != 0 {
		t.Fatalf("非法参数不应发 RPC: %#v", conn.calls)
	}
}

func TestMemoryClientDeleteRequiresNullACK(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"memory.deleteProjectMemoryFile": json.RawMessage(`{"ok":true}`),
	}}
	client, err := NewMemoryClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.DeleteProjectMemoryFile(context.Background(), "ws-1", "MEMORY.md"); !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("非 null ACK 未被协议错误拒绝: %v", err)
	}
}

func TestMemoryClientWrapsRPCDisabledAndErrors(t *testing.T) {
	if _, err := NewMemoryClientFrom(nil); err == nil {
		t.Fatal("nil 连接来源未被拒绝")
	}
	conn := &fakeGitConn{err: errors.New("offline")}
	client, err := NewMemoryClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := client.ListProjectMemories(ctx); err == nil || !strings.Contains(err.Error(), "memory.listProjectMemories 失败") {
		t.Fatalf("RPC 错误未按 memory.<method> 包装: %v", err)
	}
	offline := &settingsSource{err: errors.New("no host")}
	unavailable, err := NewMemoryClientFrom(offline)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unavailable.ListProjectMemories(ctx); err == nil {
		t.Fatal("Host 不可用未被拒绝")
	}
	var zero *MemoryClient
	if _, err := zero.ListProjectMemories(ctx); err == nil {
		t.Fatal("nil 客户端未被拒绝")
	}
}

func TestMemoryChannelAllowlisted(t *testing.T) {
	if !DefaultAllowlist().Allows(ChannelMemory) {
		t.Fatal("默认 allowlist 缺少 memory")
	}
}
