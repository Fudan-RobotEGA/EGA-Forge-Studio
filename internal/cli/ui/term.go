// Package ui 提供 EGA-CLI 统一的终端能力探测、渲染原语与动效实现。
package ui

import (
	"io"
	"os"
	"strconv"
	"strings"
)

// IsTTY 判断文件描述符是否连接到交互式终端。
func IsTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// StdinIsTTY 判断标准输入是否连接到终端。
func StdinIsTTY() bool { return IsTTY(os.Stdin) }

// StdoutIsTTY 判断标准输出是否连接到终端。
func StdoutIsTTY() bool { return IsTTY(os.Stdout) }

// StderrIsTTY 判断标准错误是否连接到终端。
func StderrIsTTY() bool { return IsTTY(os.Stderr) }

// WriterIsTTY 判断给定 io.Writer 是否指向终端。
func WriterIsTTY(w io.Writer) bool {
	if f, ok := w.(*os.File); ok {
		return IsTTY(f)
	}
	return false
}

// ColorDisabled 判断环境变量是否明确禁用了颜色与 ANSI 控制序列。
func ColorDisabled() bool {
	if os.Getenv("NO_COLOR") != "" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") {
		return true
	}
	return false
}

// ForceColorEnabled 判断环境变量是否强制开启颜色。
func ForceColorEnabled() bool {
	v := strings.TrimSpace(os.Getenv("FORCE_COLOR"))
	return v != "" && v != "0" && !strings.EqualFold(v, "false")
}

// ColorEnabled 判断面向指定写入目标时是否启用彩色输出。
func ColorEnabled(w io.Writer) bool {
	if ColorDisabled() {
		return false
	}
	if ForceColorEnabled() {
		return true
	}
	if !WriterIsTTY(w) {
		return false
	}
	return EnableVirtualTerminal()
}

// SupportsTrueColor 判断当前终端是否支持 24-bit 真彩色渐变。
func SupportsTrueColor() bool {
	if ColorDisabled() {
		return false
	}
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	if strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") {
		return true
	}
	if os.Getenv("WT_SESSION") != "" {
		return true
	}
	tp := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	switch tp {
	case "iterm.app", "wezterm", "vscode", "ghostty", "hyper", "rio", "alacritty":
		return true
	}
	term := strings.ToLower(os.Getenv("TERM"))
	if strings.Contains(term, "kitty") || strings.Contains(term, "ghostty") || strings.Contains(term, "direct") {
		return true
	}
	return ForceColorEnabled()
}

// TerminalSize 返回终端的列数与行数；探测失败时回退到 80×24。
func TerminalSize() (cols, rows int) {
	cols, rows = 80, 24
	if c, r, ok := osTerminalSize(); ok {
		cols, rows = c, r
	} else {
		if c, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && c > 0 {
			cols = c
		}
		if r, err := strconv.Atoi(os.Getenv("LINES")); err == nil && r > 0 {
			rows = r
		}
	}
	if cols < 40 {
		cols = 40
	}
	if rows < 12 {
		rows = 12
	}
	return cols, rows
}

// TerminalWidth 返回终端列宽，回退 80。
func TerminalWidth() int {
	cols, _ := TerminalSize()
	return cols
}
