package workbench

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"zcode-native/internal/contracts"
)

// ND17 展示格式化：状态词、时长、工具主文本、显示限额与 marker 文案。
// 这些函数只处理已解码的行，不读取 Host。

const (
	toolOutputMaxLines  = 64
	toolOutputMaxBytes  = 8 * 1024
	toolPrimaryMaxRunes = 140
)

func conversationTurnStateLabel(state string) string {
	switch state {
	case "running":
		return "进行中"
	case "completedSuccess":
		return "已完成"
	case "completedInterrupted":
		return "已中断"
	case "failed":
		return "失败"
	default:
		return ""
	}
}

func conversationTurnOriginLabel(origin string) string {
	switch origin {
	case "backgroundResult":
		return "后台结果"
	case "goalContinuation":
		return "目标续跑"
	case "editRerun":
		return "修改后重跑"
	case "workflowLaunch":
		return "工作流启动"
	default:
		return ""
	}
}

func conversationUserOriginLabel(origin string) string {
	switch origin {
	case "backgroundResult":
		return "后台结果"
	case "goalContinuation":
		return "目标续跑"
	case "mailbox":
		return "邮箱消息"
	case "synthetic":
		return "系统消息"
	case "workflowLaunch":
		return "工作流启动"
	default:
		return ""
	}
}

func conversationToolStatusLabel(status string) string {
	switch status {
	case "inputStreaming":
		return "准备输入"
	case "pendingApproval":
		return "等待审批"
	case "running":
		return "运行中"
	case "success":
		return "完成"
	case "error":
		return "失败"
	case "cancelled":
		return "已取消"
	default:
		return status
	}
}

func conversationSubagentStatusLabel(status string) string {
	switch status {
	case "running":
		return "运行中"
	case "success":
		return "完成"
	case "failed":
		return "失败"
	case "cancelled":
		return "已取消"
	default:
		return status
	}
}

func conversationTextStateLabel(state string) string {
	switch state {
	case "streaming":
		return "生成中…"
	case "interrupted":
		return "已中断"
	case "failed":
		return "生成失败"
	default:
		return ""
	}
}

// formatConversationDuration 复刻上游时长文案：秒级取整，最多两段，中文带空格。
func formatConversationDuration(durationMs *float64) string {
	if durationMs == nil {
		return ""
	}
	totalSeconds := int64(*durationMs/1000 + 0.5)
	if totalSeconds < 1 {
		totalSeconds = 1
	}
	days := totalSeconds / 86400
	hours := (totalSeconds % 86400) / 3600
	minutes := (totalSeconds % 3600) / 60
	seconds := totalSeconds % 60
	parts := make([]string, 0, 2)
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%d 天", days))
	}
	if hours > 0 && len(parts) < 2 {
		parts = append(parts, fmt.Sprintf("%d 小时", hours))
	}
	if minutes > 0 && len(parts) < 2 {
		parts = append(parts, fmt.Sprintf("%d 分", minutes))
	}
	if len(parts) == 0 || (len(parts) < 2 && seconds > 0) {
		parts = append(parts, fmt.Sprintf("%d 秒", seconds))
	}
	return strings.Join(parts, " ")
}

func formatToolDuration(row contracts.ConversationRow) string {
	if row.StartedAt == nil || row.EndedAt == nil {
		return ""
	}
	value := (*row.EndedAt - *row.StartedAt) * 1000
	if value < 0 {
		return ""
	}
	return formatConversationDuration(&value)
}

// toolPrimaryText 返回工具卡收起态的一行主文本。
func toolPrimaryText(row contracts.ConversationRow) string {
	if text := firstMeaningfulLine(row.InputText); text != "" {
		return truncateRunes(text, toolPrimaryMaxRunes)
	}
	if field := firstInputField(row.Input,
		"command", "file_path", "filePath", "path", "description", "prompt",
		"query", "url", "pattern", "message"); field != "" {
		return truncateRunes(firstMeaningfulLine(field), toolPrimaryMaxRunes)
	}
	for _, display := range toolDisplays(row) {
		switch {
		case display.Kind == "file_diff" && display.FilePath != "":
			return truncateRunes(display.FilePath, toolPrimaryMaxRunes)
		case display.Kind == "mcp_tool":
			return truncateRunes(strings.TrimSpace(display.ServerName+" "+display.ToolName), toolPrimaryMaxRunes)
		}
	}
	if row.Output != nil {
		return truncateRunes(firstMeaningfulLine(row.Output.Text), toolPrimaryMaxRunes)
	}
	return ""
}

func firstInputField(raw json.RawMessage, keys ...string) string {
	if len(raw) == 0 {
		return ""
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return ""
	}
	for _, key := range keys {
		if value, ok := fields[key].(string); ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func firstMeaningfulLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// toolOutputWindow 复刻 head+tail 显示限额：只裁显示，不丢状态/错误/truncated 事实。
type toolOutputWindow struct {
	Text      string
	Omitted   int
	Truncated bool
}

func truncateToolOutput(text string) toolOutputWindow {
	if text == "" {
		return toolOutputWindow{}
	}
	window := toolOutputWindow{Text: text}
	lines := strings.Split(text, "\n")
	if len(lines) > toolOutputMaxLines {
		headCount := toolOutputMaxLines * 2 / 3
		tailCount := toolOutputMaxLines - headCount
		window.Omitted = len(lines) - headCount - tailCount
		window.Text = strings.Join(lines[:headCount], "\n") + "\n…\n" +
			strings.Join(lines[len(lines)-tailCount:], "\n")
	}
	if len(window.Text) > toolOutputMaxBytes {
		headBytes := toolOutputMaxBytes * 2 / 3
		tailBytes := toolOutputMaxBytes - headBytes
		head := sliceBytesAtRune(window.Text, headBytes, true)
		tail := sliceBytesAtRune(window.Text, tailBytes, false)
		window.Text = head + "\n…\n" + tail
		window.Truncated = true
	}
	return window
}

// sliceBytesAtRune 从头部保留或从尾部保留 limit 字节，并落在 rune 边界。
func sliceBytesAtRune(text string, limit int, fromHead bool) string {
	if limit >= len(text) {
		return text
	}
	if fromHead {
		end := limit
		for end > 0 && !utf8.RuneStart(text[end]) {
			end--
		}
		return text[:end]
	}
	start := len(text) - limit
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	return text[start:]
}

func compactJSON(raw json.RawMessage, limit int) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var buffer bytes.Buffer
	if err := json.Compact(&buffer, raw); err != nil {
		return truncateRunes(string(raw), limit)
	}
	return truncateRunes(buffer.String(), limit)
}

func formatByteSize(bytes int64) string {
	switch {
	case bytes >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
	case bytes >= 1024:
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

func conversationMarkerLabel(marker *contracts.TimelineMarker) string {
	if marker == nil {
		return "时间线事件"
	}
	switch marker.Type {
	case "compact":
		label := "上下文已压缩"
		if marker.Status == "running" {
			label = "正在压缩上下文"
		} else if marker.Status == "failed" || marker.Status == "cancelled" {
			label = "上下文压缩" + markerStatusLabel(marker.Status)
		}
		if marker.TokensBefore != nil && marker.TokensAfter != nil {
			label += fmt.Sprintf("（%d → %d tokens）", *marker.TokensBefore, *marker.TokensAfter)
		}
		return label
	case "modelChange":
		to := strings.TrimSpace(marker.ToModel)
		if to == "" {
			to = marker.ToProvider
		}
		from := strings.TrimSpace(marker.FromModel)
		if from != "" && from != to {
			return fmt.Sprintf("模型切换：%s → %s", from, to)
		}
		return "模型切换为 " + to
	case "goalSet":
		if strings.TrimSpace(marker.Objective) != "" {
			return "目标：" + truncateRunes(marker.Objective, 120)
		}
		return "已设置目标"
	case "goalVerify":
		return fmt.Sprintf("目标校验 · 第 %d 轮 · %s", marker.Iteration, markerOutcomeLabel(marker.Outcome))
	case "retryNotice":
		return fmt.Sprintf("重试第 %d 次 · %s", marker.Attempt, marker.ReasonCode)
	case "checkpointRestored":
		return "已恢复检查点"
	case "forkNotice":
		return "分叉自会话 " + shortID(marker.ParentSessionID)
	case "forkCreated":
		return "已创建分叉会话 " + shortID(marker.ChildSessionID)
	default:
		return "时间线事件"
	}
}

func markerStatusLabel(status string) string {
	switch status {
	case "failed":
		return "失败"
	case "cancelled":
		return "已取消"
	case "noop":
		return "无变化"
	default:
		return status
	}
}

func markerOutcomeLabel(outcome string) string {
	switch outcome {
	case "pass":
		return "通过"
	case "notSatisfied":
		return "未满足"
	case "failed":
		return "失败"
	case "running":
		return "进行中"
	default:
		return outcome
	}
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// splitEpilogue 按 UTF-16 下标切分引擎尾注，与前端字符串下标语义一致。
func splitEpilogue(text string, epilogueStart int) (body, epilogue string) {
	if epilogueStart <= 0 {
		return "", text
	}
	units := 0
	for index, char := range text {
		width := 1
		if char > 0xFFFF {
			width = 2
		}
		if units+width > epilogueStart {
			return text[:index], text[index:]
		}
		units += width
	}
	return text, ""
}
