package ui

import "strings"

// RuneWidth 计算单个字符在等宽终端中的显示列宽（CJK 全宽为 2，常见控制字符为 0，其余为 1）。
func RuneWidth(ch rune) int {
	if ch == 0 || ch < 0x20 || (ch >= 0x7f && ch < 0xa0) {
		return 0
	}
	code := int(ch)
	wide := (code >= 0x1100 && code <= 0x11ff) ||
		(code >= 0x2e80 && code <= 0xa4cf) ||
		(code >= 0xac00 && code <= 0xd7af) ||
		(code >= 0xf900 && code <= 0xfaff) ||
		(code >= 0xfe10 && code <= 0xfe6f) ||
		(code >= 0xff00 && code <= 0xff60) ||
		(code >= 0xffe0 && code <= 0xffe6) ||
		(code >= 0x1f300 && code <= 0x1faff) ||
		code == 0x26a1 // ⚡
	if wide {
		return 2
	}
	return 1
}

// StripANSI 去除字符串中的 ANSI CSI 控制序列。
func StripANSI(s string) string {
	if !strings.ContainsRune(s, '\x1b') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// VisibleWidth 计算忽略 ANSI 颜色序列后的实际显示宽度。
func VisibleWidth(s string) int {
	plain := StripANSI(s)
	width := 0
	for _, ch := range plain {
		width += RuneWidth(ch)
	}
	return width
}

// PadRight 按可见宽度在右侧补空格（支持含 ANSI 序列与 CJK 字符）。
func PadRight(s string, width int) string {
	current := VisibleWidth(s)
	if current >= width {
		return s
	}
	return s + strings.Repeat(" ", width-current)
}

// PadLeft 按可见宽度在左侧补空格（支持含 ANSI 序列与 CJK 字符）。
func PadLeft(s string, width int) string {
	current := VisibleWidth(s)
	if current >= width {
		return s
	}
	return strings.Repeat(" ", width-current) + s
}

// Truncate 将文本按可见宽度截断，超出时以省略号 "…" 结尾（保留纯文本安全，遇 ANSI 则先剥离再截断）。
func Truncate(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if VisibleWidth(s) <= maxWidth {
		return s
	}
	plain := StripANSI(s)
	if maxWidth == 1 {
		return "…"
	}
	limit := maxWidth - 1
	var b strings.Builder
	w := 0
	for _, ch := range plain {
		cw := RuneWidth(ch)
		if w+cw > limit {
			break
		}
		b.WriteRune(ch)
		w += cw
	}
	b.WriteRune('…')
	return b.String()
}

// Wrap 按显示宽度折行。
func Wrap(text string, width int) []string {
	if width <= 1 || VisibleWidth(text) <= width {
		return []string{text}
	}
	var lines []string
	var b strings.Builder
	w := 0
	for _, ch := range text {
		cw := RuneWidth(ch)
		if w+cw > width && b.Len() > 0 {
			lines = append(lines, b.String())
			b.Reset()
			w = 0
		}
		b.WriteRune(ch)
		w += cw
	}
	if b.Len() > 0 {
		lines = append(lines, b.String())
	}
	return lines
}
