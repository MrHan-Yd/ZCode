package transport

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

func TestProjectionClientSubscribeAndUnsubscribe(t *testing.T) {
	conn := &fakeCommandConn{response: json.RawMessage(`{"ack":{"subscriptionId":"sub-1"}}`)}
	client, err := NewProjectionClient(conn)
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	target := contracts.AttachmentTarget{WorkspacePath: "/w", WorkspaceIdentity: "id", SessionID: "s1"}
	subscriptionID, err := client.Subscribe(context.Background(), target)
	if err != nil || subscriptionID != "sub-1" {
		t.Fatalf("订阅失败: %q %v", subscriptionID, err)
	}
	if conn.calls[0].method != "subscribeConversationV4" {
		t.Fatalf("订阅方法错误: %s", conn.calls[0].method)
	}
	if args := marshalArgs(t, conn.calls[0].args); !strings.Contains(args, `"sessionId":"s1"`) {
		t.Fatalf("订阅参数缺少 sessionId: %s", args)
	}
	if err := client.Unsubscribe(context.Background(), target, "sub-1"); err != nil {
		t.Fatalf("退订失败: %v", err)
	}
	if conn.calls[1].method != "unsubscribeConversationV4" ||
		!strings.Contains(marshalArgs(t, conn.calls[1].args), `"subscriptionId":"sub-1"`) {
		t.Fatalf("退订参数错误: %+v", conn.calls[1])
	}
}

func TestProjectionClientSubscribeRequiresAck(t *testing.T) {
	conn := &fakeCommandConn{response: json.RawMessage(`{"ack":{}}`)}
	client, _ := NewProjectionClient(conn)
	if _, err := client.Subscribe(context.Background(), contracts.AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}); err == nil {
		t.Fatal("缺 subscriptionId 应拒绝")
	}
}

func TestProjectionClientDecodeFrame(t *testing.T) {
	client, _ := NewProjectionClient(&fakeCommandConn{})
	inner := `{"topic":"conversation/s1","subscriptionId":"sub-1","fromSeq":0,"toSeq":3,"sentAt":1,
		"payload":{"kind":"snapshot","snapshot":{"protocolVersion":1,"sessionId":"s1"}}}`
	frame := `{"wireVersion":3,"kind":"complete","deliveryKind":"initial","logicalFrameId":"f1",
		"logicalFrameOrdinal":1,"topic":"conversation/s1","subscriptionId":"sub-1","frame":` + inner + `}`
	logical, err := client.DecodeFrame([]byte(frame), "s1")
	if err != nil || string(logical) != inner {
		t.Fatalf("解码失败: %s %v", logical, err)
	}
	if logical, err := client.DecodeFrame([]byte(frame), "other"); err != nil || logical != nil {
		t.Fatalf("其他 session 的帧应忽略: %s %v", logical, err)
	}
	bad := strings.Replace(frame, `"wireVersion":3`, `"wireVersion":2`, 1)
	if _, err := client.DecodeFrame([]byte(bad), "s1"); err == nil {
		t.Fatal("错误版本应拒绝")
	}
}
