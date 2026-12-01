package transport

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type recordedCall struct {
	channel string
	method  string
	args    []any
}

type recordedListen struct {
	channel string
	event   string
	arg     any
}

type fakeWorkbenchConn struct {
	calls    []recordedCall
	listens  []recordedListen
	response json.RawMessage
	err      error
}

func (f *fakeWorkbenchConn) Call(_ context.Context, channel, method string, args []any) (json.RawMessage, error) {
	f.calls = append(f.calls, recordedCall{channel: channel, method: method, args: args})
	if f.err != nil {
		return nil, f.err
	}
	return f.response, nil
}

func (f *fakeWorkbenchConn) Listen(_ context.Context, channel, event string, arg any) (ports.EventStream, error) {
	f.listens = append(f.listens, recordedListen{channel: channel, event: event, arg: arg})
	if f.err != nil {
		return nil, f.err
	}
	return &fakeWorkbenchStream{}, nil
}

func (f *fakeWorkbenchConn) Close() error { return nil }

func (f *fakeWorkbenchConn) WaitInitialize(context.Context) error { return nil }

type fakeWorkbenchStream struct{}

func (s *fakeWorkbenchStream) Events() <-chan ports.Event { return make(chan ports.Event) }
func (s *fakeWorkbenchStream) Err() error                 { return nil }
func (s *fakeWorkbenchStream) Close() error               { return nil }

func marshalArgs(t *testing.T, args []any) string {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatalf("参数无法编码: %v", err)
	}
	return string(raw)
}

func TestWorkbenchClientListTaskList(t *testing.T) {
	conn := &fakeWorkbenchConn{response: json.RawMessage(`{"items":[{"taskId":"t1","title":"修复","workspacePath":"/w","workspaceIdentity":"id-1","createdAt":1,"updatedAt":2,"searchSnippets":["命中"]}],"total":1,"hasMore":false}`)}
	client, err := NewWorkbenchClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.ListTaskList(context.Background(), contracts.TaskListQuery{
		Kind:   contracts.TaskListActive,
		SortBy: contracts.TaskListSortUpdated,
		Scopes: []contracts.WorkspaceScope{{WorkspacePath: "/w", WorkspaceIdentity: "id-1"}},
		Search: "修复",
		Limit:  80,
	})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(result.Items) != 1 || result.Items[0].DisplaySnippet() != "命中" {
		t.Fatalf("结果解析错误: %+v", result)
	}
	if len(conn.calls) != 1 || conn.calls[0].channel != "zcode-task" || conn.calls[0].method != "listTaskList" {
		t.Fatalf("调用目标错误: %+v", conn.calls)
	}
	encoded := marshalArgs(t, conn.calls[0].args)
	if !strings.Contains(encoded, `"workspaceScopes"`) || !strings.Contains(encoded, `"search":"修复"`) {
		t.Fatalf("查询参数错误: %s", encoded)
	}
}

func TestWorkbenchClientMutateTask(t *testing.T) {
	conn := &fakeWorkbenchConn{response: json.RawMessage(`{"taskId":"t1","title":"x","workspacePath":"/w"}`)}
	client, _ := NewWorkbenchClient(conn)
	address := contracts.TaskAddress{TaskID: "t1", WorkspacePath: "/w", WorkspaceIdentity: "id-1"}

	if _, err := client.MutateTask(context.Background(), address, contracts.TaskMutation{Kind: contracts.TaskMutationPin, Pinned: true}); err != nil {
		t.Fatalf("置顶失败: %v", err)
	}
	if conn.calls[0].method != "setTaskPinned" {
		t.Fatalf("pin 应映射 setTaskPinned: %s", conn.calls[0].method)
	}
	if got := marshalArgs(t, conn.calls[0].args); !strings.Contains(got, `"pinned":true`) {
		t.Fatalf("pin 参数错误: %s", got)
	}

	if _, err := client.MutateTask(context.Background(), address, contracts.TaskMutation{Kind: contracts.TaskMutationRename, Title: " 新标题 "}); err != nil {
		t.Fatalf("重命名失败: %v", err)
	}
	if conn.calls[1].method != "renameTask" || !strings.Contains(marshalArgs(t, conn.calls[1].args), `"title":"新标题"`) {
		t.Fatalf("rename 映射错误: %+v", conn.calls[1])
	}

	if _, err := client.MutateTask(context.Background(), address, contracts.TaskMutation{Kind: contracts.TaskMutationDelete}); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if conn.calls[2].method != "deleteTask" {
		t.Fatalf("delete 应映射 deleteTask: %s", conn.calls[2].method)
	}

	archived := contracts.TaskMutation{Kind: contracts.TaskMutationArchive}
	if _, err := client.MutateTask(context.Background(), address, archived); err != nil || conn.calls[3].method != "archiveTask" {
		t.Fatalf("archive 映射错误: %v %+v", err, conn.calls[3])
	}
}

func TestWorkbenchClientSearchAndSettings(t *testing.T) {
	conn := &fakeWorkbenchConn{response: json.RawMessage(`[{"name":"a.go","path":"/w/a.go","relativePath":"a.go","type":"file"}]`)}
	client, _ := NewWorkbenchClient(conn)
	entries, err := client.SearchWorkspaceFiles(context.Background(), "/w", "id-1", "a", 80)
	if err != nil || len(entries) != 1 || !entries[0].IsFile() {
		t.Fatalf("文件搜索结果错误: %v %+v", err, entries)
	}
	if conn.calls[0].channel != "file" || conn.calls[0].method != "searchWorkspaceFiles" {
		t.Fatalf("文件搜索调用错误: %+v", conn.calls[0])
	}
	encoded := marshalArgs(t, conn.calls[0].args)
	if !strings.Contains(encoded, `"workspaceIdentity":"id-1"`) || !strings.Contains(encoded, `"limit":80`) {
		t.Fatalf("文件搜索参数错误: %s", encoded)
	}

	conn.response = json.RawMessage(`{"recentProjects":["/w"]}`)
	settings, err := client.LoadWorkspaceSettings(context.Background())
	if err != nil || len(settings.RecentProjects) != 1 {
		t.Fatalf("设置读取错误: %v %+v", err, settings)
	}
	if conn.calls[1].channel != "setting" || conn.calls[1].method != "get" {
		t.Fatalf("设置读取调用错误: %+v", conn.calls[1])
	}

	if err := client.SaveRecentProjects(context.Background(), []string{"/w", "/x"}); err != nil {
		t.Fatalf("保存最近项目失败: %v", err)
	}
	if conn.calls[2].method != "update" || !strings.Contains(marshalArgs(t, conn.calls[2].args), `"recentProjects":["/w","/x"]`) {
		t.Fatalf("保存参数错误: %+v", conn.calls[2])
	}
}

func TestWorkbenchClientSubscribeWorkspaceEvents(t *testing.T) {
	conn := &fakeWorkbenchConn{}
	client, _ := NewWorkbenchClient(conn)
	stream, err := client.SubscribeWorkspaceEvents(context.Background(), contracts.WorkspaceScope{WorkspacePath: "/w", WorkspaceIdentity: "id-1"})
	if err != nil || stream == nil {
		t.Fatalf("订阅失败: %v", err)
	}
	if len(conn.listens) != 1 || conn.listens[0].event != "onDynamicWorkspaceEvent" {
		t.Fatalf("订阅事件错误: %+v", conn.listens)
	}
	encoded := marshalArgs(t, []any{conn.listens[0].arg})
	if !strings.Contains(encoded, `"workspaceIdentity":"id-1"`) {
		t.Fatalf("订阅参数错误: %s", encoded)
	}
}

func TestWorkbenchClientValidation(t *testing.T) {
	client, _ := NewWorkbenchClient(&fakeWorkbenchConn{})
	if _, err := client.ListTaskList(context.Background(), contracts.TaskListQuery{Kind: contracts.TaskListActive, SortBy: contracts.TaskListSortUpdated}); err == nil {
		t.Fatal("无 scope 查询应失败")
	}
	if _, err := client.MutateTask(context.Background(), contracts.TaskAddress{TaskID: "t"}, contracts.TaskMutation{Kind: contracts.TaskMutationArchive}); err == nil {
		t.Fatal("缺 workspacePath 应失败")
	}
	if _, err := NewWorkbenchClient(nil); err == nil {
		t.Fatal("nil 连接应失败")
	}
}
