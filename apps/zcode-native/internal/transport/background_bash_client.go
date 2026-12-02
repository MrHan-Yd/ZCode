package transport

import (
	"context"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// BackgroundBashOutput 调用 zcode-agent.backgroundBashOutputV4，返回一次性快照。
// 不新增 work 事件流；轮询与跟随属于 app.BackgroundBashController。
func (c *CommandClient) BackgroundBashOutput(ctx context.Context, target contracts.AttachmentTarget, workID string) (contracts.BackgroundBashResult, error) {
	if strings.TrimSpace(target.SessionID) == "" || strings.TrimSpace(workID) == "" {
		return contracts.BackgroundBashResult{}, fmt.Errorf("后台 Bash 查询需要 sessionId 与 workId")
	}
	if strings.ContainsAny(workID, "\x00\r\n") || strings.ContainsAny(target.SessionID, "\x00\r\n") {
		return contracts.BackgroundBashResult{}, fmt.Errorf("后台 Bash 标识无效")
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.BackgroundBashResult{}, err
	}
	args := commandTargetArgs(target)
	args["sessionId"] = target.SessionID
	args["workId"] = workID
	raw, err := conn.Call(ctx, ChannelAgent, "backgroundBashOutputV4", []any{args})
	if err != nil {
		return contracts.BackgroundBashResult{}, fmt.Errorf("查询后台 Bash 输出失败: %w", err)
	}
	result, err := decodeBackgroundBashResult(raw)
	if err != nil {
		return contracts.BackgroundBashResult{}, err
	}
	return result, nil
}

func decodeBackgroundBashResult(raw []byte) (contracts.BackgroundBashResult, error) {
	var wire struct {
		Kind       string  `json:"kind"`
		WorkID     string  `json:"workId"`
		Status     string  `json:"status"`
		Output     string  `json:"output"`
		Truncated  bool    `json:"truncated"`
		OutputPath string  `json:"outputPath"`
		Code       *string `json:"code"`
	}
	if err := decodeTerminalJSON(raw, &wire); err != nil {
		return contracts.BackgroundBashResult{}, err
	}
	result := contracts.BackgroundBashResult{
		Kind: wire.Kind, WorkID: wire.WorkID, Status: contracts.BackgroundBashStatus(wire.Status),
		Output: wire.Output, Truncated: wire.Truncated, OutputPath: wire.OutputPath,
	}
	if wire.Code != nil {
		result.Code = *wire.Code
	}
	if err := result.Validate(); err != nil {
		return contracts.BackgroundBashResult{}, err
	}
	return result, nil
}

var _ ports.BackgroundBashReader = (*CommandClient)(nil)
