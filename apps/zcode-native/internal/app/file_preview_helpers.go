package app

import (
	"zcode-native/internal/contracts"
)

func previewKey(scopeKey string, sourceType contracts.PreviewSourceType, path string) string {
	return scopeKey + "\x00" + string(sourceType) + "\x00" + contracts.NormalizePathKey(path)
}

// clampSelectionLocked 把选区限制在已加载行数内，并保证 start<=end。
func (s *filePreviewState) clampSelectionLocked() {
	lineCount := s.text.LineCount()
	if lineCount == 0 {
		s.selectionStart, s.selectionEnd = 0, 0
		return
	}
	if s.selectionStart > lineCount {
		s.selectionStart = lineCount
	}
	if s.selectionEnd > lineCount {
		s.selectionEnd = lineCount
	}
	if s.selectionStart > s.selectionEnd {
		s.selectionStart, s.selectionEnd = s.selectionEnd, s.selectionStart
	}
}
