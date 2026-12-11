package transport

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

const githubAuthBeginOKFixture = `{"status":"ok","deviceCode":"device-123","userCode":"ABCD-1234","verificationUri":"https://github.com/login/device","interval":5,"expiresAt":1760000000000}`

func githubAuthClientForTest(t *testing.T, conn *fakeGitConn) *GithubAuthClient {
	t.Helper()
	client, err := NewGithubAuthClientFrom(&settingsSource{conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestGithubAuthClientBeginDeviceAuth(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"github-auth.beginDeviceAuth": json.RawMessage(githubAuthBeginOKFixture),
	}}
	client := githubAuthClientForTest(t, conn)
	result, err := client.BeginDeviceAuth(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != contracts.GithubAuthBeginStatusOK || result.DeviceCode != "device-123" ||
		result.UserCode != "ABCD-1234" || result.VerificationURI != "https://github.com/login/device" ||
		result.Interval != 5 || result.ExpiresAt != 1760000000000 {
		t.Fatalf("发起结果解码错误: %+v", result)
	}
	call := conn.calls[0]
	if call.channel != "github-auth" || call.method != "beginDeviceAuth" || len(call.args) != 0 {
		t.Fatalf("发起调用=%#v", call)
	}

	for _, raw := range []string{
		`{"status":"not_configured"}`,
		`{"status":"device_flow_disabled"}`,
		`{"status":"error","message":"boom"}`,
	} {
		sub := &fakeGitConn{responses: map[string]json.RawMessage{"github-auth.beginDeviceAuth": json.RawMessage(raw)}}
		subClient := githubAuthClientForTest(t, sub)
		if _, err := subClient.BeginDeviceAuth(context.Background()); err != nil {
			t.Fatalf("带内状态 %s 被当成错误: %v", raw, err)
		}
	}
}

func TestGithubAuthClientBeginDeviceAuthRejectsInvalidResults(t *testing.T) {
	for _, raw := range []string{
		`{"status":"weird"}`,
		`{"status":"ok","userCode":"u","verificationUri":"v","interval":5,"expiresAt":1}`,
		`{"status":"ok","deviceCode":"d","verificationUri":"v","interval":5,"expiresAt":1}`,
		`{"status":"ok","deviceCode":"d","userCode":"u","verificationUri":"v","expiresAt":1}`,
		`{"status":"ok","deviceCode":"d","userCode":"u","verificationUri":"v","interval":0,"expiresAt":1}`,
		`{"status":"error","message":" "}`,
	} {
		conn := &fakeGitConn{responses: map[string]json.RawMessage{"github-auth.beginDeviceAuth": json.RawMessage(raw)}}
		client := githubAuthClientForTest(t, conn)
		_, err := client.BeginDeviceAuth(context.Background())
		if !errors.Is(err, contracts.ErrProtocol) {
			t.Fatalf("%s 应返回协议错误: %v", raw, err)
		}
	}
}

func TestGithubAuthClientPollDeviceAuthMapsOptionalInterval(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"github-auth.pollDeviceAuth": json.RawMessage(`{"status":"pending","interval":10}`),
	}}
	client := githubAuthClientForTest(t, conn)

	result, err := client.PollDeviceAuth(context.Background(), " device-123 ", 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != contracts.GithubAuthPollStatusPending || result.Interval != 10 {
		t.Fatalf("轮询结果解码错误: %+v", result)
	}
	first := conn.calls[0]
	if first.channel != "github-auth" || first.method != "pollDeviceAuth" || len(first.args) != 1 {
		t.Fatalf("轮询调用=%#v", first)
	}
	payload := first.args[0].(map[string]any)
	if payload["deviceCode"] != "device-123" || len(payload) != 1 {
		t.Fatalf("interval<=0 不应发送 interval: %#v", payload)
	}

	if _, err = client.PollDeviceAuth(context.Background(), "device-123", 10); err != nil {
		t.Fatal(err)
	}
	payload = conn.calls[1].args[0].(map[string]any)
	if payload["deviceCode"] != "device-123" || payload["interval"] != 10 {
		t.Fatalf("正 interval 应原样回传: %#v", payload)
	}
}

func TestGithubAuthClientPollDeviceAuthSuccessAndInvalid(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"github-auth.pollDeviceAuth": json.RawMessage(`{"status":"success","account":{"login":"octocat","name":"Octo","avatarUrl":"https://example.test/a.png"}}`),
	}}
	client := githubAuthClientForTest(t, conn)
	result, err := client.PollDeviceAuth(context.Background(), "device-123", 5)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != contracts.GithubAuthPollStatusSuccess || result.Account == nil ||
		result.Account.Login != "octocat" || result.Account.Name == nil || *result.Account.Name != "Octo" {
		t.Fatalf("成功轮询结果解码错误: %+v", result)
	}

	// 空 deviceCode 本地拒绝，且不得触达 RPC。
	before := len(conn.calls)
	if _, err = client.PollDeviceAuth(context.Background(), "  ", 5); err == nil {
		t.Fatal("空 deviceCode 未被拒绝")
	}
	if len(conn.calls) != before {
		t.Fatalf("空 deviceCode 不应发起 RPC: %#v", conn.calls)
	}

	for _, raw := range []string{
		`{"status":"weird"}`,
		`{"status":"pending"}`,
		`{"status":"pending","interval":0}`,
		`{"status":"success","account":{"login":" "}}`,
		`{"status":"denied","interval":5}`,
		`{"status":"error"}`,
	} {
		sub := &fakeGitConn{responses: map[string]json.RawMessage{"github-auth.pollDeviceAuth": json.RawMessage(raw)}}
		subClient := githubAuthClientForTest(t, sub)
		if _, err := subClient.PollDeviceAuth(context.Background(), "device-123", 5); !errors.Is(err, contracts.ErrProtocol) {
			t.Fatalf("%s 应返回协议错误: %v", raw, err)
		}
	}
}

func TestGithubAuthClientGetAccountAndSignOut(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{
		"github-auth.getAccount": json.RawMessage(`{"connected":true,"login":"octocat","reason":"unverified"}`),
		"github-auth.signOut":    json.RawMessage(`null`),
	}}
	client := githubAuthClientForTest(t, conn)
	state, err := client.GetAccount(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !state.Connected || state.Login == nil || *state.Login != "octocat" || state.Reason != contracts.GithubAuthReasonUnverified {
		t.Fatalf("账号态解码错误: %+v", state)
	}
	if call := conn.calls[0]; call.channel != "github-auth" || call.method != "getAccount" || len(call.args) != 0 {
		t.Fatalf("账号读取调用=%#v", call)
	}

	if err = client.SignOut(context.Background()); err != nil {
		t.Fatal(err)
	}
	if call := conn.calls[1]; call.channel != "github-auth" || call.method != "signOut" || len(call.args) != 0 {
		t.Fatalf("退出调用=%#v", call)
	}

	for _, raw := range []string{
		`{"connected":true,"reason":"reauth_required"}`,
		`{"connected":false,"reason":"other"}`,
	} {
		sub := &fakeGitConn{responses: map[string]json.RawMessage{"github-auth.getAccount": json.RawMessage(raw)}}
		subClient := githubAuthClientForTest(t, sub)
		if _, err := subClient.GetAccount(context.Background()); !errors.Is(err, contracts.ErrProtocol) {
			t.Fatalf("%s 应返回协议错误: %v", raw, err)
		}
	}
}

func TestGithubAuthClientConnectionAndErrorIdentity(t *testing.T) {
	if _, err := NewGithubAuthClientFrom(nil); err == nil {
		t.Fatal("空 source 未被拒绝")
	}
	client := githubAuthClientForTest(t, &fakeGitConn{})
	if _, err := client.BeginDeviceAuth(context.Background()); !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("空响应应返回协议错误: %v", err)
	}

	sentinel := errors.New("host down")
	conn := &fakeGitConn{err: sentinel}
	client = githubAuthClientForTest(t, conn)
	_, err := client.BeginDeviceAuth(context.Background())
	if !errors.Is(err, sentinel) {
		t.Fatalf("错误身份丢失: %v", err)
	}
	if strings.Contains(err.Error(), "deviceCode") || strings.Contains(err.Error(), "device-123") {
		t.Fatalf("RPC 错误不得携带设备码参数: %v", err)
	}
}
