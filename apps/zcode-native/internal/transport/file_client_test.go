package transport

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakeFileConn struct {
	calls     []recordedCall
	listens   []recordedListen
	responses map[string]json.RawMessage
	err       error
}

func (f *fakeFileConn) Call(_ context.Context, channel, method string, args []any) (json.RawMessage, error) {
	f.calls = append(f.calls, recordedCall{channel: channel, method: method, args: args})
	if f.err != nil {
		return nil, f.err
	}
	if raw, ok := f.responses[method]; ok {
		return raw, nil
	}
	return json.RawMessage(`null`), nil
}

func (f *fakeFileConn) Listen(_ context.Context, channel, event string, arg any) (ports.EventStream, error) {
	f.listens = append(f.listens, recordedListen{channel: channel, event: event, arg: arg})
	if f.err != nil {
		return nil, f.err
	}
	return &fakeWorkbenchStream{}, nil
}

func (f *fakeFileConn) Close() error                         { return nil }
func (f *fakeFileConn) WaitInitialize(context.Context) error { return nil }

func TestFileClientReadDirSortsAndValidates(t *testing.T) {
	conn := &fakeFileConn{responses: map[string]json.RawMessage{
		"readdir": json.RawMessage(`[
			{"name":"b.txt","path":"/w/b.txt","type":"file"},
			{"name":"src","path":"/w/src","type":"directory"}
		]`),
	}}
	client, err := NewFileClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := client.ReadDir(context.Background(), "/w", true)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(nodes) != 2 || nodes[0].Name != "src" || nodes[1].Name != "b.txt" {
		t.Fatalf("排序 = %#v", nodes)
	}
	if conn.calls[0].channel != ChannelWorkspaceFile || conn.calls[0].method != "readdir" {
		t.Fatalf("调用 = %+v", conn.calls[0])
	}
	if got := marshalArgs(t, conn.calls[0].args); got != `[{"includeHidden":true,"path":"/w"}]` {
		t.Fatalf("参数 = %s", got)
	}

	conn.responses["readdir"] = json.RawMessage(`[{"name":"x","path":"/w/x","type":"socket"}]`)
	if _, err := client.ReadDir(context.Background(), "/w", false); err == nil {
		t.Fatal("未知条目类型应被拒绝")
	}
}

func TestFileClientStatAndTextParams(t *testing.T) {
	conn := &fakeFileConn{responses: map[string]json.RawMessage{
		"stat":         json.RawMessage(`{"path":"/w/a.go","type":"file","size":12,"mtimeMs":7}`),
		"readTextFile": json.RawMessage(`{"path":"/w/a.go","content":"hi","offset":0,"bytesRead":2,"totalBytes":2,"truncated":false,"isBinary":false}`),
	}}
	client, err := NewFileClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	stat, err := client.StatFile(context.Background(), "/w/a.go")
	if err != nil || stat.Size != 12 || stat.MtimeMs != 7 {
		t.Fatalf("stat = %+v err = %v", stat, err)
	}
	slice, err := client.ReadTextFile(context.Background(), "/w/a.go", 0, 0)
	if err != nil || slice.Content != "hi" {
		t.Fatalf("slice = %+v err = %v", slice, err)
	}
	if got := marshalArgs(t, conn.calls[len(conn.calls)-1].args); got !=
		`[{"length":262144,"offset":0,"path":"/w/a.go"}]` {
		t.Fatalf("默认读取参数 = %s", got)
	}
	if _, err := client.ReadTextFile(context.Background(), "/w/a.go", -5, 100); err != nil {
		t.Fatalf("负偏移应归零: %v", err)
	}
	if got := marshalArgs(t, conn.calls[len(conn.calls)-1].args); got !=
		`[{"length":100,"offset":0,"path":"/w/a.go"}]` {
		t.Fatalf("偏移参数 = %s", got)
	}
	conn.responses["stat"] = json.RawMessage(`{"path":"/w/a.go","type":"socket"}`)
	if _, err := client.StatFile(context.Background(), "/w/a.go"); err == nil {
		t.Fatal("未知 stat 类型应被拒绝")
	}
}

func TestFileClientReadFileRange(t *testing.T) {
	conn := &fakeFileConn{responses: map[string]json.RawMessage{
		"readFileRange": json.RawMessage(`"aGVsbG8="`),
	}}
	client, err := NewFileClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	data, err := client.ReadFileRange(context.Background(), "/w/a.pdf", 0, 0)
	if err != nil {
		t.Fatalf("ReadFileRange: %v", err)
	}
	if string(data) != "hello" {
		t.Fatalf("字节 = %q", data)
	}
	if got := marshalArgs(t, conn.calls[0].args); got !=
		`[{"length":262144,"offset":0,"path":"/w/a.pdf"}]` {
		t.Fatalf("范围参数 = %s", got)
	}
	if _, err := client.ReadFileRange(context.Background(), "/w/a.pdf", 5_000_000_000, 1024); err != nil {
		t.Fatalf("大偏移: %v", err)
	}
	if got := marshalArgs(t, conn.calls[1].args); got !=
		`[{"length":1024,"offset":5000000000,"path":"/w/a.pdf"}]` {
		t.Fatalf("大偏移参数 = %s", got)
	}
	conn.responses["readFileRange"] = json.RawMessage(`null`)
	data, err = client.ReadFileRange(context.Background(), "/w/a.pdf", 0, 10)
	if err != nil || len(data) != 0 {
		t.Fatalf("空范围 = %v, %v", data, err)
	}
	conn.responses["readFileRange"] = json.RawMessage(`{"bad":true}`)
	if _, err := client.ReadFileRange(context.Background(), "/w/a.pdf", 0, 10); err == nil {
		t.Fatal("非字节响应应被拒绝")
	}
}

func TestFileClientSearchClampsLimitAndIdentity(t *testing.T) {
	conn := &fakeFileConn{responses: map[string]json.RawMessage{
		"searchWorkspaceFiles": json.RawMessage(`[{"name":"a.ts","path":"/w/a.ts","relativePath":"a.ts","type":"file"}]`),
	}}
	client, err := NewFileClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := client.SearchWorkspaceFiles(context.Background(), "/w", "", "a", 100000)
	if err != nil || len(entries) != 1 {
		t.Fatalf("search = %#v err = %v", entries, err)
	}
	if got := marshalArgs(t, conn.calls[0].args); got !=
		`[{"limit":1000,"query":"a","rootPath":"/w"}]` {
		t.Fatalf("空 identity 不应写入参数: %s", got)
	}
	_, _ = client.SearchWorkspaceFiles(context.Background(), "/w", "id-1", "a", 20)
	if got := marshalArgs(t, conn.calls[1].args); got !=
		`[{"limit":20,"query":"a","rootPath":"/w","workspaceIdentity":"id-1"}]` {
		t.Fatalf("identity 参数 = %s", got)
	}
}

func TestFileClientErrorsAreWrapped(t *testing.T) {
	conn := &fakeFileConn{err: errors.New("连接断开")}
	client, err := NewFileClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.ReadDir(context.Background(), "/w", false); err == nil {
		t.Fatal("传输错误应返回")
	}
	if _, err := client.ReadDir(context.Background(), "", false); err == nil {
		t.Fatal("空路径应被本地拒绝")
	}
}

func TestFileWatcherClientProtocol(t *testing.T) {
	conn := &fakeFileConn{responses: map[string]json.RawMessage{
		"watch": json.RawMessage(`{"id":"w-1"}`),
	}}
	client, err := NewFileWatcherClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	id, err := client.Watch(context.Background(), "/w", false)
	if err != nil || id != "w-1" {
		t.Fatalf("watch = %q err = %v", id, err)
	}
	if conn.calls[0].channel != ChannelFileWatcher || conn.calls[0].method != "watch" {
		t.Fatalf("调用 = %+v", conn.calls[0])
	}
	if got := marshalArgs(t, conn.calls[0].args); got != `[{"path":"/w","recursive":false}]` {
		t.Fatalf("watch 参数 = %s", got)
	}
	if err := client.Unwatch(context.Background(), "w-1"); err != nil {
		t.Fatalf("unwatch: %v", err)
	}
	stream, err := client.WatchEvents(context.Background(), "w-1")
	if err != nil || stream == nil {
		t.Fatalf("监听事件失败: %v", err)
	}
	if conn.listens[0].channel != ChannelFileWatcher || conn.listens[0].event != "onDynamicChange" ||
		conn.listens[0].arg != "w-1" {
		t.Fatalf("listen = %+v", conn.listens[0])
	}

	conn.responses["watch"] = json.RawMessage(`{"id":""}`)
	if _, err := client.Watch(context.Background(), "/w", false); err == nil {
		t.Fatal("空 watcher id 应被拒绝")
	}
	if err := client.Unwatch(context.Background(), ""); err != nil {
		t.Fatalf("空 id unwatch 应为 no-op: %v", err)
	}
}

func TestFileClientSatisfiesPort(t *testing.T) {
	var _ ports.FileBrowserSource = (*FileClient)(nil)
	var _ ports.FileTreeWatcher = (*FileWatcherClient)(nil)
	var _ = contracts.FileViewerMaxTextBytes
}

func TestFileClientReadMediaPreview(t *testing.T) {
	conn := &fakeFileConn{responses: map[string]json.RawMessage{
		"readMediaPreview": json.RawMessage(`{"path":"/w/a.png","mediaType":"image/png","dataBase64":"cG5n","totalBytes":3}`),
	}}
	client, err := NewFileClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := client.ReadMediaPreview(context.Background(), "/w/a.png", 0)
	if err != nil {
		t.Fatalf("ReadMediaPreview: %v", err)
	}
	if preview.MediaType != "image/png" || string(preview.Data) != "png" || preview.TotalBytes != 3 {
		t.Fatalf("预览 = %+v", preview)
	}
	if got := marshalArgs(t, conn.calls[0].args); got != `[{"path":"/w/a.png"}]` {
		t.Fatalf("默认参数 = %s", got)
	}
	if _, err := client.ReadMediaPreview(context.Background(), "/w/a.png", 4096); err != nil {
		t.Fatalf("带上限读取: %v", err)
	}
	if got := marshalArgs(t, conn.calls[1].args); got != `[{"maxBytes":4096,"path":"/w/a.png"}]` {
		t.Fatalf("带上限参数 = %s", got)
	}

	conn.responses["readMediaPreview"] = json.RawMessage(`{"path":"/w/a.png","mediaType":"image/png","dataBase64":"!!!","totalBytes":3}`)
	if _, err := client.ReadMediaPreview(context.Background(), "/w/a.png", 0); err == nil {
		t.Fatal("损坏 base64 应被拒绝")
	}
	conn.responses["readMediaPreview"] = json.RawMessage(`{"path":"/w/a.png","mediaType":"image/png","dataBase64":"","totalBytes":0}`)
	if _, err := client.ReadMediaPreview(context.Background(), "/w/a.png", 0); err == nil {
		t.Fatal("空预览字节应被拒绝")
	}
}
