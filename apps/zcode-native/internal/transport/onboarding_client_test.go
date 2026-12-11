package transport

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

func TestOnboardingRecordClientUpdateRecordPreferencesArgsAndVoidAck(t *testing.T) {
	conn := &fakeGitConn{}
	client, err := NewOnboardingRecordClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err = client.UpdateRecordPreferences(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err = client.UpdateRecordPreferences(ctx, false); err != nil {
		t.Fatal(err)
	}
	if len(conn.calls) != 2 {
		t.Fatalf("RPC 次数 = %d", len(conn.calls))
	}
	call := conn.calls[0]
	if call.channel != "onboarding-record" || call.method != "updateRecordPreferences" {
		t.Fatalf("RPC = %s.%s", call.channel, call.method)
	}
	if got := marshalArgs(t, call.args); got != `[{"memoryEnabled":true}]` {
		t.Fatalf("参数形状 = %s", got)
	}
	if got := marshalArgs(t, conn.calls[1].args); got != `[{"memoryEnabled":false}]` {
		t.Fatalf("参数形状 = %s", got)
	}
}

func TestOnboardingRecordClientRequiresNullACK(t *testing.T) {
	for _, raw := range []string{`{}`, `{"ok":true}`, `true`, `""`} {
		conn := &fakeGitConn{responses: map[string]json.RawMessage{
			"onboarding-record.updateRecordPreferences": json.RawMessage(raw),
		}}
		client, err := NewOnboardingRecordClientFrom(&settingsSource{conn: conn})
		if err != nil {
			t.Fatal(err)
		}
		if err = client.UpdateRecordPreferences(context.Background(), true); err == nil || !errors.Is(err, contracts.ErrProtocol) {
			t.Fatalf("%s 不是 null ACK，应返回协议错误: %v", raw, err)
		}
	}
}

func TestOnboardingRecordClientWrapsMethodError(t *testing.T) {
	cause := &contracts.BridgeError{Kind: contracts.ErrorKindService, Code: contracts.ProtocolErrorMethodNotFound, Message: "Method not found: updateRecordPreferences"}
	conn := &fakeGitConn{err: cause}
	client, err := NewOnboardingRecordClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	err = client.UpdateRecordPreferences(context.Background(), true)
	if err == nil {
		t.Fatal("Host 错误被吞掉")
	}
	if !strings.Contains(err.Error(), "onboarding-record.updateRecordPreferences 失败: ") {
		t.Fatalf("错误未按协议包装: %v", err)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("错误链丢失原始 BridgeError: %v", err)
	}
}

func TestOnboardingRecordClientRequiresSourceAndConnection(t *testing.T) {
	if _, err := NewOnboardingRecordClientFrom(nil); err == nil {
		t.Fatal("nil source 被接受")
	}
	client, err := NewOnboardingRecordClientFrom(&settingsSource{})
	if err != nil {
		t.Fatal(err)
	}
	if err = client.UpdateRecordPreferences(context.Background(), true); err == nil || !strings.Contains(err.Error(), "尚未连接") {
		t.Fatalf("nil 连接未被拒绝: %v", err)
	}
}

func TestOnboardingRecordClientHonorsCanceledContext(t *testing.T) {
	conn := &fakeGitConn{}
	client, err := NewOnboardingRecordClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = client.UpdateRecordPreferences(ctx, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("取消上下文未生效: %v", err)
	}
	if len(conn.calls) != 0 {
		t.Fatalf("取消后仍发起 RPC: %d", len(conn.calls))
	}
}
