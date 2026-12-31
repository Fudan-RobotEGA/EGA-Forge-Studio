package ui

import (
	"fmt"
	"math"
	"strings"
)

// RGB 表示 24-bit 真彩色值。
type RGB struct {
	R, G, B uint8
}

// EGA 品牌色：赛博青 -> 电光蓝。
var (
	BrandCyan = RGB{0, 229, 255}
	BrandBlue = RGB{72, 132, 255}
	BrandLime = RGB{80, 250, 123}
	BrandGold = RGB{255, 200, 87}
)

// Style 封装终端着色能力。
type Style struct {
	Color     bool
	TrueColor bool
}

func (s Style) wrap(code, text string) string {
	if !s.Color || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s Style) Bold(text string) string         { return s.wrap("1", text) }
func (s Style) Dim(text string) string          { return s.wrap("2", text) }
func (s Style) Red(text string) string          { return s.wrap("31", text) }
func (s Style) Green(text string) string        { return s.wrap("32", text) }
func (s Style) Yellow(text string) string       { return s.wrap("33", text) }
func (s Style) Blue(text string) string         { return s.wrap("34", text) }
func (s Style) Magenta(text string) string      { return s.wrap("35", text) }
func (s Style) Cyan(text string) string         { return s.wrap("36", text) }
func (s Style) Gray(text string) string         { return s.wrap("90", text) }
func (s Style) BrightRed(text string) string    { return s.wrap("1;91", text) }
func (s Style) BrightGreen(text string) string  { return s.wrap("1;92", text) }
func (s Style) BrightYellow(text string) string { return s.wrap("1;93", text) }
func (s Style) BrightCyan(text string) string   { return s.wrap("1;96", text) }
func (s Style) BrightWhite(text string) string  { return s.wrap("1;97", text) }
func (s Style) ErrorBadge(text string) string   { return s.wrap("1;97;41", text) }
func (s Style) Accent(text string) string {
	if !s.Color || text == "" {
		return text
	}
	if s.TrueColor {
		return fmt.Sprintf("\x1b[1;38;2;%d;%d;%dm%s\x1b[0m", BrandCyan.R, BrandCyan.G, BrandCyan.B, text)
	}
	return s.wrap("1;96", text)
}

// Gradient 给单行或多行文本施加水平真彩色渐变；不支持 TrueColor 时降级为亮青粗体。
func (s Style) Gradient(text string, from, to RGB) string {
	if !s.Color || text == "" {
		return text
	}
	if !s.TrueColor {
		return s.BrightCyan(text)
	}
	lines := strings.Split(text, "\n")
	maxRunes := 0
	for _, line := range lines {
		if n := len([]rune(line)); n > maxRunes {
			maxRunes = n
		}
	}
	if maxRunes <= 1 {
		return fmt.Sprintf("\x1b[1;38;2;%d;%d;%dm%s\x1b[0m", from.R, from.G, from.B, text)
	}
	var out strings.Builder
	for li, line := range lines {
		if li > 0 {
			out.WriteByte('\n')
		}
		runes := []rune(line)
		for i, ch := range runes {
			if ch == ' ' {
				out.WriteRune(' ')
				continue
			}
			t := float64(i) / float64(maxRunes-1)
			r := uint8(math.Round(float64(from.R) + (float64(to.R)-float64(from.R))*t))
			g := uint8(math.Round(float64(from.G) + (float64(to.G)-float64(from.G))*t))
			b := uint8(math.Round(float64(from.B) + (float64(to.B)-float64(from.B))*t))
			fmt.Fprintf(&out, "\x1b[1;38;2;%d;%d;%dm%c", r, g, b, ch)
		}
		out.WriteString("\x1b[0m")
	}
	return out.String()
}

// ProgressBar 渲染一条实心/空心进度条；ratio 范围为 [0, 1]。
func (s Style) ProgressBar(ratio float64, width int, colorCode string) string {
	if width < 4 {
		width = 4
	}
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	filled := int(math.Round(ratio * float64(width)))
	if filled > width {
		filled = width
	}
	if !s.Color {
		return strings.Repeat("#", filled) + strings.Repeat("-", width-filled)
	}
	if colorCode == "" {
		colorCode = "96"
	}
	bar := ""
	if filled > 0 {
		bar += s.wrap(colorCode, strings.Repeat("█", filled))
	}
	if filled < width {
		bar += s.Dim(strings.Repeat("░", width-filled))
	}
	return bar
}

// Sparkline 把一组数值映射为紧凑迷你波形字符（▁▂▃▄▅▆▇█）。
func Sparkline(values []float64) string {
	if len(values) == 0 {
		return ""
	}
	ticks := []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}
	minVal, maxVal := values[0], values[0]
	for _, v := range values[1:] {
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}
	span := maxVal - minVal
	var b strings.Builder
	for _, v := range values {
		idx := len(ticks) / 2
		if span > 1e-9 {
			idx = int(math.Round((v - minVal) / span * float64(len(ticks)-1)))
		} else if v <= 0 {
			idx = 0
		}
		if idx < 0 {
			idx = 0
		}
		if idx >= len(ticks) {
			idx = len(ticks) - 1
		}
		b.WriteRune(ticks[idx])
	}
	return b.String()
}

// EGALogo 渲染紧凑的 EGA-Forge 渐变 ASCII 标志（无边框）。
func (s Style) EGALogo() string {
	raw := strings.Join([]string{
		`  ___ ___   _      ___ ___  ___  ___ ___`,
		` | __/ __| /_\    | __/ _ \| _ \/ __| __|`,
		` | _| (_ |/ _ \   | _| (_) |   / (_ | _|`,
		` |___\___/_/ \_\  |_| \___/|_|_\\___|___|`,
	}, "\n")
	return s.Gradient(raw, BrandCyan, BrandBlue)
}

// DoctorLogo 渲染紧凑的 EGA DOCTOR 渐变 ASCII 标志。
func (s Style) DoctorLogo() string {
	raw := strings.Join([]string{
		`  ___ ___   _      ___  ___   ___ _____ ___  ___`,
		` | __/ __| /_\    |   \/ _ \ / __|_   _/ _ \| _ \`,
		` | _| (_ |/ _ \   | |) | (_) | (__ | || (_) |   /`,
		` |___\___/_/ \_\  |___/ \___/ \___||_| \___/|_|_\`,
	}, "\n")
	return s.Gradient(raw, BrandCyan, BrandBlue)
}
