package workbench

import "strings"

// ND17 Markdown 行内解析：强调、删除线、行内代码、链接、图片、自动链接与行内公式。
//
// 未闭合的标记一律按字面文本输出，保证流式半截语法不闪错态；
// 链接 URL 只在渲染时做安全判定，解析阶段保留原文以便复制。

type mdRun struct {
	Text   string
	Bold   bool
	Italic bool
	Strike bool
	Code   bool
	Math   bool
	Link   string
	Image  bool
	Alt    string
}

func parseMarkdownInline(text string) []mdRun {
	runs := make([]mdRun, 0, 8)
	plain := make([]byte, 0, len(text))
	flush := func() {
		if len(plain) == 0 {
			return
		}
		runs = append(runs, mdRun{Text: string(plain)})
		plain = plain[:0]
	}
	for index := 0; index < len(text); {
		if text[index] == '\\' && index+1 < len(text) {
			plain = append(plain, text[index+1])
			index += 2
			continue
		}
		if text[index] == '`' {
			count := runLength(text[index:], '`')
			if end := findBacktickClose(text, index+count, count); end >= 0 {
				flush()
				content := text[index+count : end]
				if strings.HasPrefix(content, " ") && strings.HasSuffix(content, " ") &&
					strings.TrimSpace(content) != "" {
					content = content[1 : len(content)-1]
				}
				runs = append(runs, mdRun{Text: content, Code: true})
				index = end + count
				continue
			}
		}
		if strings.HasPrefix(text[index:], "![") {
			if label, url, end, ok := parseMarkdownInlineLink(text, index+1); ok {
				flush()
				runs = append(runs, mdRun{Text: label, Alt: label, Image: true, Link: url})
				index = end
				continue
			}
		}
		if text[index] == '[' {
			if label, url, end, ok := parseMarkdownInlineLink(text, index); ok {
				flush()
				runs = append(runs, applyLink(parseMarkdownInline(label), url)...)
				index = end
				continue
			}
		}
		if text[index] == '<' {
			if url, end, ok := parseMarkdownAutolink(text, index); ok {
				flush()
				runs = append(runs, mdRun{Text: url, Link: url})
				index = end
				continue
			}
		}
		for _, marker := range []struct {
			token  string
			bold   bool
			italic bool
			strike bool
		}{
			{"**", true, false, false},
			{"__", true, false, false},
			{"~~", false, false, true},
			{"*", false, true, false},
			{"_", false, true, false},
		} {
			if !strings.HasPrefix(text[index:], marker.token) {
				continue
			}
			contentStart := index + len(marker.token)
			if end := findInlineClose(text, contentStart, marker.token); end > contentStart {
				flush()
				inner := parseMarkdownInline(text[contentStart:end])
				for _, run := range inner {
					run.Bold = run.Bold || marker.bold
					run.Italic = run.Italic || marker.italic
					run.Strike = run.Strike || marker.strike
					runs = append(runs, run)
				}
				index = end + len(marker.token)
				break
			}
		}
		if index < len(text) && text[index] == '$' && !strings.HasPrefix(text[index:], "$$") {
			if end := strings.IndexByte(text[index+1:], '$'); end > 0 {
				flush()
				runs = append(runs, mdRun{Text: text[index+1 : index+1+end], Math: true})
				index = index + 1 + end + 1
				continue
			}
		}
		if index < len(text) && text[index] == '$' && strings.HasPrefix(text[index:], "$$") {
			// 行内 $$...$$ 只当普通文本，块级由块解析处理。
			plain = append(plain, '$')
			index++
			continue
		}
		plain = append(plain, text[index])
		index++
	}
	flush()
	return runs
}

func runLength(text string, marker byte) int {
	count := 0
	for count < len(text) && text[count] == marker {
		count++
	}
	return count
}

func findBacktickClose(text string, start, count int) int {
	for index := start; index < len(text); index++ {
		if text[index] != '`' {
			continue
		}
		if runLength(text[index:], '`') == count {
			return index
		}
	}
	return -1
}

// findInlineClose 查找未转义的闭合标记；没有闭合返回 -1。
func findInlineClose(text string, start int, token string) int {
	for index := start; index+len(token) <= len(text); index++ {
		if text[index] == '\\' {
			index++
			continue
		}
		if strings.HasPrefix(text[index:], token) {
			if len(token) == 1 && index+1 < len(text) && text[index+1] == token[0] {
				index++
				continue
			}
			if index == start {
				return -1
			}
			return index
		}
	}
	return -1
}

// parseMarkdownInlineLink 解析 [label](url "title")；未闭合返回 ok=false。
func parseMarkdownInlineLink(text string, start int) (label, url string, end int, ok bool) {
	if start >= len(text) || text[start] != '[' {
		return "", "", start, false
	}
	closeBracket := strings.IndexByte(text[start+1:], ']')
	if closeBracket < 0 {
		return "", "", start, false
	}
	closeBracket += start + 1
	if closeBracket+1 >= len(text) || text[closeBracket+1] != '(' {
		return "", "", start, false
	}
	closeParen := strings.IndexByte(text[closeBracket+2:], ')')
	if closeParen < 0 {
		return "", "", start, false
	}
	closeParen += closeBracket + 2
	target := strings.TrimSpace(text[closeBracket+2 : closeParen])
	if strings.HasPrefix(target, "<") && strings.Contains(target, ">") {
		target = target[1:strings.IndexByte(target, '>')]
	}
	target = linkTargetURL(target)
	label = text[start+1 : closeBracket]
	if strings.TrimSpace(label) == "" && target != "" {
		label = target
	}
	return label, target, closeParen + 1, true
}

func linkTargetURL(target string) string {
	if index := strings.IndexByte(target, ' '); index > 0 {
		rest := strings.TrimSpace(target[index+1:])
		if strings.HasPrefix(rest, "\"") || strings.HasPrefix(rest, "'") {
			return strings.TrimSpace(target[:index])
		}
	}
	return target
}

func parseMarkdownAutolink(text string, start int) (url string, end int, ok bool) {
	close := strings.IndexByte(text[start+1:], '>')
	if close < 0 {
		return "", start, false
	}
	close += start + 1
	candidate := strings.TrimSpace(text[start+1 : close])
	if !strings.Contains(candidate, ":") || strings.ContainsAny(candidate, " \t\n") {
		return "", start, false
	}
	return candidate, close + 1, true
}

func applyLink(runs []mdRun, url string) []mdRun {
	for index := range runs {
		runs[index].Link = url
	}
	return runs
}
