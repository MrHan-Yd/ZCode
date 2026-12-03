package contracts

import (
	"math"
	"net/url"
	"strings"
	"unicode"
)

// 本文件是 ND25 PDF 的选区、字符命中与链接命中纯函数。

// IsSafePDFLink 只允许用户可见的普通外链协议。
func IsSafePDFLink(uri string) bool {
	parsed, err := url.Parse(strings.TrimSpace(uri))
	if err != nil || parsed.Scheme == "" {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "mailto":
		return true
	default:
		return false
	}
}

// PDFCharIndexAt 返回点 (x,y)（PDF 点，左上原点）命中的字符索引；
// 未命中矩形时返回同一行最近字符，保证拖选可以越过行尾。
func PDFCharIndexAt(chars []PDFCharBox, x, y float64) int {
	if len(chars) == 0 {
		return -1
	}
	for i, ch := range chars {
		if x >= ch.Left && x <= ch.Right && y >= ch.Top && y <= ch.Bottom {
			return i
		}
	}
	best, bestDistance := -1, math.MaxFloat64
	for i, ch := range chars {
		centerX := (ch.Left + ch.Right) / 2
		if y < ch.Top-2 || y > ch.Bottom+2 {
			continue
		}
		distance := math.Abs(x - centerX)
		if distance < bestDistance {
			best, bestDistance = i, distance
		}
	}
	if best >= 0 {
		return best
	}
	for i, ch := range chars {
		centerX := (ch.Left + ch.Right) / 2
		centerY := (ch.Top + ch.Bottom) / 2
		distance := math.Hypot(x-centerX, y-centerY)
		if distance < bestDistance {
			best, bestDistance = i, distance
		}
	}
	return best
}

// PDFNormalizeSelection 返回闭区间 [start,end]；空选择返回 -1,-1。
func PDFNormalizeSelection(anchor, focus, count int) (int, int) {
	if count <= 0 || anchor < 0 || focus < 0 {
		return -1, -1
	}
	if anchor >= count {
		anchor = count - 1
	}
	if focus >= count {
		focus = count - 1
	}
	if anchor > focus {
		anchor, focus = focus, anchor
	}
	return anchor, focus
}

// PDFSelectedText 把闭区间字符拼接为文本；跨行插入换行，同一行的大间距插入空格。
func PDFSelectedText(chars []PDFCharBox, start, end int) string {
	start, end = PDFNormalizeSelection(start, end, len(chars))
	if start < 0 {
		return ""
	}
	var out strings.Builder
	var previous PDFCharBox
	for i := start; i <= end; i++ {
		ch := chars[i]
		if i > start {
			if !pdfSameLine(previous, ch) {
				out.WriteByte('\n')
			} else if pdfGapIsSpace(previous, ch) {
				out.WriteByte(' ')
			}
		}
		if ch.Rune != 0 {
			out.WriteRune(ch.Rune)
		}
		previous = ch
	}
	return out.String()
}

func pdfSameLine(a, b PDFCharBox) bool {
	overlap := math.Min(a.Bottom, b.Bottom) - math.Max(a.Top, b.Top)
	height := math.Min(a.Bottom-a.Top, b.Bottom-b.Top)
	return height > 0 && overlap > height*0.5
}

func pdfGapIsSpace(previous, current PDFCharBox) bool {
	if unicode.IsSpace(previous.Rune) || unicode.IsSpace(current.Rune) {
		return false
	}
	gap := current.Left - previous.Right
	height := math.Min(previous.Bottom-previous.Top, current.Bottom-current.Top)
	averageWidth := ((previous.Right - previous.Left) + (current.Right - current.Left)) / 2
	if averageWidth < height*0.2 {
		averageWidth = height
	}
	// 普通字距不能变成空格；只有明显的词间距才补空格，显式空格字符另计。
	return gap > height*0.5 && gap > averageWidth*0.5
}

// PDFSelectionRects 把选区按行合并为矩形；返回 PDF 点坐标。
func PDFSelectionRects(chars []PDFCharBox, start, end int) [][4]float64 {
	start, end = PDFNormalizeSelection(start, end, len(chars))
	if start < 0 {
		return nil
	}
	rects := make([][4]float64, 0, 8)
	run := [4]float64{chars[start].Left, chars[start].Top, chars[start].Right, chars[start].Bottom}
	for i := start + 1; i <= end; i++ {
		ch := chars[i]
		if pdfSameLine(chars[i-1], ch) && ch.Left <= run[2]+(ch.Bottom-ch.Top) {
			run[2] = math.Max(run[2], ch.Right)
			run[1] = math.Min(run[1], ch.Top)
			run[3] = math.Max(run[3], ch.Bottom)
			continue
		}
		rects = append(rects, run)
		run = [4]float64{ch.Left, ch.Top, ch.Right, ch.Bottom}
	}
	rects = append(rects, run)
	return rects
}

// PDFWordRange 返回 index 所在词的闭区间；词边界为空白与常见 ASCII 标点。
func PDFWordRange(chars []PDFCharBox, index int) (int, int) {
	if index < 0 || index >= len(chars) {
		return -1, -1
	}
	if !pdfWordRune(chars[index].Rune) {
		return index, index
	}
	start, end := index, index
	for start > 0 && chars[start-1].Rune != 0 && pdfWordRune(chars[start-1].Rune) &&
		pdfSameLine(chars[start-1], chars[start]) {
		start--
	}
	for end+1 < len(chars) && chars[end+1].Rune != 0 && pdfWordRune(chars[end+1].Rune) &&
		pdfSameLine(chars[end], chars[end+1]) {
		end++
	}
	return start, end
}

func pdfWordRune(r rune) bool {
	if unicode.IsSpace(r) {
		return false
	}
	switch r {
	case '.', ',', ';', ':', '!', '?', '(', ')', '[', ']', '{', '}', '"', '\'',
		'“', '”', '‘', '’', '，', '。', '；', '：', '！', '？', '（', '）', '【', '】':
		return false
	default:
		return true
	}
}

// PDFLinkAt 返回点 (x,y)（PDF 点，左上原点）命中的最后一个链接；后绘制的优先。
func PDFLinkAt(links []PDFLink, x, y float64) (PDFLink, bool) {
	for i := len(links) - 1; i >= 0; i-- {
		link := links[i]
		if x >= link.Left && x <= link.Right && y >= link.Top && y <= link.Bottom {
			return link, true
		}
	}
	return PDFLink{}, false
}
