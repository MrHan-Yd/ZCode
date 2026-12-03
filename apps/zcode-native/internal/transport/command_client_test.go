package transport

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakeCommandConn struct {
	calls    []recordedCall
	response json.RawMessage
	err      error
}

func (f *fakeCommandConn) Call(_ context.Context, channel, method string, args []any) (json.RawMessage, error) {
	f.calls = append(f.calls, recordedCall{channel: channel, method: method, args: args})
	if f.err != nil {
		return nil, f.err
	}
	return f.response, nil
}

func (f *fakeCommandConn) Listen(context.Context, string, string, any) (ports.EventStream, error) {
	return nil, nil
}

func (f *fakeCommandConn) Close() error                         { return nil }
func (f *fakeCommandConn) WaitInitialize(context.Context) error { return nil }

func TestCommandClientSubmit(t *testing.T) {
	conn := &fakeCommandConn{response: json.RawMessage(`{"commandId":"c1","status":"accepted","revisionAtDecision":2,
		"result":{"type":"inputAccepted","delivery":"startNow","inputId":"c1"}}`)}
	client, err := NewCommandClient(conn)
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	session := "s1"
	envelope, err := contracts.NewCommandEnvelope(contracts.CommandEnvelopeInput{
		CommandID: "c1", ClientID: "client-1", SessionID: &session, Type: contracts.CommandSendText,
		Payload: contracts.SendTextPayload{Text: "hi"}, IssuedAt: 1,
	})
	if err != nil {
		t.Fatalf("构造信封失败: %v", err)
	}
	ack, err := client.SubmitCommand(context.Background(), contracts.AttachmentTarget{
		WorkspacePath: "/w", WorkspaceIdentity: "id", RemoteSessionID: "r1",
	}, envelope)
	if err != nil || !ack.Accepted() || ack.Result.InputDelivery() != contracts.DeliveryStartNow {
		t.Fatalf("提交结果错误: %+v %v", ack, err)
	}
	if len(conn.calls) != 1 || conn.calls[0].channel != ChannelAgent || conn.calls[0].method != "sendConversationCommandV4" {
		t.Fatalf("调用通道/方法错误: %+v", conn.calls)
	}
	args := marshalArgs(t, conn.calls[0].args)
	for _, want := range []string{`"workspacePath":"/w"`, `"workspaceIdentity":"id"`, `"remoteSessionId":"r1"`,
		`"commandId":"c1"`, `"sessionId":"s1"`, `"text":"hi"`} {
		if !strings.Contains(args, want) {
			t.Fatalf("参数缺少 %s: %s", want, args)
		}
	}
}

func TestCommandClientRejectsMismatchedAck(t *testing.T) {
	conn := &fakeCommandConn{response: json.RawMessage(`{"commandId":"other","status":"accepted","revisionAtDecision":2}`)}
	client, _ := NewCommandClient(conn)
	session := "s1"
	envelope, _ := contracts.NewCommandEnvelope(contracts.CommandEnvelopeInput{
		CommandID: "c1", ClientID: "cl", SessionID: &session, Type: contracts.CommandSendText,
		Payload: contracts.SendTextPayload{Text: "hi"}, IssuedAt: 1,
	})
	if _, err := client.SubmitCommand(context.Background(), contracts.AttachmentTarget{WorkspacePath: "/w"}, envelope); err == nil {
		t.Fatal("commandId 不一致应报错")
	}
}

func TestCommandClientDoesNotCallOnInvalidEnvelope(t *testing.T) {
	conn := &fakeCommandConn{}
	client, _ := NewCommandClient(conn)
	if _, err := client.SubmitCommand(context.Background(), contracts.AttachmentTarget{WorkspacePath: "/w"},
		contracts.CommandEnvelope{CommandID: "c", ClientID: "cl", Type: contracts.CommandSendText}); err == nil {
		t.Fatal("非法信封应拒绝")
	}
	if len(conn.calls) != 0 {
		t.Fatal("非法信封不应发起调用")
	}
}

func TestCommandClientQuery(t *testing.T) {
	conn := &fakeCommandConn{response: json.RawMessage(`{"results":[
		{"key":{"sessionId":"s1","commandId":"c1"},"result":"unknown"}]}`)}
	client, _ := NewCommandClient(conn)
	session := "s1"
	result, err := client.QueryCommands(context.Background(), contracts.AttachmentTarget{WorkspacePath: "/w"},
		contracts.CommandsQueryParams{Commands: []contracts.CommandKey{{SessionID: &session, CommandID: "c1"}}})
	if err != nil || len(result.Results) != 1 || !result.Results[0].Unknown {
		t.Fatalf("查询结果错误: %+v %v", result, err)
	}
	if conn.calls[0].method != "queryConversationCommandsV4" {
		t.Fatalf("查询方法错误: %s", conn.calls[0].method)
	}
}

func TestCommandClientQueryRejectsInvalidParams(t *testing.T) {
	conn := &fakeCommandConn{}
	client, _ := NewCommandClient(conn)
	if _, err := client.QueryCommands(context.Background(), contracts.AttachmentTarget{}, contracts.CommandsQueryParams{}); err == nil {
		t.Fatal("空批次应拒绝")
	}
	if len(conn.calls) != 0 {
		t.Fatal("非法参数不应发起调用")
	}
}

func TestCommandClientOrchestrationState(t *testing.T) {
	conn := &fakeCommandConn{response: json.RawMessage(`{"config":{"enabled":true,"team":["general-purpose"],"maxConcurrency":2},"runs":[]}`)}
	client, err := NewCommandClient(conn)
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	limit := 4
	result, err := client.OrchestrationState(context.Background(), contracts.AttachmentTarget{
		WorkspacePath: "/w", WorkspaceIdentity: "id", RemoteSessionID: "r1",
	}, contracts.OrchestrationStateParams{SessionID: "s1", Limit: &limit})
	if err != nil || !result.Config.Enabled || result.Config.MaxConcurrency != 2 {
		t.Fatalf("查询结果错误: %+v %v", result, err)
	}
	if len(conn.calls) != 1 || conn.calls[0].channel != ChannelAgent || conn.calls[0].method != "conversationOrchestrationStateV4" {
		t.Fatalf("调用通道/方法错误: %+v", conn.calls)
	}
	args := marshalArgs(t, conn.calls[0].args)
	for _, want := range []string{`"sessionId":"s1"`, `"limit":4`, `"workspacePath":"/w"`, `"workspaceIdentity":"id"`, `"remoteSessionId":"r1"`} {
		if !strings.Contains(args, want) {
			t.Fatalf("参数缺少 %s: %s", want, args)
		}
	}
}
