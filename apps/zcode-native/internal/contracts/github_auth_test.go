package contracts

import (
	"encoding/json"
	"testing"
)

func TestGithubAuthAccountDecodeAndValidate(t *testing.T) {
	var account GithubAuthAccount
	raw := `{"login":"octocat","name":"The Octocat","avatarUrl":"https://avatars.example/u/1"}`
	if err := json.Unmarshal([]byte(raw), &account); err != nil {
		t.Fatal(err)
	}
	if account.Login != "octocat" || account.Name == nil || *account.Name != "The Octocat" ||
		account.AvatarURL == nil || *account.AvatarURL != "https://avatars.example/u/1" {
		t.Fatalf("账号字段解码错误: %+v", account)
	}
	if err := account.Validate(); err != nil {
		t.Fatalf("合法账号被拒绝: %v", err)
	}
	// login 必填；name/avatarUrl 存在时不得为空白。
	for _, invalid := range []string{
		`{}`,
		`{"login":"   "}`,
		`{"login":"a","name":"  "}`,
		`{"login":"a","avatarUrl":""}`,
	} {
		var value GithubAuthAccount
		if err := json.Unmarshal([]byte(invalid), &value); err != nil {
			t.Fatalf("解码 %s: %v", invalid, err)
		}
		if err := value.Validate(); err == nil {
			t.Errorf("接受了非法账号 %s", invalid)
		}
	}
}

func TestGithubAuthBeginResultDecodeAndValidate(t *testing.T) {
	var result GithubAuthBeginResult
	raw := `{"status":"ok","deviceCode":"dev-1","userCode":"ABCD-1234","verificationUri":"https://github.com/login/device","interval":5,"expiresAt":1760000000000}`
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatal(err)
	}
	if result.Status != GithubAuthBeginStatusOK || result.DeviceCode != "dev-1" || result.UserCode != "ABCD-1234" ||
		result.VerificationURI != "https://github.com/login/device" || result.Interval != 5 || result.ExpiresAt != 1760000000000 {
		t.Fatalf("发起结果字段解码错误: %+v", result)
	}
	if err := result.Validate(); err != nil {
		t.Fatalf("合法发起结果被拒绝: %v", err)
	}
	// 已知字段类型不符必须解码失败（verificationUri 是 camelCase tag）。
	if err := json.Unmarshal([]byte(`{"status":"ok","verificationUri":1}`), &result); err == nil {
		t.Error("verificationUri 类型不符仍被解码")
	}
	if err := json.Unmarshal([]byte(`{"status":"ok","interval":"5"}`), &result); err == nil {
		t.Error("interval 类型不符仍被解码")
	}
	for _, valid := range []string{`{"status":"not_configured"}`, `{"status":"device_flow_disabled"}`, `{"status":"error","message":"boom"}`} {
		var value GithubAuthBeginResult
		if err := json.Unmarshal([]byte(valid), &value); err != nil {
			t.Fatalf("解码 %s: %v", valid, err)
		}
		if err := value.Validate(); err != nil {
			t.Errorf("合法发起结果 %s 被拒绝: %v", valid, err)
		}
	}
	for _, invalid := range []string{
		`{"status":"bogus"}`,
		`{"status":""}`,
		// ok 缺设备码字段
		`{"status":"ok","userCode":"u","verificationUri":"v","interval":1,"expiresAt":1}`,
		`{"status":"ok","deviceCode":"d","verificationUri":"v","interval":1,"expiresAt":1}`,
		`{"status":"ok","deviceCode":"d","userCode":"u","interval":1,"expiresAt":1}`,
		// ok 的 interval/expiresAt 必须为正
		`{"status":"ok","deviceCode":"d","userCode":"u","verificationUri":"v","interval":0,"expiresAt":1}`,
		`{"status":"ok","deviceCode":"d","userCode":"u","verificationUri":"v","interval":1}`,
		// error 必须带 message
		`{"status":"error"}`,
		`{"status":"error","message":"   "}`,
	} {
		var value GithubAuthBeginResult
		if err := json.Unmarshal([]byte(invalid), &value); err != nil {
			t.Fatalf("解码 %s: %v", invalid, err)
		}
		if err := value.Validate(); err == nil {
			t.Errorf("接受了非法发起结果 %s", invalid)
		}
	}
}

func TestGithubAuthPollResultDecodeAndValidate(t *testing.T) {
	var pending GithubAuthPollResult
	if err := json.Unmarshal([]byte(`{"status":"pending","interval":8}`), &pending); err != nil {
		t.Fatal(err)
	}
	if pending.Status != GithubAuthPollStatusPending || pending.Interval != 8 || pending.Account != nil {
		t.Fatalf("pending 解码错误: %+v", pending)
	}
	if err := pending.Validate(); err != nil {
		t.Fatalf("合法 pending 被拒绝: %v", err)
	}

	var success GithubAuthPollResult
	if err := json.Unmarshal([]byte(`{"status":"success","account":{"login":"octocat","avatarUrl":"https://a.example/x"}}`), &success); err != nil {
		t.Fatal(err)
	}
	if success.Account == nil || success.Account.Login != "octocat" || success.Account.AvatarURL == nil {
		t.Fatalf("success.account 解码错误: %+v", success)
	}
	if err := success.Validate(); err != nil {
		t.Fatalf("合法 success 被拒绝: %v", err)
	}
	// success 缺 account 合法：token 有效但 GET /user 暂不可达。
	if err := (GithubAuthPollResult{Status: GithubAuthPollStatusSuccess}).Validate(); err != nil {
		t.Fatalf("无 account 的 success 被拒绝: %v", err)
	}

	for _, valid := range []string{
		`{"status":"denied"}`,
		`{"status":"expired"}`,
		`{"status":"device_flow_disabled"}`,
		`{"status":"error","message":"network"}`,
	} {
		var value GithubAuthPollResult
		if err := json.Unmarshal([]byte(valid), &value); err != nil {
			t.Fatalf("解码 %s: %v", valid, err)
		}
		if err := value.Validate(); err != nil {
			t.Errorf("合法轮询结果 %s 被拒绝: %v", valid, err)
		}
	}

	for _, invalid := range []string{
		`{"status":"bogus"}`,
		`{"status":"pending"}`,
		`{"status":"pending","interval":5,"account":{"login":"a"}}`,
		`{"status":"success","account":{"login":"   "}}`,
		`{"status":"denied","interval":5}`,
		`{"status":"expired","account":{"login":"a"}}`,
		`{"status":"device_flow_disabled","interval":1}`,
		`{"status":"error"}`,
	} {
		var value GithubAuthPollResult
		if err := json.Unmarshal([]byte(invalid), &value); err != nil {
			t.Fatalf("解码 %s: %v", invalid, err)
		}
		if err := value.Validate(); err == nil {
			t.Errorf("接受了非法轮询结果 %s", invalid)
		}
	}
}

func TestGithubAuthAccountStateValidate(t *testing.T) {
	var state GithubAuthAccountState
	raw := `{"connected":true,"login":"octocat","name":"The Octocat","avatarUrl":"https://a.example/x","reason":"unverified"}`
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		t.Fatal(err)
	}
	if !state.Connected || state.Login == nil || state.Reason != GithubAuthReasonUnverified {
		t.Fatalf("账号态解码错误: %+v", state)
	}
	if err := state.Validate(); err != nil {
		t.Fatalf("合法账号态被拒绝: %v", err)
	}
	if err := (GithubAuthAccountState{Connected: false, Reason: GithubAuthReasonReauthRequired}).Validate(); err != nil {
		t.Fatalf("reauth_required 未连接态被拒绝: %v", err)
	}
	if err := (GithubAuthAccountState{}).Validate(); err != nil {
		t.Fatalf("无 reason 账号态被拒绝: %v", err)
	}
	if err := (GithubAuthAccountState{Connected: true, Reason: GithubAuthReasonReauthRequired}).Validate(); err == nil {
		t.Error("reauth_required 却 connected=true 未拒绝")
	}
	if err := (GithubAuthAccountState{Reason: "unknown"}).Validate(); err == nil {
		t.Error("未知 reason 未拒绝")
	}
}
