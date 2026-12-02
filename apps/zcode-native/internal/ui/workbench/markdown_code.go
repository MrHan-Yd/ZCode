package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND17 代码高亮：受控的关键词/字符串/注释/数字着色，不执行代码，也不引入外部高亮引擎。
// 未知语言退化为单色，复制始终可用。

var codeKeywords = map[string]struct{}{
	"break": {}, "case": {}, "chan": {}, "const": {}, "continue": {}, "default": {},
	"defer": {}, "else": {}, "fallthrough": {}, "for": {}, "func": {}, "go": {},
	"goto": {}, "if": {}, "import": {}, "interface": {}, "map": {}, "package": {},
	"range": {}, "return": {}, "select": {}, "struct": {}, "switch": {}, "type": {},
	"var": {}, "class": {}, "def": {}, "from": {}, "as": {}, "async": {}, "await": {},
	"try": {}, "catch": {}, "finally": {}, "throw": {}, "new": {}, "this": {}, "super": {},
	"extends": {}, "implements": {}, "public": {}, "private": {}, "protected": {},
	"static": {}, "readonly": {}, "enum": {}, "namespace": {}, "declare": {},
	"let": {}, "export": {}, "yield": {}, "in": {}, "of": {}, "typeof": {}, "instanceof": {},
	"void": {}, "null": {}, "undefined": {}, "true": {}, "false": {}, "nil": {},
	"fn": {}, "mut": {}, "impl": {}, "trait": {}, "pub": {}, "use": {}, "match": {},
	"where": {}, "loop": {}, "mod": {}, "crate": {}, "ref": {}, "move": {},
	"elif": {}, "except": {}, "raise": {}, "pass": {}, "with": {}, "lambda": {},
	"global": {}, "nonlocal": {}, "assert": {}, "del": {}, "and": {}, "or": {}, "not": {},
	"is": {}, "None": {}, "True": {}, "False": {}, "self": {},
}

var codeLineComment = map[string]string{
	"go": "//", "ts": "//", "tsx": "//", "js": "//", "jsx": "//", "java": "//",
	"c": "//", "cpp": "//", "rust": "//", "swift": "//", "kotlin": "//",
	"sh": "#", "bash": "#", "zsh": "#", "python": "#", "py": "#", "yaml": "#",
	"yml": "#", "toml": "#", "ruby": "#", "r": "#",
}

func normalizeCodeLanguage(language string) string {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(language)))
	if len(fields) == 0 {
		return ""
	}
	switch fields[0] {
	case "golang":
		return "go"
	case "typescript", "tsx":
		return "ts"
	case "javascript", "jsx", "mjs", "cjs":
		return "js"
	case "shell", "console":
		return "sh"
	case "python3", "py":
		return "python"
	case "c++":
		return "cpp"
	case "jsonc":
		return "json"
	default:
		return fields[0]
	}
}

// highlightCode 把代码切成带色 span；每行保留换行以维持块内布局。
func highlightCode(language, code string, palette theme.Palette) []ui.Span {
	lang := normalizeCodeLanguage(language)
	if lang == "diff" || lang == "patch" {
		return highlightDiff(code, palette)
	}
	foreground := palette.MustColor(tokens.ColorForeground)
	subtle := palette.MustColor(tokens.ColorForegroundSubtle)
	keyword := palette.MustColor(tokens.ColorAccent)
	stringColor := palette.MustColor(tokens.ColorSuccess)
	numberColor := palette.MustColor(tokens.ColorWarning)
	commentMarker := codeLineComment[lang]

	spans := make([]ui.Span, 0, 24)
	for _, line := range splitMarkdownLines(code) {
		spans = append(spans, highlightCodeLine(line, commentMarker, palette,
			foreground, subtle, keyword, stringColor, numberColor)...)
		spans = append(spans, ui.Span{Text: "\n"})
	}
	return spans
}

func highlightCodeLine(line, commentMarker string, palette theme.Palette,
	foreground, subtle, keyword, stringColor, numberColor ui.Color) []ui.Span {
	spans := make([]ui.Span, 0, 8)
	trimmed := strings.TrimSpace(line)
	if commentMarker != "" && strings.HasPrefix(trimmed, commentMarker) {
		return append(spans, ui.Span{Text: line, Color: subtle})
	}
	for index := 0; index < len(line); {
		char := line[index]
		if commentMarker != "" && strings.HasPrefix(line[index:], commentMarker) {
			spans = append(spans, ui.Span{Text: line[index:], Color: subtle})
			return spans
		}
		if char == '"' || char == '\'' || char == '`' {
			end := index + 1
			for end < len(line) {
				if line[end] == '\\' {
					end += 2
					continue
				}
				if line[end] == char {
					end++
					break
				}
				end++
			}
			if end > len(line) {
				end = len(line)
			}
			spans = append(spans, ui.Span{Text: line[index:end], Color: stringColor})
			index = end
			continue
		}
		if char >= '0' && char <= '9' {
			end := index + 1
			for end < len(line) && (isCodeDigit(line[end]) || line[end] == '.') {
				end++
			}
			spans = append(spans, ui.Span{Text: line[index:end], Color: numberColor})
			index = end
			continue
		}
		if isCodeIdentStart(char) {
			end := index + 1
			for end < len(line) && isCodeIdent(line[end]) {
				end++
			}
			word := line[index:end]
			if _, ok := codeKeywords[word]; ok {
				spans = append(spans, ui.Span{Text: word, Color: keyword, Weight: 600})
			} else {
				spans = append(spans, ui.Span{Text: word, Color: foreground})
			}
			index = end
			continue
		}
		spans = append(spans, ui.Span{Text: line[index : index+1], Color: foreground})
		index++
	}
	return spans
}

func highlightDiff(code string, palette theme.Palette) []ui.Span {
	spans := make([]ui.Span, 0, 16)
	foreground := palette.MustColor(tokens.ColorForeground)
	added := palette.MustColor(tokens.ColorDiffAddedForeground)
	removed := palette.MustColor(tokens.ColorDiffRemovedForeground)
	for _, line := range splitMarkdownLines(code) {
		color := foreground
		switch {
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			color = added
		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			color = removed
		}
		spans = append(spans, ui.Span{Text: line, Color: color}, ui.Span{Text: "\n"})
	}
	return spans
}

func isCodeDigit(value byte) bool { return value >= '0' && value <= '9' }

func isCodeIdentStart(value byte) bool {
	return value == '_' || value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
}

func isCodeIdent(value byte) bool { return isCodeIdentStart(value) || isCodeDigit(value) }
