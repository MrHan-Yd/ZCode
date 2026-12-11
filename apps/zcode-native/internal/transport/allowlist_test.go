package transport

import (
	"context"
	"errors"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

func TestDefaultAllowlistIncludesNd33Channels(t *testing.T) {
	if ChannelGithubAuth != "github-auth" || ChannelModelSmartConfig != "model-smart-config" {
		t.Fatalf("公开 channel 名与协议表不一致: %s / %s", ChannelGithubAuth, ChannelModelSmartConfig)
	}
	allowlist := DefaultAllowlist()
	for _, channel := range []string{ChannelGithubAuth, ChannelModelSmartConfig, ChannelProviderSettings} {
		if !allowlist.Allows(channel) {
			t.Fatalf("默认 allowlist 缺少 %s", channel)
		}
	}
	for _, denied := range []string{"github-auth ", "model-smart", "eval", "credential"} {
		if allowlist.Allows(denied) {
			t.Fatalf("不应扩大公开边界: %s", denied)
		}
	}
}

func TestDefaultAllowlistIncludesNd37ServiceChannels(t *testing.T) {
	if ChannelMemory != "memory" || ChannelPromptLibrary != "prompt-library" || ChannelOnboardingRecord != "onboarding-record" {
		t.Fatalf("ND37 channel 名与协议表不一致: %s / %s / %s", ChannelMemory, ChannelPromptLibrary, ChannelOnboardingRecord)
	}
	allowlist := DefaultAllowlist()
	for _, channel := range []string{ChannelMemory, ChannelPromptLibrary, ChannelOnboardingRecord} {
		if !allowlist.Allows(channel) {
			t.Fatalf("默认 allowlist 缺少 %s", channel)
		}
	}
	for _, denied := range []string{"memory ", "memories", "prompt_library", "prompt-library ", "onboarding-record ", "onboarding-records"} {
		if allowlist.Allows(denied) {
			t.Fatalf("不应扩大公开边界: %s", denied)
		}
	}
}

func TestChannelAllowsNd33ChannelAndRejectsUnknown(t *testing.T) {
	channel, peer, cleanup := newReadyChannel(t)
	defer cleanup()
	ctx := context.Background()

	resultCh := make(chan callResult, 1)
	go func() {
		raw, err := channel.Call(ctx, ChannelModelSmartConfig, "read", nil)
		resultCh <- callResult{raw: raw, err: err}
	}()
	header, _, err := peer.read()
	if err != nil {
		t.Fatalf("读取请求失败: %v", err)
	}
	if header[2] != ChannelModelSmartConfig || header[3] != "read" {
		t.Fatalf("请求头=%#v", header)
	}
	if err := peer.send([]any{int32(contracts.ResponseTypePromiseOK), header[1]},
		JSONValue{Raw: []byte(`{"filePath":"p","remoteUrl":"r","revision":"x","present":false,"entries":[]}`)}); err != nil {
		t.Fatalf("发送响应失败: %v", err)
	}
	select {
	case result := <-resultCh:
		if result.err != nil {
			t.Fatalf("允许的 channel 调用失败: %v", result.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("调用未返回")
	}

	if _, err := channel.Call(ctx, "unknown-channel", "read", nil); !errors.Is(err, contracts.ErrDenied) {
		t.Fatalf("未知 channel 应被拒绝: %v", err)
	}
}
