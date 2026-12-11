package transport

import (
	"bytes"
	"context"
	"fmt"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// OnboardingRecordClient 只访问窗口 base Host 的 onboarding-record 偏好镜像服务。
//
// 镜像失败不是设置写入失败；调用方按 best-effort 处理，缺失方法用
// contracts.IsServiceMethodUnavailable 降级。
type OnboardingRecordClient struct{ source ports.ChannelSource }

func NewOnboardingRecordClientFrom(source ports.ChannelSource) (*OnboardingRecordClient, error) {
	if source == nil {
		return nil, fmt.Errorf("onboarding-record client 需要原生 Host 连接来源")
	}
	return &OnboardingRecordClient{source: source}, nil
}

func (c *OnboardingRecordClient) UpdateRecordPreferences(ctx context.Context, memoryEnabled bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c == nil || c.source == nil {
		return fmt.Errorf("onboarding-record client 未初始化")
	}
	conn, err := c.source.Channel()
	if err != nil {
		return fmt.Errorf("onboarding-record Host 连接不可用: %w", err)
	}
	if conn == nil {
		return fmt.Errorf("onboarding-record Host 尚未连接")
	}
	raw, err := conn.Call(ctx, ChannelOnboardingRecord, "updateRecordPreferences", []any{map[string]any{"memoryEnabled": memoryEnabled}})
	if err != nil {
		return fmt.Errorf("%s.updateRecordPreferences 失败: %w", ChannelOnboardingRecord, err)
	}
	// Host 的写方法以 JSON null 表示 void ACK；其它形状视为协议错误而不是成功。
	if !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("%w: onboarding-record 写入未返回 void ACK", contracts.ErrProtocol)
	}
	return nil
}

var _ ports.OnboardingRecordGateway = (*OnboardingRecordClient)(nil)
