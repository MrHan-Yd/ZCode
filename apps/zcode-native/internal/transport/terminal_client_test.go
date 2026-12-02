package transport

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

const terminalProfileFixture = `{"id":"terminal-1","shell":"pwsh.exe","fontFamily":"Cascadia Mono","fontSize":14,"theme":{"background":"#101010","foreground":"#f0f0f0"},"fontFamilySource":"custom","windowsPty":{"backend":"conpty","buildNumber":26100}}`

type fakeTerminalConn struct {
	calls     []recordedCall
	listens   []recordedListen
	responses map[string]json.RawMessage
	streams   map[string]ports.EventStream
	err       error
}

func (f *fakeTerminalConn) Call(_ context.Context, channel, method string, args []any) (json.RawMessage, error) {
	f.calls = append(f.calls, recordedCall{channel: channel, method: method, args: args})
	if f.err != nil {
		return nil, f.err
	}
	if raw, ok := f.responses[channel+"."+method]; ok {
		return raw, nil
	}
	return json.RawMessage(`null`), nil
}

func (f *fakeTerminalConn) Listen(_ context.Context, channel, event string, arg any) (ports.EventStream, error) {
	f.listens = append(f.listens, recordedListen{channel: channel, event: event, arg: arg})
	if stream, ok := f.streams[event]; ok {
		return stream, nil
	}
	return nil, errors.New("缺少事件流")
}
func (f *fakeTerminalConn) Close() error                         { return nil }
func (f *fakeTerminalConn) WaitInitialize(context.Context) error { return nil }

type fakeEventStream struct {
	events chan ports.Event
	err    error
	closed bool
}

func newFakeEventStream(events ...ports.Event) *fakeEventStream {
	stream := &fakeEventStream{events: make(chan ports.Event, len(events))}
	for _, event := range events {
		stream.events <- event
	}
	close(stream.events)
	return stream
}

func (s *fakeEventStream) Events() <-chan ports.Event { return s.events }
func (s *fakeEventStream) Err() error                 { return s.err }
func (s *fakeEventStream) Close() error               { s.closed = true; return nil }

func TestTerminalClientExactRPCMapping(t *testing.T) {
	conn := &fakeTerminalConn{responses: map[string]json.RawMessage{
		"terminal.create": json.RawMessage(terminalProfileFixture),
	}}
	client, err := NewTerminalClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	profile, err := client.Create(ctx, contracts.TerminalCreateParams{Cols: 100, Rows: 30, Cwd: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	if profile.ID != "terminal-1" || profile.Shell != "pwsh.exe" || profile.Theme == nil || profile.Theme.Background == nil || *profile.Theme.Background != "#101010" {
		t.Fatalf("profile = %+v", profile)
	}
	if profile.WindowsPty == nil || profile.WindowsPty.BuildNumber == nil || *profile.WindowsPty.BuildNumber != 26100 {
		t.Fatalf("windowsPty = %+v", profile.WindowsPty)
	}
	gitAssertCall(t, conn.calls[0], "terminal", "create", `[{"cols":100,"cwd":"/work","rows":30}]`)

	if err := client.Write(ctx, "terminal-1", []byte("ls\r")); err != nil {
		t.Fatal(err)
	}
	gitAssertCall(t, conn.calls[1], "terminal", "write", `[{"data":"ls\r","id":"terminal-1"}]`)
	if err := client.Resize(ctx, "terminal-1", 120, 40); err != nil {
		t.Fatal(err)
	}
	gitAssertCall(t, conn.calls[2], "terminal", "resize", `[{"cols":120,"id":"terminal-1","rows":40}]`)
	if err := client.Dispose(ctx, "terminal-1"); err != nil {
		t.Fatal(err)
	}
	gitAssertCall(t, conn.calls[3], "terminal", "dispose", `[{"id":"terminal-1"}]`)
}

func TestTerminalClientRejectsInvalidProfile(t *testing.T) {
	cases := []string{
		`{"id":"t","shell":"s","fontFamily":"f","fontFamilySource":"other"}`,
		`{"id":"","shell":"s","fontFamily":"f","fontFamilySource":"custom"}`,
		`{"id":"t","shell":"s","fontFamily":"f","fontFamilySource":"custom","extra":1}`,
		`{"id":"t","shell":"s","fontFamily":"f","fontFamilySource":"custom","theme":{"background":""}}`,
	}
	for _, fixture := range cases {
		conn := &fakeTerminalConn{responses: map[string]json.RawMessage{"terminal.create": json.RawMessage(fixture)}}
		client, _ := NewTerminalClient(conn)
		if _, err := client.Create(context.Background(), contracts.TerminalCreateParams{Cols: 80, Rows: 24}); err == nil {
			t.Fatalf("应拒绝 profile: %s", fixture)
		}
	}
}

func TestTerminalClientEventStreams(t *testing.T) {
	data := newFakeEventStream(
		ports.Event{Channel: ChannelTerminal, Event: "onDynamicData", Data: json.RawMessage(`"hello"`)},
		ports.Event{Channel: ChannelTerminal, Event: "onDynamicData", Data: json.RawMessage(`"世界"`)},
	)
	exit := newFakeEventStream(
		ports.Event{Channel: ChannelTerminal, Event: "onDynamicExit", Data: json.RawMessage(`7`)},
	)
	conn := &fakeTerminalConn{streams: map[string]ports.EventStream{"onDynamicData": data, "onDynamicExit": exit}}
	client, _ := NewTerminalClient(conn)

	dataStream, err := client.Data(context.Background(), "terminal-1")
	if err != nil {
		t.Fatal(err)
	}
	defer dataStream.Close()
	if got := string(<-dataStream.Data()); got != "hello" {
		t.Fatalf("data=%q", got)
	}
	if got := string(<-dataStream.Data()); got != "世界" {
		t.Fatalf("data=%q", got)
	}

	exitStream, err := client.Exit(context.Background(), "terminal-1")
	if err != nil {
		t.Fatal(err)
	}
	defer exitStream.Close()
	if code := <-exitStream.Exit(); code != 7 {
		t.Fatalf("exit=%d", code)
	}
	if len(conn.listens) != 2 || conn.listens[0].channel != ChannelTerminal || conn.listens[0].event != "onDynamicData" || conn.listens[0].arg != "terminal-1" {
		t.Fatalf("listens=%+v", conn.listens)
	}
	if conn.listens[1].event != "onDynamicExit" || conn.listens[1].arg != "terminal-1" {
		t.Fatalf("listens=%+v", conn.listens)
	}
}

func TestTerminalClientRejectsMalformedEvents(t *testing.T) {
	data := newFakeEventStream(
		ports.Event{Channel: ChannelTerminal, Event: "onDynamicData", Data: json.RawMessage(`42`)},
	)
	conn := &fakeTerminalConn{streams: map[string]ports.EventStream{"onDynamicData": data}}
	client, _ := NewTerminalClient(conn)
	stream, err := client.Data(context.Background(), "terminal-1")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if _, ok := <-stream.Data(); ok {
		t.Fatal("损坏事件不能产生数据")
	}
	if stream.Err() == nil {
		t.Fatal("损坏事件必须保留协议错误")
	}
}

func TestTerminalClientAllowlist(t *testing.T) {
	if ChannelTerminal != "terminal" {
		t.Fatalf("channel=%q", ChannelTerminal)
	}
	if !DefaultAllowlist().Allows(ChannelTerminal) {
		t.Fatal("默认 allowlist 缺少 terminal")
	}
}

func TestBackgroundBashClientMapping(t *testing.T) {
	conn := &fakeTerminalConn{responses: map[string]json.RawMessage{
		"zcode-agent.backgroundBashOutputV4": json.RawMessage(`{"kind":"output","workId":"w1","status":"running","output":"hello","truncated":false,"outputPath":"/tmp/out.log"}`),
	}}
	client, _ := NewCommandClient(conn)
	target := contracts.AttachmentTarget{WorkspacePath: "/w", WorkspaceIdentity: "id", SessionID: "s1"}
	result, err := client.BackgroundBashOutput(context.Background(), target, "w1")
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsOutput() || result.Status != contracts.BackgroundBashRunning || result.Output != "hello" || result.OutputPath != "/tmp/out.log" {
		t.Fatalf("result=%+v", result)
	}
	if len(conn.calls) != 1 {
		t.Fatalf("calls=%+v", conn.calls)
	}
	want := `[{"sessionId":"s1","workId":"w1","workspaceIdentity":"id","workspacePath":"/w"}]`
	gitAssertCall(t, conn.calls[0], "zcode-agent", "backgroundBashOutputV4", want)

	conn.responses["zcode-agent.backgroundBashOutputV4"] = json.RawMessage(`{"kind":"unavailable","workId":"w1","code":"missing"}`)
	result, err = client.BackgroundBashOutput(context.Background(), target, "w1")
	if err != nil {
		t.Fatal(err)
	}
	if result.IsOutput() || result.Code != "missing" {
		t.Fatalf("result=%+v", result)
	}

	conn.responses["zcode-agent.backgroundBashOutputV4"] = json.RawMessage(`{"kind":"output","workId":"w1","status":"running","output":"x","outputPath":"/tmp/out.log","extra":true}`)
	if _, err := client.BackgroundBashOutput(context.Background(), target, "w1"); err == nil {
		t.Fatal("未知字段应拒绝")
	}
}

func TestTerminalClientNilConnection(t *testing.T) {
	var client *TerminalClient
	if _, err := client.Create(context.Background(), contracts.TerminalCreateParams{Cols: 80, Rows: 24}); err == nil {
		t.Fatal("nil client 必须报错")
	}
	if _, err := NewTerminalClientFrom(nil); err == nil {
		t.Fatal("nil source 必须报错")
	}
}
