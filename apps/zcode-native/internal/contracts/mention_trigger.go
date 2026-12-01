package contracts

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ErrInvalidMentionTrigger 表示触发词不属于当前协议。
var ErrInvalidMentionTrigger = errors.New("未知 mention 触发词")

// 本文件是 ND13 composer 触发词的纯合同，对应
// packages/ui/src/lib/promptInputTriggers.ts 与 activePromptInputToken.ts。
// 偏移量统一用 rune 下标，与 MyGo TextSelection/ReplaceText 一致。

// MentionTrigger 是一个候选面板触发符；兼容别名归一到这里，但输入层不改写用户字符。
type MentionTrigger string

const (
	MentionTriggerSlash   MentionTrigger = "/"
	MentionTriggerFile    MentionTrigger = "@"
	MentionTriggerSkill   MentionTrigger = "$"
	MentionTriggerSession MentionTrigger = "#"
	MentionTriggerPrompt  MentionTrigger = ";"
)

// IsValidMentionTrigger 判断触发符是否属于当前协议。
func IsValidMentionTrigger(trigger MentionTrigger) bool {
	switch trigger {
	case MentionTriggerSlash, MentionTriggerFile, MentionTriggerSkill,
		MentionTriggerSession, MentionTriggerPrompt:
		return true
	default:
		return false
	}
}

// ActiveMentionTrigger 是光标前一行的触发词与 query。
type ActiveMentionTrigger struct {
	Trigger MentionTrigger
	Query   string
}

// MentionToken 是光标所在候选 token 的快照。
type MentionToken struct {
	Trigger    MentionTrigger
	Query      string
	TokenStart int
	TokenEnd   int
	TokenText  string
}

// Signature 用于判断是否需要重新查询候选。
func (t MentionToken) Signature() string {
	return string(t.Trigger) + "\x00" + t.Query
}

const (
	mentionWhitespaceContent = `\t\n\v\f\r \x{00A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}`
	mentionWhitespaceClass   = `[` + mentionWhitespaceContent + `]`
)

var (
	activeMentionTriggerRE = regexp.MustCompile(
		`(^|[` + mentionWhitespaceContent + `\p{Han}\x{3000}-\x{303F}\x{FF00}-\x{FFEF}])(@)([^` +
			mentionWhitespaceContent + `/@$#¥￥]*)$`)
	activeTriggerRE = regexp.MustCompile(
		`(^|` + mentionWhitespaceClass + `)([/@$#¥￥;；])([^` + mentionWhitespaceContent + `/@$#¥￥;；]*)$`)
	domainLikeQueryRE = regexp.MustCompile(`\S\.\S`)
	hanPrefixRE       = regexp.MustCompile(`\p{Han}`)
	tokenTailRE       = regexp.MustCompile(`^[^` + mentionWhitespaceContent + `/@$#¥￥;；]*`)
)

func normalizeMentionTriggerAlias(trigger string) MentionTrigger {
	switch trigger {
	case "¥", "￥":
		// 部分键盘/输入法把 $ 输入成日元符号：只归一触发语义，不改写正文。
		return MentionTriggerSkill
	case "；":
		return MentionTriggerPrompt
	default:
		return MentionTrigger(trigger)
	}
}

// ExtractActiveMentionTrigger 解析光标前文本的触发词。
//
// `;`/`；` 必须位于行首或空白之后；`@` 允许汉字紧邻，但汉字前缀后跟域名形态 query
// 时不触发，避免把邮箱当 mention。
func ExtractActiveMentionTrigger(textBeforeCursor string) (ActiveMentionTrigger, bool) {
	match := activeMentionTriggerRE.FindStringSubmatch(textBeforeCursor)
	if match == nil {
		match = activeTriggerRE.FindStringSubmatch(textBeforeCursor)
	}
	if match == nil {
		return ActiveMentionTrigger{}, false
	}
	prefix, trigger, query := match[1], match[2], match[3]
	if hanPrefixRE.MatchString(prefix) && domainLikeQueryRE.MatchString(query) {
		return ActiveMentionTrigger{}, false
	}
	normalized := normalizeMentionTriggerAlias(trigger)
	if !IsValidMentionTrigger(normalized) {
		return ActiveMentionTrigger{}, false
	}
	return ActiveMentionTrigger{Trigger: normalized, Query: query}, true
}

// CreateMentionToken 以光标位置创建 token 快照；光标不在触发 token 上时返回 false。
func CreateMentionToken(text string, caret int) (MentionToken, bool) {
	runes := []rune(text)
	if caret < 0 || caret > len(runes) {
		return MentionToken{}, false
	}
	active, ok := ExtractActiveMentionTrigger(string(runes[:caret]))
	if !ok {
		return MentionToken{}, false
	}
	queryLen := utf8.RuneCountInString(active.Query)
	start := caret - queryLen - 1
	if start < 0 {
		return MentionToken{}, false
	}
	return MentionToken{
		Trigger:    active.Trigger,
		Query:      active.Query,
		TokenStart: start,
		TokenEnd:   caret,
		TokenText:  string(runes[start:caret]),
	}, true
}

// ReconcileMentionToken 在光标只移动时保留 token 快照，只有文本变化或移出 token 才重算。
func ReconcileMentionToken(previous *MentionToken, text string, caret int, selectionOnly bool) (MentionToken, bool) {
	if !selectionOnly || previous == nil {
		return CreateMentionToken(text, caret)
	}
	runes := []rune(text)
	if previous.TokenStart < 0 || previous.TokenEnd > len(runes) || previous.TokenStart > previous.TokenEnd {
		return CreateMentionToken(text, caret)
	}
	if string(runes[previous.TokenStart:previous.TokenEnd]) != previous.TokenText {
		return CreateMentionToken(text, caret)
	}
	if caret < previous.TokenStart+1 || caret > previous.TokenEnd {
		return MentionToken{}, false
	}
	return *previous, true
}

// MentionTokenTailLength 只计算光标后与候选未输入后缀能对上的尾部长度。
//
// 空 query 或光标后没有正文时不吞尾部；已经输入完整候选时没有“未输入后缀”，也不吞。
func MentionTokenTailLength(token MentionToken, textAfterCursor string, candidates []string) int {
	if token.Query == "" {
		return 0
	}
	tail := tokenTailRE.FindString(textAfterCursor)
	if tail == "" {
		return 0
	}
	query := strings.ToLower(token.Query)
	maxMatched := 0
	for _, raw := range candidates {
		candidate := strings.TrimSpace(strings.TrimLeft(raw, "/@$#¥￥;；"))
		if candidate == "" {
			continue
		}
		lower := strings.ToLower(candidate)
		if !strings.HasPrefix(lower, query) {
			continue
		}
		expected := []rune(lower[len(query):])
		if len(expected) == 0 {
			continue
		}
		typed := []rune(strings.ToLower(tail))
		limit := min(len(typed), len(expected))
		matched := 0
		for matched < limit && typed[matched] == expected[matched] {
			matched++
		}
		if matched > maxMatched {
			maxMatched = matched
		}
	}
	return maxMatched
}

// MentionReplacementEnd 返回应被替换的结束位置：token 末尾加上匹配的尾部。
func MentionReplacementEnd(text string, token MentionToken, candidates []string) int {
	runes := []rune(text)
	end := token.TokenEnd
	if end > len(runes) {
		end = len(runes)
	}
	tail := MentionTokenTailLength(token, string(runes[end:]), candidates)
	return min(end+tail, len(runes))
}
